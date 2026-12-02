package services

import (
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/models"
)

// TestEffectiveConcurrencyClampsToTheBudgets pins the worker count: more workers
// than slots would only wait in memory.
func TestEffectiveConcurrencyClampsToTheBudgets(t *testing.T) {
	batches := &Batches{settings: newTestSettings(config.GAM{
		MaxConcurrentRuns: 4, ProjectMaxConcurrentRuns: 2,
	})}
	cases := map[string]struct {
		requested int
		want      int
	}{
		"unset uses the project budget": {0, 2},
		"inside the budget":             {1, 1},
		"at the budget":                 {2, 2},
		"above the budget":              {8, 2},
		"negative uses the budget":      {-3, 2},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			if got := batches.effectiveConcurrency(testCase.requested); got != testCase.want {
				t.Errorf("effectiveConcurrency(%d) = %d, want %d",
					testCase.requested, got, testCase.want)
			}
		})
	}

	// The global budget caps the pool even when the project allows more.
	batches.settings = newTestSettings(config.GAM{
		MaxConcurrentRuns: 1, ProjectMaxConcurrentRuns: 8,
	})
	if got := batches.effectiveConcurrency(8); got != 1 {
		t.Errorf("effectiveConcurrency(8) = %d, want the global budget 1", got)
	}
}

// TestBatchViewCountsTheItems is what a caller polls to follow a batch.
func TestBatchViewCountsTheItems(t *testing.T) {
	now := time.Now().UTC()
	runID := uint(11)
	exit := 0
	row := &models.Batch{
		ID: 5, ProjectSlug: "acme", Status: models.BatchRunning, Concurrency: 2,
		TimeoutSeconds: 600, MaxOutputBytes: 1 << 20, StopOnError: true,
		Total: 4, CreatedAt: now,
	}
	items := []models.BatchItem{
		{ID: 1, Position: 0, Status: models.BatchItemSucceeded, RunID: &runID, ExitCode: &exit},
		{ID: 2, Position: 1, Status: models.BatchItemFailed, Error: "gam said no"},
		{ID: 3, Position: 2, Status: models.BatchItemCanceled},
		{ID: 4, Position: 3, Status: models.BatchItemQueued},
	}
	items[0].SetArgv([]string{"print", "users"})

	view := batchView(row, items)
	if view.Succeeded != 1 || view.Failed != 1 || view.Canceled != 1 || view.Queued != 1 {
		t.Errorf("counts = %d/%d/%d/%d", view.Succeeded, view.Failed, view.Canceled, view.Queued)
	}
	if view.Running != 0 {
		t.Errorf("Running = %d, want 0", view.Running)
	}
	if len(view.Items) != 4 {
		t.Fatalf("items = %d", len(view.Items))
	}
	if view.Items[0].Command != "print users" {
		t.Errorf("command = %q", view.Items[0].Command)
	}
	if argv := view.Items[0].Argv; len(argv) != 2 || argv[0] != "print" {
		t.Errorf("argv = %v", argv)
	}
	if view.Items[1].Error != "gam said no" {
		t.Errorf("error = %q", view.Items[1].Error)
	}
	if view.Items[0].RunID == nil || *view.Items[0].RunID != runID {
		t.Error("the run id of the item must reach the caller")
	}
	if view.Total != 4 || view.Concurrency != 2 || !view.StopOnError {
		t.Errorf("metadata = %+v", view)
	}
}

// TestBatchViewWithoutItemsRendersTheCountsOnly covers the collection endpoint.
func TestBatchViewWithoutItemsRendersTheCountsOnly(t *testing.T) {
	view := batchView(&models.Batch{ID: 9, ProjectSlug: "acme", Total: 3}, nil)
	if len(view.Items) != 0 {
		t.Errorf("items = %v, want none", view.Items)
	}
	if view.Total != 3 {
		t.Errorf("Total = %d", view.Total)
	}
	if view.Status != models.BatchStatus("") {
		t.Errorf("Status = %q", view.Status)
	}
}

// TestBatchItemStatusTerminality keeps the scheduler and the API agreeing.
func TestBatchItemStatusTerminality(t *testing.T) {
	for _, status := range []models.BatchItemStatus{
		models.BatchItemSucceeded, models.BatchItemFailed, models.BatchItemCanceled,
	} {
		if !status.Terminal() {
			t.Errorf("%s must be terminal", status)
		}
	}
	for _, status := range []models.BatchItemStatus{models.BatchItemQueued, models.BatchItemRunning} {
		if status.Terminal() {
			t.Errorf("%s must not be terminal", status)
		}
	}
}
