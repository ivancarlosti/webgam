package services

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Update changes a job. The project cannot change: move it by recreating it.
func (j *Jobs) Update(ctx context.Context, id uint, in JobInput, operator, ip string) (models.Job, error) {
	row, err := j.ByID(ctx, id)
	if err != nil {
		return models.Job{}, err
	}
	in, argv, err := validateJob(in)
	if err != nil {
		return models.Job{}, err
	}
	if err := gam.ValidateArgv(argv, j.settings.Current().AllowRawCommands); err != nil {
		return models.Job{}, Invalid("command", "%v", err)
	}
	argvJSON, _ := json.Marshal(argv)
	row.Name = in.Name
	row.Command = in.Command
	row.ArgvJSON = string(argvJSON)
	row.Argv = argv
	row.IntervalMinutes = in.IntervalMinutes
	row.TimeoutMinutes = in.TimeoutMinutes
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	if row.Enabled {
		next := nowUTC().Add(time.Duration(row.IntervalMinutes) * time.Minute)
		row.NextRunAt = &next
	}
	row.UpdatedAt = nowUTC()
	if err := j.db.WithContext(ctx).Save(&row).Error; err != nil {
		return models.Job{}, fmt.Errorf("jobs: cannot save the job: %w", err)
	}
	j.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionJobUpdate,
		Project: row.ProjectSlug, Target: row.Name,
		Detail: map[string]any{"id": row.ID, "argv": argv, "enabled": row.Enabled},
	})
	return row, nil
}

// Delete removes a job; its past runs stay in the history.
func (j *Jobs) Delete(ctx context.Context, id uint, operator, ip string) error {
	row, err := j.ByID(ctx, id)
	if err != nil {
		return err
	}
	if err := j.db.WithContext(ctx).Delete(&models.Job{}, row.ID).Error; err != nil {
		return fmt.Errorf("jobs: cannot delete the job: %w", err)
	}
	j.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionJobDelete,
		Project: row.ProjectSlug, Target: row.Name, Detail: map[string]any{"id": row.ID},
	})
	return nil
}

// RunNow starts a job immediately without touching its schedule.
func (j *Jobs) RunNow(ctx context.Context, id uint, operator, ip string) (models.Run, error) {
	row, err := j.ByID(ctx, id)
	if err != nil {
		return models.Run{}, err
	}
	run, err := j.launch(ctx, row, operator, ip)
	if err != nil {
		return models.Run{}, err
	}
	j.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionJobRun,
		Project: row.ProjectSlug, Target: row.Name, Detail: map[string]any{"run_id": run.ID},
	})
	return run, nil
}

// launch starts the job's command and records the attempt.
func (j *Jobs) launch(ctx context.Context, job models.Job, operator, ip string) (models.Run, error) {
	project, err := j.projects.BySlug(ctx, job.ProjectSlug)
	if err != nil {
		j.markFailed(ctx, job, err)
		return models.Run{}, err
	}
	now := nowUTC()
	run, err := j.runs.Start(ctx, StartInput{
		Project:  project,
		Argv:     DecodeArgv(job.ArgvJSON),
		Source:   models.SourceJob,
		JobID:    &job.ID,
		Operator: operator,
		ClientIP: ip,
		Timeout:  time.Duration(job.TimeoutMinutes) * time.Minute,
	})
	if err != nil {
		j.markFailed(ctx, job, err)
		return models.Run{}, err
	}
	update := map[string]any{
		"last_run_at": now, "last_status": string(models.RunRunning),
		"last_run_id": run.ID, "last_error": "",
	}
	if job.Enabled {
		next := now.Add(time.Duration(job.IntervalMinutes) * time.Minute)
		update["next_run_at"] = next
	}
	if err := j.db.WithContext(ctx).Model(&models.Job{}).Where("id = ?", job.ID).Updates(update).Error; err != nil {
		j.log.Error("cannot record the job launch", "job", job.ID, "error", err)
	}
	return run, nil
}

func (j *Jobs) markFailed(ctx context.Context, job models.Job, cause error) {
	now := nowUTC()
	update := map[string]any{
		"last_run_at": now, "last_status": string(models.RunFailed),
		"last_error": truncate(cause.Error(), 190),
	}
	if job.Enabled {
		update["next_run_at"] = now.Add(time.Duration(job.IntervalMinutes) * time.Minute)
	}
	if err := j.db.WithContext(ctx).Model(&models.Job{}).Where("id = ?", job.ID).Updates(update).Error; err != nil {
		j.log.Error("cannot record the job failure", "job", job.ID, "error", err)
	}
}

// OnRunFinished keeps the job status in sync with its runs.
func (j *Jobs) OnRunFinished(run *models.Run) {
	if run.JobID == nil {
		return
	}
	update := map[string]any{
		"last_status": run.Status,
		"last_error":  run.Error,
		"last_run_id": run.ID,
	}
	if run.FinishedAt != nil {
		update["last_run_at"] = *run.FinishedAt
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := j.db.WithContext(ctx).Model(&models.Job{}).Where("id = ?", *run.JobID).Updates(update).Error; err != nil {
		j.log.Error("cannot update the job after its run", "job", *run.JobID, "error", err)
	}
}
