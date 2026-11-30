package config

import (
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Load reads `.env` (best effort), the environment, and validates the result.
func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		AppURL:          envString("APP_URL", "http://localhost:3000"),
		AppPort:         envInt("APP_PORT", 3000),
		TrustProxy:      envBool("APP_TRUST_PROXY", false),
		LogLevel:        strings.ToLower(envString("LOG_LEVEL", "info")),
		AuthMethod:      models.AuthMode(strings.ToLower(envString("AUTH_METHOD", string(models.AuthAccount)))),
		AccountLogin:    envString("ACCOUNT_LOGIN", ""),
		AccountPassword: envString("ACCOUNT_PASSWORD", ""),
		CaptchaSiteKey:  envString("RECAPTCHA_CLIENTID", ""),
		CaptchaSecret:   envString("RECAPTCHA_CLIENTSECRET", ""),
		SessionTTL:      time.Duration(envInt("SESSION_TTL_HOURS", 8)) * time.Hour,
		DefaultLocale:   envString("DEFAULT_LOCALE", "en-US"),
		DefaultTheme:    strings.ToLower(envString("DEFAULT_THEME", "system")),
		Keycloak: Keycloak{
			BaseURL:      strings.TrimSuffix(envString("KEYCLOAK_BASE_URL", ""), "/"),
			Realm:        envString("KEYCLOAK_REALM", ""),
			ClientID:     envString("KEYCLOAK_CLIENT_ID", ""),
			ClientSecret: envString("KEYCLOAK_CLIENT_SECRET", ""),
			RedirectURI:  envString("KEYCLOAK_REDIRECT_URI", ""),
			Accounts:     envList("KEYCLOAK_ACCOUNTS"),
		},
		Database: Database{
			Host:     envString("DB_HOST", ""),
			Port:     envInt("DB_PORT", 3306),
			Name:     envString("DB_DATABASE", ""),
			Username: envString("DB_USERNAME", ""),
			Password: envString("DB_PASSWORD", ""),
			SSL:      envBool("DB_SSL", false),
		},
		GAM: GAM{
			ConfigDir:                 envString("GAM_CONFIG_DIR", "/data/gam"),
			Bin:                       envString("GAM_BIN", "/opt/gam/current/gam"),
			GLIBC:                     envString("GAM_GLIBC", ""),
			UpdateRepo:                envString("GAM_UPDATE_REPO", "GAM-team/GAM"),
			UpdateCheckEnabled:        envBool("GAM_UPDATE_CHECK_ENABLED", true),
			GitHubToken:               envString("GAM_GITHUB_TOKEN", ""),
			RunTimeoutMinutes:         envInt("GAM_RUN_TIMEOUT_MINUTES", 30),
			InteractiveTimeoutMinutes: envInt("GAM_INTERACTIVE_TIMEOUT_MINUTES", 15),
			MaxConcurrentRuns:         envInt("GAM_MAX_CONCURRENT_RUNS", 2),
			MaxOutputKB:               envInt("GAM_MAX_OUTPUT_KB", 2048),
			RetentionDays:             envInt("GAM_RETENTION_DAYS", 30),
			AllowRawCommands:          envBool("GAM_ALLOW_RAW_COMMANDS", true),
			AllowUnverifiedUpdate:     envBool("GAM_ALLOW_UNVERIFIED_UPDATE", false),
		},
	}

	cfg.EncryptionRaw = envString("ENCRYPTION_KEY", "")
	if key, err := crypto.ParseKey(cfg.EncryptionRaw); err == nil {
		cfg.EncryptionKey = key
	}

	if cfg.Keycloak.RedirectURI == "" {
		cfg.Keycloak.RedirectURI = strings.TrimSuffix(cfg.AppURL, "/") + "/api/auth/callback"
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}
