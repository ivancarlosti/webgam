package services

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// execute runs one command to completion and records the outcome.
func (r *Runs) execute(ctx context.Context, act *activeRun, in StartInput, bin string) {
	defer r.finish(act)

	settings := r.settings.Current()
	limit := settings.MaxOutputKB * 1024
	var outMu sync.Mutex
	var out strings.Builder
	var outBytes int64
	truncated := false

	appendOutput := func(stream, chunk string) {
		outMu.Lock()
		outBytes += int64(len(chunk))
		if out.Len() < limit {
			remaining := limit - out.Len()
			if len(chunk) <= remaining {
				out.WriteString(chunk)
			} else {
				out.WriteString(chunk[:remaining])
				truncated = true
			}
		} else {
			truncated = true
		}
		outMu.Unlock()
		act.stream.append(stream, chunk)
	}
	snapshot := func() (string, int64, bool) {
		outMu.Lock()
		defer outMu.Unlock()
		text := out.String()
		if !utf8.ValidString(text) {
			text = strings.ToValidUTF8(text, "\uFFFD")
		}
		return text, outBytes, truncated
	}

	started := nowUTC()
	if err := r.db.Model(&models.Run{}).Where("id = ?", act.run.ID).
		Updates(map[string]any{"status": string(models.RunRunning), "started_at": started}).Error; err != nil {
		r.log.Error("cannot mark the run as running", "run", act.run.ID, "error", err)
	}
	act.run.Status = string(models.RunRunning)
	act.run.StartedAt = &started
	act.stream.emitState(&act.run)

	proc, err := gam.Start(ctx, gam.ExecOptions{
		Bin:         bin,
		Argv:        in.Argv,
		Dir:         r.paths.ProjectWorkDir(in.Project.Slug),
		Env:         r.paths.GamEnv(gam.EnvOptions{Section: in.Project.Slug, ConfigDir: in.Project.ConfigDir}),
		Interactive: in.Interactive,
		OnChunk:     appendOutput,
	})
	if err != nil {
		status := models.RunFailed
		errText := err.Error()
		switch ctx.Err() {
		case context.Canceled:
			status, errText = models.RunCanceled, "the command was canceled"
		case context.DeadlineExceeded:
			status, errText = models.RunTimeout, "the command timed out"
		}
		r.complete(act, status, -1, errText, snapshot)
		return
	}
	act.procMu.Lock()
	act.proc = proc
	act.procMu.Unlock()

	stopPersist := make(chan struct{})
	go r.persistPeriodically(stopPersist, act.run.ID, started, snapshot)

	code, waitErr := proc.Wait()
	close(stopPersist)

	status := models.RunSucceeded
	errText := ""
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		status, errText = models.RunTimeout, "the command timed out"
	case ctx.Err() == context.Canceled:
		status, errText = models.RunCanceled, "the command was canceled"
	case code != 0:
		status, errText = models.RunFailed, fmt.Sprintf("exit code %d", code)
	case waitErr != nil:
		status, errText = models.RunFailed, waitErr.Error()
	}
	r.complete(act, status, code, errText, snapshot)
}

// persistPeriodically snapshots partial output so a restart does not lose the
// transcript of a long run.
func (r *Runs) persistPeriodically(stop <-chan struct{}, id uint, started time.Time, snapshot func() (string, int64, bool)) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			text, bytes, truncated := snapshot()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := r.db.WithContext(ctx).Model(&models.Run{}).
				Where("id = ? AND status = ?", id, string(models.RunRunning)).
				Updates(map[string]any{
					"output": text, "output_bytes": bytes, "truncated": truncated,
					"duration_ms": time.Since(started).Milliseconds(),
				}).Error
			cancel()
			if err != nil {
				r.log.Warn("cannot persist partial output", "run", id, "error", err)
			}
		}
	}
}

func (r *Runs) complete(act *activeRun, status models.RunStatus, code int, errText string, snapshot func() (string, int64, bool)) {
	finished := nowUTC()
	text, bytes, truncated := snapshot()
	started := finished
	if act.run.StartedAt != nil {
		started = *act.run.StartedAt
	}
	duration := finished.Sub(started).Milliseconds()

	updates := map[string]any{
		"status": string(status), "finished_at": finished, "duration_ms": duration,
		"output": text, "output_bytes": bytes, "truncated": truncated,
	}
	if code >= 0 {
		updates["exit_code"] = code
	}
	if errText != "" {
		updates["error"] = truncate(errText, 190)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := r.db.WithContext(ctx).Model(&models.Run{}).Where("id = ?", act.run.ID).Updates(updates).Error; err != nil {
		r.log.Error("cannot persist the run result", "run", act.run.ID, "error", err)
	}
	cancel()

	act.run.Status = string(status)
	act.run.FinishedAt = &finished
	act.run.DurationMS = duration
	act.run.Output = text
	act.run.OutputBytes = bytes
	act.run.Truncated = truncated
	act.run.Error = truncate(errText, 190)
	if code >= 0 {
		exit := code
		act.run.ExitCode = &exit
	}
	act.stream.end(&act.run)

	r.audit.Log(context.Background(), Entry{
		Operator: act.run.Operator, ClientIP: act.run.ClientIP, Action: ActionRunFinish,
		Project: act.project, Target: fmt.Sprintf("run %d", act.run.ID),
		Detail: map[string]any{"status": string(status), "exit_code": code, "duration_ms": duration, "truncated": truncated},
	})
}

// finish releases every resource of a run, in an order that never blocks a
// waiting HTTP handler.
func (r *Runs) finish(act *activeRun) {
	act.cancel()
	r.mu.Lock()
	delete(r.active, act.run.ID)
	act.stream.close()
	callback := r.onFinish
	r.mu.Unlock()

	act.lock.Unlock()
	<-r.sem
	close(act.done)

	if callback != nil {
		final := act.run
		callback(&final)
	}
}
