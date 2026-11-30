package services

import (
	"context"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

func TestJobValidation(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	cases := []JobInput{
		{Name: "", Command: "print users", IntervalMinutes: 60},
		{Name: "x", Command: "print 'unterminated", IntervalMinutes: 60},
		{Name: "x", Command: "print users", IntervalMinutes: 1},
		{Name: "x", Command: "print users", IntervalMinutes: 60, TimeoutMinutes: 5000},
		{Name: "x", Command: "select other", IntervalMinutes: 60},
	}
	for _, input := range cases {
		if _, err := env.Jobs.Create(context.Background(), project.Slug, input, "tester", "127.0.0.1"); err == nil {
			t.Errorf("input %+v should be rejected", input)
		}
	}
}

func TestJobRunNowUpdatesTheJob(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	job, err := env.Jobs.Create(context.Background(), project.Slug, JobInput{
		Name: "nightly", Command: "env", IntervalMinutes: 1440, TimeoutMinutes: 5,
	}, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(job.Argv) != 1 || job.Argv[0] != "env" {
		t.Fatalf("argv = %#v", job.Argv)
	}
	if job.NextRunAt == nil || !job.NextRunAt.After(time.Now()) {
		t.Fatalf("next_run_at = %v", job.NextRunAt)
	}

	run, err := env.Jobs.RunNow(context.Background(), job.ID, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("run now: %v", err)
	}
	final := env.waitRun(t, run.ID)
	if final.Status != string(models.RunSucceeded) {
		t.Fatalf("run status = %q", final.Status)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		updated, err := env.Jobs.ByID(context.Background(), job.ID)
		if err != nil {
			t.Fatalf("reload job: %v", err)
		}
		if updated.LastStatus == string(models.RunSucceeded) && updated.LastRunID != nil && *updated.LastRunID == run.ID {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the job status was not updated after the run")
}

func TestSchedulerStartsDueJobs(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	job, err := env.Jobs.Create(context.Background(), project.Slug, JobInput{
		Name: "due", Command: "env", IntervalMinutes: 60, TimeoutMinutes: 5,
	}, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	past := time.Now().UTC().Add(-time.Minute)
	if err := env.DB.Model(&models.Job{}).Where("id = ?", job.ID).Update("next_run_at", past).Error; err != nil {
		t.Fatalf("rewind: %v", err)
	}

	env.Jobs.tick(context.Background())

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		updated, err := env.Jobs.ByID(context.Background(), job.ID)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		if updated.LastRunID != nil {
			if updated.NextRunAt == nil || !updated.NextRunAt.After(time.Now()) {
				t.Fatalf("next_run_at was not advanced: %v", updated.NextRunAt)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the scheduler did not start the due job")
}

func TestJobDelete(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	job, err := env.Jobs.Create(context.Background(), project.Slug, JobInput{
		Name: "temp", Command: "env", IntervalMinutes: 60,
	}, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := env.Jobs.Delete(context.Background(), job.ID, "tester", "127.0.0.1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := env.Jobs.ByID(context.Background(), job.ID); err == nil {
		t.Fatal("the job should be gone")
	}
}
