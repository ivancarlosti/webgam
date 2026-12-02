package services

import (
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/ivancarlosti/webgam/internal/gam"
)

// newArtifactForTest builds an artifact inside a temporary mount.
func newArtifactForTest(t *testing.T, budget int64) (*runArtifact, *gam.Paths) {
	t.Helper()
	paths, err := gam.NewPaths(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewPaths: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return openRunArtifact(paths, log, 1, budget), paths
}

// readFile reads one artifact back.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// TestArtifactDisabledKeepsTheOldBehaviour covers GAM_RUN_OUTPUT_MAX_BYTES=0.
func TestArtifactDisabledKeepsTheOldBehaviour(t *testing.T) {
	artifact, paths := newArtifactForTest(t, 0)
	if artifact != nil {
		t.Fatal("a zero budget must not open an artifact")
	}
	// The run code calls every method unconditionally.
	artifact.write("stdout", "hello\n")
	artifact.persist(RunEvent{Sequence: 1, Type: EventStdout, Data: "hello\n"})
	if artifact.complete() || artifact.bytes("stdout") != 0 {
		t.Error("a nil artifact must report an incomplete, empty one")
	}
	artifact.close()
	if _, err := os.Stat(paths.RunDir(1)); !os.IsNotExist(err) {
		t.Errorf("no folder must be created when the budget is zero: %v", err)
	}
}

// TestArtifactSpoolsBothStreams is the R1 case: the file holds what the buffer
// dropped.
func TestArtifactSpoolsBothStreams(t *testing.T) {
	artifact, paths := newArtifactForTest(t, 1<<20)
	if artifact == nil {
		t.Fatal("the artifact was not opened")
	}
	artifact.write("stdout", "email,role\n")
	artifact.write("stdout", "a@b.c,admin\n")
	artifact.write("stderr", "warning\n")
	if got := readFile(t, paths.RunStdoutPath(1)); got != "email,role\na@b.c,admin\n" {
		t.Errorf("stdout artifact = %q", got)
	}
	if got := readFile(t, paths.RunStderrPath(1)); got != "warning\n" {
		t.Errorf("stderr artifact = %q", got)
	}
	if !artifact.complete() {
		t.Error("an artifact under its budget is complete")
	}
	if got := artifact.bytes("stdout"); got != 23 {
		t.Errorf("bytes(stdout) = %d, want 23", got)
	}
	info, err := os.Stat(paths.RunStdoutPath(1))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o640 {
		t.Errorf("mode = %o, want 640", mode)
	}
	artifact.close()
}

// TestArtifactStopsAtItsBudget checks the cap and the "not complete" flag.
func TestArtifactStopsAtItsBudget(t *testing.T) {
	artifact, paths := newArtifactForTest(t, 8)
	artifact.write("stdout", "0123456789")
	artifact.write("stdout", "ignored")
	artifact.close()
	if got := readFile(t, paths.RunStdoutPath(1)); got != "01234567" {
		t.Errorf("artifact = %q, want the first 8 bytes", got)
	}
	if artifact.complete() {
		t.Error("a capped artifact is not complete")
	}
}

// TestArtifactCutsOnARuneBoundary keeps the file valid UTF-8.
func TestArtifactCutsOnARuneBoundary(t *testing.T) {
	artifact, paths := newArtifactForTest(t, 3)
	artifact.write("stdout", "ééé") // six bytes, two bytes per rune
	artifact.close()
	got := readFile(t, paths.RunStdoutPath(1))
	if got != "é" {
		t.Errorf("artifact = %q, want one whole rune", got)
	}
	if artifact.complete() {
		t.Error("a rune cut is still a truncation of the stream")
	}
}

// TestArtifactEventLogIsReplayable is the R6 case: the log can be read back and
// filtered by sequence.
func TestArtifactEventLogIsReplayable(t *testing.T) {
	artifact, paths := newArtifactForTest(t, 1<<20)
	artifact.persist(RunEvent{Sequence: 1, Type: EventStdout, Stream: "stdout", Data: "one\n"})
	artifact.persist(RunEvent{Sequence: 2, Type: EventStdout, Stream: "stdout", Data: "two\n"})
	artifact.persist(RunEvent{Sequence: 3, Type: EventEnd})
	artifact.close()

	all, err := readEventsFile(paths.RunEventsPath(1), 0)
	if err != nil {
		t.Fatalf("readEventsFile: %v", err)
	}
	if len(all) != 3 || all[2].Type != EventEnd {
		t.Fatalf("events = %+v", all)
	}
	tail, err := readEventsFile(paths.RunEventsPath(1), 1)
	if err != nil {
		t.Fatalf("readEventsFile: %v", err)
	}
	if len(tail) != 2 || tail[0].Sequence != 2 {
		t.Fatalf("events after 1 = %+v", tail)
	}
	if !artifact.complete() {
		t.Error("writing the event log must not mark the artifact incomplete")
	}
}

// TestArtifactEventLogHasItsOwnBudget keeps the replay possible even when the
// output budget is tiny: one frame is up to 32 KiB, so the log cannot share it.
func TestArtifactEventLogHasItsOwnBudget(t *testing.T) {
	cases := map[int64]int64{
		1024:             minEventLogBytes,
		8 << 20:          8 << 20,
		256 << 20:        maxEventLogBytes,
		4 << 30:          maxEventLogBytes,
		minEventLogBytes: minEventLogBytes,
	}
	for budget, want := range cases {
		if got := eventLogBudget(budget); got != want {
			t.Errorf("eventLogBudget(%d) = %d, want %d", budget, got, want)
		}
	}
}

// TestArtifactEventLogStopsAtItsBudget keeps the volume bounded.
func TestArtifactEventLogStopsAtItsBudget(t *testing.T) {
	artifact, paths := newArtifactForTest(t, 1024)
	payload := strings.Repeat("x", 8*1024)
	for sequence := int64(1); sequence <= 500; sequence++ {
		artifact.persist(RunEvent{Sequence: sequence, Type: EventStdout, Data: payload})
	}
	artifact.close()
	events, err := readEventsFile(paths.RunEventsPath(1), 0)
	if err != nil {
		t.Fatalf("readEventsFile: %v", err)
	}
	if len(events) == 0 || len(events) >= 500 {
		t.Fatalf("the log kept %d events, want a bounded number", len(events))
	}
	info, err := os.Stat(paths.RunEventsPath(1))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() > maxEventLogBytes {
		t.Errorf("the log is %d bytes, above the ceiling", info.Size())
	}
}

// TestReadEventsFileIgnoresATornLine covers a run that died mid-write.
func TestReadEventsFileIgnoresATornLine(t *testing.T) {
	paths, err := gam.NewPaths(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewPaths: %v", err)
	}
	if err := paths.EnsureRunDir(2); err != nil {
		t.Fatalf("EnsureRunDir: %v", err)
	}
	content := "{\"sequence\":1,\"type\":\"stdout\",\"data\":\"ok\\n\"}\n{\"sequence\":2,\"ty"
	if err := os.WriteFile(paths.RunEventsPath(2), []byte(content), 0o640); err != nil {
		t.Fatalf("write: %v", err)
	}
	events, err := readEventsFile(paths.RunEventsPath(2), 0)
	if err != nil {
		t.Fatalf("readEventsFile: %v", err)
	}
	if len(events) != 1 || events[0].Data != "ok\n" {
		t.Fatalf("events = %+v", events)
	}
}

// TestReadEventsFileReportsAMissingLog keeps the caller in control of the
// fallback.
func TestReadEventsFileReportsAMissingLog(t *testing.T) {
	if _, err := readEventsFile("/nonexistent/events.jsonl", 0); err == nil {
		t.Fatal("a missing log must be an error")
	}
}
