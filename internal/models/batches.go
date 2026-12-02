package models

import (
	"encoding/json"
	"strings"
	"time"
)

// Batch is one request that queued several commands for the same project. The
// rows exist so the batch survives a restart, can be inspected from the API and
// can be retried; the workers that run it live in memory.
type Batch struct {
	ID          uint        `gorm:"primaryKey" json:"id"`
	ProjectSlug string      `gorm:"size:32;index;not null" json:"project_slug"`
	Status      BatchStatus `gorm:"size:16;index;not null" json:"status"`
	// Concurrency is the number of workers the caller asked for, already
	// clamped to the project and process budgets.
	Concurrency int `gorm:"not null;default:1" json:"concurrency"`
	// TimeoutSeconds and MaxOutputBytes are the per-item overrides; 0 means the
	// server default applies.
	TimeoutSeconds int   `gorm:"not null;default:0" json:"timeout_seconds"`
	MaxOutputBytes int64 `gorm:"not null;default:0" json:"max_output_bytes"`
	// StopOnError stops queueing new items after the first failure.
	StopOnError bool `gorm:"not null;default:false" json:"stop_on_error"`
	// Total is the number of items; the per status counts are derived.
	Total      int        `gorm:"not null;default:0" json:"total"`
	Error      string     `gorm:"size:255" json:"error"`
	Operator   string     `gorm:"size:191" json:"operator"`
	ClientIP   string     `gorm:"size:64" json:"client_ip"`
	Source     RunSource  `gorm:"size:8" json:"source"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// BatchItem is one command of a batch. The argv is stored so a retry can run the
// same command again without the caller sending it twice.
type BatchItem struct {
	ID         uint            `gorm:"primaryKey" json:"id"`
	BatchID    uint            `gorm:"index;not null" json:"batch_id"`
	Position   int             `gorm:"not null;default:0" json:"position"`
	ArgvJSON   string          `gorm:"type:text" json:"-"`
	Command    string          `gorm:"size:512" json:"command"`
	Status     BatchItemStatus `gorm:"size:16;index;not null" json:"status"`
	RunID      *uint           `gorm:"index" json:"run_id"`
	ExitCode   *int            `json:"exit_code"`
	Error      string          `gorm:"size:255" json:"error"`
	Attempts   int             `gorm:"not null;default:0" json:"attempts"`
	CreatedAt  time.Time       `json:"created_at"`
	StartedAt  *time.Time      `json:"started_at"`
	FinishedAt *time.Time      `json:"finished_at"`
}

// SetArgv stores the argument vector and the readable command of the item.
func (i *BatchItem) SetArgv(argv []string) {
	encoded, err := json.Marshal(argv)
	if err != nil {
		encoded = []byte("[]")
	}
	i.ArgvJSON = string(encoded)
	i.Command = strings.Join(argv, " ")
}

// Argv decodes the stored argument vector.
func (i *BatchItem) Argv() []string {
	if i.ArgvJSON == "" {
		return nil
	}
	var argv []string
	if err := json.Unmarshal([]byte(i.ArgvJSON), &argv); err != nil {
		return nil
	}
	return argv
}
