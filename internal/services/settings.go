package services

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/database"
)

// Settings keys stored in the settings table.
const (
	KeyDefaultLocale             = "default_locale"
	KeyDefaultTheme              = "default_theme"
	KeyRunTimeoutMinutes         = "run_timeout_minutes"
	KeyInteractiveTimeoutMinutes = "interactive_timeout_minutes"
	KeyMaxConcurrentRuns         = "max_concurrent_runs"
	KeyMaxOutputKB               = "max_output_kb"
	KeyRetentionDays             = "retention_days"
	KeyAllowRawCommands          = "allow_raw_commands"
	KeyUpdateCheckEnabled        = "update_check_enabled"
)

// SettingsValues is the runtime configuration an administrator can change from
// the UI. Environment variables provide the defaults and the hard ceilings.
type SettingsValues struct {
	DefaultLocale             string `json:"default_locale"`
	DefaultTheme              string `json:"default_theme"`
	RunTimeoutMinutes         int    `json:"run_timeout_minutes"`
	InteractiveTimeoutMinutes int    `json:"interactive_timeout_minutes"`
	MaxConcurrentRuns         int    `json:"max_concurrent_runs"`
	MaxOutputKB               int    `json:"max_output_kb"`
	RetentionDays             int    `json:"retention_days"`
	AllowRawCommands          bool   `json:"allow_raw_commands"`
	UpdateCheckEnabled        bool   `json:"update_check_enabled"`
}

// Settings caches the settings in memory and persists changes.
type Settings struct {
	repo *database.Settings
	cfg  *config.Config

	mu     sync.RWMutex
	values SettingsValues
}

// NewSettings builds the service with environment-derived defaults.
func NewSettings(repo *database.Settings, cfg *config.Config) *Settings {
	return &Settings{
		repo: repo,
		cfg:  cfg,
		values: SettingsValues{
			DefaultLocale:             cfg.DefaultLocale,
			DefaultTheme:              cfg.DefaultTheme,
			RunTimeoutMinutes:         cfg.GAM.RunTimeoutMinutes,
			InteractiveTimeoutMinutes: cfg.GAM.InteractiveTimeoutMinutes,
			MaxConcurrentRuns:         cfg.GAM.MaxConcurrentRuns,
			MaxOutputKB:               cfg.GAM.MaxOutputKB,
			RetentionDays:             cfg.GAM.RetentionDays,
			AllowRawCommands:          cfg.GAM.AllowRawCommands,
			UpdateCheckEnabled:        cfg.GAM.UpdateCheckEnabled,
		},
	}
}

// Load seeds missing rows with the defaults, then loads every value.
func (s *Settings) Load(ctx context.Context) error {
	stored, err := s.repo.All(ctx)
	if err != nil {
		return err
	}
	defaults := map[string]string{
		KeyDefaultLocale:             s.cfg.DefaultLocale,
		KeyDefaultTheme:              s.cfg.DefaultTheme,
		KeyRunTimeoutMinutes:         strconv.Itoa(s.cfg.GAM.RunTimeoutMinutes),
		KeyInteractiveTimeoutMinutes: strconv.Itoa(s.cfg.GAM.InteractiveTimeoutMinutes),
		KeyMaxConcurrentRuns:         strconv.Itoa(s.cfg.GAM.MaxConcurrentRuns),
		KeyMaxOutputKB:               strconv.Itoa(s.cfg.GAM.MaxOutputKB),
		KeyRetentionDays:             strconv.Itoa(s.cfg.GAM.RetentionDays),
		KeyAllowRawCommands:          strconv.FormatBool(s.cfg.GAM.AllowRawCommands),
		KeyUpdateCheckEnabled:        strconv.FormatBool(s.cfg.GAM.UpdateCheckEnabled),
	}
	missing := map[string]string{}
	for key, value := range defaults {
		if _, ok := stored[key]; !ok {
			missing[key] = value
		}
	}
	if len(missing) > 0 {
		if err := s.repo.PutMany(ctx, missing); err != nil {
			return err
		}
	}
	values := s.values
	values.DefaultLocale = pick(stored, KeyDefaultLocale, values.DefaultLocale)
	values.DefaultTheme = pick(stored, KeyDefaultTheme, values.DefaultTheme)
	values.RunTimeoutMinutes = pickInt(stored, KeyRunTimeoutMinutes, values.RunTimeoutMinutes)
	values.InteractiveTimeoutMinutes = pickInt(stored, KeyInteractiveTimeoutMinutes, values.InteractiveTimeoutMinutes)
	values.MaxConcurrentRuns = pickInt(stored, KeyMaxConcurrentRuns, values.MaxConcurrentRuns)
	values.MaxOutputKB = pickInt(stored, KeyMaxOutputKB, values.MaxOutputKB)
	values.RetentionDays = pickInt(stored, KeyRetentionDays, values.RetentionDays)
	values.AllowRawCommands = pickBool(stored, KeyAllowRawCommands, values.AllowRawCommands)
	values.UpdateCheckEnabled = pickBool(stored, KeyUpdateCheckEnabled, values.UpdateCheckEnabled)

	if err := s.validate(&values); err != nil {
		return fmt.Errorf("settings: stored values are invalid: %w", err)
	}
	s.mu.Lock()
	s.values = values
	s.mu.Unlock()
	return nil
}

// Current returns a copy of the effective values.
func (s *Settings) Current() SettingsValues {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values
}
