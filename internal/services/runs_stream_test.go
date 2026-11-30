package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

func TestRunTimeout(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	run, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"slow"}, Source: models.SourceConsole,
		Timeout: 300 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	final := env.waitRun(t, run.ID)
	if final.Status != string(models.RunTimeout) {
		t.Fatalf("status = %q, want timeout", final.Status)
	}
}

func TestRunStream(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	run, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"env"}, Source: models.SourceConsole,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	events, stop, err := env.Runs.Stream(ctx, run.ID)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer stop()

	var transcript strings.Builder
	ended := false
	for !ended {
		select {
		case event, open := <-events:
			if !open {
				ended = true
				break
			}
			transcript.WriteString(event.Text)
			if event.Type == "end" && event.Run != nil && event.Run.Status != string(models.RunSucceeded) {
				t.Fatalf("end event status = %q", event.Run.Status)
			}
			ended = event.Type == "end"
		case <-ctx.Done():
			t.Fatalf("stream did not end; transcript: %q", transcript.String())
		}
	}
	if !strings.Contains(transcript.String(), "SECTION=acme") {
		t.Fatalf("transcript missing the output: %q", transcript.String())
	}

	finished, stopFinished, err := env.Runs.Stream(ctx, run.ID)
	if err != nil {
		t.Fatalf("stream finished run: %v", err)
	}
	defer stopFinished()
	snapshot := <-finished
	if !strings.Contains(snapshot.Text, "SECTION=acme") {
		t.Fatalf("finished snapshot missing output: %q", snapshot.Text)
	}
}

func TestInputRequiresAnActiveInteractiveRun(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	run, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"env"}, Source: models.SourceConsole,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	env.waitRun(t, run.ID)
	if err := env.Runs.Input(context.Background(), run.ID, "x", "tester", "127.0.0.1"); err == nil {
		t.Fatal("input on a finished run must be refused")
	}
}

func TestRunOutputIsCapped(t *testing.T) {
	env := newTestEnv(t, `echo start; head -c 400000 /dev/zero | tr '\0' 'x'; echo done`)
	project := env.createProject(t, "acme")
	run, err := env.Runs.Start(context.Background(), StartInput{
		Project: project, Argv: []string{"big"}, Source: models.SourceConsole,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	final := env.waitRun(t, run.ID)
	if final.OutputBytes <= 400_000 {
		t.Fatalf("output_bytes = %d, the whole output should have been counted", final.OutputBytes)
	}
	if len(final.Output) > env.Cfg.GAM.MaxOutputKB*1024 {
		t.Fatalf("stored output is larger than the cap: %d bytes", len(final.Output))
	}
	if !final.Truncated {
		t.Fatal("the run should be marked truncated")
	}
}
