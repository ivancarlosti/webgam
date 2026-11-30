package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Start validates and launches a GAM command. It returns as soon as the process
// has been queued; the caller follows progress through the stream.
func (r *Runs) Start(ctx context.Context, in StartInput) (models.Run, error) {
	if !in.Project.Enabled {
		return models.Run{}, fmt.Errorf("%w: project %q is disabled", ErrForbidden, in.Project.Slug)
	}
	settings := r.settings.Current()
	if err := gam.ValidateArgv(in.Argv, settings.AllowRawCommands); err != nil {
		if errors.Is(err, gam.ErrForbidden) {
			return models.Run{}, fmt.Errorf("%w: %v", ErrForbidden, err)
		}
		return models.Run{}, Invalid("command", "%v", err)
	}
	bin, err := r.resolve()
	if err != nil {
		return models.Run{}, fmt.Errorf("%w: %v", ErrConflict, err)
	}

	// The settings page may lower the limit below the environment ceiling, so the
	// check reads the current value instead of relying on the channel capacity.
	limit := settings.MaxConcurrentRuns
	r.mu.Lock()
	if len(r.sem) >= limit {
		r.mu.Unlock()
		return models.Run{}, ErrTooManyRuns
	}
	select {
	case r.sem <- struct{}{}:
		r.mu.Unlock()
	default:
		r.mu.Unlock()
		return models.Run{}, ErrTooManyRuns
	}
	lock := r.projectLock(in.Project.Slug)
	if !lock.TryLock() {
		<-r.sem
		return models.Run{}, ErrBusy
	}

	argvJSON, _ := json.Marshal(in.Argv)
	timeout := in.Timeout
	if timeout <= 0 {
		minutes := settings.RunTimeoutMinutes
		if in.Interactive {
			minutes = settings.InteractiveTimeoutMinutes
		}
		timeout = time.Duration(minutes) * time.Minute
	}
	run := models.Run{
		ProjectID:   in.Project.ID,
		ProjectSlug: in.Project.Slug,
		JobID:       in.JobID,
		Source:      string(in.Source),
		ArgvJSON:    string(argvJSON),
		Argv:        in.Argv,
		Status:      string(models.RunQueued),
		Interactive: in.Interactive,
		Operator:    in.Operator,
		ClientIP:    in.ClientIP,
		CreatedAt:   nowUTC(),
	}
	if err := r.db.WithContext(ctx).Create(&run).Error; err != nil {
		lock.Unlock()
		<-r.sem
		return models.Run{}, fmt.Errorf("runs: cannot create the run: %w", err)
	}

	runCtx, cancel := context.WithTimeout(r.baseContext(), timeout)
	act := &activeRun{
		run:     run,
		project: in.Project.Slug,
		lock:    lock,
		stream:  newRunStream(settings.MaxOutputKB * 1024),
		cancel:  cancel,
		done:    make(chan struct{}),
	}
	r.mu.Lock()
	r.active[run.ID] = act
	r.mu.Unlock()

	r.audit.Log(ctx, Entry{
		Operator: in.Operator, ClientIP: in.ClientIP, Action: ActionRunStart,
		Project: in.Project.Slug, Target: strings.Join(in.Argv, " "),
		Detail: map[string]any{"run_id": run.ID, "source": string(in.Source), "interactive": in.Interactive},
	})

	go r.execute(runCtx, act, in, bin)
	return run, nil
}

func (r *Runs) projectLock(slug string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	lock, ok := r.locks[slug]
	if !ok {
		lock = &sync.Mutex{}
		r.locks[slug] = lock
	}
	return lock
}

func (r *Runs) baseContext() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.base != nil {
		return r.base
	}
	return context.Background()
}

// SetBaseContext wires the process lifetime to the server lifetime: cancelling
// it terminates every running GAM process group.
func (r *Runs) SetBaseContext(ctx context.Context) {
	r.mu.Lock()
	r.base = ctx
	r.mu.Unlock()
}
