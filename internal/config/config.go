// Package config loads the process configuration from the environment (and,
// when present, from a .env file) and validates it as a whole: every problem is
// reported at once so a bad deployment fails on the first start, not on the
// first request.
package config

import (
	"net"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/netutil"
)

// TLS modes accepted by DB_TLS.
const (
	TLSNone       = "none"
	TLSSkipVerify = "skip-verify"
	TLSVerifyFull = "verify-full"
)

// Config is the fully validated configuration of the process.
type Config struct {
	// AppURL is the public URL, without a trailing slash.
	AppURL string
	// AppPort is the listening port.
	AppPort int
	// TrustProxy enables X-Forwarded-For handling for peers in TrustedProxies.
	TrustProxy     bool
	TrustedProxies netutil.Set
	// LogLevel is one of debug, info, warn, error.
	LogLevel string
	// EncryptionKey signs session cookies (32 bytes).
	EncryptionKey []byte
	// SessionTTL is how long a login lasts.
	SessionTTL time.Duration
	// DefaultLocale and DefaultTheme seed a visitor with no preference.
	DefaultLocale string
	DefaultTheme  string

	AuthMethod models.AuthMode
	Account    Account
	Recaptcha  Recaptcha
	Keycloak   Keycloak
	Database   Database
	GAM        GAM
}

// Account is the single local operator.
type Account struct {
	Login    string
	Password string
}

// Recaptcha is optional and only used by the account login form.
type Recaptcha struct {
	SiteKey   string
	SecretKey string
}

// Enabled reports whether reCAPTCHA is configured.
func (r Recaptcha) Enabled() bool {
	return r.SiteKey != "" && r.SecretKey != ""
}

// Keycloak is the OIDC provider configuration.
type Keycloak struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// Accounts allow-lists subjects, emails or usernames. Empty means everyone
	// the provider authenticates may sign in.
	Accounts []string
	// PostLogoutRedirect is where the provider sends the browser back after the
	// logout. Empty omits post_logout_redirect_uri: the user then stays on the
	// provider's logged-out page, and an unregistered URI cannot cause a 400.
	PostLogoutRedirect string
}

// Enabled reports whether Keycloak is configured.
func (k Keycloak) Enabled() bool {
	return k.Issuer != "" && k.ClientID != "" && k.ClientSecret != ""
}

// Database is the external MariaDB/MySQL instance.
type Database struct {
	Host     string
	Port     int
	Name     string
	User     string
	Password string
	TLS      string
}

// DSN builds the go-sql-driver connection string.
func (d Database) DSN() string {
	dsn := mysql.NewConfig()
	dsn.User = d.User
	dsn.Passwd = d.Password
	dsn.Net = "tcp"
	dsn.Addr = net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
	dsn.DBName = d.Name
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	dsn.Timeout = 10 * time.Second
	dsn.ReadTimeout = 120 * time.Second
	dsn.WriteTimeout = 60 * time.Second
	dsn.Params = map[string]string{"charset": "utf8mb4"}
	switch d.TLS {
	case TLSSkipVerify:
		dsn.TLSConfig = "skip-verify"
	case TLSVerifyFull:
		dsn.TLSConfig = "true"
	}
	return dsn.FormatDSN()
}

// GAM is everything the runner needs to know about the mounted folder and the
// embedded binary.
type GAM struct {
	// ConfigDir is the mount point (GAMCFGDIR), /data/gam in the image.
	ConfigDir string
	// Bin overrides binary discovery; empty means "the one in the image".
	Bin string
	// Timeout bounds a single execution.
	Timeout time.Duration
	// MaxConcurrentRuns is the global process budget.
	MaxConcurrentRuns int
	// ProjectMaxConcurrentRuns is how many runs one project may have in flight
	// at the same time. GAM shares files between the processes of a project, so
	// 1 is the only value that is safe for every project kind.
	ProjectMaxConcurrentRuns int
	// MaxOutputBytes is how much stdout/stderr is kept per run in memory.
	MaxOutputBytes int
	// RunOutputMaxBytes is the ceiling of the stdout/stderr artifact kept on
	// disk for one run. Zero disables the artifacts.
	RunOutputMaxBytes int64
	// RunTimeoutMax is the ceiling a per-run timeout can reach.
	RunTimeoutMax time.Duration
	// ReplayEvents is how many events of a run stay in memory for the SSE
	// replay. The rest is replayed from the artifact.
	ReplayEvents int
	// BatchMaxItems bounds how many commands one batch can queue.
	BatchMaxItems int
	// AllowRawCommands permits argv outside the read-only allow-list.
	AllowRawCommands bool
	// RetentionDays prunes finished runs and audit entries; 0 disables pruning.
	RetentionDays int
}

// AllowedLocale reports whether the configured default locale is supported.
func (c *Config) AllowedLocale() bool {
	return models.IsLocale(c.DefaultLocale)
}

// ListeningAddr is the address the HTTP server binds to.
func (c *Config) ListeningAddr() string {
	return ":" + strconv.Itoa(c.AppPort)
}

// IsKeycloak reports whether the OIDC login is active.
func (c *Config) IsKeycloak() bool {
	return c.AuthMethod == models.AuthKeycloak
}

// IsAccount reports whether the local login is active.
func (c *Config) IsAccount() bool {
	return c.AuthMethod == models.AuthAccount
}

// IsOpen reports whether the instance has no login at all.
func (c *Config) IsOpen() bool {
	return c.AuthMethod == models.AuthNone
}

// Redacted returns a copy that is safe to log: no password, key or secret.
func (c Config) Redacted() Config {
	c.EncryptionKey = nil
	c.Account.Password = ""
	c.Recaptcha.SecretKey = ""
	c.Keycloak.ClientSecret = ""
	c.Database.Password = ""
	return c
}
