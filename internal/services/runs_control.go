package services

import (
	"context"
	"fmt"

	"github.com/ivancarlosti/webgam/internal/models"
)

// Input writes one line to an interactive run (OAuth verification code, y/n
// confirmation). The content is never written to the audit log.
func (r *Runs) Input(ctx context.Context, id uint, line, operator, ip string) error {
	r.mu.Lock()
	act := r.active[id]
	r.mu.Unlock()
	if act == nil {
		return fmt.Errorf("%w: the run is not active", ErrConflict)
	}
	if !act.run.Interactive {
		return fmt.Errorf("%w: the run is not interactive", ErrForbidden)
	}
	act.procMu.Lock()
	proc := act.proc
	act.procMu.Unlock()
	if proc == nil {
		return fmt.Errorf("%w: the process has not started yet", ErrConflict)
	}
	if err := proc.WriteLine(line); err != nil {
		return fmt.Errorf("%w: %v", ErrConflict, err)
	}
	r.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionRunInput,
		Project: act.project, Target: fmt.Sprintf("run %d", id),
		Detail: map[string]any{"length": len(line)},
	})
	return nil
}

// Cancel terminates an active run's process group.
func (r *Runs) Cancel(ctx context.Context, id uint, operator, ip string) error {
	r.mu.Lock()
	act := r.active[id]
	r.mu.Unlock()
	if act == nil {
		run, err := r.Get(ctx, id)
		if err != nil {
			return err
		}
		if models.RunStatus(run.Status).Terminal() {
			return fmt.Errorf("%w: the run already finished", ErrConflict)
		}
		return fmt.Errorf("%w: the run is not active", ErrConflict)
	}
	act.cancel()
	act.procMu.Lock()
	proc := act.proc
	act.procMu.Unlock()
	if proc != nil {
		proc.Stop()
	}
	r.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionRunCancel,
		Project: act.project, Target: fmt.Sprintf("run %d", id),
	})
	return nil
}
