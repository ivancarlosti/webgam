package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

func TestRunSuccessPinsTheSection(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")

	run, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"env"}, Source: models.SourceConsole, Operator: "tester",
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	final := env.waitRun(t, run.ID)
	if final.Status != string(models.RunSucceeded) {
		t.Fatalf("status = %q, output: %s", final.Status, final.Output)
	}
	if final.ExitCode == nil || *final.ExitCode != 0 {
		t.Fatalf("exit code = %v", final.ExitCode)
	}
	if !strings.Contains(final.Output, "SECTION=acme") {
		t.Fatalf("GAMCFGSECTION was not pinned: %q", final.Output)
	}
	if !strings.Contains(final.Output, "CONFIGDIR="+project.ConfigDir) {
		t.Fatalf("GAMUSERCONFIGDIR was not pinned: %q", final.Output)
	}
	if final.FinishedAt == nil {
		t.Fatalf("run was not finalised: %+v", final)
	}

	runs, total, err := env.Runs.List(context.Background(), ListFilter{Project: "acme"})
	if err != nil || total != 1 || len(runs) != 1 {
		t.Fatalf("list: %v (%d/%d)", err, total, len(runs))
	}
	if len(runs[0].Argv) != 1 || runs[0].Argv[0] != "env" {
		t.Fatalf("argv was not hydrated: %#v", runs[0].Argv)
	}
	if runs[0].Output != "" {
		t.Fatal("the list must not include the output column")
	}
}

func TestRunFailure(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	run, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"fail"}, Source: models.SourceConsole, Operator: "tester",
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	final := env.waitRun(t, run.ID)
	if final.Status != string(models.RunFailed) {
		t.Fatalf("status = %q", final.Status)
	}
	if final.ExitCode == nil || *final.ExitCode != 3 {
		t.Fatalf("exit code = %v", final.ExitCode)
	}
	if !strings.Contains(final.Output, "boom") {
		t.Fatalf("stderr was not captured: %q", final.Output)
	}
	if final.Error != "exit code 3" {
		t.Fatalf("error = %q", final.Error)
	}
}

func TestRunRejectsForbiddenCommands(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	_, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"select", "other"}, Source: models.SourceConsole,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("select must be refused with ErrForbidden, got %v", err)
	}
	_, err = env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"config", "save"}, Source: models.SourceConsole,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("config save must be refused, got %v", err)
	}
}

func TestRunOnePerProject(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	first, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"slow"}, Source: models.SourceConsole,
		Timeout: 60 * time.Second,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	_, err = env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"env"}, Source: models.SourceConsole,
	})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("second run must be refused with ErrBusy, got %v", err)
	}
	if err := env.Runs.Cancel(context.Background(), first.ID, "tester", "127.0.0.1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	final := env.waitRun(t, first.ID)
	if final.Status != string(models.RunCanceled) {
		t.Fatalf("status = %q, want canceled", final.Status)
	}
}
