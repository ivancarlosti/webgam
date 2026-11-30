package services

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

// StreamEvent is one server-sent event of a run stream.
type StreamEvent struct {
	Seq    int64        `json:"seq"`
	Type   string       `json:"type"`
	Stream string       `json:"stream,omitempty"`
	Text   string       `json:"text,omitempty"`
	Run    *models.Run  `json:"run,omitempty"`
	At     time.Time    `json:"at"`
}

// runStream is the in-memory fan-out of one run. It keeps the (capped) output
// so a reconnecting browser receives the whole transcript, then every new chunk.
type runStream struct {
	mu        sync.Mutex
	limit     int
	text      strings.Builder
	truncated bool
	seq       int64
	subs      map[chan StreamEvent]struct{}
	closed    bool
}

func newRunStream(limit int) *runStream {
	if limit <= 0 {
		limit = 2 << 20
	}
	return &runStream{limit: limit, subs: map[chan StreamEvent]struct{}{}}
}

func (s *runStream) deliver(event StreamEvent) {
	for ch := range s.subs {
		select {
		case ch <- event:
		default:
			// A slow subscriber misses this chunk; it can reconnect and get the
			// snapshot.
		}
	}
}

// append buffers a chunk and broadcasts it.
func (s *runStream) append(stream, chunk string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if s.text.Len() < s.limit {
		remaining := s.limit - s.text.Len()
		if len(chunk) <= remaining {
			s.text.WriteString(chunk)
		} else {
			s.text.WriteString(chunk[:remaining])
			s.truncated = true
		}
	} else {
		s.truncated = true
	}
	s.seq++
	s.deliver(StreamEvent{Seq: s.seq, Type: "chunk", Stream: stream, Text: chunk, At: nowUTC()})
}

// emitState broadcasts a run state change (queued → running).
func (s *runStream) emitState(run *models.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	copyRun := *run
	copyRun.Output = ""
	s.seq++
	s.deliver(StreamEvent{Seq: s.seq, Type: "state", Run: &copyRun, At: nowUTC()})
}

// end broadcasts the terminal state.
func (s *runStream) end(run *models.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copyRun := *run
	copyRun.Output = ""
	s.seq++
	s.deliver(StreamEvent{Seq: s.seq, Type: "end", Run: &copyRun, At: nowUTC()})
}

func (s *runStream) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for ch := range s.subs {
		close(ch)
		delete(s.subs, ch)
	}
}

// subscribe registers a listener and returns the full transcript as the first
// event. The cancel function must always be called.
func (s *runStream) subscribe(run *models.Run) (<-chan StreamEvent, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan StreamEvent, 512)
	snapshot := *run
	snapshot.Output = ""
	snapshot.Argv = nil
	HydrateRun(&snapshot)
	text := s.text.String()
	if s.truncated {
		snapshot.Truncated = true
	}
	ch <- StreamEvent{Seq: s.seq, Type: "snapshot", Text: text, Run: &snapshot, At: nowUTC()}
	if s.closed {
		ch <- StreamEvent{Seq: s.seq, Type: "end", Run: &snapshot, At: nowUTC()}
		close(ch)
		return ch, func() {}
	}
	s.subs[ch] = struct{}{}
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if _, ok := s.subs[ch]; ok {
				delete(s.subs, ch)
				close(ch)
			}
		})
	}
}

// Stream returns the live events of a run. For a finished run it emits the
// stored output once. The caller must call cancel when done.
func (r *Runs) Stream(ctx context.Context, id uint) (<-chan StreamEvent, func(), error) {
	run, err := r.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		r.mu.Lock()
		act := r.active[id]
		r.mu.Unlock()
		if act != nil {
			ch, cancel := act.stream.subscribe(&run)
			return ch, cancel, nil
		}
		if models.RunStatus(run.Status).Terminal() || time.Now().After(deadline) {
			ch := make(chan StreamEvent, 2)
			ch <- StreamEvent{Type: "snapshot", Text: run.Output, Run: &run, At: nowUTC()}
			ch <- StreamEvent{Type: "end", Run: &run, At: nowUTC()}
			close(ch)
			return ch, func() {}, nil
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
