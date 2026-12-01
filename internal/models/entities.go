package models

import (
	"encoding/json"
	"strings"
	"time"
)

// Setting is one key/value pair of the runtime settings edited in the UI.
type Setting struct {
	Key       string    `gorm:"primaryKey;size:64" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Project caches the metadata of a GAM project discovered in the mounted
// folder. The folder is the source of truth: a row is refreshed on every
// listing and marked Missing when its section disappears from gam.cfg.
type Project struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	Slug       string `gorm:"size:32;uniqueIndex;not null" json:"slug"`
	Name       string `gorm:"size:191" json:"name"`
	AdminEmail string `gorm:"size:191" json:"admin_email"`
	CustomerID string `gorm:"size:64" json:"customer_id"`
	ConfigDir  string `gorm:"size:512" json:"config_dir"`
	// Enabled hides a project from the run endpoints without touching the folder.
	Enabled    bool       `gorm:"not null;default:true" json:"enabled"`
	Missing    bool       `gorm:"not null;default:false" json:"missing"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Run is one GAM invocation kept for the history page and for the API. A run
// with StepsJSON is a preprogrammed action: an ordered list of invocations run
// one after the other in a single process slot.
type Run struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	ProjectSlug string     `gorm:"size:32;index" json:"project_slug"`
	Command     string     `gorm:"type:text" json:"command"`
	ArgvJSON    string     `gorm:"type:text" json:"-"`
	Action      string     `gorm:"size:64" json:"action"`
	StepsJSON   string     `gorm:"type:text" json:"-"`
	Status      RunStatus  `gorm:"size:16;index" json:"status"`
	ExitCode    *int       `json:"exit_code"`
	Stdout      string     `gorm:"type:mediumtext" json:"stdout"`
	Stderr      string     `gorm:"type:mediumtext" json:"stderr"`
	Truncated   bool       `json:"truncated"`
	Interactive bool       `json:"interactive"`
	Error       string     `gorm:"size:255" json:"error"`
	Operator    string     `gorm:"size:191" json:"operator"`
	ClientIP    string     `gorm:"size:64" json:"client_ip"`
	Source      RunSource  `gorm:"size:8" json:"source"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	DurationMS  int64      `json:"duration_ms"`
	CreatedAt   time.Time  `json:"created_at"`
}

// RunStepRecord is one step of a stored multi-step run, kept short enough for
// the history page: the title, the argv and the argv rendered for display.
type RunStepRecord struct {
	Title   string   `json:"title,omitempty"`
	Argv    []string `json:"argv"`
	Command string   `json:"command"`
}

// SetSteps stores the rendered steps of a multi-step run.
func (r *Run) SetSteps(steps []RunStepRecord) {
	encoded, err := json.Marshal(steps)
	if err != nil {
		r.StepsJSON = "[]"
		return
	}
	r.StepsJSON = string(encoded)
}

// Steps decodes the stored steps. A single-command run has none.
func (r *Run) Steps() []RunStepRecord {
	if r.StepsJSON == "" {
		return nil
	}
	var steps []RunStepRecord
	if err := json.Unmarshal([]byte(r.StepsJSON), &steps); err != nil {
		return nil
	}
	return steps
}

// SetArgv stores the argument vector and the human readable command.
func (r *Run) SetArgv(argv []string) {
	encoded, err := json.Marshal(argv)
	if err != nil {
		encoded = []byte("[]")
	}
	r.ArgvJSON = string(encoded)
	r.Command = strings.Join(argv, " ")
}

// Argv decodes the stored argument vector.
func (r *Run) Argv() []string {
	if r.ArgvJSON == "" {
		return nil
	}
	var argv []string
	if err := json.Unmarshal([]byte(r.ArgvJSON), &argv); err != nil {
		return nil
	}
	return argv
}

// APIToken authorises machine callers. Exactly one token is active at a time:
// the secret is shown once, only its SHA-256 hash is stored, and rotating it
// replaces the hash so the previous secret stops working immediately.
type APIToken struct {
	ID     uint   `gorm:"primaryKey" json:"id"`
	Name   string `gorm:"size:191;not null" json:"name"`
	Prefix string `gorm:"size:32;index" json:"prefix"`
	Hash   string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	// AllowedCIDRs is a comma or newline separated list of IPv4/IPv6 ranges.
	// Empty means every address is accepted.
	AllowedCIDRs string     `gorm:"type:text" json:"allowed_cidrs"`
	CreatedBy    string     `gorm:"size:191" json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	RotatedAt    *time.Time `json:"rotated_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	LastUsedIP   string     `gorm:"size:64" json:"last_used_ip"`
	RevokedAt    *time.Time `json:"revoked_at"`
}

// Active reports whether the token can still be used.
func (t *APIToken) Active() bool {
	return t != nil && t.RevokedAt == nil
}

// AuditLog is the immutable record of every state-changing action.
type AuditLog struct {
	ID       uint      `gorm:"primaryKey" json:"id"`
	At       time.Time `gorm:"index" json:"at"`
	Operator string    `gorm:"size:191" json:"operator"`
	ClientIP string    `gorm:"size:64" json:"client_ip"`
	Action   string    `gorm:"size:64;index" json:"action"`
	Project  string    `gorm:"size:32" json:"project"`
	Target   string    `gorm:"size:191" json:"target"`
	Detail   string    `gorm:"type:mediumtext" json:"detail"`
}
