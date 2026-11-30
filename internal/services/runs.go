package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Runs executes GAM and streams its output. One command per project may run at
// a time: GAM refreshes oauth2.txt in place, and two concurrent refreshes would
// corrupt the token file.
type Runs struct {
	db       *database.DB
	paths    *gam.Paths
	settings *Settings
	audit    *Audit
	log      *slog.Logger
	resolve  func() (string, error)

	mu       sync.Mutex
	active   map[uint]*activeRun
	locks    map[string]*sync.Mutex
	sem      chan struct{}
	base     context.Context
	onFinish func(*models.Run)
}

type activeRun struct {
	run      models.Run
	project  string
	lock     *sync.Mutex
	stream   *runStream
	proc     *gam.Process
	procMu   sync.Mutex
	cancel   context.CancelFunc
	done     chan struct{}
	finished bool
}

// StartInput describes one GAM execution.
type StartInput struct {
	Project     models.Project
	Argv        []string
	Source      models.RunSource
	JobID       *uint
	Operator    string
	ClientIP    string
	Interactive bool
	// Timeout overrides the settings default (0 = default).
	Timeout time.Duration
}

// NewRuns builds the service and the global concurrency semaphore.
func NewRuns(db *database.DB, paths *gam.Paths, settings *Settings, audit *Audit, log *slog.Logger, resolve func() (string, error)) *Runs {
	return &Runs{
		db:       db,
		paths:    paths,
		settings: settings,
		audit:    audit,
		log:      log,
		resolve:  resolve,
		active:   map[uint]*activeRun{},
		locks:    map[string]*sync.Mutex{},
		sem:      make(chan struct{}, settings.cfg.GAM.MaxConcurrentRuns),
	}
}

// OnFinish registers a callback invoked once a run reaches a terminal state.
func (r *Runs) OnFinish(fn func(*models.Run)) {
	r.mu.Lock()
	r.onFinish = fn
	r.mu.Unlock()
}

// ListFilter narrows a run listing.
type ListFilter struct {
	Project string
	Status  string
	Source  string
	Limit   int
	Offset  int
}

// runListColumns omits the potentially large output column.
const runListColumns = "id, project_id, project_slug, job_id, source, argv_json, status, interactive, exit_code, started_at, finished_at, duration_ms, output_bytes, truncated, operator, client_ip, error, created_at"

// List returns runs ordered newest first, without their output.
func (r *Runs) List(ctx context.Context, filter ListFilter) ([]models.Run, int64, error) {
	query := r.db.WithContext(ctx).Model(&models.Run{})
	if filter.Project != "" {
		query = query.Where("project_slug = ?", filter.Project)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Source != "" {
		query = query.Where("source = ?", filter.Source)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("runs: cannot count: %w", err)
	}
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	var rows []models.Run
	if err := query.Select(runListColumns).Order("id DESC").Limit(limit).Offset(filter.Offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("runs: cannot list: %w", err)
	}
	for i := range rows {
		HydrateRun(&rows[i])
	}
	return rows, total, nil
}

// Get returns one run with its output.
func (r *Runs) Get(ctx context.Context, id uint) (models.Run, error) {
	var row models.Run
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		if isNotFound(err) {
			return models.Run{}, ErrNotFound
		}
		return models.Run{}, fmt.Errorf("runs: cannot load %d: %w", id, err)
	}
	HydrateRun(&row)
	return row, nil
}

// Prune deletes finished runs older than the retention window.
func (r *Runs) Prune(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = r.settings.Current().RetentionDays
	}
	cutoff := nowUTC().AddDate(0, 0, -retentionDays)
	result := r.db.WithContext(ctx).
		Where("status IN ?", []string{
			string(models.RunSucceeded), string(models.RunFailed),
			string(models.RunCanceled), string(models.RunTimeout),
		}).
		Where("finished_at IS NOT NULL AND finished_at < ?", cutoff).
		Delete(&models.Run{})
	if result.Error != nil {
		return 0, fmt.Errorf("runs: cannot prune: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// HydrateRun rebuilds the Argv view from its JSON column.
func HydrateRun(run *models.Run) {
	if run.ArgvJSON != "" && len(run.Argv) == 0 {
		run.Argv = DecodeArgv(run.ArgvJSON)
	}
}

// DecodeArgv decodes the stored argument vector, tolerating an empty column.
func DecodeArgv(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}
