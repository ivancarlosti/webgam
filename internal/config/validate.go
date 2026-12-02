package config

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/ivancarlosti/webgam/internal/models"
)

// placeholder markers that must never reach a running instance.
var placeholders = []string{"change_me", "changeme", "change-me"}

func isPlaceholder(value string) bool {
	lower := strings.ToLower(value)
	for _, marker := range placeholders {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// Validate re-checks a configuration built by hand (tests, embedded callers).
func (c *Config) Validate(problems []string) error {
	return c.validate(problems)
}

func (c *Config) validate(inherited []string) error {
	problems := append([]string{}, inherited...)
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	if err := validateURL(c.AppURL); err != nil {
		add("APP_URL: %s", err)
	}
	if len(c.EncryptionKey) < 32 {
		add("ENCRYPTION_KEY: must decode to at least 32 bytes")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		add("LOG_LEVEL: must be debug, info, warn or error (got %q)", c.LogLevel)
	}
	if !models.IsLocale(c.DefaultLocale) {
		add("DEFAULT_LOCALE: must be one of %s (got %q)", strings.Join(models.Locales, ", "), c.DefaultLocale)
	}
	if !models.IsTheme(c.DefaultTheme) {
		add("DEFAULT_THEME: must be one of %s (got %q)", strings.Join(models.Themes, ", "), c.DefaultTheme)
	}
	if c.TrustProxy && len(c.TrustedProxies) == 0 {
		add("TRUSTED_PROXIES: required when APP_TRUST_PROXY is true")
	}
	if !c.AuthMethod.Valid() {
		add("AUTH_METHOD: must be none, account or keycloak (got %q)", c.AuthMethod)
	}
	switch c.AuthMethod {
	case models.AuthAccount:
		if c.Account.Login == "" {
			add("ACCOUNT_LOGIN: required when AUTH_METHOD=account")
		}
		if len(c.Account.Password) < 12 {
			add("ACCOUNT_PASSWORD: must be at least 12 characters")
		} else if isPlaceholder(c.Account.Password) {
			add("ACCOUNT_PASSWORD: still contains a placeholder")
		}
	case models.AuthKeycloak:
		if err := validateURL(c.Keycloak.Issuer); err != nil {
			add("KEYCLOAK_ISSUER: %s", err)
		}
		if c.Keycloak.ClientID == "" {
			add("KEYCLOAK_CLIENT_ID: required when AUTH_METHOD=keycloak")
		}
		if c.Keycloak.ClientSecret == "" {
			add("KEYCLOAK_CLIENT_SECRET: required when AUTH_METHOD=keycloak")
		}
		if c.Keycloak.PostLogoutRedirect != "" {
			if err := validateURL(c.Keycloak.PostLogoutRedirect); err != nil {
				add("KEYCLOAK_POST_LOGOUT_REDIRECT_URI: %s", err)
			}
		}
	}
	if (c.Recaptcha.SiteKey == "") != (c.Recaptcha.SecretKey == "") {
		add("RECAPTCHA_SITE_KEY and RECAPTCHA_SECRET_KEY: set both or neither")
	}

	if c.Database.Host == "" {
		add("DB_HOST: required")
	}
	if c.Database.Name == "" {
		add("DB_NAME: required")
	}
	if c.Database.User == "" {
		add("DB_USER: required")
	}
	if c.Database.Password == "" {
		add("DB_PASSWORD: required")
	} else if isPlaceholder(c.Database.Password) {
		add("DB_PASSWORD: still contains a placeholder")
	}
	switch c.Database.TLS {
	case TLSNone, TLSSkipVerify, TLSVerifyFull:
	default:
		add("DB_TLS: must be none, skip-verify or verify-full (got %q)", c.Database.TLS)
	}

	if c.GAM.ConfigDir == "" {
		add("GAM_CONFIG_DIR: required")
	} else if !filepath.IsAbs(c.GAM.ConfigDir) {
		add("GAM_CONFIG_DIR: must be an absolute path (got %q)", c.GAM.ConfigDir)
	} else if strings.Contains(filepath.Clean(c.GAM.ConfigDir), "..") {
		add("GAM_CONFIG_DIR: must not contain '..'")
	}
	if c.GAM.Bin != "" && !filepath.IsAbs(c.GAM.Bin) {
		add("GAM_BIN: must be an absolute path when set (got %q)", c.GAM.Bin)
	}
	if c.GAM.RunTimeoutMax < c.GAM.Timeout {
		add("GAM_RUN_TIMEOUT_MAX: must be at least GAM_TIMEOUT_SECONDS (%s)", c.GAM.Timeout)
	}
	if c.GAM.RunOutputMaxBytes < 0 {
		add("GAM_RUN_OUTPUT_MAX_BYTES: must not be negative (got %d)", c.GAM.RunOutputMaxBytes)
	}
	if c.GAM.ProjectMaxConcurrentRuns > c.GAM.MaxConcurrentRuns && c.GAM.MaxConcurrentRuns > 0 {
		add("GAM_PROJECT_MAX_CONCURRENT_RUNS: must not exceed GAM_MAX_CONCURRENT_RUNS (%d)",
			c.GAM.MaxConcurrentRuns)
	}

	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("invalid configuration:\n  - %s", strings.Join(problems, "\n  - "))
}

// validateURL accepts an absolute http(s) URL.
func validateURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("is not a valid URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("must start with http:// or https:// (got %q)", raw)
	}
	if parsed.Host == "" {
		return fmt.Errorf("has no host (got %q)", raw)
	}
	return nil
}
