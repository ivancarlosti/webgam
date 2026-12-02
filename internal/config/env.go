package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/netutil"
)

// reader reads the environment and collects every problem instead of stopping
// at the first one.
type reader struct {
	problems []string
}

func (r *reader) fail(key, format string, args ...any) {
	r.problems = append(r.problems, fmt.Sprintf("%s: %s", key, fmt.Sprintf(format, args...)))
}

func (r *reader) raw(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

// str returns the trimmed value or def when the variable is unset.
func (r *reader) str(key, def string) string {
	if value := r.raw(key); value != "" {
		return value
	}
	return def
}

// required returns the trimmed value and records a problem when it is unset.
func (r *reader) required(key string) string {
	value := r.raw(key)
	if value == "" {
		r.fail(key, "is required")
	}
	return value
}

// boolean parses 1/0, true/false, yes/no, on/off.
func (r *reader) boolean(key string, def bool) bool {
	raw := r.raw(key)
	if raw == "" {
		return def
	}
	switch strings.ToLower(raw) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		r.fail(key, "must be true or false (got %q)", raw)
		return def
	}
}

// integer parses an int inside [min, max].
func (r *reader) integer(key string, def, min, max int) int {
	raw := r.raw(key)
	if raw == "" {
		return def
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		r.fail(key, "must be a number (got %q)", raw)
		return def
	}
	if value < min || value > max {
		r.fail(key, "must be between %d and %d (got %d)", min, max, value)
		return def
	}
	return value
}

// hours parses a duration expressed in hours (0 is rejected when min is > 0).
func (r *reader) hours(key string, def, min, max int) time.Duration {
	return time.Duration(r.integer(key, def, min, max)) * time.Hour
}

// size parses a 64 bit number of bytes inside [min, max]. Byte budgets do not
// fit an int on 32 bit builds, and a misconfigured 4 GiB limit must not wrap.
func (r *reader) size(key string, def, min, max int64) int64 {
	raw := r.raw(key)
	if raw == "" {
		return def
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		r.fail(key, "must be a number of bytes (got %q)", raw)
		return def
	}
	if value < min || value > max {
		r.fail(key, "must be between %d and %d bytes (got %d)", min, max, value)
		return def
	}
	return value
}

// base64Key decodes ENCRYPTION_KEY and requires at least 32 bytes.
func (r *reader) base64Key(key string) []byte {
	raw := r.required(key)
	if raw == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		decoded, err = base64.RawURLEncoding.DecodeString(raw)
	}
	if err != nil {
		r.fail(key, "must be base64 (generate it with `openssl rand -base64 32`)")
		return nil
	}
	if len(decoded) < 32 {
		r.fail(key, "must decode to at least 32 bytes (got %d)", len(decoded))
		return nil
	}
	return decoded
}

// prefixes parses a CIDR list, ignoring entries that do not parse (they are
// reported through the problem list).
func (r *reader) prefixes(key string) netutil.Set {
	raw := r.raw(key)
	if raw == "" {
		return nil
	}
	set, err := netutil.ParseString(raw)
	if err != nil {
		r.fail(key, "%s", err.Error())
		return nil
	}
	return set
}

// csv splits a comma separated list.
func (r *reader) csv(key string) []string {
	raw := r.raw(key)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// joinProblems renders the collected problems as one error.
func (r *reader) joinProblems() error {
	if len(r.problems) == 0 {
		return nil
	}
	var sb strings.Builder
	sb.WriteString("invalid configuration:")
	for _, problem := range r.problems {
		sb.WriteString("\n  - ")
		sb.WriteString(problem)
	}
	return fmt.Errorf("%s", sb.String())
}
