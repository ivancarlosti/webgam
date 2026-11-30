package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Tokens issues and verifies API bearer tokens. Only the SHA-256 hash is stored,
// so a database dump cannot be replayed against the API.
type Tokens struct {
	db  *database.DB
	log *slog.Logger
}

// NewTokens builds the service.
func NewTokens(db *database.DB, log *slog.Logger) *Tokens {
	return &Tokens{db: db, log: log}
}

// IssuedToken is returned once, at creation time.
type IssuedToken struct {
	Token string `json:"token"`
	models.APIToken
}

// List returns every token, revoked ones included.
func (t *Tokens) List(ctx context.Context) ([]models.APIToken, error) {
	var rows []models.APIToken
	if err := t.db.WithContext(ctx).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("tokens: cannot list: %w", err)
	}
	return rows, nil
}

// Create issues a token. The plaintext is never recoverable afterwards.
func (t *Tokens) Create(ctx context.Context, name, createdBy string) (IssuedToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 190 {
		return IssuedToken{}, Invalid("name", "must be between 1 and 190 characters")
	}
	secret := "wg_" + crypto.RandomToken(32)
	row := models.APIToken{
		Name:      name,
		Prefix:    secret[:11],
		Hash:      crypto.HashToken(secret),
		CreatedBy: createdBy,
		CreatedAt: time.Now().UTC(),
	}
	if err := t.db.WithContext(ctx).Create(&row).Error; err != nil {
		return IssuedToken{}, fmt.Errorf("tokens: cannot store the token: %w", err)
	}
	return IssuedToken{Token: secret, APIToken: row}, nil
}

// Revoke marks a token as unusable.
func (t *Tokens) Revoke(ctx context.Context, id uint) error {
	now := time.Now().UTC()
	result := t.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("id = ? AND revoked_at IS NULL", id).
		Update("revoked_at", now)
	if result.Error != nil {
		return fmt.Errorf("tokens: cannot revoke: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// Authenticate resolves a bearer token. It uses the deterministic hash as the
// lookup key, so no timing leak is possible.
func (t *Tokens) Authenticate(ctx context.Context, raw string) (models.APIToken, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "wg_") || len(raw) < 20 {
		return models.APIToken{}, false
	}
	var row models.APIToken
	err := t.db.WithContext(ctx).
		Where("hash = ? AND revoked_at IS NULL", crypto.HashToken(raw)).
		First(&row).Error
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			t.log.Error("cannot look up the API token", "error", err)
		}
		return models.APIToken{}, false
	}
	if row.LastUsedAt == nil || time.Since(*row.LastUsedAt) > time.Minute {
		now := time.Now().UTC()
		if err := t.db.WithContext(ctx).Model(&models.APIToken{}).
			Where("id = ?", row.ID).Update("last_used_at", now).Error; err == nil {
			row.LastUsedAt = &now
		}
	}
	return row, true
}
