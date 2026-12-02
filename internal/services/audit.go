package services

import (
	"context"
	"log/slog"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Action names used in the audit trail.
const (
	ActionLogin         = "login"
	ActionLogout        = "logout"
	ActionLoginFailed   = "login_failed"
	ActionTokenCreate   = "token.create"
	ActionTokenUpdate   = "token.update"
	ActionTokenRotate   = "token.rotate"
	ActionTokenRevoke   = "token.revoke"
	ActionProjectSync   = "project.sync"
	ActionProjectEdit   = "project.update"
	ActionProjectDelete = "project.delete"
	ActionProjectCred   = "project.credentials"
	ActionProjectVerify = "project.verify"
	ActionRunStart      = "run.start"
	ActionRunCancel     = "run.cancel"
	ActionRunDownload   = "run.download"
	ActionBatchStart    = "batch.start"
	ActionBatchCancel   = "batch.cancel"
	ActionBatchRetry    = "batch.retry"
	ActionSettingsSet   = "settings.update"
)

// AuditEntry is one record of the trail.
type AuditEntry struct {
	Operator string
	ClientIP string
	Action   string
	Project  string
	Target   string
	Detail   string
}

// Audit writes the audit trail. A failure to write is logged but never fails
// the action that produced it.
type Audit struct {
	db  *database.DB
	log *slog.Logger
}

// NewAudit returns the audit service.
func NewAudit(db *database.DB, log *slog.Logger) *Audit {
	return &Audit{db: db, log: log}
}

// Record appends an entry.
func (a *Audit) Record(ctx context.Context, entry AuditEntry) {
	row := models.AuditLog{
		At:       time.Now().UTC(),
		Operator: entry.Operator,
		ClientIP: entry.ClientIP,
		Action:   entry.Action,
		Project:  entry.Project,
		Target:   entry.Target,
		Detail:   entry.Detail,
	}
	if err := a.db.WithContext(ctx).Create(&row).Error; err != nil {
		a.log.Warn("cannot write the audit trail", "action", entry.Action, "error", err)
	}
}

// Filter narrows an audit listing.
type AuditFilter struct {
	Action  string
	Project string
	Limit   int
	Offset  int
}

// List returns the newest entries first.
func (a *Audit) List(ctx context.Context, filter AuditFilter) ([]models.AuditLog, int64, error) {
	query := a.db.WithContext(ctx).Model(&models.AuditLog{})
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.Project != "" {
		query = query.Where("project = ?", filter.Project)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, As(err)
	}
	// Capacity is clamped before it reaches make: the value comes from the
	// query string, so it must never size an allocation directly.
	rows := make([]models.AuditLog, 0, clampLimit(filter.Limit))
	if err := query.Order("at DESC, id DESC").
		Limit(clampLimit(filter.Limit)).Offset(maxOffset(filter.Offset)).
		Find(&rows).Error; err != nil {
		return nil, 0, As(err)
	}
	return rows, total, nil
}

// Prune deletes entries older than the cut-off.
func (a *Audit) Prune(ctx context.Context, before time.Time) (int64, error) {
	result := a.db.WithContext(ctx).Where("at < ?", before).Delete(&models.AuditLog{})
	if result.Error != nil {
		return 0, As(result.Error)
	}
	return result.RowsAffected, nil
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 500 {
		return 500
	}
	return limit
}

func maxOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}
