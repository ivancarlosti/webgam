// Package config loads and validates every environment variable webgam needs.
//
// Boot contract: the process reads `.env` (current working directory) then the
// real environment, validates everything, and either returns a fully usable
// Config or an error listing *all* problems at once. Nothing outside this file
// reads os.Getenv, so the configuration is auditable from one place.
package config

import (
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

// SupportedLocales lists the locales shipped by the SPA.
var SupportedLocales = []string{"en-US", "pt-BR", "es-MX", "fr-FR", "h-CN", "hi-IN", "ar-SA"}

// SupportedThemes lists the theme preferences the SPA understands.
var SupportedThemes = []string{"light", "dark", "system"}

const minSecretLength = 12

// Keycloak holds the OIDC settings used in `keycloak` authentication mode.
type Keycloak struct {
	BaseURL      string
	Realm        string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	// Accounts is the allow-list of e-mails or domains permitted to log in.
	Accounts []string
}

// Issuer returns the OIDC issuer URL of the configured realm.
func (k Keycloak) Issuer() string {
	if k.BaseURL == "" || k.Realm == "" {
		return ""
	}
	return strings.TrimSuffix(k.BaseURL, "/") + "/realms/" + k.Realm
}

// Database holds the external MySQL/MariaDB connection settings.
type Database struct {
	Host     string
	Port     int
	Name     string
	Username string
	Password string
	SSL      bool
}

// GAM holds every knob of the GAM integration.
type GAM struct {
	// ConfigDir is GAMCFGDIR: the directory holding gam.cfg.
	ConfigDir string
	// Bin is the GAM executable to use when no runtime-installed version is
	// active under ConfigDir.
	Bin string
	// GLIBC overrides the detected glibc level (used by tests).
	GLIBC string
	// UpdateRepo is the GitHub repository releases are read from.
	UpdateRepo string
	// UpdateCheckEnabled allows the update banner and /api/gam/releases.
	UpdateCheckEnabled bool
	// GitHubToken lifts the unauthenticated rate limit of the releases API.
	GitHubToken string
	// RunTimeoutMinutes bounds a console/setup run.
	RunTimeoutMinutes int
	// InteractiveTimeoutMinutes bounds an OAuth flow waiting for a code.
	InteractiveTimeoutMinutes int
	// MaxConcurrentRuns bounds simultaneously running GAM processes.
	MaxConcurrentRuns int
	// MaxOutputKB caps the stored output of one run.
	MaxOutputKB int
	// RetentionDays is how long run history is kept.
	RetentionDays int
	// AllowRawCommands lets operators run any GAM command instead of a read-only
	// allow-list.
	AllowRawCommands bool
	// AllowUnverifiedUpdate permits installing a release without a sha256
	// digest. Off by default: an unverified binary is never swapped in.
	AllowUnverifiedUpdate bool
}

// Config is the validated runtime configuration.
type Config struct {
	AppURL          string
	AppPort         int
	TrustProxy      bool
	LogLevel        string
	EncryptionKey   []byte
	EncryptionRaw   string
	AuthMethod      models.AuthMode
	AccountLogin    string
	AccountPassword string
	CaptchaSiteKey  string
	CaptchaSecret   string
	SessionTTL      time.Duration

	Keycloak Keycloak
	Database Database
	GAM      GAM

	DefaultLocale string
	DefaultTheme  string
}
