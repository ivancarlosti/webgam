package config

import (
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/ivancarlosti/webgam/internal/models"
)

// EnvFiles are loaded when present, in order. A missing file is not an error:
// in the image the variables come from docker-compose's env_file.
var EnvFiles = []string{".env", "docker/.env"}

// Load reads the environment, applies the optional .env files and validates the
// result. Every problem is reported in a single error.
func Load() (*Config, error) {
	for _, path := range EnvFiles {
		// A missing file simply means the variables come from the environment.
		_ = godotenv.Load(path)
	}
	cfg, problems := fromEnv()
	if err := cfg.validate(problems); err != nil {
		return nil, err
	}
	return cfg, nil
}

// fromEnv materialises the configuration and returns the problems met while
// reading it, so validation can report them together with its own.
func fromEnv() (*Config, []string) {
	r := &reader{}

	cfg := &Config{
		AppURL:         strings.TrimRight(r.str("APP_URL", "http://localhost:3000"), "/"),
		AppPort:        r.integer("APP_PORT", 3000, 1, 65535),
		TrustProxy:     r.boolean("APP_TRUST_PROXY", false),
		TrustedProxies: r.prefixes("TRUSTED_PROXIES"),
		LogLevel:       strings.ToLower(r.str("LOG_LEVEL", "info")),
		EncryptionKey:  r.base64Key("ENCRYPTION_KEY"),
		SessionTTL:     r.hours("SESSION_TTL_HOURS", 12, 1, 720),
		DefaultLocale:  r.str("DEFAULT_LOCALE", "en-US"),
		DefaultTheme:   strings.ToLower(r.str("DEFAULT_THEME", "system")),

		AuthMethod: models.AuthMode(strings.ToLower(r.str("AUTH_METHOD", string(models.AuthAccount)))),
		Account: Account{
			Login:    r.str("ACCOUNT_LOGIN", ""),
			Password: r.raw("ACCOUNT_PASSWORD"),
		},
		Recaptcha: Recaptcha{
			SiteKey:   r.str("RECAPTCHA_SITE_KEY", ""),
			SecretKey: r.raw("RECAPTCHA_SECRET_KEY"),
		},
		Keycloak: Keycloak{
			Issuer:             strings.TrimRight(r.str("KEYCLOAK_ISSUER", ""), "/"),
			ClientID:           r.str("KEYCLOAK_CLIENT_ID", ""),
			ClientSecret:       r.raw("KEYCLOAK_CLIENT_SECRET"),
			Accounts:           r.csv("KEYCLOAK_ACCOUNTS"),
			PostLogoutRedirect: strings.TrimSpace(r.str("KEYCLOAK_POST_LOGOUT_REDIRECT_URI", "")),
		},
		Database: Database{
			Host:     r.str("DB_HOST", ""),
			Port:     r.integer("DB_PORT", 3306, 1, 65535),
			Name:     r.str("DB_NAME", ""),
			User:     r.str("DB_USER", ""),
			Password: r.raw("DB_PASSWORD"),
			TLS:      strings.ToLower(r.str("DB_TLS", TLSNone)),
		},
		GAM: GAM{
			ConfigDir:                r.str("GAM_CONFIG_DIR", "/data/gam"),
			Bin:                      r.str("GAM_BIN", ""),
			Timeout:                  time.Duration(r.integer("GAM_TIMEOUT_SECONDS", 300, 5, 14400)) * time.Second,
			RunTimeoutMax:            time.Duration(r.integer("GAM_RUN_TIMEOUT_MAX", 14400, 5, 86400)) * time.Second,
			MaxConcurrentRuns:        r.integer("GAM_MAX_CONCURRENT_RUNS", 2, 1, 16),
			ProjectMaxConcurrentRuns: r.integer("GAM_PROJECT_MAX_CONCURRENT_RUNS", 1, 1, 16),
			MaxOutputBytes:           r.integer("GAM_MAX_OUTPUT_BYTES", 262144, 4096, 64*1024*1024),
			RunOutputMaxBytes:        r.size("GAM_RUN_OUTPUT_MAX_BYTES", 256*1024*1024, 0, 4*1024*1024*1024),
			ReplayEvents:             r.integer("GAM_RUN_REPLAY_EVENTS", 8192, 0, 1048576),
			BatchMaxItems:            r.integer("GAM_BATCH_MAX_ITEMS", 100, 1, 1000),
			AllowRawCommands:         r.boolean("GAM_ALLOW_RAW_COMMANDS", true),
			RetentionDays:            r.integer("GAM_RETENTION_DAYS", 30, 0, 3650),
		},
	}
	return cfg, r.problems
}
