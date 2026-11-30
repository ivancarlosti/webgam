package services

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/models"
)

// SessionCookieName is the signed session cookie.
const SessionCookieName = "webgam_session"

// Identity is the authenticated operator of one request.
type Identity struct {
	Authenticated bool   `json:"authenticated"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	Email         string `json:"email"`
}

// Display is the label written to the audit log.
func (i Identity) Display() string {
	if i.Email != "" {
		return i.Email
	}
	if i.Name != "" {
		return i.Name
	}
	return "anonymous"
}

// OpenIdentity is the synthetic identity of `none` mode.
func OpenIdentity() Identity {
	return Identity{Authenticated: true, Kind: "open", Name: "administrator", Email: ""}
}

type failureBucket struct {
	count        int
	first        time.Time
	blockedUntil time.Time
}

// Auth implements the three authentication modes.
type Auth struct {
	cfg  *config.Config
	key  []byte
	http *http.Client

	mu       sync.Mutex
	failures map[string]*failureBucket
}

// NewAuth builds the service. The cookie signer is a sub-key of the master key,
// so sessions cannot be forged from a leaked encryption key use elsewhere.
func NewAuth(cfg *config.Config) *Auth {
	return &Auth{
		cfg:      cfg,
		key:      crypto.DeriveKey(cfg.EncryptionKey, "session"),
		http:     &http.Client{Timeout: 20 * time.Second},
		failures: map[string]*failureBucket{},
	}
}

// Mode returns the configured authentication mode.
func (a *Auth) Mode() models.AuthMode { return a.cfg.AuthMethod }

// Open reports whether the instance is unauthenticated by design.
func (a *Auth) Open() bool { return a.cfg.AuthMethod == models.AuthNone }

// Captcha returns the public site key and whether it is enabled.
func (a *Auth) Captcha() (string, bool) {
	if a.cfg.CaptchaSiteKey == "" || a.cfg.CaptchaSecret == "" {
		return "", false
	}
	return a.cfg.CaptchaSiteKey, true
}

// KeycloakEnabled reports whether the OIDC button must be shown.
func (a *Auth) KeycloakEnabled() bool { return a.cfg.AuthMethod == models.AuthKeycloak }

// SessionMaxAge is the cookie lifetime in seconds.
func (a *Auth) SessionMaxAge() int { return int(a.cfg.SessionTTL / time.Second) }

// SecureCookies is true when the public URL is HTTPS.
func (a *Auth) SecureCookies() bool {
	return strings.HasPrefix(strings.ToLower(a.cfg.AppURL), "https://")
}

// Login verifies the local account credentials (account mode only).
func (a *Auth) Login(ctx context.Context, login, password, captchaToken, ip string) (Identity, error) {
	if a.cfg.AuthMethod == models.AuthNone {
		return OpenIdentity(), nil
	}
	if a.cfg.AuthMethod != models.AuthAccount {
		return Identity{}, ErrNotFound
	}
	if a.isBlocked(ip) {
		return Identity{}, fmt.Errorf("%w: too many failed attempts, try again later", ErrUnauthorized)
	}
	if err := a.verifyCaptcha(ctx, captchaToken, ip); err != nil {
		a.recordFailure(ip)
		return Identity{}, err
	}
	loginOK := crypto.Equal(strings.ToLower(strings.TrimSpace(login)), strings.ToLower(a.cfg.AccountLogin))
	passwordOK := crypto.Equal(password, a.cfg.AccountPassword)
	if !loginOK || !passwordOK {
		a.recordFailure(ip)
		return Identity{}, ErrUnauthorized
	}
	a.resetFailures(ip)
	return Identity{Authenticated: true, Kind: string(models.AuthAccount), Name: a.cfg.AccountLogin, Email: a.cfg.AccountLogin}, nil
}

func (a *Auth) isBlocked(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	bucket, ok := a.failures[ip]
	if !ok {
		return false
	}
	if time.Now().Before(bucket.blockedUntil) {
		return true
	}
	if time.Since(bucket.first) > 15*time.Minute {
		delete(a.failures, ip)
	}
	return false
}

func (a *Auth) recordFailure(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.failures) > 4096 {
		for key, bucket := range a.failures {
			if time.Since(bucket.first) > 15*time.Minute && time.Now().After(bucket.blockedUntil) {
				delete(a.failures, key)
			}
		}
	}
	bucket, ok := a.failures[ip]
	now := time.Now()
	if !ok || now.Sub(bucket.first) > 15*time.Minute {
		a.failures[ip] = &failureBucket{count: 1, first: now}
		return
	}
	bucket.count++
	if bucket.count >= 10 {
		bucket.blockedUntil = now.Add(15 * time.Minute)
	}
}

func (a *Auth) resetFailures(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.failures, ip)
}
