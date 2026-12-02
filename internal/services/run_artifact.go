package services

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"unicode/utf8"

	"github.com/ivancarlosti/webgam/internal/gam"
)

// runArtifact spools the output of one run to disk, under its own byte budget.
// The in-memory buffers keep feeding the console (they stay small on purpose);
// the artifact is what a client downloads when it needs the whole CSV of a large
// export, and it is what makes an SSE replay possible after the memory window
// is gone.
//
// A nil *runArtifact is the "not spooling" case: every method accepts a nil
// receiver, so the run code needs no branches when artifacts are disabled.
type runArtifact struct {
	log    *slog.Logger
	id     uint
	budget int64

	mu          sync.Mutex
	stdout      *os.File
	stderr      *os.File
	events      *os.File
	written     map[string]int64
	capped      map[string]bool
	eventLen    int64
	eventsLimit int64
	eventsFull  bool
	closed      bool
	failures    int
}

// maxArtifactFailures is how many write errors are logged per run: a full disk
// would otherwise turn one run into thousands of identical warnings.
const maxArtifactFailures = 3

// Bounds of the event log. It is a duplicate of the output in JSON, so it gets
// its own budget: a floor, because a replay must hold at least a few whole
// frames, and a ceiling, because a 256 MiB export must not double its footprint
// on disk just to be replayable.
const (
	minEventLogBytes = 1 << 20
	maxEventLogBytes = 32 << 20
)

// eventLogBudget is the space the event log of one run may use.
func eventLogBudget(outputBudget int64) int64 {
	return min(max(outputBudget, minEventLogBytes), maxEventLogBytes)
}

// openRunArtifact creates runs/<id>/ and opens the three files. It returns nil
// when the budget is zero or when the folder cannot be prepared: the run then
// continues with the in-memory transcript only, exactly like before.
func openRunArtifact(paths *gam.Paths, log *slog.Logger, id uint, budget int64) *runArtifact {
	if budget <= 0 {
		return nil
	}
	if err := paths.EnsureRunDir(id); err != nil {
		log.Warn("cannot create the artifact folder of a run", "run", id, "error", err)
		return nil
	}
	artifact := &runArtifact{
		log: log, id: id, budget: budget,
		eventsLimit: eventLogBudget(budget),
		written:     map[string]int64{},
		capped:      map[string]bool{},
	}
	stdout, err := createArtifactFile(paths.RunStdoutPath(id))
	if err != nil {
		log.Warn("cannot open the stdout artifact of a run", "run", id, "error", err)
		return nil
	}
	stderr, err := createArtifactFile(paths.RunStderrPath(id))
	if err != nil {
		log.Warn("cannot open the stderr artifact of a run", "run", id, "error", err)
		_ = stdout.Close()
		return nil
	}
	events, err := createArtifactFile(paths.RunEventsPath(id))
	if err != nil {
		log.Warn("cannot open the event log of a run", "run", id, "error", err)
		_ = stdout.Close()
		_ = stderr.Close()
		return nil
	}
	artifact.stdout = stdout
	artifact.stderr = stderr
	artifact.events = events
	return artifact
}

// createArtifactFile creates one artifact: readable by the group, never by
// others. The content is the output of a command that may hold user data.
func createArtifactFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", path, err)
	}
	// OpenFile honours the umask; the mode is enforced once more so a permissive
	// umask cannot expose the artifact.
	if err := file.Chmod(0o640); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("chmod %s: %w", path, err)
	}
	return file, nil
}

// write appends one chunk of GAM output. The budget is per stream, and the cut
// is made on a rune boundary so the artifact stays valid UTF-8.
func (a *runArtifact) write(stream, text string) {
	if a == nil || text == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.capped[stream] {
		return
	}
	file := a.stdout
	if stream == "stderr" {
		file = a.stderr
	}
	if file == nil {
		return
	}
	remaining := a.budget - a.written[stream]
	if remaining <= 0 {
		a.capped[stream] = true
		return
	}
	if int64(len(text)) > remaining {
		text = text[:runeBoundary(text, int(remaining))]
		a.capped[stream] = true
	}
	if _, err := file.WriteString(text); err != nil {
		a.failLocked("cannot append to the artifact of a run", err)
		return
	}
	a.written[stream] += int64(len(text))
}

// runeBoundary walks back from cut until a rune starts, so a truncated multibyte
// character is dropped instead of written half.
func runeBoundary(text string, cut int) int {
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return cut
}

// persist appends one event to the event log, which is what a reconnecting
// client replays. The log has its own budget: it duplicates the output as JSON,
// and the frames of a chatty command are bounded so a replay stays possible even
// when the output budget is small.
func (a *runArtifact) persist(event RunEvent) {
	if a == nil || a.events == nil {
		return
	}
	line, err := json.Marshal(event)
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.eventsFull {
		return
	}
	if a.eventLen+int64(len(line))+1 > a.eventsLimit {
		a.eventsFull = true
		return
	}
	if _, err := a.events.Write(append(line, '\n')); err != nil {
		a.failLocked("cannot append to the event log of a run", err)
		return
	}
	a.eventLen += int64(len(line)) + 1
}

// failLocked records a write error, logging only the first few.
func (a *runArtifact) failLocked(action string, err error) {
	a.failures++
	if a.failures > maxArtifactFailures {
		return
	}
	a.log.Warn(action, "run", a.id, "error", err)
}

// complete reports whether the artifact holds everything GAM wrote: no stream
// hit the budget and no write failed.
func (a *runArtifact) complete() bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.failures == 0 && !a.capped["stdout"] && !a.capped["stderr"]
}

// bytes returns how much of one stream reached the artifact.
func (a *runArtifact) bytes(stream string) int64 {
	if a == nil {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.written[stream]
}

// close flushes and closes the three files. The flags stay readable afterwards,
// so a view rendered after the run settled still reports the right answer.
func (a *runArtifact) close() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	a.closed = true
	for _, file := range []*os.File{a.stdout, a.stderr, a.events} {
		if file != nil {
			_ = file.Close()
		}
	}
}
