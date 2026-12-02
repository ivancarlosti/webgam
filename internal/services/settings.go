package services

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/models"
)

// SettingStore persists the runtime settings. database.SettingsStore is the
// production implementation.
type SettingStore interface {
	All(ctx context.Context) (map[string]string, error)
	Put(ctx context.Context, key, value string) error
}

// Keys used in the settings table.
const (
	settingTheme         = "default_theme"
	settingLocale        = "default_locale"
	settingTimeout       = "gam_timeout_seconds"
	settingConcurrency   = "gam_max_concurrent_runs"
	settingOutputBytes   = "gam_max_output_bytes"
	settingRetentionDays = "retention_days"
	settingAllowRaw      = "allow_raw_commands"
)

// Deployment defaults used when the environment leaves a budget unset.
const (
	// defaultRunTimeoutMax is the ceiling of a per-run timeout (4 hours).
	defaultRunTimeoutMax = 4 * time.Hour
	// defaultReplayEvents is how many events of a run stay in memory.
	defaultReplayEvents = 8192
	// defaultBatchMaxItems bounds a batch when the environment says nothing.
	defaultBatchMaxItems = 100
)

// Values are the settings an operator can change without restarting.
type Values struct {
	DefaultTheme         string `json:"default_theme"`
	DefaultLocale        string `json:"default_locale"`
	GAMTimeoutSeconds    int    `json:"gam_timeout_seconds"`
	GAMMaxConcurrentRuns int    `json:"gam_max_concurrent_runs"`
	GAMMaxOutputBytes    int    `json:"gam_max_output_bytes"`
	RetentionDays        int    `json:"retention_days"`
	AllowRawCommands     bool   `json:"allow_raw_commands"`
}

// Settings keeps the effective values in memory and writes the overrides to the
// database. The environment provides the defaults.
type Settings struct {
	store    SettingStore
	defaults Values
	// ceiling is the environment budget the runtime settings cannot exceed. It
	// is deployment policy, not something the console changes.
	ceiling config.GAM

	mu     sync.RWMutex
	values Values
}

// NewSettings builds the service from the environment defaults.
func NewSettings(store SettingStore, cfg *config.Config) *Settings {
	defaults := Values{
		DefaultTheme:         cfg.DefaultTheme,
		DefaultLocale:        cfg.DefaultLocale,
		GAMTimeoutSeconds:    int(cfg.GAM.Timeout / time.Second),
		GAMMaxConcurrentRuns: cfg.GAM.MaxConcurrentRuns,
		GAMMaxOutputBytes:    cfg.GAM.MaxOutputBytes,
		RetentionDays:        cfg.GAM.RetentionDays,
		AllowRawCommands:     cfg.GAM.AllowRawCommands,
	}
	return &Settings{store: store, defaults: defaults, ceiling: cfg.GAM, values: defaults}
}

// Load reads the stored overrides.
func (s *Settings) Load(ctx context.Context) error {
	stored, err := s.store.All(ctx)
	if err != nil {
		return As(err)
	}
	values := s.defaults
	applyStored(&values, stored, int(s.RunTimeoutMax()/time.Second))
	s.mu.Lock()
	s.values = values
	s.mu.Unlock()
	return nil
}

// Values returns a copy of the effective values.
func (s *Settings) Values() Values {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values
}

// Defaults returns the environment values.
func (s *Settings) Defaults() Values { return s.defaults }

// Timeout bounds a single run.
func (s *Settings) Timeout() time.Duration {
	return time.Duration(s.Values().GAMTimeoutSeconds) * time.Second
}

// MaxOutputBytes is the per run output limit.
func (s *Settings) MaxOutputBytes() int { return s.Values().GAMMaxOutputBytes }

// MaxConcurrentRuns is the global process budget.
func (s *Settings) MaxConcurrentRuns() int { return s.Values().GAMMaxConcurrentRuns }

// AllowRawCommands reports whether the strict allow-list is disabled.
func (s *Settings) AllowRawCommands() bool { return s.Values().AllowRawCommands }

// RetentionDays is how long runs and audit entries are kept.
func (s *Settings) RetentionDays() int { return s.Values().RetentionDays }

// RunTimeoutMax is the ceiling a per-run timeout can reach. It never falls
// below the default timeout, so a hand-built configuration cannot make every
// run time out at once.
func (s *Settings) RunTimeoutMax() time.Duration {
	ceiling := s.ceiling.RunTimeoutMax
	if ceiling <= 0 {
		ceiling = defaultRunTimeoutMax
	}
	if timeout := s.Timeout(); timeout > ceiling {
		return timeout
	}
	return ceiling
}

// ProjectMaxConcurrentRuns is how many runs one project may have in flight.
func (s *Settings) ProjectMaxConcurrentRuns() int {
	if limit := s.ceiling.ProjectMaxConcurrentRuns; limit > 0 {
		return limit
	}
	return 1
}

// RunOutputMaxBytes is the size of the artifact kept per run; 0 disables it.
func (s *Settings) RunOutputMaxBytes() int64 {
	budget := s.ceiling.RunOutputMaxBytes
	if budget < 0 {
		return 0
	}
	return budget
}

// ArtifactsEnabled reports whether run output is spooled to disk.
func (s *Settings) ArtifactsEnabled() bool { return s.RunOutputMaxBytes() > 0 }

// ReplayEvents is how many events of a run stay in memory.
func (s *Settings) ReplayEvents() int {
	if events := s.ceiling.ReplayEvents; events > 0 {
		return events
	}
	return defaultReplayEvents
}

// BatchMaxItems bounds one batch request.
func (s *Settings) BatchMaxItems() int {
	if items := s.ceiling.BatchMaxItems; items > 0 {
		return items
	}
	return defaultBatchMaxItems
}

// LimitsView tells a client what it may ask for before it starts anything.
type LimitsView struct {
	ProjectSlug              string `json:"project_slug,omitempty"`
	TimeoutSeconds           int    `json:"timeout_seconds"`
	RunTimeoutMaxSeconds     int    `json:"run_timeout_max_seconds"`
	RunOutputMaxBytes        int64  `json:"run_output_max_bytes"`
	ArtifactsEnabled         bool   `json:"artifacts_enabled"`
	MaxOutputBufferBytes     int    `json:"max_output_buffer_bytes"`
	MaxConcurrentRuns        int    `json:"max_concurrent_runs"`
	ProjectMaxConcurrentRuns int    `json:"project_max_concurrent_runs"`
	ReplayEvents             int    `json:"replay_events"`
	BatchMaxItems            int    `json:"batch_max_items"`
	AllowRawCommands         bool   `json:"allow_raw_commands"`
}

// Limits renders the effective budgets for the API.
func (s *Settings) Limits() LimitsView {
	values := s.Values()
	return LimitsView{
		TimeoutSeconds:           values.GAMTimeoutSeconds,
		RunTimeoutMaxSeconds:     int(s.RunTimeoutMax() / time.Second),
		RunOutputMaxBytes:        s.RunOutputMaxBytes(),
		ArtifactsEnabled:         s.ArtifactsEnabled(),
		MaxOutputBufferBytes:     values.GAMMaxOutputBytes,
		MaxConcurrentRuns:        values.GAMMaxConcurrentRuns,
		ProjectMaxConcurrentRuns: s.ProjectMaxConcurrentRuns(),
		ReplayEvents:             s.ReplayEvents(),
		BatchMaxItems:            s.BatchMaxItems(),
		AllowRawCommands:         values.AllowRawCommands,
	}
}

// Update validates, persists and applies new values.
func (s *Settings) Update(ctx context.Context, values Values) (Values, error) {
	normalized, err := s.validateValues(values)
	if err != nil {
		return Values{}, err
	}
	entries := map[string]string{
		settingTheme:         normalized.DefaultTheme,
		settingLocale:        normalized.DefaultLocale,
		settingTimeout:       strconv.Itoa(normalized.GAMTimeoutSeconds),
		settingConcurrency:   strconv.Itoa(normalized.GAMMaxConcurrentRuns),
		settingOutputBytes:   strconv.Itoa(normalized.GAMMaxOutputBytes),
		settingRetentionDays: strconv.Itoa(normalized.RetentionDays),
		settingAllowRaw:      strconv.FormatBool(normalized.AllowRawCommands),
	}
	for key, value := range entries {
		if err := s.store.Put(ctx, key, value); err != nil {
			return Values{}, As(err)
		}
	}
	s.mu.Lock()
	s.values = normalized
	s.mu.Unlock()
	return normalized, nil
}

func (s *Settings) validateValues(values Values) (Values, error) {
	if !models.IsLocale(values.DefaultLocale) {
		return Values{}, BadRequest(CodeInvalidRequest, "unsupported locale %q", values.DefaultLocale)
	}
	if !models.IsTheme(values.DefaultTheme) {
		return Values{}, BadRequest(CodeInvalidRequest, "unsupported theme %q", values.DefaultTheme)
	}
	timeoutMax := int(s.RunTimeoutMax() / time.Second)
	if values.GAMTimeoutSeconds < minRunTimeoutSeconds || values.GAMTimeoutSeconds > timeoutMax {
		return Values{}, BadRequest(CodeInvalidRequest,
			"the timeout must be between %d and %d seconds", minRunTimeoutSeconds, timeoutMax)
	}
	if values.GAMMaxConcurrentRuns < 1 || values.GAMMaxConcurrentRuns > 16 {
		return Values{}, BadRequest(CodeInvalidRequest, "the concurrency must be between 1 and 16")
	}
	if values.GAMMaxOutputBytes < 4096 || values.GAMMaxOutputBytes > 64*1024*1024 {
		return Values{}, BadRequest(CodeInvalidRequest, "the output limit must be between 4 KiB and 64 MiB")
	}
	if values.RetentionDays < 0 || values.RetentionDays > 3650 {
		return Values{}, BadRequest(CodeInvalidRequest, "the retention must be between 0 and 3650 days")
	}
	return values, nil
}

// applyStored overlays the stored values, ignoring anything unparsable.
func applyStored(values *Values, stored map[string]string, timeoutMax int) {
	text := func(key string, target *string) {
		if value, ok := stored[key]; ok && value != "" {
			*target = value
		}
	}
	number := func(key string, target *int, min, max int) {
		value, ok := stored[key]
		if !ok {
			return
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < min || parsed > max {
			return
		}
		*target = parsed
	}
	flag := func(key string, target *bool) {
		value, ok := stored[key]
		if !ok {
			return
		}
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return
		}
		*target = parsed
	}

	text(settingTheme, &values.DefaultTheme)
	text(settingLocale, &values.DefaultLocale)
	number(settingTimeout, &values.GAMTimeoutSeconds, minRunTimeoutSeconds, timeoutMax)
	number(settingConcurrency, &values.GAMMaxConcurrentRuns, 1, 16)
	number(settingOutputBytes, &values.GAMMaxOutputBytes, 4096, 64*1024*1024)
	number(settingRetentionDays, &values.RetentionDays, 0, 3650)
	flag(settingAllowRaw, &values.AllowRawCommands)
}
