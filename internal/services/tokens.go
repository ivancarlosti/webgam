package services

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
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

// Limits of the descriptive fields of a token.
const (
	maxTokenName       = 64
	maxTokenLabel      = 32
	maxTokenLabels     = 10
	nameFallbackSuffix = 4
	nameFallbackPrefix = "token-"
)

// labelPattern is the accepted shape of a label: lower case letters, digits,
// dots, dashes and underscores, starting with a letter or a digit.
var labelPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Tokens manages the API tokens. Several can be active at once, each with its
// own name, labels and CIDR allow-list, so one automation can be rotated or
// revoked without disturbing the others.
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
	Labels       []string   `json:"labels"`
	Prefix       string     `json:"prefix"`
	AllowedCIDRs []string   `json:"allowed_cidrs"`
	HasAllowlist bool       `json:"has_allowlist"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	RotatedAt    *time.Time `json:"rotated_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	LastUsedIP   string     `json:"last_used_ip"`
	RevokedAt    *time.Time `json:"revoked_at"`
	Active       bool       `json:"active"`
}

// CreateTokenInput is the body of POST /api/tokens. Every field is optional: an
// empty name is derived from the generated prefix and an empty allow-list
// accepts every address, IPv4 or IPv6.
type CreateTokenInput struct {
	Name         string   `json:"name"`
	Labels       []string `json:"labels"`
	AllowedCIDRs []string `json:"allowed_cidrs"`
}

// UpdateTokenInput is the body of PATCH /api/tokens/:id. A nil field is left
// untouched, so the console can clear a list by sending an empty one.
type UpdateTokenInput struct {
	Name         *string   `json:"name"`
	Labels       *[]string `json:"labels"`
	AllowedCIDRs *[]string `json:"allowed_cidrs"`
}

// View converts a model into its JSON shape.
func (t *Tokens) View(token *models.APIToken) TokenView {
	if token == nil {
		return TokenView{Labels: []string{}, AllowedCIDRs: []string{}}
	}
	set, err := netutil.ParseString(token.AllowedCIDRs)
	if err != nil {
		set = nil
	}
	return TokenView{
		ID:           token.ID,
		Name:         token.Name,
		Labels:       token.LabelList(),
		Prefix:       token.Prefix,
		AllowedCIDRs: set.Strings(),
		HasAllowlist: len(set) > 0,
		CreatedBy:    token.CreatedBy,
		CreatedAt:    token.CreatedAt,
		RotatedAt:    token.RotatedAt,
		LastUsedAt:   token.LastUsedAt,
		LastUsedIP:   token.LastUsedIP,
		RevokedAt:    token.RevokedAt,
		Active:       token.Active(),
	}
}

// List returns every token, oldest first. Revoked rows stay in the list so the
// console can show what was removed: their `active` flag is false and their
// secret no longer authenticates.
func (t *Tokens) List(ctx context.Context) ([]models.APIToken, error) {
	rows := make([]models.APIToken, 0, 8)
	if err := t.db.WithContext(ctx).
		Order("id ASC").
		Find(&rows).Error; err != nil {
		return nil, As(err)
	}
	return rows, nil
}

// Count returns how many tokens are active.
func (t *Tokens) Count(ctx context.Context) (int64, error) {
	var total int64
	if err := t.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("revoked_at IS NULL").Count(&total).Error; err != nil {
		return 0, As(err)
	}
	return total, nil
}

// Get returns one token by id, revoked or not.
func (t *Tokens) Get(ctx context.Context, id uint) (*models.APIToken, error) {
	var token models.APIToken
	err := t.db.WithContext(ctx).First(&token, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, NotFound(CodeTokenMissing, "no API token has that id")
	}
	if err != nil {
		return nil, As(err)
	}
	return &token, nil
}

// requireActive is Get for the mutating calls: a revoked token cannot be edited,
// rotated or revoked again.
func (t *Tokens) requireActive(ctx context.Context, id uint) (*models.APIToken, error) {
	token, err := t.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !token.Active() {
		return nil, NotFound(CodeTokenMissing, "the API token was revoked; create a new one instead")
	}
	return token, nil
}

// ParseLabels normalises the labels of a token: trimmed, lower case, unique and
// limited to maxTokenLabels entries of at most maxTokenLabel characters. A
// single entry may hold a comma separated list, which is what the console sends.
func ParseLabels(labels []string) ([]string, error) {
	seen := make(map[string]struct{}, len(labels))
	out := make([]string, 0, len(labels))
	for _, raw := range labels {
		for _, entry := range strings.Split(raw, ",") {
			label := strings.ToLower(strings.TrimSpace(entry))
			if label == "" {
				continue
			}
			if len(label) > maxTokenLabel {
				return nil, BadRequest(CodeInvalidRequest,
					"the label %q is longer than %d characters", label, maxTokenLabel)
			}
			if !labelPattern.MatchString(label) {
				return nil, BadRequest(CodeInvalidRequest,
					"%q is not a valid label; use letters, digits, dots, dashes and underscores", label)
			}
			if _, duplicate := seen[label]; duplicate {
				continue
			}
			seen[label] = struct{}{}
			out = append(out, label)
		}
	}
	if len(out) > maxTokenLabels {
		return nil, BadRequest(CodeInvalidRequest, "a token carries at most %d labels", maxTokenLabels)
	}
	return out, nil
}

// NormalizeName trims the requested name and falls back to one derived from the
// generated prefix, so a token always has something to call it by.
func NormalizeName(raw, prefix string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		suffix := strings.TrimPrefix(prefix, TokenPrefix)
		if len(suffix) > nameFallbackSuffix {
			suffix = suffix[:nameFallbackSuffix]
		}
		name = nameFallbackPrefix + suffix
	}
	if len([]rune(name)) > maxTokenName {
		return "", BadRequest(CodeInvalidRequest, "the token name is longer than %d characters", maxTokenName)
	}
	return name, nil
}

// parseCIDRs validates and canonicalises an allow-list, accepting IPv4 and IPv6.
func parseCIDRs(entries []string) ([]string, error) {
	set, err := netutil.Parse(entries)
	if err != nil {
		return nil, BadRequest(CodeInvalidRequest, "%s", err.Error())
	}
	return set.Strings(), nil
}

// describeCIDRs is the audit wording of an allow-list.
func describeCIDRs(entries []string) string {
	if len(entries) == 0 {
		return "any address"
	}
	return strings.Join(entries, ", ")
}

// ensureNameFree rejects a name already used by a token that is still active.
// Revoked rows keep their name, so a unique index would forbid reusing it.
func (t *Tokens) ensureNameFree(ctx context.Context, name string, exceptID uint) error {
	query := t.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("revoked_at IS NULL AND LOWER(name) = LOWER(?)", name)
	if exceptID != 0 {
		query = query.Where("id <> ?", exceptID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return As(err)
	}
	if total > 0 {
		return Conflict(CodeTokenExists, "a token named %q already exists", name)
	}
	return nil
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

// Create mints a token and returns its plaintext exactly once. Any number of
// tokens can exist: only the name has to be unique among the active ones.
func (t *Tokens) Create(ctx context.Context, operator, clientIP string, input CreateTokenInput) (*models.APIToken, string, error) {
	secret, prefix, hash, err := t.newSecret()
	if err != nil {
		return nil, "", err
	}
	name, err := NormalizeName(input.Name, prefix)
	if err != nil {
		return nil, "", err
	}
	if err := t.ensureNameFree(ctx, name, 0); err != nil {
		return nil, "", err
	}
	labels, err := ParseLabels(input.Labels)
	if err != nil {
		return nil, "", err
	}
	cidrs, err := parseCIDRs(input.AllowedCIDRs)
	if err != nil {
		return nil, "", err
	}
	token := models.APIToken{
		Name:         name,
		Prefix:       prefix,
		Hash:         hash,
		AllowedCIDRs: strings.Join(cidrs, ","),
		CreatedBy:    operator,
		CreatedAt:    time.Now().UTC(),
	}
	token.SetLabels(labels)
	if err := t.db.WithContext(ctx).Create(&token).Error; err != nil {
		return nil, "", As(err)
	}
	t.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionTokenCreate,
		Target: token.Name, Detail: "prefix " + prefix + ", " + describeCIDRs(cidrs),
	})
	return &token, secret, nil
}

// Update edits the name, the labels and the allow-list of one token. A field
// missing from the body is left untouched; an empty list clears it.
func (t *Tokens) Update(ctx context.Context, operator, clientIP string, id uint, input UpdateTokenInput) (*models.APIToken, error) {
	token, err := t.requireActive(ctx, id)
	if err != nil {
		return nil, err
	}
	updates := make(map[string]any, 3)
	changed := make([]string, 0, 3)
	target := token.Name

	if input.Name != nil {
		if strings.TrimSpace(*input.Name) == "" {
			return nil, BadRequest(CodeInvalidRequest, "the token name cannot be empty")
		}
		name, err := NormalizeName(*input.Name, token.Prefix)
		if err != nil {
			return nil, err
		}
		if name != token.Name {
			if err := t.ensureNameFree(ctx, name, token.ID); err != nil {
				return nil, err
			}
			updates["name"] = name
			changed = append(changed, "name")
			target = name
		}
	}
	if input.Labels != nil {
		labels, err := ParseLabels(*input.Labels)
		if err != nil {
			return nil, err
		}
		if stored := strings.Join(labels, ","); stored != token.Labels {
			updates["labels"] = stored
			changed = append(changed, "labels")
		}
	}
	if input.AllowedCIDRs != nil {
		cidrs, err := parseCIDRs(*input.AllowedCIDRs)
		if err != nil {
			return nil, err
		}
		if stored := strings.Join(cidrs, ","); stored != token.AllowedCIDRs {
			updates["allowed_cidrs"] = stored
			changed = append(changed, "networks "+describeCIDRs(cidrs))
		}
	}
	if len(updates) == 0 {
		return token, nil
	}
	if err := t.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("id = ?", token.ID).Updates(updates).Error; err != nil {
		return nil, As(err)
	}
	t.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionTokenUpdate,
		Target: target, Detail: strings.Join(changed, ", "),
	})
	return t.Get(ctx, token.ID)
}

// Rotate replaces the secret of one token. The previous secret stops working on
// the next request because only the new hash is stored; the name, the labels and
// the allow-list are preserved.
func (t *Tokens) Rotate(ctx context.Context, operator, clientIP string, id uint) (*models.APIToken, string, error) {
	token, err := t.requireActive(ctx, id)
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

// Revoke disables one token. The row stays so the run history and the audit
// trail keep naming it, while the name becomes available again.
func (t *Tokens) Revoke(ctx context.Context, operator, clientIP string, id uint) error {
	token, err := t.requireActive(ctx, id)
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
