package services

import (
	"context"
	"fmt"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Stats is the dashboard summary.
type Stats struct {
	Projects    int64       `json:"projects"`
	Runs24h     int64       `json:"runs_24h"`
	Failures24h int64       `json:"failures_24h"`
	ActiveRuns  int64       `json:"active_runs"`
	Jobs        int64       `json:"jobs"`
	NextJobAt   *time.Time  `json:"next_job_at"`
	LastRun     *models.Run `json:"last_run,omitempty"`
}

// NewStats builds the service.
func NewStats(db *database.DB) *StatsService { return &StatsService{db: db} }

// StatsService computes the dashboard counters.
type StatsService struct {
	db *database.DB
}

// Load reads every counter. The five queries are cheap (indexed counts) and run
// when the dashboard is opened, not on every request.
func (s *StatsService) Load(ctx context.Context) (Stats, error) {
	var out Stats
	since := nowUTC().Add(-24 * time.Hour)
	if err := s.db.WithContext(ctx).Model(&models.Project{}).Count(&out.Projects).Error; err != nil {
		return out, fmt.Errorf("stats: projects: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Run{}).Where("created_at >= ?", since).Count(&out.Runs24h).Error; err != nil {
		return out, fmt.Errorf("stats: runs: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Run{}).
		Where("created_at >= ? AND status IN ?", since, []string{string(models.RunFailed), string(models.RunTimeout)}).
		Count(&out.Failures24h).Error; err != nil {
		return out, fmt.Errorf("stats: failures: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Run{}).
		Where("status IN ?", []string{string(models.RunQueued), string(models.RunRunning)}).
		Count(&out.ActiveRuns).Error; err != nil {
		return out, fmt.Errorf("stats: active: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Job{}).Where("enabled = ?", true).Count(&out.Jobs).Error; err != nil {
		return out, fmt.Errorf("stats: jobs: %w", err)
	}
	var next struct {
		At *time.Time
	}
	if err := s.db.WithContext(ctx).Model(&models.Job{}).Select("MIN(next_run_at) AS at").
		Where("enabled = ? AND next_run_at IS NOT NULL", true).Scan(&next).Error; err != nil {
		return out, fmt.Errorf("stats: next job: %w", err)
	}
	out.NextJobAt = next.At

	var last models.Run
	err := s.db.WithContext(ctx).Select(runListColumns).Order("id DESC").Limit(1).Find(&last).Error
	if err == nil && last.ID != 0 {
		HydrateRun(&last)
		out.LastRun = &last
	}
	return out, nil
}
