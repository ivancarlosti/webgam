package services

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

const (
	// outputFlushInterval coalesces the output of a chatty command. `show
	// filelist` on a large Drive prints thousands of lines per second and one
	// SSE frame per PTY read is what froze the browser: the pane has to paint
	// (and re-layout) every single frame it receives.
	outputFlushInterval = 60 * time.Millisecond
)

// emit publishes an event to the replay buffer and to the live listeners.
func (r *run) emit(event RunEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.emitLocked(event)
}

// emitLocked is emit for callers that already hold the run lock.
func (r *run) emitLocked(event RunEvent) {
	r.sequence++
	event.Sequence = r.sequence
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	r.history = append(r.history, event)
	limit := r.replay
	if limit <= 0 {
		limit = defaultReplayEvents
	}
	if len(r.history) > limit {
		r.history = append(r.history[:0], r.history[len(r.history)-limit:]...)
	}
	// The event log is what makes a replay possible once the window above has
	// dropped the beginning of a long run.
	r.artifact.persist(event)
	for ch := range r.subscribers {
		select {
		case ch <- event:
		default:
			// A stalled listener loses lines instead of blocking the run; it
			// can always re-read the run once it catches up.
		}
	}
}

// meta writes a transcript line the server produced itself. The line is part of
// stdout, so the stored run shows the whole story, and it streams as a meta
// event so the console can style it differently from GAM output.
func (r *run) meta(text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stdout.Append(text)
	// Whatever the command printed so far comes before this line.
	r.flushPendingLocked()
	r.emitLocked(RunEvent{Type: EventMeta, Stream: "meta", Data: text})
}

// chunk is the sink handed to the runner. The text is buffered and published by
// the flush timer, so a burst of reads costs one event instead of a few hundred.
// It also keeps the byte/line counters and appends to the artifact.
func (r *run) chunk(stream, text string) {
	if text == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	newlines := int64(strings.Count(text, "\n"))
	partial := !strings.HasSuffix(text, "\n")
	now := time.Now().UTC()
	r.lastOutput = &now
	if stream == "stderr" {
		r.stderr.Append(text)
		r.pendingErr.WriteString(text)
		r.bytesErr += int64(len(text))
		r.linesErr += newlines
		r.partialErr = partial
	} else {
		r.stdout.Append(text)
		r.pendingOut.WriteString(text)
		r.bytesOut += int64(len(text))
		r.linesOut += newlines
		r.partialOut = partial
	}
	r.artifact.write(stream, text)
	r.scheduleFlushLocked()
}

// scheduleFlushLocked arms the coalescing timer. One timer is enough: while it
// is pending every chunk only grows the buffer.
func (r *run) scheduleFlushLocked() {
	if r.flushTimer != nil {
		return
	}
	r.flushTimer = time.AfterFunc(outputFlushInterval, r.flushPending)
}

// flushPending publishes what the command printed since the last flush.
func (r *run) flushPending() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.flushPendingLocked()
}

// flushPendingLocked emits at most one stdout and one stderr event. Every caller
// that publishes something else first flushes, so the transcript stays ordered:
// a step banner never overtakes the output of the previous step.
func (r *run) flushPendingLocked() {
	if r.flushTimer != nil {
		r.flushTimer.Stop()
		r.flushTimer = nil
	}
	// A frame is bounded: one SSE frame the browser must parse and paint is what
	// used to freeze the tab, and one oversized event would not fit in the event
	// log either.
	for r.pendingOut.Len() > 0 {
		r.emitLocked(RunEvent{Type: EventStdout, Stream: "stdout", Data: takeFrame(&r.pendingOut)})
	}
	for r.pendingErr.Len() > 0 {
		r.emitLocked(RunEvent{Type: EventStderr, Stream: "stderr", Data: takeFrame(&r.pendingErr)})
	}
}

// maxEventFrame bounds the output one event carries. A PTY read is 32 KiB, so
// this only splits the output of a command that produced more than that between
// two ticks of the coalescing timer.
const maxEventFrame = 32 * 1024

// takeFrame removes and returns at most maxEventFrame bytes of the pending
// output, cutting on a rune boundary so the frame stays valid UTF-8.
func takeFrame(pending *strings.Builder) string {
	text := pending.String()
	if len(text) <= maxEventFrame {
		pending.Reset()
		return text
	}
	cut := runeBoundary(text, maxEventFrame)
	frame := text[:cut]
	pending.Reset()
	pending.WriteString(text[cut:])
	return frame
}

// view renders the current state of the run.
func (r *run) view() RunView {
	r.mu.Lock()
	defer r.mu.Unlock()
	duration := int64(0)
	if r.startedAt != nil {
		end := time.Now().UTC()
		if r.finishedAt != nil {
			end = *r.finishedAt
		}
		duration = end.Sub(*r.startedAt).Milliseconds()
	}
	batchID := (*uint)(nil)
	if r.batchID > 0 {
		id := r.batchID
		batchID = &id
	}
	return RunView{
		ID:              r.id,
		ProjectSlug:     r.project,
		Command:         r.command,
		Argv:            r.argv,
		Status:          r.status,
		ExitCode:        r.exitCode,
		Stdout:          r.stdout.String(),
		Stderr:          r.stderr.String(),
		Truncated:       r.truncated,
		OutputTruncated: r.truncated,
		OutputComplete:  r.artifact.complete(),
		BytesStdout:     r.bytesOut,
		BytesStderr:     r.bytesErr,
		LinesStdout:     countedLines(r.linesOut, r.partialOut),
		LinesStderr:     countedLines(r.linesErr, r.partialErr),
		LastOutputAt:    r.lastOutput,
		TimeoutSeconds:  int(r.timeout / time.Second),
		MaxOutputBytes:  r.maxOutput,
		BatchID:         batchID,
		Interactive:     r.interactive,
		Error:           r.runError,
		Operator:        r.operator,
		ClientIP:        r.clientIP,
		Source:          r.source,
		StartedAt:       r.startedAt,
		FinishedAt:      r.finishedAt,
		DurationMS:      duration,
		CreatedAt:       r.createdAt,
		Action:          r.action,
		Steps:           stepRecords(r.steps),
	}
}

// stepRecords renders the steps of a live run for the API.
func stepRecords(steps []RunStep) []models.RunStepRecord {
	if len(steps) == 0 {
		return []models.RunStepRecord{}
	}
	records := make([]models.RunStepRecord, len(steps))
	for index, step := range steps {
		records[index] = models.RunStepRecord{
			Title:   step.Title,
			Argv:    step.Argv,
			Command: gam.Join(step.Argv),
		}
	}
	return records
}

func (s *Runs) view(job *run) *RunView {
	view := job.view()
	return &view
}

// runViewFromModel renders a stored run.
func runViewFromModel(row *models.Run) RunView {
	return RunView{
		ID:              row.ID,
		ProjectSlug:     row.ProjectSlug,
		Command:         row.Command,
		Argv:            row.Argv(),
		Status:          row.Status,
		ExitCode:        row.ExitCode,
		Stdout:          row.Stdout,
		Stderr:          row.Stderr,
		Truncated:       row.Truncated,
		OutputTruncated: row.OutputTruncated,
		OutputComplete:  row.OutputComplete,
		BytesStdout:     row.BytesStdout,
		BytesStderr:     row.BytesStderr,
		LinesStdout:     row.LinesStdout,
		LinesStderr:     row.LinesStderr,
		LastOutputAt:    row.LastOutputAt,
		TimeoutSeconds:  row.TimeoutSeconds,
		MaxOutputBytes:  row.MaxOutputBytes,
		BatchID:         row.BatchID,
		Interactive:     row.Interactive,
		Error:           row.Error,
		Operator:        row.Operator,
		ClientIP:        row.ClientIP,
		Source:          row.Source,
		StartedAt:       row.StartedAt,
		FinishedAt:      row.FinishedAt,
		DurationMS:      row.DurationMS,
		CreatedAt:       row.CreatedAt,
		Action:          row.Action,
		Steps:           row.Steps(),
	}
}

// Get returns one run, live or stored.
func (s *Runs) Get(ctx context.Context, id uint) (RunView, error) {
	if job := s.live(id); job != nil {
		return job.view(), nil
	}
	var row models.Run
	err := s.db.WithContext(ctx).First(&row, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return RunView{}, NotFound(CodeNotFound, "unknown run %d", id)
	}
	if err != nil {
		return RunView{}, As(err)
	}
	return runViewFromModel(&row), nil
}

// RunFilter narrows the run history.
type RunFilter struct {
	Project string
	Status  string
	// Since asks only for the runs newer than one id, which is what a polling
	// client needs in order to fetch what it has not seen yet.
	Since  uint
	Limit  int
	Offset int
}

// List returns the newest runs first. The output is omitted: the history page
// only needs the metadata, and the detail endpoint returns the rest.
func (s *Runs) List(ctx context.Context, filter RunFilter) ([]RunView, int64, error) {
	query := s.db.WithContext(ctx).Model(&models.Run{})
	if filter.Project != "" {
		query = query.Where("project_slug = ?", filter.Project)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Since > 0 {
		query = query.Where("id > ?", filter.Since)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, As(err)
	}
	rows := make([]models.Run, 0, clampLimit(filter.Limit))
	if err := query.Order("id DESC").Limit(clampLimit(filter.Limit)).Offset(maxOffset(filter.Offset)).
		Find(&rows).Error; err != nil {
		return nil, 0, As(err)
	}
	views := make([]RunView, 0, len(rows))
	for index := range rows {
		view := runViewFromModel(&rows[index])
		view.Stdout, view.Stderr = "", ""
		views = append(views, view)
	}
	return views, total, nil
}

// Prune deletes the runs older than the cut-off, artifact folders included.
func (s *Runs) Prune(ctx context.Context, before time.Time) (int64, error) {
	var ids []uint
	if err := s.db.WithContext(ctx).Model(&models.Run{}).
		Where("created_at < ?", before).Pluck("id", &ids).Error; err != nil {
		return 0, As(err)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	result := s.db.WithContext(ctx).Where("id IN ?", ids).Delete(&models.Run{})
	if result.Error != nil {
		return 0, As(result.Error)
	}
	// The transcript is gone from the database; the files must not outlive it,
	// or the retention setting would only clean half of the footprint.
	for _, id := range ids {
		if err := os.RemoveAll(s.paths.RunDir(id)); err != nil {
			s.log.Warn("cannot remove the artifacts of a pruned run", "run", id, "error", err)
		}
	}
	return result.RowsAffected, nil
}

// maxReplayEvents bounds how many events one reconnect can hold in memory. A
// run produces thousands of events, not millions; the cap only protects the
// server from a hostile or corrupted log.
const maxReplayEvents = 200000

// readEventsFile returns the events of a run that are newer than since.
func readEventsFile(path string, since int64) ([]RunEvent, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	events := make([]RunEvent, 0, 256)
	for scanner.Scan() {
		var event RunEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			// A torn line is the tail of a run that died mid-write; the rest of
			// the log is still valid.
			continue
		}
		if event.Sequence <= since {
			continue
		}
		events = append(events, event)
		if len(events) >= maxReplayEvents {
			break
		}
	}
	return events, scanner.Err()
}

// Stream replays the events after since and then follows the run until it ends.
// The returned channel is closed when the run ends or the context is canceled.
// The replay is lossless: when the memory window no longer covers since, the
// events come from the artifact instead of a snapshot.
func (s *Runs) Stream(ctx context.Context, id uint, since int64) (<-chan RunEvent, error) {
	if since < 0 {
		since = 0
	}
	job := s.live(id)
	if job == nil {
		return s.streamStored(ctx, id, since)
	}

	live := make(chan RunEvent, 512)
	job.mu.Lock()
	if len(job.subscribers) >= maxSubscribers {
		job.mu.Unlock()
		return nil, Unavailable(CodeUnavailable, "too many listeners on this run")
	}
	// The history covers since when its oldest event is the one right after it.
	covered := len(job.history) == 0 || job.history[0].Sequence <= since+1
	replay := make([]RunEvent, 0, len(job.history))
	if covered {
		for _, event := range job.history {
			if event.Sequence > since {
				replay = append(replay, event)
			}
		}
	}
	terminal := job.status.Terminal()
	if !terminal {
		job.subscribers[live] = struct{}{}
	}
	job.mu.Unlock()

	if !covered {
		// Subscribe first, then read the log: an event emitted in between lands
		// in the channel and is dropped by the sequence filter, never lost.
		events, err := readEventsFile(s.paths.RunEventsPath(id), since)
		if err != nil {
			s.log.Debug("cannot replay the event log of a run", "run", id, "error", err)
			job.mu.Lock()
			for _, event := range job.history {
				if event.Sequence > since {
					replay = append(replay, event)
				}
			}
			job.mu.Unlock()
		} else {
			replay = events
		}
	}

	out := make(chan RunEvent, 512)
	go func() {
		defer close(out)
		defer func() {
			job.mu.Lock()
			delete(job.subscribers, live)
			job.mu.Unlock()
		}()
		last := since
		send := func(event RunEvent) bool {
			if event.Sequence <= last {
				return true
			}
			last = event.Sequence
			select {
			case out <- event:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for _, event := range replay {
			if !send(event) {
				return
			}
		}
		if terminal {
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-live:
				if !send(event) {
					return
				}
			case <-job.finished:
				// The end event is already queued; drain it before closing.
				for {
					select {
					case event := <-live:
						if !send(event) {
							return
						}
					default:
						return
					}
				}
			}
		}
	}()
	return out, nil
}

// streamStored answers the stream of a run that is no longer in memory: the
// event log when the run was spooled, plus the terminal snapshot.
func (s *Runs) streamStored(ctx context.Context, id uint, since int64) (<-chan RunEvent, error) {
	view, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	events, logErr := readEventsFile(s.paths.RunEventsPath(id), since)
	if logErr != nil {
		s.log.Debug("cannot replay the event log of a finished run", "run", id, "error", logErr)
	}
	out := make(chan RunEvent, 512)
	go func() {
		defer close(out)
		send := func(event RunEvent) bool {
			select {
			case out <- event:
				return true
			case <-ctx.Done():
				return false
			}
		}
		// The snapshot is a state marker, not a position in the stream, so it
		// carries no sequence: giving it one would make the client drop the
		// events of the log that come after it. The end frame continues the log,
		// so the id a client stores for its next reconnect never rewinds.
		next := since
		for _, event := range events {
			if event.Sequence > next {
				next = event.Sequence
			}
		}
		if !send(RunEvent{
			Type: EventSnapshot, Status: view.Status,
			ExitCode: view.ExitCode, At: time.Now().UTC(),
		}) {
			return
		}
		for _, event := range events {
			if !send(event) {
				return
			}
		}
		send(RunEvent{
			Sequence: next + 1, Type: EventEnd, Status: view.Status,
			ExitCode: view.ExitCode, Error: view.Error,
			Truncated: view.Truncated, At: time.Now().UTC(),
		})
	}()
	return out, nil
}

// Cancel stops a live run.
func (s *Runs) Cancel(ctx context.Context, operator, clientIP string, id uint) (RunView, error) {
	job := s.live(id)
	if job == nil {
		view, err := s.Get(ctx, id)
		if err != nil {
			return RunView{}, err
		}
		if view.Status.Terminal() {
			return RunView{}, Conflict(CodeRunFinished, "the run has already finished")
		}
		return RunView{}, Conflict(CodeRunFinished, "the run is no longer attached to this server")
	}
	job.mu.Lock()
	if job.status.Terminal() {
		job.mu.Unlock()
		return RunView{}, Conflict(CodeRunFinished, "the run has already finished")
	}
	job.canceled = true
	process := job.process
	cancel := job.cancel
	job.mu.Unlock()

	if process != nil {
		process.Cancel()
	}
	if cancel != nil {
		cancel()
	}
	s.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionRunCancel,
		Project: job.project, Target: job.command, Detail: "canceled",
	})
	return s.Get(ctx, id)
}

// Write forwards a line to an interactive run (an OAuth code, a y/n prompt).
func (s *Runs) Write(ctx context.Context, id uint, text string) error {
	job := s.live(id)
	if job == nil {
		return Conflict(CodeRunFinished, "the run is no longer active")
	}
	if len(text) > 4096 {
		return BadRequest(CodeInvalidRequest, "the input is longer than 4096 bytes")
	}
	if strings.ContainsRune(text, 0) {
		return BadRequest(CodeInvalidRequest, "the input contains a NUL byte")
	}
	job.mu.Lock()
	interactive := job.interactive
	process := job.process
	status := job.status
	job.mu.Unlock()
	if !interactive {
		return BadRequest(CodeInvalidRequest, "the run does not accept input")
	}
	if process == nil || status.Terminal() {
		return Conflict(CodeRunFinished, "the run has already finished")
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := process.Write(text); err != nil {
		return Conflict(CodeRunFinished, "%v", err)
	}
	return nil
}
