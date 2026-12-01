package services

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/netutil"
)

// TokenPrefix marks a webgam API token so it is recognisable in logs and secret
// scanners that know the convention.
const TokenPrefix = "wg_"

// tokenSecretBytes is the entropy of the secret part.
const tokenSecretBytes = 32

// prefixLength is how many secret characters are kept in clear for display.
const prefixLength = 8

// Tokens manages the single API token. Exactly one token is active at a time:
// generating a new one requires rotating or revoking the previous one, which
// keeps "the" credential of an instance unambiguous.
type Tokens struct {
	db    *database.DB
	log   *slog.Logger
	audit *Audit
}

// NewTokens returns the token service.
func NewTokens(db *database.DB, log *slog.Logger, audit *Audit) *Tokens {
	return &Tokens{db: db, log: log, audit: audit}
}

// TokenView is the JSON representation of a token: never the hash.
type TokenView struct {
	ID           uint       `json:"id"`
	Name         string     `json:"name"`
	Prefix       string     `json:"prefix"`
	AllowedCIDRs []string   `json:"allowed_cidrs"`
	HasAllowlist bool       `json:"has_allowlist"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	RotatedAt    *time.Time `json:"rotated_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	LastUsedIP   string     `json:"last_used_ip"`
	Active       bool       `json:"active"`
}

// View converts a model into its JSON shape.
func (t *Tokens) View(token *models.APIToken) TokenView {
	if token == nil {
		return TokenView{AllowedCIDRs: []string{}}
	}
	set, err := netutil.ParseString(token.AllowedCIDRs)
	if err != nil {
		set = nil
	}
	return TokenView{
		ID:           token.ID,
		Name:         token.Name,
		Prefix:       token.Prefix,
		AllowedCIDRs: set.Strings(),
		HasAllowlist: len(set) > 0,
		CreatedBy:    token.CreatedBy,
		CreatedAt:    token.CreatedAt,
		RotatedAt:    token.RotatedAt,
		LastUsedAt:   token.LastUsedAt,
		LastUsedIP:   token.LastUsedIP,
		Active:       token.Active(),
	}
}

// Active returns the active token or nil when none exists.
func (t *Tokens) Active(ctx context.Context) (*models.APIToken, error) {
	var token models.APIToken
	err := t.db.WithContext(ctx).Where("revoked_at IS NULL").Order("id DESC").First(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, As(err)
	}
	return &token, nil
}

// RequireActive is Active with a 404 when no token exists.
func (t *Tokens) RequireActive(ctx context.Context) (*models.APIToken, error) {
	token, err := t.Active(ctx)
	if err != nil {
		return nil, err
	}
	if token == nil {
		return nil, NotFound(CodeTokenMissing, "no API token exists yet")
	}
	return token, nil
}

// newSecret returns the plaintext secret and the values stored for it.
func (t *Tokens) newSecret() (secret, prefix, hash string, err error) {
	random, err := crypto.RandomToken(tokenSecretBytes)
	if err != nil {
		return "", "", "", Internal("cannot generate a token: %v", err)
	}
	secret = TokenPrefix + random
	trimmed := random
	if len(trimmed) > prefixLength {
		trimmed = trimmed[:prefixLength]
	}
	return secret, TokenPrefix + trimmed, crypto.HashToken(secret), nil
}

// Create generates the singleton token and returns the plaintext exactly once.
func (t *Tokens) Create(ctx context.Context, operator, clientIP, name string) (*models.APIToken, string, error) {
	existing, err := t.Active(ctx)
	if err != nil {
		return nil, "", err
	}
	if existing != nil {
		return nil, "", Conflict(CodeTokenExists, "an API token already exists; rotate it instead")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "default"
	}
	secret, prefix, hash, err := t.newSecret()
	if err != nil {
		return nil, "", err
	}
	token := models.APIToken{
		Name:      name,
		Prefix:    prefix,
		Hash:      hash,
		CreatedBy: operator,
		CreatedAt: time.Now().UTC(),
	}
	if err := t.db.WithContext(ctx).Create(&token).Error; err != nil {
		return nil, "", As(err)
	}
	t.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionTokenCreate,
		Target: token.Name, Detail: "prefix " + prefix,
	})
	return &token, secret, nil
}

// Rotate replaces the secret of the active token. The previous secret stops
// working on the next request because only the new hash is stored; the name and
// the IP allow-list are preserved.
func (t *Tokens) Rotate(ctx context.Context, operator, clientIP string) (*models.APIToken, string, error) {
	token, err := t.RequireActive(ctx)
	if err != nil {
		return nil, "", err
	}
	secret, prefix, hash, err := t.newSecret()
	if err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	updates := map[string]any{
		"hash":       hash,
		"prefix":     prefix,
		"rotated_at": now,
	}
	if err := t.db.WithContext(ctx).Model(&models.APIToken{}).Where("id = ?", token.ID).Updates(updates).Error; err != nil {
		return nil, "", As(err)
	}
	token.Hash, token.Prefix, token.RotatedAt = hash, prefix, &now
	t.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionTokenRotate,
		Target: token.Name, Detail: "new prefix " + prefix,
	})
	return token, secret, nil
}

// Revoke permanently disables the active token.
func (t *Tokens) Revoke(ctx context.Context, operator, clientIP string) error {
	token, err := t.RequireActive(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := t.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("id = ?", token.ID).Update("revoked_at", now).Error; err != nil {
		return As(err)
	}
	token.RevokedAt = &now
	t.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionTokenRevoke,
		Target: token.Name, Detail: "revoked",
	})
	return nil
}

// SetNetwork replaces the IP allow-list of the active token. An empty list
// removes the restriction.
func (t *Tokens) SetNetwork(ctx context.Context, operator, clientIP string, entries []string) (*models.APIToken, error) {
	token, err := t.RequireActive(ctx)
	if err != nil {
		return nil, err
	}
	set, err := netutil.Parse(entries)
	if err != nil {
		return nil, BadRequest(CodeInvalidRequest, "%s", err.Error())
	}
	stored := strings.Join(set.Strings(), ",")
	if err := t.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("id = ?", token.ID).Update("allowed_cidrs", stored).Error; err != nil {
		return nil, As(err)
	}
	token.AllowedCIDRs = stored
	detail := "any address"
	if len(set) > 0 {
		detail = strings.Join(set.Strings(), ", ")
	}
	t.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionTokenIP,
		Target: token.Name, Detail: detail,
	})
	return token, nil
}

// Authenticate verifies a bearer secret and the address it was used from.
func (t *Tokens) Authenticate(ctx context.Context, secret, clientIP string) (*models.APIToken, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" || !strings.HasPrefix(secret, TokenPrefix) {
		return nil, Unauthorized(CodeUnauthorized, "an API token is required")
	}
	hash := crypto.HashToken(secret)

	var token models.APIToken
	err := t.db.WithContext(ctx).
		Where("hash = ? AND revoked_at IS NULL", hash).
		First(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, Unauthorized(CodeUnauthorized, "the API token is not valid")
	}
	if err != nil {
		return nil, As(err)
	}
	if !crypto.EqualHash(token.Hash, hash) {
		return nil, Unauthorized(CodeUnauthorized, "the API token is not valid")
	}

	if strings.TrimSpace(token.AllowedCIDRs) != "" {
		set, parseErr := netutil.ParseString(token.AllowedCIDRs)
		if parseErr != nil {
			t.log.Warn("the stored token allow-list is unreadable", "token", token.ID, "error", parseErr)
			return nil, Forbidden(CodeIPNotAllowed, "the token allow-list is misconfigured")
		}
		addr, ok := netutil.ParseAddr(clientIP)
		if !ok || !set.Allows(addr) {
			return nil, Forbidden(CodeIPNotAllowed, "this address is not allowed to use the API token")
		}
	}
	return &token, nil
}

// Touch records the last use of the token. Failures are logged only.
func (t *Tokens) Touch(ctx context.Context, token *models.APIToken, clientIP string) {
	if token == nil {
		return
	}
	now := time.Now().UTC()
	err := t.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("id = ?", token.ID).
		Updates(map[string]any{"last_used_at": now, "last_used_ip": clientIP}).Error
	if err != nil {
		t.log.Debug("cannot update the token usage", "error", err)
	}
}
