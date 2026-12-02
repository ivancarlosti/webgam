package services

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ivancarlosti/webgam/internal/gam"
)

// newStreamRun builds the minimum state the stream needs: buffers, a subscriber
// set and the finished channel. No database, no process.
func newStreamRun() *run {
	return &run{
		id:          1,
		stdout:      gam.NewBuffer(1 << 20),
		stderr:      gam.NewBuffer(1 << 20),
		subscribers: map[chan RunEvent]struct{}{},
		finished:    make(chan struct{}),
	}
}

// historyOf returns the events published so far, copied under the lock.
func historyOf(job *run) []RunEvent {
	job.mu.Lock()
	defer job.mu.Unlock()
	out := make([]RunEvent, len(job.history))
	copy(out, job.history)
	return out
}

func TestChunksAreCoalesced(t *testing.T) {
	job := newStreamRun()
	job.chunk("stdout", "line 1\n")
	job.chunk("stdout", "line 2\n")
	job.chunk("stdout", "line 3\n")

	if events := historyOf(job); len(events) != 0 {
		t.Fatalf("chunks must wait for the flush, got %d events", len(events))
	}

	job.flushPending()

	events := historyOf(job)
	if len(events) != 1 {
		t.Fatalf("flush produced %d events, want 1", len(events))
	}
	if events[0].Type != EventStdout || events[0].Stream != "stdout" {
		t.Errorf("event = %q/%q, want stdout/stdout", events[0].Type, events[0].Stream)
	}
	if events[0].Data != "line 1\nline 2\nline 3\n" {
		t.Errorf("data = %q", events[0].Data)
	}
	if events[0].Sequence != 1 {
		t.Errorf("sequence = %d, want 1", events[0].Sequence)
	}
	if got := job.view().Stdout; got != "line 1\nline 2\nline 3\n" {
		t.Errorf("stored stdout = %q", got)
	}
}

func TestFlushKeepsStdoutAndStderrApart(t *testing.T) {
	job := newStreamRun()
	job.chunk("stdout", "out\n")
	job.chunk("stderr", "err\n")
	job.flushPending()

	events := historyOf(job)
	if len(events) != 2 {
		t.Fatalf("flush produced %d events, want 2", len(events))
	}
	if events[0].Type != EventStdout || events[0].Data != "out\n" {
		t.Errorf("first event = %q/%q", events[0].Type, events[0].Data)
	}
	if events[1].Type != EventStderr || events[1].Data != "err\n" {
		t.Errorf("second event = %q/%q", events[1].Type, events[1].Data)
	}
	if events[1].Sequence <= events[0].Sequence {
		t.Errorf("sequences must increase: %d then %d", events[0].Sequence, events[1].Sequence)
	}
}

func TestMetaFlushesPendingOutputFirst(t *testing.T) {
	job := newStreamRun()
	job.chunk("stdout", "step output\n")
	job.meta("\n> step 2\n")
	job.chunk("stdout", "more\n")
	job.flushPending()

	events := historyOf(job)
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(events), events)
	}
	if events[0].Type != EventStdout || events[0].Data != "step output\n" {
		t.Errorf("first event = %q/%q", events[0].Type, events[0].Data)
	}
	if events[1].Type != EventMeta || events[1].Data != "\n> step 2\n" {
		t.Errorf("second event = %q/%q", events[1].Type, events[1].Data)
	}
	if events[2].Type != EventStdout || events[2].Data != "more\n" {
		t.Errorf("third event = %q/%q", events[2].Type, events[2].Data)
	}
	// The transcript keeps the banner between the two bursts.
	if got := job.view().Stdout; got != "step output\n\n> step 2\nmore\n" {
		t.Errorf("stored stdout = %q", got)
	}
}

func TestFlushTimerPublishesOnItsOwn(t *testing.T) {
	job := newStreamRun()
	channel := make(chan RunEvent, 8)
	job.mu.Lock()
	job.subscribers[channel] = struct{}{}
	job.mu.Unlock()

	job.chunk("stdout", "async\n")

	select {
	case event := <-channel:
		if event.Type != EventStdout || event.Data != "async\n" {
			t.Fatalf("event = %q/%q", event.Type, event.Data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the flush timer never published the pending output")
	}
}

func TestFlushWithoutOutputEmitsNothing(t *testing.T) {
	job := newStreamRun()
	job.flushPending()
	job.meta("only meta\n")
	job.flushPending()
	if events := historyOf(job); len(events) != 1 || events[0].Type != EventMeta {
		t.Fatalf("events = %+v, want a single meta event", events)
	}
}

// TestTakeFrameBoundsTheEventSize keeps one event from carrying a whole export:
// 32 KiB is what the browser paints per frame, and what the event log has room
// for.
func TestTakeFrameBoundsTheEventSize(t *testing.T) {
	pending := &strings.Builder{}
	pending.WriteString(strings.Repeat("a", maxEventFrame*3+7))
	frame := takeFrame(pending)
	if len(frame) != maxEventFrame {
		t.Fatalf("frame = %d bytes, want %d", len(frame), maxEventFrame)
	}
	if pending.Len() != maxEventFrame*2+7 {
		t.Fatalf("pending = %d bytes", pending.Len())
	}

	small := &strings.Builder{}
	small.WriteString("one line\n")
	if got := takeFrame(small); got != "one line\n" {
		t.Errorf("frame = %q", got)
	}
	if small.Len() != 0 {
		t.Errorf("the builder must be drained, %d bytes left", small.Len())
	}

	// A multibyte character is never cut in half.
	wide := &strings.Builder{}
	wide.WriteString(strings.Repeat("é", maxEventFrame))
	got := takeFrame(wide)
	if len(got) > maxEventFrame {
		t.Errorf("frame = %d bytes, above the bound", len(got))
	}
	if !utf8.ValidString(got) {
		t.Error("the frame must stay valid UTF-8")
	}
}

// TestFlushSplitsABigBurst covers the run side: a burst larger than one frame
// becomes several stdout events, in order.
func TestFlushSplitsABigBurst(t *testing.T) {
	job := newStreamRun()
	burst := strings.Repeat("x", maxEventFrame*2+10)
	job.chunk("stdout", burst)
	job.flushPending()

	events := historyOf(job)
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3", len(events))
	}
	var joined strings.Builder
	for _, event := range events {
		if event.Type != EventStdout {
			t.Fatalf("event type = %q", event.Type)
		}
		joined.WriteString(event.Data)
	}
	if joined.String() != burst {
		t.Errorf("the frames lost or reordered bytes (%d vs %d)", joined.Len(), len(burst))
	}
}
