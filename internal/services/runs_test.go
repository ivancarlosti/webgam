package services

import (
	"regexp"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
)

func TestSummarizeCommand(t *testing.T) {
	steps := []RunStep{{Argv: []string{"info", "domain"}}, {Argv: []string{"print", "groups"}}}
	if got := summarizeCommand("", steps); got != "2 steps" {
		t.Errorf("summarizeCommand = %q", got)
	}
	if got := summarizeCommand("inspect-domain", steps); got != "inspect-domain (2 steps)" {
		t.Errorf("summarizeCommand = %q", got)
	}
	if got := summarizeCommand("", steps[:1]); got != "info domain" {
		t.Errorf("summarizeCommand = %q", got)
	}
	if got := summarizeCommand("inspect-domain", steps[:1]); got != "info domain" {
		t.Errorf("summarizeCommand = %q", got)
	}
	if got := stepLabel(1, ""); got != "step 2" {
		t.Errorf("stepLabel = %q", got)
	}
	if got := stepLabel(0, "Calendars"); got != "step 1 (Calendars)" {
		t.Errorf("stepLabel = %q", got)
	}
}

func TestResolveStepArgv(t *testing.T) {
	argv, err := resolveStepArgv([]string{"shareddriveparentid", "{{captured.drive_id}}"},
		map[string]string{"drive_id": "0AJAbc123"})
	if err != nil {
		t.Fatalf("resolveStepArgv: %v", err)
	}
	if argv[1] != "0AJAbc123" {
		t.Errorf("resolveStepArgv = %v", argv)
	}
	if _, err := resolveStepArgv([]string{"x", "{{captured.drive_id}}"}, map[string]string{}); err == nil {
		t.Error("a missing capture must abort the step")
	}
	if _, err := resolveStepArgv([]string{"plain"}, nil); err != nil {
		t.Errorf("argv without placeholders must pass: %v", err)
	}
}

func TestCaptureValue(t *testing.T) {
	pattern := regexp.MustCompile(`(?m)^\s*(0A[0-9A-Za-z_-]{4,})\s*$`)
	output := "Creating Shared Drive\n0AJAbc123def\n"
	if got := captureValue(pattern, output); got != "0AJAbc123def" {
		t.Errorf("captureValue = %q", got)
	}
	if got := captureValue(pattern, "no id here"); got != "" {
		t.Errorf("captureValue = %q, want empty", got)
	}
	if got := captureValue(nil, output); got != "" {
		t.Errorf("captureValue without a pattern = %q", got)
	}
}

func TestStepOutputKeepsTheStreamsApart(t *testing.T) {
	output := &stepOutput{}
	output.append("stdout", "drive 0AJAbc\n")
	output.append("stderr", "boom\n")
	if got := output.stdoutText(); got != "drive 0AJAbc\n" {
		t.Errorf("stdoutText = %q", got)
	}
	if got := output.stderrText(); got != "boom\n" {
		t.Errorf("stderrText = %q", got)
	}
	if got := stepFailureMessage(output.stderrText()); got != "boom" {
		t.Errorf("stepFailureMessage = %q", got)
	}
	if got := stepFailureMessage("  \n"); got != "gam exited with a non-zero status" {
		t.Errorf("stepFailureMessage = %q", got)
	}
}

// TestResolveTimeoutAppliesTheCeiling is R3: a caller may ask for more time, but
// never more than the operator allows.
func TestResolveTimeoutAppliesTheCeiling(t *testing.T) {
	runs := &Runs{settings: newTestSettings(config.GAM{
		Timeout: 300 * time.Second, RunTimeoutMax: time.Hour,
	})}
	cases := []struct {
		requested int
		want      time.Duration
		fails     bool
	}{
		{requested: 0, want: 300 * time.Second},
		{requested: 60, want: 60 * time.Second},
		{requested: 3600, want: time.Hour},
		{requested: 7200, want: time.Hour},
		{requested: 4, fails: true},
		{requested: -1, fails: true},
		{requested: maxRunTimeoutSecondsHard + 1, fails: true},
	}
	for _, testCase := range cases {
		got, err := runs.resolveTimeout(testCase.requested)
		if testCase.fails {
			if err == nil {
				t.Errorf("resolveTimeout(%d) must fail", testCase.requested)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolveTimeout(%d): %v", testCase.requested, err)
			continue
		}
		if got != testCase.want {
			t.Errorf("resolveTimeout(%d) = %s, want %s", testCase.requested, got, testCase.want)
		}
	}
}

// TestResolveOutputBudgetClampsToTheArtifactBudget is the other half of R3.
func TestResolveOutputBudgetClampsToTheArtifactBudget(t *testing.T) {
	runs := &Runs{settings: newTestSettings(config.GAM{
		Timeout: 300 * time.Second, RunOutputMaxBytes: 1 << 20,
	})}
	cases := []struct {
		requested int64
		want      int64
		fails     bool
	}{
		{requested: 0, want: 1 << 20},
		{requested: 4096, want: 4096},
		{requested: 1 << 30, want: 1 << 20},
		{requested: minRunOutputBytes - 1, fails: true},
		{requested: -1, fails: true},
	}
	for _, testCase := range cases {
		got, err := runs.resolveOutputBudget(testCase.requested)
		if testCase.fails {
			if err == nil {
				t.Errorf("resolveOutputBudget(%d) must fail", testCase.requested)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolveOutputBudget(%d): %v", testCase.requested, err)
			continue
		}
		if got != testCase.want {
			t.Errorf("resolveOutputBudget(%d) = %d, want %d", testCase.requested, got, testCase.want)
		}
	}
}

// TestResolveOutputBudgetRejectsOverridesWhenArtifactsAreOff keeps the failure
// explicit: a caller asking for a file that will never exist must hear about it.
func TestResolveOutputBudgetRejectsOverridesWhenArtifactsAreOff(t *testing.T) {
	runs := &Runs{settings: newTestSettings(config.GAM{Timeout: 300 * time.Second})}
	if got, err := runs.resolveOutputBudget(0); err != nil || got != 0 {
		t.Fatalf("resolveOutputBudget(0) = %d, %v", got, err)
	}
	if _, err := runs.resolveOutputBudget(1 << 20); err == nil {
		t.Error("an override must be rejected when the artifacts are disabled")
	}
}

// TestPerProjectSlotsAreCounted covers the counter that replaced the mutex.
func TestPerProjectSlotsAreCounted(t *testing.T) {
	runs := NewRuns(t.Context(), nil, nil, nil,
		newTestSettings(config.GAM{MaxConcurrentRuns: 4, ProjectMaxConcurrentRuns: 2}), nil, nil)
	if runs.Busy("acme") {
		t.Fatal("a project without runs must not be busy")
	}
	if !runs.tryAcquireProject("acme") || !runs.tryAcquireProject("acme") {
		t.Fatal("two slots must be available")
	}
	if runs.tryAcquireProject("acme") {
		t.Error("the third slot must be refused")
	}
	if !runs.Busy("acme") {
		t.Error("the project is running two commands")
	}
	runs.releaseProject("acme")
	if !runs.tryAcquireProject("acme") {
		t.Error("releasing a slot must free it again")
	}
	runs.releaseProject("acme")
	runs.releaseProject("acme")
	if runs.Busy("acme") {
		t.Error("every slot must be released")
	}
	if runs.perProject["acme"] != 0 {
		t.Errorf("the counter of acme = %d, want it deleted", runs.perProject["acme"])
	}
}
