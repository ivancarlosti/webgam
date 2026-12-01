package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm/clause"

	"github.com/ivancarlosti/webgam/internal/models"
)

// SettingsStore persists the runtime settings as one row per key.
type SettingsStore struct {
	db *DB
}

// NewSettingsStore returns the store used by the settings service.
func NewSettingsStore(db *DB) *SettingsStore {
	return &SettingsStore{db: db}
}

// All returns every stored key/value pair.
func (s *SettingsStore) All(ctx context.Context) (map[string]string, error) {
	var rows []models.Setting
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("settings: cannot list: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Key] = row.Value
	}
	return out, nil
}

// Put upserts one key.
func (s *SettingsStore) Put(ctx context.Context, key, value string) error {
	row := models.Setting{Key: key, Value: value, UpdatedAt: time.Now().UTC()}
	err := s.db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).
		Create(&row).Error
	if err != nil {
		return fmt.Errorf("settings: cannot save %s: %w", key, err)
	}
	return nil
}

// ErrMissingKey reports a key that was never written.
var ErrMissingKey = errors.New("settings: key not found")
