package models

import "time"

// Setting is one key/value row of the settings table. `key` is a reserved word
// in MySQL, so it is quoted in every query (see database.Settings).
type Setting struct {
	ID    uint   `gorm:"primaryKey" json:"-"`
	Key   string `gorm:"column:key;size:191;uniqueIndex;not null" json:"key"`
	Value string `gorm:"type:mediumtext" json:"value"`
}

// TableName pins the table name against a future model rename.
func (Setting) TableName() string { return "settings" }

// Project is one GAM project/section of gam.cfg.
type Project struct {
	ID     uint   `gorm:"primaryKey" json:"id"`
	Slug   string `gorm:"size:32;uniqueIndex;not null" json:"slug"`
	Name   string `gorm:"size:191;not null" json:"name"`
	Domain string `gorm:"size:191" json:"domain"`
	// CustomerID is `my_customer` or an explicit C… identifier.
	CustomerID string `gorm:"size:64" json:"customer_id"`
	AdminEmail string `gorm:"size:191" json:"admin_email"`
	AuthMode   string `gorm:"size:32" json:"auth_mode"`
	AuthState  string `gorm:"size:16" json:"auth_state"`
	// ConfigDir and DriveDir are absolute paths inside the container.
	ConfigDir string `gorm:"size:512" json:"config_dir"`
	DriveDir  string `gorm:"size:512" json:"drive_dir"`
	Enabled   bool   `gorm:"default:true" json:"enabled"`
	// LastVerifiedAt is the last successful `gam version` verification.
	LastVerifiedAt   *time.Time `json:"last_verified_at"`
	LastVerifyStatus string     `gorm:"size:16" json:"last_verify_status"`
	CreatedBy        string     `gorm:"size:191" json:"created_by"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// Run is one GAM execution.
type Run struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	ProjectID   uint   `gorm:"index" json:"project_id"`
	ProjectSlug string `gorm:"size:32;index" json:"project_slug"`
	JobID       *uint  `gorm:"index" json:"job_id,omitempty"`
	Source      string `gorm:"size:16" json:"source"`
	// ArgvJSON is the argument vector; Argv is the JSON view.
	ArgvJSON string   `gorm:"type:text" json:"-"`
	Argv     []string `gorm:"-" json:"argv"`
	Status   string   `gorm:"size:16;index" json:"status"`
	// Interactive runs keep stdin open so the operator can answer prompts.
	Interactive bool       `json:"interactive"`
	ExitCode    *int       `json:"exit_code,omitempty"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	DurationMS  int64      `json:"duration_ms"`
	// Output is MEDIUMTEXT (16 MB) and additionally capped by the caller.
	Output      string    `gorm:"type:mediumtext" json:"output,omitempty"`
	OutputBytes int64     `json:"output_bytes"`
	Truncated   bool      `json:"truncated"`
	Operator    string    `gorm:"size:191" json:"operator"`
	ClientIP    string    `gorm:"size:64" json:"client_ip"`
	Error       string    `gorm:"size:191" json:"error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}
