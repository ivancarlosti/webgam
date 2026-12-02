package services

import (
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/models"
)

// newTestSettings builds the service from a hand-made configuration.
func newTestSettings(gam config.GAM) *Settings {
	return NewSettings(nil, &config.Config{
		DefaultLocale: "en-US", DefaultTheme: "system", GAM: gam,
	})
}

// TestSettingsReadsTheDeploymentBudgets pins the accessors that replace the old
// process wide constants.
func TestSettingsReadsTheDeploymentBudgets(t *testing.T) {
	settings := newTestSettings(config.GAM{
		Timeout:                  300 * time.Second,
		RunTimeoutMax:            4 * time.Hour,
		MaxConcurrentRuns:        4,
		ProjectMaxConcurrentRuns: 2,
		MaxOutputBytes:           262144,
		RunOutputMaxBytes:        256 << 20,
		ReplayEvents:             4096,
		BatchMaxItems:            50,
	})
	if got := settings.RunTimeoutMax(); got != 4*time.Hour {
		t.Errorf("RunTimeoutMax = %s", got)
	}
	if got := settings.ProjectMaxConcurrentRuns(); got != 2 {
		t.Errorf("ProjectMaxConcurrentRuns = %d", got)
	}
	if got := settings.RunOutputMaxBytes(); got != 256<<20 {
		t.Errorf("RunOutputMaxBytes = %d", got)
	}
	if !settings.ArtifactsEnabled() {
		t.Error("artifacts must be enabled")
	}
	if got := settings.ReplayEvents(); got != 4096 {
		t.Errorf("ReplayEvents = %d", got)
	}
	if got := settings.BatchMaxItems(); got != 50 {
		t.Errorf("BatchMaxItems = %d", got)
	}

	limits := settings.Limits()
	if limits.RunTimeoutMaxSeconds != 14400 || limits.TimeoutSeconds != 300 {
		t.Errorf("limits = %+v", limits)
	}
	if !limits.ArtifactsEnabled || limits.ProjectMaxConcurrentRuns != 2 {
		t.Errorf("limits = %+v", limits)
	}
}

// TestSettingsDefaultsCoverAHandMadeConfiguration keeps a config built in a test
// from clamping every run to zero.
func TestSettingsDefaultsCoverAHandMadeConfiguration(t *testing.T) {
	settings := newTestSettings(config.GAM{Timeout: 300 * time.Second})
	if got := settings.RunTimeoutMax(); got != defaultRunTimeoutMax {
		t.Errorf("RunTimeoutMax = %s, want the default ceiling", got)
	}
	if got := settings.ProjectMaxConcurrentRuns(); got != 1 {
		t.Errorf("ProjectMaxConcurrentRuns = %d, want 1", got)
	}
	if settings.ArtifactsEnabled() {
		t.Error("artifacts are off unless the environment budgets them")
	}
	if got := settings.ReplayEvents(); got != defaultReplayEvents {
		t.Errorf("ReplayEvents = %d", got)
	}
	if got := settings.BatchMaxItems(); got != defaultBatchMaxItems {
		t.Errorf("BatchMaxItems = %d", got)
	}
}

// TestSettingsCeilingFollowsTheTimeout keeps "the ceiling is never below the
// default" true after a settings change.
func TestSettingsCeilingFollowsTheTimeout(t *testing.T) {
	settings := newTestSettings(config.GAM{
		Timeout: 300 * time.Second, RunTimeoutMax: 10 * time.Minute,
	})
	if got := settings.RunTimeoutMax(); got != 10*time.Minute {
		t.Fatalf("RunTimeoutMax = %s", got)
	}
	settings.mu.Lock()
	settings.values.GAMTimeoutSeconds = 3600
	settings.mu.Unlock()
	if got := settings.RunTimeoutMax(); got != time.Hour {
		t.Errorf("RunTimeoutMax = %s, want the timeout itself", got)
	}
}

// TestValidateValuesUsesTheCeiling checks the new upper bound of the timeout.
func TestValidateValuesUsesTheCeiling(t *testing.T) {
	settings := newTestSettings(config.GAM{
		Timeout: 300 * time.Second, RunTimeoutMax: 2 * time.Hour,
		MaxConcurrentRuns: 4, MaxOutputBytes: 262144,
	})
	base := settings.Values()
	base.DefaultTheme = "system"
	base.DefaultLocale = "en-US"
	base.GAMMaxOutputBytes = 262144

	atCeiling := base
	atCeiling.GAMTimeoutSeconds = 7200
	atCeiling.GAMMaxConcurrentRuns = 2
	if _, err := settings.validateValues(atCeiling); err != nil {
		t.Fatalf("7200s is inside a two hour ceiling: %v", err)
	}

	aboveCeiling := atCeiling
	aboveCeiling.GAMTimeoutSeconds = 7201
	if _, err := settings.validateValues(aboveCeiling); err == nil {
		t.Error("a timeout above the ceiling must be rejected")
	}

	tooShort := atCeiling
	tooShort.GAMTimeoutSeconds = 1
	if _, err := settings.validateValues(tooShort); err == nil {
		t.Error("a timeout under the floor must be rejected")
	}
}

// TestLimitsViewIsTheContractTheClientsRead keeps the JSON shape stable.
func TestLimitsViewIsTheContractTheClientsRead(t *testing.T) {
	settings := newTestSettings(config.GAM{
		Timeout: time.Hour, RunTimeoutMax: 4 * time.Hour,
		MaxConcurrentRuns: 2, ProjectMaxConcurrentRuns: 1,
		MaxOutputBytes: 262144, RunOutputMaxBytes: 1 << 30,
		BatchMaxItems: 100, AllowRawCommands: true,
	})
	limits := settings.Limits()
	limits.ProjectSlug = "acme"
	if limits.ProjectSlug != "acme" {
		t.Errorf("ProjectSlug = %q", limits.ProjectSlug)
	}
	if limits.ArtifactsEnabled != (limits.RunOutputMaxBytes > 0) {
		t.Error("ArtifactsEnabled must follow the budget")
	}
	if limits.MaxOutputBufferBytes != 262144 {
		t.Errorf("MaxOutputBufferBytes = %d", limits.MaxOutputBufferBytes)
	}
	if limits.RunOutputMaxBytes != 1<<30 {
		t.Errorf("RunOutputMaxBytes = %d", limits.RunOutputMaxBytes)
	}
}

// ensure the batch status helpers stay consistent with the model package.
func TestBatchStatusTerminality(t *testing.T) {
	for _, status := range []models.BatchStatus{
		models.BatchSucceeded, models.BatchFailed, models.BatchCanceled, models.BatchInterrupted,
	} {
		if !status.Terminal() {
			t.Errorf("%s must be terminal", status)
		}
	}
	for _, status := range []models.BatchStatus{models.BatchQueued, models.BatchRunning} {
		if status.Terminal() {
			t.Errorf("%s must not be terminal", status)
		}
	}
	if models.BatchStatus("done").Valid() {
		t.Error("an unknown status must not be valid")
	}
}
