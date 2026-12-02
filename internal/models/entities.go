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
	ID          uint      `gorm:"primaryKey" json:"id"`
	ProjectSlug string    `gorm:"size:32;index" json:"project_slug"`
	Command     string    `gorm:"type:text" json:"command"`
	ArgvJSON    string    `gorm:"type:text" json:"-"`
	Action      string    `gorm:"size:64" json:"action"`
	StepsJSON   string    `gorm:"type:text" json:"-"`
	Status      RunStatus `gorm:"size:16;index" json:"status"`
	ExitCode    *int      `json:"exit_code"`
	Stdout      string    `gorm:"type:mediumtext" json:"stdout"`
	Stderr      string    `gorm:"type:mediumtext" json:"stderr"`
	// Truncated keeps its 1.x meaning: the stored transcript lost bytes. The
	// two flags below separate the two budgets: OutputTruncated is about the
	// in-memory transcript, OutputComplete about the artifact on disk.
	Truncated       bool       `json:"truncated"`
	OutputTruncated bool       `gorm:"not null;default:false" json:"output_truncated"`
	OutputComplete  bool       `gorm:"not null;default:false" json:"output_complete"`
	BytesStdout     int64      `gorm:"not null;default:0" json:"bytes_stdout"`
	BytesStderr     int64      `gorm:"not null;default:0" json:"bytes_stderr"`
	LinesStdout     int64      `gorm:"not null;default:0" json:"lines_stdout"`
	LinesStderr     int64      `gorm:"not null;default:0" json:"lines_stderr"`
	LastOutputAt    *time.Time `json:"last_output_at"`
	TimeoutSeconds  int        `gorm:"not null;default:0" json:"timeout_seconds"`
	MaxOutputBytes  int64      `gorm:"not null;default:0" json:"max_output_bytes"`
	// BatchID is set when the run was queued by a batch.
	BatchID     *uint      `gorm:"index" json:"batch_id"`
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

// APIToken authorises machine callers. Several tokens can be active at once,
// each with its own name, labels and CIDR allow-list, so one automation can be
// rotated or revoked without touching the others. The secret is shown once,
// only its SHA-256 hash is stored, and rotating a token replaces the hash so the
// previous secret stops working immediately.
type APIToken struct {
	ID   uint   `gorm:"primaryKey" json:"id"`
	Name string `gorm:"size:191;not null" json:"name"`
	// Labels is the comma separated list of tags shown in the console and copied
	// into the audit trail (empty when the token carries none).
	Labels string `gorm:"size:255" json:"labels"`
	Prefix string `gorm:"size:32;index" json:"prefix"`
	Hash   string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	// AllowedCIDRs is a comma or newline separated list of IPv4/IPv6 ranges.
	// Empty means every address is accepted. The column is spelled out because
	// GORM would otherwise name it allowed_c_id_rs: the first release stored the
	// list there and Migrate copies it over.
	AllowedCIDRs string     `gorm:"column:allowed_cidrs;type:text" json:"allowed_cidrs"`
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

// LabelList splits the stored labels, never returning nil: the JSON shape of a
// token without labels is an empty list.
func (t *APIToken) LabelList() []string {
	if t == nil {
		return []string{}
	}
	return splitList(t.Labels)
}

// SetLabels stores the labels in their canonical comma separated form.
func (t *APIToken) SetLabels(labels []string) {
	t.Labels = strings.Join(labels, ",")
}

// splitList breaks a comma separated column into its non-empty entries.
func splitList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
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
