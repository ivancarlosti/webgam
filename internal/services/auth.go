package services

import (
	"crypto/subtle"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Cookie names. All three are HttpOnly and SameSite=Lax; the session and the
// OIDC state are signed with the encryption key, while the id_token is kept
// verbatim for the RP-initiated logout and scoped to the Keycloak routes.
const (
	SessionCookie = "webgam_session"
	OIDCCookie    = "webgam_oidc"
	IDTokenCookie = "webgam_idt"
)

// Identity is the signed-in operator carried by the session cookie.
type Identity struct {
	Subject   string    `json:"sub,omitempty"`
	Username  string    `json:"username,omitempty"`
	Email     string    `json:"email,omitempty"`
	Name      string    `json:"name,omitempty"`
	Method    string    `json:"method"`
	ExpiresAt time.Time `json:"exp"`
}

// DisplayName is what the audit trail records.
func (i Identity) DisplayName() string {
	for _, candidate := range []string{i.Email, i.Username, i.Subject} {
		if candidate != "" {
			return candidate
		}
	}
	return "operator"
}

// Auth implements the three login modes and the failed-login budget.
type Auth struct {
	cfg      *config.Config
	keycloak *KeycloakClient
	attempts *attempts
}

// NewAuth returns the authentication service.
func NewAuth(cfg *config.Config) *Auth {
	return &Auth{
		cfg:      cfg,
		keycloak: NewKeycloak(cfg.Keycloak),
		attempts: newAttempts(5, 15*time.Minute),
	}
}

// Mode is the configured login mode.
func (a *Auth) Mode() models.AuthMode { return a.cfg.AuthMethod }

// SessionTTL is how long a login lasts.
func (a *Auth) SessionTTL() time.Duration { return a.cfg.SessionTTL }

// Keycloak returns the OIDC client.
func (a *Auth) Keycloak() *KeycloakClient { return a.keycloak }

// RecaptchaEnabled reports whether the account form shows a captcha.
func (a *Auth) RecaptchaEnabled() bool { return a.cfg.Recaptcha.Enabled() }

// RecaptchaSiteKey is the public captcha key.
func (a *Auth) RecaptchaSiteKey() string { return a.cfg.Recaptcha.SiteKey }

// AccountIdentity is the identity of the local operator.
func (a *Auth) AccountIdentity() Identity {
	return Identity{
		Username: a.cfg.Account.Login,
		Name:     a.cfg.Account.Login,
		Method:   string(models.AuthAccount),
	}
}

// OpenIdentity is used when AUTH_METHOD=none: the instance has no login.
func (a *Auth) OpenIdentity() Identity {
	return Identity{Username: "anonymous", Name: "anonymous", Method: string(models.AuthNone)}
}

// VerifyCredentials compares both fields in constant time, so a wrong login and
// a wrong password take the same time.
func (a *Auth) VerifyCredentials(login, password string) bool {
	if !a.cfg.IsAccount() {
		return false
	}
	loginOK := subtle.ConstantTimeCompare([]byte(login), []byte(a.cfg.Account.Login)) == 1
	passwordOK := subtle.ConstantTimeCompare([]byte(password), []byte(a.cfg.Account.Password)) == 1
	return loginOK && passwordOK
}

// Blocked reports whether key has exhausted its failed-login budget.
func (a *Auth) Blocked(key string) (bool, time.Duration) {
	return a.attempts.blocked(key)
}

// RegisterFailure counts a failed attempt.
func (a *Auth) RegisterFailure(key string) { a.attempts.failure(key) }

// ResetFailures clears the budget after a successful login.
func (a *Auth) ResetFailures(key string) { a.attempts.reset(key) }

// attempts is a tiny in-memory budget: after limit failures inside window the
// key is refused for the rest of the window.
type attempts struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]*attempt
}

type attempt struct {
	count int
	first time.Time
	until time.Time
}

func newAttempts(limit int, window time.Duration) *attempts {
	return &attempts{limit: limit, window: window, entries: map[string]*attempt{}}
}

func (a *attempts) blocked(key string) (bool, time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	entry, ok := a.entries[key]
	if !ok {
		return false, 0
	}
	now := time.Now()
	if now.After(entry.until) {
		delete(a.entries, key)
		return false, 0
	}
	if now.Sub(entry.first) > a.window && entry.count < a.limit {
		delete(a.entries, key)
		return false, 0
	}
	if entry.count >= a.limit {
		return true, entry.until.Sub(now)
	}
	return false, 0
}

func (a *attempts) failure(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	entry, ok := a.entries[key]
	if !ok || now.Sub(entry.first) > a.window {
		entry = &attempt{first: now}
		a.entries[key] = entry
	}
	entry.count++
	if entry.count >= a.limit {
		entry.until = now.Add(a.window)
	}
	if len(a.entries) > 4096 {
		for candidate, value := range a.entries {
			if now.After(value.until) {
				delete(a.entries, candidate)
			}
		}
	}
}

func (a *attempts) reset(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.entries, key)
}
