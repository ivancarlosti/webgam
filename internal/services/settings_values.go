package services

import (
	"context"
	"strconv"
	"strings"

	"github.com/ivancarlosti/webgam/internal/config"
)

// Update validates, persists and applies the given values.
func (s *Settings) Update(ctx context.Context, in SettingsValues) (SettingsValues, error) {
	if err := s.validate(&in); err != nil {
		return SettingsValues{}, err
	}
	err := s.repo.PutMany(ctx, map[string]string{
		KeyDefaultLocale:             in.DefaultLocale,
		KeyDefaultTheme:              in.DefaultTheme,
		KeyRunTimeoutMinutes:         strconv.Itoa(in.RunTimeoutMinutes),
		KeyInteractiveTimeoutMinutes: strconv.Itoa(in.InteractiveTimeoutMinutes),
		KeyMaxConcurrentRuns:         strconv.Itoa(in.MaxConcurrentRuns),
		KeyMaxOutputKB:               strconv.Itoa(in.MaxOutputKB),
		KeyRetentionDays:             strconv.Itoa(in.RetentionDays),
		KeyAllowRawCommands:          strconv.FormatBool(in.AllowRawCommands),
		KeyUpdateCheckEnabled:        strconv.FormatBool(in.UpdateCheckEnabled),
	})
	if err != nil {
		return SettingsValues{}, err
	}
	s.mu.Lock()
	s.values = in
	s.mu.Unlock()
	return in, nil
}

// validate enforces ranges and the environment ceilings.
func (s *Settings) validate(values *SettingsValues) error {
	if !containsString(config.SupportedLocales, values.DefaultLocale) {
		return Invalid("default_locale", "must be one of %s", strings.Join(config.SupportedLocales, ", "))
	}
	if !containsString(config.SupportedThemes, values.DefaultTheme) {
		return Invalid("default_theme", "must be one of %s", strings.Join(config.SupportedThemes, ", "))
	}
	if values.RunTimeoutMinutes < 1 || values.RunTimeoutMinutes > 1440 {
		return Invalid("run_timeout_minutes", "must be between 1 and 1440")
	}
	if values.InteractiveTimeoutMinutes < 1 || values.InteractiveTimeoutMinutes > 1440 {
		return Invalid("interactive_timeout_minutes", "must be between 1 and 1440")
	}
	if values.MaxConcurrentRuns < 1 || values.MaxConcurrentRuns > s.cfg.GAM.MaxConcurrentRuns {
		return Invalid("max_concurrent_runs", "must be between 1 and %d (GAM_MAX_CONCURRENT_RUNS)", s.cfg.GAM.MaxConcurrentRuns)
	}
	if values.MaxOutputKB < 64 || values.MaxOutputKB > s.cfg.GAM.MaxOutputKB {
		return Invalid("max_output_kb", "must be between 64 and %d (GAM_MAX_OUTPUT_KB)", s.cfg.GAM.MaxOutputKB)
	}
	if values.RetentionDays < 1 || values.RetentionDays > 3650 {
		return Invalid("retention_days", "must be between 1 and 3650")
	}
	// Environment switches can only tighten, never widen, the policy.
	if !s.cfg.GAM.AllowRawCommands {
		values.AllowRawCommands = false
	}
	if !s.cfg.GAM.UpdateCheckEnabled {
		values.UpdateCheckEnabled = false
	}
	return nil
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func pick(values map[string]string, key, fallback string) string {
	if value, ok := values[key]; ok && strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func pickInt(values map[string]string, key string, fallback int) int {
	if value, ok := values[key]; ok {
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			return parsed
		}
	}
	return fallback
}

func pickBool(values map[string]string, key string, fallback bool) bool {
	if value, ok := values[key]; ok {
		if parsed, err := strconv.ParseBool(strings.TrimSpace(value)); err == nil {
			return parsed
		}
	}
	return fallback
}
