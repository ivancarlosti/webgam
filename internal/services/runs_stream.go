package services

import (
	"context"
	"errors"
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
	if len(r.history) > maxEventHistory {
		r.history = append(r.history[:0], r.history[len(r.history)-maxEventHistory:]...)
	}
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
func (r *run) chunk(stream, text string) {
	if text == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if stream == "stderr" {
		r.stderr.Append(text)
		r.pendingErr.WriteString(text)
	} else {
		r.stdout.Append(text)
		r.pendingOut.WriteString(text)
	}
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
	if r.pendingOut.Len() > 0 {
		text := r.pendingOut.String()
		r.pendingOut.Reset()
		r.emitLocked(RunEvent{Type: EventStdout, Stream: "stdout", Data: text})
	}
	if r.pendingErr.Len() > 0 {
		text := r.pendingErr.String()
		r.pendingErr.Reset()
		r.emitLocked(RunEvent{Type: EventStderr, Stream: "stderr", Data: text})
	}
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
	return RunView{
		ID:          r.id,
		ProjectSlug: r.project,
		Command:     r.command,
		Argv:        r.argv,
		Status:      r.status,
		ExitCode:    r.exitCode,
		Stdout:      r.stdout.String(),
		Stderr:      r.stderr.String(),
		Truncated:   r.truncated,
		Interactive: r.interactive,
		Error:       r.runError,
		Operator:    r.operator,
		ClientIP:    r.clientIP,
		Source:      r.source,
		StartedAt:   r.startedAt,
		FinishedAt:  r.finishedAt,
		DurationMS:  duration,
		CreatedAt:   r.createdAt,
		Action:      r.action,
		Steps:       stepRecords(r.steps),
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
		ID:          row.ID,
		ProjectSlug: row.ProjectSlug,
		Command:     row.Command,
		Argv:        row.Argv(),
		Status:      row.Status,
		ExitCode:    row.ExitCode,
		Stdout:      row.Stdout,
		Stderr:      row.Stderr,
		Truncated:   row.Truncated,
		Interactive: row.Interactive,
		Error:       row.Error,
		Operator:    row.Operator,
		ClientIP:    row.ClientIP,
		Source:      row.Source,
		StartedAt:   row.StartedAt,
		FinishedAt:  row.FinishedAt,
		DurationMS:  row.DurationMS,
		CreatedAt:   row.CreatedAt,
		Action:      row.Action,
		Steps:       row.Steps(),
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
	Limit   int
	Offset  int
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

// Prune deletes the runs older than the cut-off.
func (s *Runs) Prune(ctx context.Context, before time.Time) (int64, error) {
	result := s.db.WithContext(ctx).Where("created_at < ?", before).Delete(&models.Run{})
	if result.Error != nil {
		return 0, As(result.Error)
	}
	return result.RowsAffected, nil
}

// Stream replays the events after since and then follows the run until it ends.
// The returned channel is closed when the run ends or the context is canceled.
func (s *Runs) Stream(ctx context.Context, id uint, since int64) (<-chan RunEvent, error) {
	job := s.live(id)
	if job == nil {
		view, err := s.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		// A finished run has no live process: answer with a snapshot and end.
		out := make(chan RunEvent, 2)
		out <- RunEvent{Type: EventSnapshot, Status: view.Status, ExitCode: view.ExitCode, At: time.Now().UTC()}
		out <- RunEvent{Type: EventEnd, Status: view.Status, ExitCode: view.ExitCode, Error: view.Error, Truncated: view.Truncated, At: time.Now().UTC()}
		close(out)
		return out, nil
	}

	channel := make(chan RunEvent, 512)
	job.mu.Lock()
	if len(job.subscribers) >= maxSubscribers {
		job.mu.Unlock()
		return nil, Unavailable(CodeUnavailable, "too many listeners on this run")
	}
	replay := make([]RunEvent, 0, len(job.history))
	for _, event := range job.history {
		if event.Sequence > since {
			replay = append(replay, event)
		}
	}
	terminal := job.status.Terminal()
	if !terminal {
		job.subscribers[channel] = struct{}{}
	}
	job.mu.Unlock()

	go func() {
		defer close(channel)
		for _, event := range replay {
			select {
			case channel <- event:
			case <-ctx.Done():
				return
			}
		}
		if terminal {
			return
		}
		select {
		case <-ctx.Done():
		case <-job.finished:
		}
		job.mu.Lock()
		delete(job.subscribers, channel)
		job.mu.Unlock()
	}()
	return channel, nil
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
