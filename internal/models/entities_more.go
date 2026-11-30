package models

import "time"

// Job is a recurring GAM command.
type Job struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	ProjectID   uint   `gorm:"index" json:"project_id"`
	ProjectSlug string `gorm:"size:32;index" json:"project_slug"`
	Name        string `gorm:"size:191;not null" json:"name"`
	// Command is the raw text the operator typed; Argv is its tokenisation.
	Command  string   `gorm:"type:text" json:"command"`
	ArgvJSON string   `gorm:"type:text" json:"-"`
	Argv     []string `gorm:"-" json:"argv"`
	// IntervalMinutes is how often the command runs (minimum 5).
	IntervalMinutes int        `gorm:"not null" json:"interval_minutes"`
	TimeoutMinutes  int        `gorm:"not null" json:"timeout_minutes"`
	Enabled         bool       `gorm:"index:idx_jobs_due" json:"enabled"`
	LastRunAt       *time.Time `json:"last_run_at"`
	NextRunAt       *time.Time `gorm:"index:idx_jobs_due" json:"next_run_at"`
	LastStatus      string     `gorm:"size:16" json:"last_status"`
	LastRunID       *uint      `json:"last_run_id,omitempty"`
	LastError       string     `gorm:"size:191" json:"last_error"`
	CreatedBy       string     `gorm:"size:191" json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// APIToken authorises machine callers. Only the SHA-256 hash is stored.
type APIToken struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	Name       string     `gorm:"size:191;not null" json:"name"`
	Prefix     string     `gorm:"size:32;index" json:"prefix"`
	Hash       string     `gorm:"size:64;uniqueIndex;not null" json:"-"`
	CreatedBy  string     `gorm:"size:191" json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// AuditLog is the immutable record of every state-changing action.
type AuditLog struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	At          time.Time `gorm:"index" json:"at"`
	Operator    string    `gorm:"size:191" json:"operator"`
	ClientIP    string    `gorm:"size:64" json:"client_ip"`
	Action      string    `gorm:"size:64;index" json:"action"`
	ProjectSlug string    `gorm:"size:32" json:"project_slug"`
	Target      string    `gorm:"size:191" json:"target"`
	Detail      string    `gorm:"type:mediumtext" json:"detail"`
}

// GamInstall is one GAM binary tree available to the runner.
type GamInstall struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Version     string    `gorm:"size:64;uniqueIndex" json:"version"`
	Path        string    `gorm:"size:512" json:"path"`
	SHA256      string    `gorm:"size:64" json:"sha256"`
	Source      string    `gorm:"size:16" json:"source"`
	Active      bool      `json:"active"`
	Verified    bool      `json:"verified"`
	Asset       string    `gorm:"size:191" json:"asset"`
	InstalledAt time.Time `json:"installed_at"`
}
