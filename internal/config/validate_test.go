package config

import (
	"strings"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

func validConfig() *Config {
	return &Config{
		AppURL:          "http://localhost:3000",
		AppPort:         3000,
		LogLevel:        "info",
		EncryptionKey:   []byte("0123456789abcdef0123456789abcdef"),
		EncryptionRaw:   "0123456789abcdef0123456789abcdef",
		AuthMethod:      models.AuthNone,
		SessionTTL:      8 * time.Hour,
		DefaultLocale:   "en-US",
		DefaultTheme:    "system",
		Database:        Database{Host: "db", Port: 3306, Name: "webgam", Username: "webgam", Password: "secret"},
		GAM: GAM{
			ConfigDir: "/data/gam", Bin: "/opt/gam/current/gam",
			RunTimeoutMinutes: 30, InteractiveTimeoutMinutes: 15,
			MaxConcurrentRuns: 2, MaxOutputKB: 2048, RetentionDays: 30,
			AllowRawCommands: true,
		},
	}
}

func TestValidateAcceptsAValidConfiguration(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateCollectsEveryProblem(t *testing.T) {
	cfg := validConfig()
	cfg.AppURL = "not-a-url"
	cfg.AppPort = 0
	cfg.LogLevel = "loud"
	cfg.EncryptionKey = nil
	cfg.EncryptionRaw = "password"
	cfg.SessionTTL = time.Second
	cfg.AuthMethod = "magic"
	cfg.DefaultLocale = "xx-YY"
	cfg.DefaultTheme = "neon"
	cfg.Database = Database{}
	cfg.GAM.ConfigDir = "relative"
	cfg.GAM.Bin = "relative"
	cfg.GAM.RunTimeoutMinutes = 0
	cfg.GAM.InteractiveTimeoutMinutes = 0
	cfg.GAM.MaxConcurrentRuns = 0
	cfg.GAM.MaxOutputKB = 1
	cfg.GAM.RetentionDays = 0

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected validation to fail")
	}
	problems := strings.Count(err.Error(), "  - ")
	if problems < 12 {
		t.Fatalf("expected many problems to be reported at once, got %d:\n%v", problems, err)
	}
}

func TestValidateAccountMode(t *testing.T) {
	cfg := validConfig()
	cfg.AuthMethod = models.AuthAccount
	cfg.AccountLogin = "not-an-email"
	cfg.AccountPassword = "short"
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "ACCOUNT_LOGIN") || !strings.Contains(err.Error(), "ACCOUNT_PASSWORD") {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg.AccountLogin = "admin@example.com"
	cfg.AccountPassword = "this-is-long-enough"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid account mode rejected: %v", err)
	}
}

func TestValidateKeycloakMode(t *testing.T) {
	cfg := validConfig()
	cfg.AuthMethod = models.AuthKeycloak
	cfg.CaptchaSiteKey = "only-one-half"
	err := cfg.Validate()
	if err == nil {
		t.Fatal("keycloak without any setting must fail")
	}

	cfg.Keycloak = Keycloak{BaseURL: "https://sso.example.com", Realm: "workspace", ClientID: "webgam", ClientSecret: "s3cret", Accounts: []string{"@example.com"}}
	cfg.CaptchaSiteKey = ""
	cfg.Keycloak.RedirectURI = "https://webgam.example.com/api/auth/callback"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid keycloak mode rejected: %v", err)
	}
}

func TestIsKeycloakAllowed(t *testing.T) {
	cfg := validConfig()
	cfg.Keycloak.Accounts = []string{"Admin@Example.com", "@partner.test", "contractor.test"}
	cases := map[string]bool{
		"admin@example.com":   true,
		"ADMIN@example.com":   true,
		"other@example.com":   false,
		"anyone@partner.test": true,
		"x@contractor.test":   true,
		"":                    false,
		"nonsense":            false,
	}
	for email, want := range cases {
		if got := cfg.IsKeycloakAllowed(email); got != want {
			t.Errorf("IsKeycloakAllowed(%q) = %v, want %v", email, got, want)
		}
	}
}
