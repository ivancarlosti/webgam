package config

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

func valid() *Config {
	return &Config{
		AppURL:        "http://localhost:3000",
		AppPort:       3000,
		LogLevel:      "info",
		EncryptionKey: bytes.Repeat([]byte("k"), 32),
		SessionTTL:    12 * time.Hour,
		DefaultLocale: "en-US",
		DefaultTheme:  "system",
		AuthMethod:    models.AuthAccount,
		Account:       Account{Login: "admin", Password: "a-long-enough-password"},
		Database: Database{
			Host: "db", Port: 3306, Name: "webgam", User: "webgam",
			Password: "s3cret-password", TLS: TLSNone,
		},
		GAM: GAM{
			ConfigDir: "/data/gam", Timeout: 300 * time.Second,
			RunTimeoutMax: 4 * time.Hour, MaxConcurrentRuns: 2,
			ProjectMaxConcurrentRuns: 1, MaxOutputBytes: 262144,
			RunOutputMaxBytes: 256 << 20, ReplayEvents: 8192, BatchMaxItems: 100,
			RetentionDays: 30,
		},
	}
}

func TestValidateAcceptsAValidConfiguration(t *testing.T) {
	if err := valid().Validate(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateOpenInstanceNeedsNoAccount(t *testing.T) {
	cfg := valid()
	cfg.AuthMethod = models.AuthNone
	cfg.Account = Account{}
	if err := cfg.Validate(nil); err != nil {
		t.Fatalf("AUTH_METHOD=none must not require an account: %v", err)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cases := map[string]func(*Config){
		"short password":         func(c *Config) { c.Account.Password = "short" },
		"placeholder password":   func(c *Config) { c.Account.Password = "CHANGE_ME_AT_LEAST_12_CHARS" },
		"bad url":                func(c *Config) { c.AppURL = "localhost:3000" },
		"bad theme":              func(c *Config) { c.DefaultTheme = "amoled" },
		"bad locale":             func(c *Config) { c.DefaultLocale = "xx-YY" },
		"bad log level":          func(c *Config) { c.LogLevel = "trace" },
		"relative config dir":    func(c *Config) { c.GAM.ConfigDir = "gam" },
		"bad db tls":             func(c *Config) { c.Database.TLS = "prefer" },
		"placeholder db pass":    func(c *Config) { c.Database.Password = "CHANGE_ME" },
		"proxy without list":     func(c *Config) { c.TrustProxy = true },
		"keycloak without ids":   func(c *Config) { c.AuthMethod = models.AuthKeycloak },
		"half a recaptcha":       func(c *Config) { c.Recaptcha.SiteKey = "site" },
		"missing encryption key": func(c *Config) { c.EncryptionKey = nil },
		"ceiling below the default timeout": func(c *Config) {
			c.GAM.RunTimeoutMax = 60 * time.Second
		},
		"project budget above the global one": func(c *Config) {
			c.GAM.ProjectMaxConcurrentRuns = 4
		},
		"negative artifact budget": func(c *Config) { c.GAM.RunOutputMaxBytes = -1 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := valid()
			mutate(cfg)
			if err := cfg.Validate(nil); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestValidateReportsEveryProblemAtOnce(t *testing.T) {
	cfg := valid()
	cfg.AppURL = "nope"
	cfg.LogLevel = "trace"
	cfg.DefaultLocale = "xx-YY"
	err := cfg.Validate(nil)
	if err == nil {
		t.Fatal("expected a validation error")
	}
	message := err.Error()
	for _, needle := range []string{"APP_URL", "LOG_LEVEL", "DEFAULT_LOCALE"} {
		if !strings.Contains(message, needle) {
			t.Errorf("error does not mention %s:\n%s", needle, message)
		}
	}
	if count := strings.Count(message, "\n  - "); count != 3 {
		t.Errorf("expected 3 problems, got %d:\n%s", count, message)
	}
}

func TestValidateKeepsInheritedProblems(t *testing.T) {
	err := valid().Validate([]string{"DB_PORT: must be a number"})
	if err == nil || !strings.Contains(err.Error(), "DB_PORT") {
		t.Fatalf("inherited problems must be reported, got %v", err)
	}
}

func TestDSNUsesTLSAndSocketAddress(t *testing.T) {
	db := Database{Host: "127.0.0.1", Port: 3306, Name: "webgam", User: "u", Password: "p", TLS: TLSSkipVerify}
	dsn := db.DSN()
	for _, needle := range []string{"tcp(127.0.0.1:3306)", "/webgam", "tls=skip-verify", "parseTime=true"} {
		if !strings.Contains(dsn, needle) {
			t.Errorf("DSN %q does not contain %q", dsn, needle)
		}
	}
}
