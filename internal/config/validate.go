package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

// Validate collects every problem instead of failing on the first one.
func (c *Config) Validate() error {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if u, err := url.Parse(c.AppURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		add("APP_URL must be an absolute http(s) URL (got %q)", c.AppURL)
	}
	if c.AppPort < 1 || c.AppPort > 65535 {
		add("APP_PORT must be between 1 and 65535 (got %d)", c.AppPort)
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		add("LOG_LEVEL must be debug, info, warn or error (got %q)", c.LogLevel)
	}

	if len(c.EncryptionKey) != 32 || contains(publishedPlaceholders, strings.ToLower(c.EncryptionRaw)) {
		add("ENCRYPTION_KEY is required: 32 raw bytes, 64 hex characters or base64 (openssl rand -base64 32)")
	}
	if c.SessionTTL < time.Hour || c.SessionTTL > 30*24*time.Hour {
		add("SESSION_TTL_HOURS must be between 1 and 720 (got %d)", int(c.SessionTTL/time.Hour))
	}

	if !c.AuthMethod.Valid() {
		add("AUTH_METHOD must be none, account or keycloak (got %q)", c.AuthMethod)
	}
	switch c.AuthMethod {
	case models.AuthAccount:
		if !strings.Contains(c.AccountLogin, "@") {
			add("ACCOUNT_LOGIN must be an e-mail address in account mode")
		}
		if len(c.AccountPassword) < minSecretLength {
			add("ACCOUNT_PASSWORD must have at least %d characters in account mode", minSecretLength)
		}
		if contains(publishedPlaceholders, strings.ToLower(c.AccountPassword)) {
			add("ACCOUNT_PASSWORD must not be a published placeholder")
		}
		if c.AccountPassword != "" && c.AccountPassword == c.AccountLogin {
			add("ACCOUNT_PASSWORD must differ from ACCOUNT_LOGIN")
		}
	case models.AuthKeycloak:
		if c.Keycloak.BaseURL == "" {
			add("KEYCLOAK_BASE_URL is required in keycloak mode")
		}
		if c.Keycloak.Realm == "" {
			add("KEYCLOAK_REALM is required in keycloak mode")
		}
		if c.Keycloak.ClientID == "" {
			add("KEYCLOAK_CLIENT_ID is required in keycloak mode")
		}
		if c.Keycloak.ClientSecret == "" {
			add("KEYCLOAK_CLIENT_SECRET is required in keycloak mode")
		}
		if len(c.Keycloak.Accounts) == 0 {
			add("KEYCLOAK_ACCOUNTS must list at least one e-mail or domain in keycloak mode")
		}
	}

	if (c.CaptchaSiteKey == "") != (c.CaptchaSecret == "") {
		add("RECAPTCHA_CLIENTID and RECAPTCHA_CLIENTSECRET must be set together")
	}

	if strings.TrimSpace(c.Database.Host) == "" {
		add("DB_HOST is required (the database is external; docker users usually set host.docker.internal)")
	}
	if c.Database.Port < 1 || c.Database.Port > 65535 {
		add("DB_PORT must be between 1 and 65535 (got %d)", c.Database.Port)
	}
	if strings.TrimSpace(c.Database.Name) == "" {
		add("DB_DATABASE is required")
	}
	if strings.TrimSpace(c.Database.Username) == "" {
		add("DB_USERNAME is required")
	}
	if strings.TrimSpace(c.Database.Password) == "" {
		add("DB_PASSWORD is required (never commit the real value)")
	}

	if !strings.HasPrefix(c.GAM.ConfigDir, "/") {
		add("GAM_CONFIG_DIR must be an absolute path (got %q)", c.GAM.ConfigDir)
	}
	if !strings.HasPrefix(c.GAM.Bin, "/") {
		add("GAM_BIN must be an absolute path (got %q)", c.GAM.Bin)
	}
	if c.GAM.RunTimeoutMinutes < 1 || c.GAM.RunTimeoutMinutes > 1440 {
		add("GAM_RUN_TIMEOUT_MINUTES must be between 1 and 1440 (got %d)", c.GAM.RunTimeoutMinutes)
	}
	if c.GAM.InteractiveTimeoutMinutes < 1 || c.GAM.InteractiveTimeoutMinutes > 1440 {
		add("GAM_INTERACTIVE_TIMEOUT_MINUTES must be between 1 and 1440 (got %d)", c.GAM.InteractiveTimeoutMinutes)
	}
	if c.GAM.MaxConcurrentRuns < 1 || c.GAM.MaxConcurrentRuns > 16 {
		add("GAM_MAX_CONCURRENT_RUNS must be between 1 and 16 (got %d)", c.GAM.MaxConcurrentRuns)
	}
	if c.GAM.MaxOutputKB < 64 || c.GAM.MaxOutputKB > 65536 {
		add("GAM_MAX_OUTPUT_KB must be between 64 and 65536 (got %d)", c.GAM.MaxOutputKB)
	}
	if c.GAM.RetentionDays < 1 || c.GAM.RetentionDays > 3650 {
		add("GAM_RETENTION_DAYS must be between 1 and 3650 (got %d)", c.GAM.RetentionDays)
	}

	if !contains(SupportedLocales, c.DefaultLocale) {
		add("DEFAULT_LOCALE must be one of %s (got %q)", strings.Join(SupportedLocales, ", "), c.DefaultLocale)
	}
	if !contains(SupportedThemes, c.DefaultTheme) {
		add("DEFAULT_THEME must be one of %s (got %q)", strings.Join(SupportedThemes, ", "), c.DefaultTheme)
	}

	if len(problems) == 0 {
		return nil
	}
	return errors.New("configuration errors:\n  - " + strings.Join(problems, "\n  - "))
}
