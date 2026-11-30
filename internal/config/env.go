package config

import (
	"os"
	"strconv"
	"strings"
)

// publishedPlaceholders are values committed to public templates; they are
// rejected wherever a secret is configured.
var publishedPlaceholders = []string{
	"admin123", "changeme", "password", "password123", "secret", "yoursecret",
	"base64_32bytes_key_generate_openssl_rand_32",
}

// IsKeycloakAllowed reports whether an e-mail may log in through OIDC. A rule
// without `@` is a bare domain, a rule starting with `@` is a domain and a rule
// containing `@` is a full address.
func (c *Config) IsKeycloakAllowed(email string) bool {
	value := strings.ToLower(strings.TrimSpace(email))
	if value == "" || !strings.Contains(value, "@") {
		return false
	}
	domain := value[strings.LastIndex(value, "@")+1:]
	for _, entry := range c.Keycloak.Accounts {
		rule := strings.ToLower(strings.TrimSpace(entry))
		switch {
		case rule == "":
			continue
		case strings.HasPrefix(rule, "@"):
			if domain == strings.TrimPrefix(rule, "@") {
				return true
			}
		case strings.Contains(rule, "@"):
			if value == rule {
				return true
			}
		default:
			if domain == rule {
				return true
			}
		}
	}
	return false
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func envString(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(value)
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func envBool(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func envList(key string) []string {
	raw := envString(key, "")
	if raw == "" {
		return nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if trimmed := strings.TrimSpace(field); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
