package database

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ivancarlosti/webgam/internal/models"
)

// Settings is the key/value repository behind the settings table. `key` is a
// reserved word in MySQL: always let GORM quote it, never build SQL by hand.
type Settings struct {
	db *DB
}

// NewSettings builds the repository.
func NewSettings(db *DB) *Settings { return &Settings{db: db} }

// All returns every row as a map.
func (s *Settings) All(ctx context.Context) (map[string]string, error) {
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

// Put upserts one setting.
func (s *Settings) Put(ctx context.Context, key, value string) error {
	row := models.Setting{Key: key, Value: value}
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("settings: cannot store %q: %w", key, err)
	}
	return nil
}

// PutMany upserts a batch in one transaction.
func (s *Settings) PutMany(ctx context.Context, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			row := models.Setting{Key: key, Value: value}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value"}),
			}).Create(&row).Error; err != nil {
				return fmt.Errorf("settings: cannot store %q: %w", key, err)
			}
		}
		return nil
	})
}
