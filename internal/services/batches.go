package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/models"
)

const (
	// batchBusyRetry is how long a worker waits before asking for a project
	// slot again. The previous command of the project just released it, so a
	// short wait turns a 409 into a queued command.
	batchBusyRetry = 500 * time.Millisecond
	// minBatchConcurrency is the floor: one worker always makes progress.
	minBatchConcurrency = 1
	// maxBatchConcurrency bounds the workers of one batch, above the settings
	// bound so a hand-built configuration cannot spawn an army.
	maxBatchConcurrency = 16
	// batchPollInterval is how often Wait looks at the batch again.
	batchPollInterval = 50 * time.Millisecond
	// batchCancelGrace bounds how long Cancel waits for the workers to notice
	// the cancel before it settles the remaining items itself.
	batchCancelGrace = 10 * time.Second
)

// runStarter is the slice of Runs a batch needs. The interface keeps the
// scheduler testable without a database or a GAM binary.
type runStarter interface {
	Start(ctx context.Context, input StartInput) (*RunView, error)
	Wait(ctx context.Context, id uint) (RunView, error)
	Cancel(ctx context.Context, operator, clientIP string, id uint) (RunView, error)
}

// BatchInput is the body of POST /projects/:slug/batches.
type BatchInput struct {
	// ArgvList is the ordered list of commands to queue. Each entry is one GAM
	// argument vector, validated by the same guard as a single run.
	ArgvList [][]string `json:"argv_list"`
	// Concurrency defaults to the project budget and never exceeds it.
	Concurrency int `json:"concurrency"`
	// TimeoutSeconds and MaxOutputBytes apply to every item of the batch.
	TimeoutSeconds int   `json:"timeout_seconds"`
	MaxOutputBytes int64 `json:"max_output_bytes"`
	// StopOnError stops starting new commands after the first failure.
	StopOnError bool `json:"stop_on_error"`
}

// BatchItemView is the JSON shape of one command of a batch.
type BatchItemView struct {
	ID         uint                   `json:"id"`
	Position   int                    `json:"position"`
	Command    string                 `json:"command"`
	Argv       []string               `json:"argv"`
	Status     models.BatchItemStatus `json:"status"`
	RunID      *uint                  `json:"run_id"`
	ExitCode   *int                   `json:"exit_code"`
	Error      string                 `json:"error"`
	Attempts   int                    `json:"attempts"`
	StartedAt  *time.Time             `json:"started_at"`
	FinishedAt *time.Time             `json:"finished_at"`
}

// BatchView is the JSON shape of a batch, with its items and the per status
// counts a caller needs to follow it without polling every item.
type BatchView struct {
	ID             uint               `json:"id"`
	ProjectSlug    string             `json:"project_slug"`
	Status         models.BatchStatus `json:"status"`
	Concurrency    int                `json:"concurrency"`
	TimeoutSeconds int                `json:"timeout_seconds"`
	MaxOutputBytes int64              `json:"max_output_bytes"`
	StopOnError    bool               `json:"stop_on_error"`
	Total          int                `json:"total"`
	Queued         int                `json:"queued"`
	Running        int                `json:"running"`
	Succeeded      int                `json:"succeeded"`
	Failed         int                `json:"failed"`
	Canceled       int                `json:"canceled"`
	Error          string             `json:"error"`
	Operator       string             `json:"operator"`
	ClientIP       string             `json:"client_ip"`
	Source         models.RunSource   `json:"source"`
	CreatedAt      time.Time          `json:"created_at"`
	StartedAt      *time.Time         `json:"started_at"`
	FinishedAt     *time.Time         `json:"finished_at"`
	Items          []BatchItemView    `json:"items"`
}

// Batches queues several commands for one project, runs them with a bounded
// worker pool and records the outcome. The rows live in the database so the
// batch survives a restart and can be retried; the workers live in memory.
type Batches struct {
	base     context.Context
	db       *database.DB
	runs     runStarter
	projects *Projects
	settings *Settings
	audit    *Audit
	log      *slog.Logger

	mu   sync.Mutex
	live map[uint]*batchRun
}

// batchRun is the in-memory half of a running batch: the cancel of its workers
// and a channel closed when the pool has drained.
type batchRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// NewBatches returns the scheduler. base bounds every worker: a shutdown
// cancels it and the items stop asking for new commands.
func NewBatches(base context.Context, db *database.DB, runs runStarter, projects *Projects,
	settings *Settings, audit *Audit, log *slog.Logger) *Batches {
	return &Batches{
		base: base, db: db, runs: runs, projects: projects,
		settings: settings, audit: audit, log: log,
		live: map[uint]*batchRun{},
	}
}

// Create validates the request, stores the batch with its items and starts the
// workers.
func (s *Batches) Create(ctx context.Context, operator, clientIP, slug string,
	input BatchInput, source models.RunSource) (*BatchView, error) {
	if !source.Valid() {
		return nil, BadRequest(CodeInvalidRequest, "unknown batch source %q", source)
	}
	if _, err := s.projects.Get(ctx, slug); err != nil {
		return nil, err
	}
	if len(input.ArgvList) == 0 {
		return nil, BadRequest(CodeInvalidRequest, "the batch is empty")
	}
	if limit := s.settings.BatchMaxItems(); len(input.ArgvList) > limit {
		return nil, BadRequest(CodeInvalidRequest,
			"a batch has at most %d commands (got %d)", limit, len(input.ArgvList))
	}
	concurrency := s.effectiveConcurrency(input.Concurrency)
	now := time.Now().UTC()
	batch := models.Batch{
		ProjectSlug: slug, Status: models.BatchQueued, Concurrency: concurrency,
		TimeoutSeconds: input.TimeoutSeconds, MaxOutputBytes: input.MaxOutputBytes,
		StopOnError: input.StopOnError, Total: len(input.ArgvList),
		Operator: operator, ClientIP: clientIP, Source: source, CreatedAt: now,
	}
	items := make([]models.BatchItem, len(input.ArgvList))
	for index, argv := range input.ArgvList {
		if len(argv) == 0 {
			return nil, BadRequest(CodeInvalidRequest, "command %d is empty", index+1)
		}
		items[index] = models.BatchItem{Position: index, Status: models.BatchItemQueued, CreatedAt: now}
		items[index].SetArgv(argv)
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&batch).Error; err != nil {
			return err
		}
		for index := range items {
			items[index].BatchID = batch.ID
		}
		return tx.Create(&items).Error
	}); err != nil {
		return nil, As(err)
	}

	s.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionBatchStart,
		Project: slug, Target: fmt.Sprintf("batch %d", batch.ID),
		Detail: fmt.Sprintf("%d commands, concurrency %d", len(items), concurrency),
	})
	s.launch(&batch)
	return s.Get(ctx, batch.ID)
}

// effectiveConcurrency clamps the request to the project and process budgets:
// more workers than slots would only queue in memory.
func (s *Batches) effectiveConcurrency(requested int) int {
	project := s.settings.ProjectMaxConcurrentRuns()
	if project < minBatchConcurrency {
		project = minBatchConcurrency
	}
	if project > maxBatchConcurrency {
		project = maxBatchConcurrency
	}
	if global := s.settings.MaxConcurrentRuns(); global > 0 && global < project {
		project = global
	}
	if requested <= 0 || requested > project {
		return project
	}
	if requested < minBatchConcurrency {
		return minBatchConcurrency
	}
	return requested
}

// launch starts the worker pool of a batch and returns immediately.
func (s *Batches) launch(batch *models.Batch) {
	ctx, cancel := context.WithCancel(s.base)
	entry := &batchRun{cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	s.live[batch.ID] = entry
	s.mu.Unlock()

	startedAt := time.Now().UTC()
	if err := s.db.Model(&models.Batch{}).Where("id = ?", batch.ID).Updates(map[string]any{
		"status": models.BatchRunning, "started_at": startedAt, "error": "",
	}).Error; err != nil {
		s.log.Error("cannot mark the batch as running", "batch", batch.ID, "error", err)
	}
	queued := []uint{}
	if err := s.db.Model(&models.BatchItem{}).
		Where("batch_id = ? AND status = ?", batch.ID, models.BatchItemQueued).
		Order("position").Pluck("id", &queued).Error; err != nil {
		s.log.Error("cannot list the items of a batch", "batch", batch.ID, "error", err)
	}

	go func() {
		defer close(entry.done)
		defer cancel()
		s.runPool(ctx, batch, queued)
		// A retry may have registered a new pool for the same batch while this
		// one was draining: only the newest pool owns the final state.
		s.mu.Lock()
		current := s.live[batch.ID]
		if current == entry {
			delete(s.live, batch.ID)
		}
		s.mu.Unlock()
		if current == entry {
			s.finalize(batch.ID)
		}
	}()
}

// runPool drains the item queue with a fixed number of workers. The queue is a
// shared index instead of a channel so a stop can leave the rest untouched.
func (s *Batches) runPool(ctx context.Context, batch *models.Batch, itemIDs []uint) {
	workers := batch.Concurrency
	if workers < minBatchConcurrency {
		workers = minBatchConcurrency
	}
	var mu sync.Mutex
	next := 0
	stop := false
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if stop || next >= len(itemIDs) || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				itemID := itemIDs[next]
				next++
				mu.Unlock()

				if !s.runItem(ctx, batch, itemID) && batch.StopOnError {
					mu.Lock()
					stop = true
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
}

// runItem executes one command of a batch and records the outcome. It returns
// true when the command succeeded.
func (s *Batches) runItem(ctx context.Context, batch *models.Batch, itemID uint) bool {
	var item models.BatchItem
	if err := s.db.First(&item, itemID).Error; err != nil {
		s.log.Error("cannot load a batch item", "item", itemID, "error", err)
		return false
	}
	if item.Status != models.BatchItemQueued {
		return item.Status == models.BatchItemSucceeded
	}
	if ctx.Err() != nil {
		s.markItem(itemID, models.BatchItemCanceled, nil, nil, "the batch was canceled")
		return false
	}
	s.db.Model(&models.BatchItem{}).Where("id = ?", itemID).Updates(map[string]any{
		"status":     models.BatchItemRunning,
		"started_at": time.Now().UTC(),
		"attempts":   gorm.Expr("attempts + 1"),
	})

	runID, err := s.startItemRun(ctx, batch, item.Argv())
	if err != nil {
		s.markItem(itemID, models.BatchItemFailed, nil, nil, err.Error())
		return false
	}
	view, err := s.runs.Wait(ctx, runID)
	if err != nil {
		// A canceled batch stops the wait of its own workers: that is a cancel,
		// not a failure of the command.
		if ctx.Err() != nil {
			s.markItem(itemID, models.BatchItemCanceled, &runID, nil, "the batch was canceled")
			return false
		}
		s.markItem(itemID, models.BatchItemFailed, &runID, nil, err.Error())
		return false
	}
	status := models.BatchItemFailed
	switch view.Status {
	case models.RunSucceeded:
		status = models.BatchItemSucceeded
	case models.RunCanceled:
		status = models.BatchItemCanceled
	}
	s.markItem(itemID, status, &runID, view.ExitCode, view.Error)
	return status == models.BatchItemSucceeded
}

// startItemRun queues one command, waiting when the project budget is full: the
// item that just finished is what releases the slot.
func (s *Batches) startItemRun(ctx context.Context, batch *models.Batch, argv []string) (uint, error) {
	for {
		view, err := s.runs.Start(ctx, StartInput{
			ProjectSlug:    batch.ProjectSlug,
			Argv:           argv,
			Operator:       batch.Operator,
			ClientIP:       batch.ClientIP,
			Source:         batch.Source,
			BatchID:        batch.ID,
			TimeoutSeconds: batch.TimeoutSeconds,
			MaxOutputBytes: batch.MaxOutputBytes,
		})
		if err == nil {
			return view.ID, nil
		}
		if typed := As(err); typed.Code != CodeProjectBusy {
			return 0, err
		}
		if !sleepCtx(ctx, batchBusyRetry) {
			return 0, BadRequest(CodeInvalidRequest, "the batch was canceled while its commands were queued")
		}
	}
}

// markItem records the outcome of one command.
func (s *Batches) markItem(id uint, status models.BatchItemStatus, runID *uint,
	exitCode *int, message string) {
	updates := map[string]any{
		"status":      status,
		"error":       message,
		"finished_at": time.Now().UTC(),
	}
	if runID != nil {
		updates["run_id"] = *runID
	}
	if exitCode != nil {
		updates["exit_code"] = *exitCode
	}
	if err := s.db.Model(&models.BatchItem{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		s.log.Error("cannot store the state of a batch item", "item", id, "error", err)
	}
}

// batchCounts are the per status totals of one batch.
type batchCounts struct {
	queued    int
	running   int
	succeeded int
	failed    int
	canceled  int
}

// countItems groups the items of a batch by status.
func (s *Batches) countItems(batchID uint) (batchCounts, error) {
	var counts batchCounts
	rows := make([]struct {
		Status models.BatchItemStatus
		Total  int
	}, 0, 5)
	if err := s.db.Model(&models.BatchItem{}).
		Select("status, count(*) as total").
		Where("batch_id = ?", batchID).Group("status").Scan(&rows).Error; err != nil {
		return counts, As(err)
	}
	for _, row := range rows {
		switch row.Status {
		case models.BatchItemQueued:
			counts.queued = row.Total
		case models.BatchItemRunning:
			counts.running = row.Total
		case models.BatchItemSucceeded:
			counts.succeeded = row.Total
		case models.BatchItemFailed:
			counts.failed = row.Total
		case models.BatchItemCanceled:
			counts.canceled = row.Total
		}
	}
	return counts, nil
}

// finalize derives the batch status from its items: a batch is what its
// commands are.
func (s *Batches) finalize(batchID uint) {
	counts, err := s.countItems(batchID)
	if err != nil {
		s.log.Error("cannot count the items of a batch", "batch", batchID, "error", err)
		return
	}
	status := models.BatchSucceeded
	message := ""
	switch {
	case counts.failed > 0:
		status = models.BatchFailed
		message = fmt.Sprintf("%d command(s) failed", counts.failed)
	case counts.canceled > 0 || counts.queued > 0 || counts.running > 0:
		status = models.BatchCanceled
		message = "the batch stopped before every command ran"
	}
	if err := s.db.Model(&models.Batch{}).Where("id = ?", batchID).Updates(map[string]any{
		"status": status, "error": message, "finished_at": time.Now().UTC(),
	}).Error; err != nil {
		s.log.Error("cannot store the result of a batch", "batch", batchID, "error", err)
	}
}

// Get returns one batch with its items.
func (s *Batches) Get(ctx context.Context, id uint) (*BatchView, error) {
	var row models.Batch
	err := s.db.WithContext(ctx).First(&row, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound(CodeNotFound, "unknown batch %d", id)
	}
	if err != nil {
		return nil, As(err)
	}
	items := make([]models.BatchItem, 0, row.Total)
	if err := s.db.WithContext(ctx).Where("batch_id = ?", id).Order("position").
		Find(&items).Error; err != nil {
		return nil, As(err)
	}
	return batchView(&row, items), nil
}

// List returns the batches of one project, newest first. The items are left out
// on purpose: the collection endpoint is for following progress, GET /batches/:id
// returns the commands.
func (s *Batches) List(ctx context.Context, project string, limit, offset int) ([]BatchView, int64, error) {
	query := s.db.WithContext(ctx).Model(&models.Batch{})
	if project != "" {
		query = query.Where("project_slug = ?", project)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, As(err)
	}
	rows := make([]models.Batch, 0, clampLimit(limit))
	if err := query.Order("id DESC").Limit(clampLimit(limit)).Offset(maxOffset(offset)).
		Find(&rows).Error; err != nil {
		return nil, 0, As(err)
	}
	views := make([]BatchView, 0, len(rows))
	for index := range rows {
		views = append(views, *batchView(&rows[index], nil))
	}
	return views, total, nil
}

// batchView renders a batch and its items.
func batchView(row *models.Batch, items []models.BatchItem) *BatchView {
	view := &BatchView{
		ID: row.ID, ProjectSlug: row.ProjectSlug, Status: row.Status,
		Concurrency: row.Concurrency, TimeoutSeconds: row.TimeoutSeconds,
		MaxOutputBytes: row.MaxOutputBytes, StopOnError: row.StopOnError,
		Total: row.Total, Error: row.Error, Operator: row.Operator,
		ClientIP: row.ClientIP, Source: row.Source, CreatedAt: row.CreatedAt,
		StartedAt: row.StartedAt, FinishedAt: row.FinishedAt,
		Items: make([]BatchItemView, 0, len(items)),
	}
	for index := range items {
		item := &items[index]
		switch item.Status {
		case models.BatchItemQueued:
			view.Queued++
		case models.BatchItemRunning:
			view.Running++
		case models.BatchItemSucceeded:
			view.Succeeded++
		case models.BatchItemFailed:
			view.Failed++
		case models.BatchItemCanceled:
			view.Canceled++
		}
		view.Items = append(view.Items, BatchItemView{
			ID: item.ID, Position: item.Position, Command: item.Command,
			Argv: item.Argv(), Status: item.Status, RunID: item.RunID,
			ExitCode: item.ExitCode, Error: item.Error, Attempts: item.Attempts,
			StartedAt: item.StartedAt, FinishedAt: item.FinishedAt,
		})
	}
	return view
}

// Cancel stops a batch: the workers of the pool stop taking items, the runs in
// flight are canceled and everything still queued becomes canceled.
func (s *Batches) Cancel(ctx context.Context, operator, clientIP string, id uint) (*BatchView, error) {
	var row models.Batch
	err := s.db.WithContext(ctx).First(&row, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound(CodeNotFound, "unknown batch %d", id)
	}
	if err != nil {
		return nil, As(err)
	}
	if row.Status.Terminal() {
		return nil, Conflict(CodeBatchFinished, "the batch has already finished")
	}
	s.mu.Lock()
	entry := s.live[id]
	s.mu.Unlock()
	if entry != nil {
		entry.cancel()
		// Wait for the workers to stop before touching the items: a worker that
		// is between "take the item" and "start the run" would otherwise mark
		// as canceled an item this function is about to settle.
		select {
		case <-entry.done:
		case <-time.After(batchCancelGrace):
			s.log.Warn("the workers of a canceled batch did not stop in time", "batch", id)
		}
	}

	running := make([]models.BatchItem, 0, 8)
	if err := s.db.WithContext(ctx).Where("batch_id = ? AND status = ?", id, models.BatchItemRunning).
		Find(&running).Error; err != nil {
		return nil, As(err)
	}
	for index := range running {
		if running[index].RunID == nil {
			continue
		}
		if _, err := s.runs.Cancel(ctx, operator, clientIP, *running[index].RunID); err != nil {
			s.log.Debug("cannot cancel a run of a batch", "run", *running[index].RunID, "error", err)
		}
	}
	now := time.Now().UTC()
	if err := s.db.WithContext(ctx).Model(&models.BatchItem{}).
		Where("batch_id = ? AND status = ?", id, models.BatchItemQueued).
		Updates(map[string]any{
			"status": models.BatchItemCanceled, "error": "the batch was canceled", "finished_at": now,
		}).Error; err != nil {
		return nil, As(err)
	}
	// The derived status is what the items say: a batch that already had a
	// failure stays failed even when the operator stops the rest.
	s.finalize(id)
	s.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionBatchCancel,
		Project: row.ProjectSlug, Target: fmt.Sprintf("batch %d", id), Detail: "canceled",
	})
	return s.Get(ctx, id)
}

// Retry queues the failed commands again (or every command that did not
// succeed, when failedOnly is false) and starts a fresh pool over them.
func (s *Batches) Retry(ctx context.Context, operator, clientIP string, id uint,
	failedOnly bool) (*BatchView, error) {
	var row models.Batch
	err := s.db.WithContext(ctx).First(&row, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound(CodeNotFound, "unknown batch %d", id)
	}
	if err != nil {
		return nil, As(err)
	}
	if !row.Status.Terminal() {
		return nil, Conflict(CodeBatchFinished, "the batch is still running")
	}
	statuses := []models.BatchItemStatus{models.BatchItemFailed}
	if !failedOnly {
		statuses = append(statuses, models.BatchItemCanceled, models.BatchItemQueued)
	}
	reset := s.db.WithContext(ctx).Model(&models.BatchItem{}).
		Where("batch_id = ? AND status IN ?", id, statuses).
		Updates(map[string]any{
			"status": models.BatchItemQueued, "run_id": nil, "exit_code": nil,
			"error": "", "started_at": nil, "finished_at": nil,
		})
	if reset.Error != nil {
		return nil, As(reset.Error)
	}
	if reset.RowsAffected == 0 {
		return nil, Conflict(CodeBatchFinished, "there is nothing to retry")
	}
	if err := s.db.WithContext(ctx).Model(&models.Batch{}).Where("id = ?", id).Updates(map[string]any{
		"status": models.BatchQueued, "error": "", "started_at": nil, "finished_at": nil,
	}).Error; err != nil {
		return nil, As(err)
	}
	row.Status = models.BatchQueued
	row.Error = ""
	row.StartedAt = nil
	row.FinishedAt = nil
	s.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionBatchRetry,
		Project: row.ProjectSlug, Target: fmt.Sprintf("batch %d", id),
		Detail: fmt.Sprintf("%d command(s) queued again", reset.RowsAffected),
	})
	s.launch(&row)
	return s.Get(ctx, id)
}

// Recover marks the batches a previous process left in flight. Their runs died
// with the process, so the items are failed instead of being retried silently:
// a command that may have already changed the domain must be looked at.
func (s *Batches) Recover(ctx context.Context) error {
	stale := make([]models.Batch, 0, 8)
	if err := s.db.WithContext(ctx).
		Where("status IN ?", []models.BatchStatus{models.BatchQueued, models.BatchRunning}).
		Find(&stale).Error; err != nil {
		return As(err)
	}
	for index := range stale {
		batch := &stale[index]
		now := time.Now().UTC()
		if err := s.db.WithContext(ctx).Model(&models.BatchItem{}).
			Where("batch_id = ? AND status IN ?", batch.ID,
				[]models.BatchItemStatus{models.BatchItemQueued, models.BatchItemRunning}).
			Updates(map[string]any{
				"status":      models.BatchItemFailed,
				"error":       "the server restarted before this command finished",
				"finished_at": now,
			}).Error; err != nil {
			return As(err)
		}
		if err := s.db.WithContext(ctx).Model(&models.Batch{}).Where("id = ?", batch.ID).Updates(map[string]any{
			"status":      models.BatchInterrupted,
			"error":       "the server restarted while the batch was running",
			"finished_at": now,
		}).Error; err != nil {
			return As(err)
		}
		s.log.Warn("a batch was interrupted by the restart",
			"batch", batch.ID, "project", batch.ProjectSlug)
	}
	return nil
}

// Wait blocks until the batch reaches a terminal state.
func (s *Batches) Wait(ctx context.Context, id uint) (*BatchView, error) {
	for {
		view, err := s.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if view.Status.Terminal() {
			return view, nil
		}
		select {
		case <-ctx.Done():
			return view, Unavailable(CodeUnavailable, "the wait for batch %d ended", id)
		case <-time.After(batchPollInterval):
		}
	}
}
