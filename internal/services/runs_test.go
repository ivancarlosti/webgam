package services

import (
	"regexp"
	"testing"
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
