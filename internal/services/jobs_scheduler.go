package services

import (
	"context"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

// StartScheduler ticks every interval and launches due jobs. The returned
// function stops it.
func (j *Jobs) StartScheduler(ctx context.Context, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				j.tick(ctx)
			}
		}
	}()
	return cancel
}

// tick launches every enabled job whose next_run_at is in the past. At most 20
// jobs per tick are started, which bounds the burst after a long pause.
func (j *Jobs) tick(ctx context.Context) {
	now := nowUTC()
	var due []models.Job
	err := j.db.WithContext(ctx).
		Where("enabled = ? AND next_run_at IS NOT NULL AND next_run_at <= ?", true, now).
		Order("next_run_at ASC").Limit(20).Find(&due).Error
	if err != nil {
		j.log.Error("cannot list due jobs", "error", err)
		return
	}
	for _, job := range due {
		run, err := j.launch(ctx, job, "scheduler", "")
		if err != nil {
			j.log.Warn("scheduled job could not start", "job", job.ID, "project", job.ProjectSlug, "error", err)
			continue
		}
		j.log.Info("scheduled job started", "job", job.ID, "run", run.ID, "project", job.ProjectSlug)
	}
}
