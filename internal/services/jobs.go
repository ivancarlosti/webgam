package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Jobs schedules recurring GAM commands per project.
type Jobs struct {
	db       *database.DB
	projects *Projects
	runs     *Runs
	settings *Settings
	audit    *Audit
	log      *slog.Logger
}

// JobInput is the create/update payload.
type JobInput struct {
	Name            string `json:"name"`
	Command         string `json:"command"`
	IntervalMinutes int    `json:"interval_minutes"`
	TimeoutMinutes  int    `json:"timeout_minutes"`
	Enabled         *bool  `json:"enabled"`
}

// NewJobs builds the service.
func NewJobs(db *database.DB, projects *Projects, runs *Runs, settings *Settings, audit *Audit, log *slog.Logger) *Jobs {
	return &Jobs{db: db, projects: projects, runs: runs, settings: settings, audit: audit, log: log}
}

// List returns the jobs of one project, or all of them.
func (j *Jobs) List(ctx context.Context, project string) ([]models.Job, error) {
	query := j.db.WithContext(ctx).Order("id ASC")
	if project != "" {
		query = query.Where("project_slug = ?", project)
	}
	var rows []models.Job
	if err := query.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("jobs: cannot list: %w", err)
	}
	for i := range rows {
		rows[i].Argv = DecodeArgv(rows[i].ArgvJSON)
	}
	return rows, nil
}

// ByID loads one job.
func (j *Jobs) ByID(ctx context.Context, id uint) (models.Job, error) {
	var row models.Job
	if err := j.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		if isNotFound(err) {
			return models.Job{}, ErrNotFound
		}
		return models.Job{}, fmt.Errorf("jobs: cannot load %d: %w", id, err)
	}
	row.Argv = DecodeArgv(row.ArgvJSON)
	return row, nil
}

// validateJob normalises and validates the payload, returning the argv.
func validateJob(in JobInput) (JobInput, []string, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Command = strings.TrimSpace(in.Command)
	if in.Name == "" || len(in.Name) > 190 {
		return in, nil, Invalid("name", "must be between 1 and 190 characters")
	}
	argv, err := gam.SplitCommand(in.Command)
	if err != nil {
		return in, nil, Invalid("command", "%v", err)
	}
	if in.IntervalMinutes < 5 || in.IntervalMinutes > 525_600 {
		return in, nil, Invalid("interval_minutes", "must be between 5 and 525600 (one year)")
	}
	if in.TimeoutMinutes == 0 {
		in.TimeoutMinutes = 60
	}
	if in.TimeoutMinutes < 1 || in.TimeoutMinutes > 1440 {
		return in, nil, Invalid("timeout_minutes", "must be between 1 and 1440")
	}
	return in, argv, nil
}

// Create registers a job for a project.
func (j *Jobs) Create(ctx context.Context, projectSlug string, in JobInput, operator, ip string) (models.Job, error) {
	project, err := j.projects.BySlug(ctx, projectSlug)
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
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := nowUTC()
	next := now.Add(time.Duration(in.IntervalMinutes) * time.Minute)
	row := models.Job{
		ProjectID:       project.ID,
		ProjectSlug:     project.Slug,
		Name:            in.Name,
		Command:         in.Command,
		ArgvJSON:        string(argvJSON),
		Argv:            argv,
		IntervalMinutes: in.IntervalMinutes,
		TimeoutMinutes:  in.TimeoutMinutes,
		Enabled:         enabled,
		NextRunAt:       &next,
		CreatedBy:       operator,
		CreatedAt:       now,
	}
	row.UpdatedAt = now
	if err := j.db.WithContext(ctx).Create(&row).Error; err != nil {
		return models.Job{}, fmt.Errorf("jobs: cannot create the job: %w", err)
	}
	j.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionJobCreate,
		Project: row.ProjectSlug, Target: row.Name,
		Detail: map[string]any{"id": row.ID, "argv": argv, "interval_minutes": row.IntervalMinutes},
	})
	return row, nil
}
