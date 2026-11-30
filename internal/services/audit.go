package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Audit records every state-changing action. A failure to write the audit row
// must never fail the action itself, but it is logged at error level.
type Audit struct {
	db  *database.DB
	log *slog.Logger
}

// NewAudit builds the service.
func NewAudit(db *database.DB, log *slog.Logger) *Audit {
	return &Audit{db: db, log: log}
}

// Entry is one audited action.
type Entry struct {
	Operator string
	ClientIP string
	Action   string
	Project  string
	Target   string
	Detail   any
	Err      error
}

// Log persists the entry.
func (a *Audit) Log(ctx context.Context, entry Entry) {
	detail := ""
	if entry.Detail != nil || entry.Err != nil {
		payload := map[string]any{}
		if entry.Detail != nil {
			if encoded, err := json.Marshal(entry.Detail); err == nil {
				var decoded map[string]any
				if json.Unmarshal(encoded, &decoded) == nil {
					payload = decoded
				} else {
					payload["detail"] = string(encoded)
				}
			}
		}
		if entry.Err != nil {
			payload["error"] = entry.Err.Error()
		}
		if encoded, err := json.Marshal(payload); err == nil {
			detail = string(encoded)
		}
	}
	if len(detail) > 60_000 {
		detail = detail[:60_000]
	}
	row := models.AuditLog{
		At:          time.Now().UTC(),
		Operator:    entry.Operator,
		ClientIP:    entry.ClientIP,
		Action:      entry.Action,
		ProjectSlug: entry.Project,
		Target:      truncate(entry.Target, 190),
		Detail:      detail,
	}
	if err := a.db.WithContext(ctx).Create(&row).Error; err != nil {
		a.log.Error("cannot write the audit log", "action", entry.Action, "error", err)
	}
}

// AuditFilter narrows a listing.
type AuditFilter struct {
	Project  string
	Action   string
	Operator string
	Limit    int
	Offset   int
}

// List returns the newest entries first.
func (a *Audit) List(ctx context.Context, filter AuditFilter) ([]models.AuditLog, int64, error) {
	query := a.db.WithContext(ctx).Model(&models.AuditLog{})
	if filter.Project != "" {
		query = query.Where("project_slug = ?", filter.Project)
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.Operator != "" {
		query = query.Where("operator = ?", filter.Operator)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("audit: cannot count: %w", err)
	}
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	var rows []models.AuditLog
	err := query.Order("id DESC").Limit(limit).Offset(filter.Offset).Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("audit: cannot list: %w", err)
	}
	return rows, total, nil
}

// Prune deletes entries older than the retention window.
func (a *Audit) Prune(ctx context.Context, retentionDays int) (int64, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	result := a.db.WithContext(ctx).Where("at < ?", cutoff).Delete(&models.AuditLog{})
	if result.Error != nil {
		return 0, fmt.Errorf("audit: cannot prune: %w", result.Error)
	}
	return result.RowsAffected, nil
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

// AuditAction constants keep the action names stable for filtering.
const (
	ActionLogin          = "auth.login"
	ActionLoginFailed    = "auth.login_failed"
	ActionLogout         = "auth.logout"
	ActionProjectCreate  = "project.create"
	ActionProjectUpdate  = "project.update"
	ActionProjectDelete  = "project.delete"
	ActionProjectVerify  = "project.verify"
	ActionCredentials    = "project.credentials"
	ActionSectionsImport = "project.import"
	ActionRunStart       = "run.start"
	ActionRunFinish      = "run.finish"
	ActionRunCancel      = "run.cancel"
	ActionRunInput       = "run.input"
	ActionJobCreate      = "job.create"
	ActionJobUpdate      = "job.update"
	ActionJobDelete      = "job.delete"
	ActionJobRun         = "job.run"
	ActionSettingsUpdate = "settings.update"
	ActionTokenCreate    = "token.create"
	ActionTokenRevoke    = "token.revoke"
	ActionGamUpdate      = "gam.update"
	ActionGamActivate    = "gam.activate"
)

// String normalises an action for the audit filter.
func normalizeAction(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
