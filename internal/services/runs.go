package services

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

const (
	// maxEventHistory bounds the replay buffer of a run.
	maxEventHistory = 8192
	// maxSubscribers bounds the listeners on one run.
	maxSubscribers = 32
	// queuePoll is how often a queued run retries the global budget.
	queuePoll = 200 * time.Millisecond
)

// StartInput describes a run to start.
type StartInput struct {
	ProjectSlug string
	Argv        []string
	Operator    string
	ClientIP    string
	Source      models.RunSource
	// Interactive keeps stdin available for prompts through Write.
	Interactive bool
}

// RunView is the JSON shape of a run.
type RunView struct {
	ID          uint             `json:"id"`
	ProjectSlug string           `json:"project_slug"`
	Command     string           `json:"command"`
	Argv        []string         `json:"argv"`
	Status      models.RunStatus `json:"status"`
	ExitCode    *int             `json:"exit_code"`
	Stdout      string           `json:"stdout"`
	Stderr      string           `json:"stderr"`
	Truncated   bool             `json:"truncated"`
	Interactive bool             `json:"interactive"`
	Error       string           `json:"error"`
	Operator    string           `json:"operator"`
	ClientIP    string           `json:"client_ip"`
	Source      models.RunSource `json:"source"`
	StartedAt   *time.Time       `json:"started_at"`
	FinishedAt  *time.Time       `json:"finished_at"`
	DurationMS  int64            `json:"duration_ms"`
	CreatedAt   time.Time        `json:"created_at"`
}

// RunEvent is one message of the stream.
type RunEvent struct {
	Sequence  int64            `json:"sequence"`
	Type      string           `json:"type"`
	Stream    string           `json:"stream,omitempty"`
	Data      string           `json:"data,omitempty"`
	Status    models.RunStatus `json:"status,omitempty"`
	ExitCode  *int             `json:"exit_code,omitempty"`
	Error     string           `json:"error,omitempty"`
	Truncated bool             `json:"truncated,omitempty"`
	At        time.Time        `json:"at"`
}

// Event types.
const (
	EventSnapshot = "snapshot"
	EventStdout   = "stdout"
	EventStderr   = "stderr"
	EventStatus   = "status"
	EventEnd      = "end"
)

// run is the in-memory state of a live run.
type run struct {
	id          uint
	project     string
	command     string
	argv        []string
	operator    string
	clientIP    string
	source      models.RunSource
	interactive bool
	createdAt   time.Time

	mu          sync.Mutex
	status      models.RunStatus
	exitCode    *int
	runError    string
	stdout      *gam.Buffer
	stderr      *gam.Buffer
	truncated   bool
	sequence    int64
	history     []RunEvent
	subscribers map[chan RunEvent]struct{}
	startedAt   *time.Time
	finishedAt  *time.Time
	canceled    bool
	process     *gam.Process
	cancel      context.CancelFunc
	finished    chan struct{}
	once        sync.Once
}

// Runs owns every GAM process of the server.
type Runs struct {
	base     context.Context
	db       *database.DB
	paths    *gam.Paths
	projects *Projects
	settings *Settings
	audit    *Audit
	log      *slog.Logger

	mu     sync.RWMutex
	active map[uint]*run
	locks  map[string]*sync.Mutex

	gateMu  sync.Mutex
	running int
}

// NewRuns returns the runner. base bounds the lifetime of every process: when
// the server shuts down it cancels this context and the children are killed.
func NewRuns(base context.Context, db *database.DB, paths *gam.Paths, projects *Projects, settings *Settings, audit *Audit, log *slog.Logger) *Runs {
	return &Runs{
		base:     base,
		db:       db,
		paths:    paths,
		projects: projects,
		settings: settings,
		audit:    audit,
		log:      log,
		active:   map[uint]*run{},
		locks:    map[string]*sync.Mutex{},
	}
}

// projectLock returns the mutex serialising the commands of one project: GAM
// shares files between processes of the same project, so two runs at once is a
// bug, not concurrency.
func (s *Runs) projectLock(slug string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, ok := s.locks[slug]
	if !ok {
		lock = &sync.Mutex{}
		s.locks[slug] = lock
	}
	return lock
}

// acquire reserves one of the global process slots, waiting for one when the
// budget is full. The limit is read at every attempt, so a settings change also
// applies to the runs already queued.
func (s *Runs) acquire(ctx context.Context) bool {
	for {
		s.gateMu.Lock()
		if s.running < s.settings.MaxConcurrentRuns() {
			s.running++
			s.gateMu.Unlock()
			return true
		}
		s.gateMu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-time.After(queuePoll):
		}
	}
}

func (s *Runs) release() {
	s.gateMu.Lock()
	if s.running > 0 {
		s.running--
	}
	s.gateMu.Unlock()
}

// Running is the number of processes currently alive.
func (s *Runs) Running() int {
	s.gateMu.Lock()
	defer s.gateMu.Unlock()
	return s.running
}

// Active lists the runs still in memory.
func (s *Runs) Active() []uint {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]uint, 0, len(s.active))
	for id := range s.active {
		out = append(out, id)
	}
	return out
}

// live returns the in-memory state of a run, if it still exists.
func (s *Runs) live(id uint) *run {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active[id]
}

func (s *Runs) unregister(id uint) {
	s.mu.Lock()
	delete(s.active, id)
	s.mu.Unlock()
}

// Start validates, queues and launches a run.
func (s *Runs) Start(ctx context.Context, input StartInput) (*RunView, error) {
	if !input.Source.Valid() {
		return nil, BadRequest(CodeInvalidRequest, "unknown run source %q", input.Source)
	}
	if err := gam.Validate(input.Argv, s.settings.AllowRawCommands()); err != nil {
		return nil, BadRequest(CodeGamRejected, "%s", strings.TrimPrefix(err.Error(), "gam: "))
	}
	credentials, err := s.projects.Credentials(ctx, input.ProjectSlug)
	if err != nil {
		return nil, err
	}
	bin, err := s.paths.ResolveBin()
	if err != nil {
		return nil, Unavailable(CodeGamMissing, "%v", err)
	}

	lock := s.projectLock(input.ProjectSlug)
	if !lock.TryLock() {
		return nil, Conflict(CodeProjectBusy, "the project is already running a command")
	}

	now := time.Now().UTC()
	row := models.Run{
		ProjectSlug: input.ProjectSlug,
		Status:      models.RunQueued,
		Interactive: input.Interactive,
		Operator:    input.Operator,
		ClientIP:    input.ClientIP,
		Source:      input.Source,
		CreatedAt:   now,
	}
	row.SetArgv(input.Argv)
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		lock.Unlock()
		return nil, As(err)
	}

	job := &run{
		id:          row.ID,
		project:     input.ProjectSlug,
		command:     row.Command,
		argv:        input.Argv,
		operator:    input.Operator,
		clientIP:    input.ClientIP,
		source:      input.Source,
		interactive: input.Interactive,
		createdAt:   now,
		status:      models.RunQueued,
		stdout:      gam.NewBuffer(s.settings.MaxOutputBytes()),
		stderr:      gam.NewBuffer(s.settings.MaxOutputBytes()),
		subscribers: map[chan RunEvent]struct{}{},
		finished:    make(chan struct{}),
	}
	s.mu.Lock()
	s.active[job.id] = job
	s.mu.Unlock()

	s.audit.Record(ctx, AuditEntry{
		Operator: input.Operator, ClientIP: input.ClientIP, Action: ActionRunStart,
		Project: input.ProjectSlug, Target: row.Command, Detail: string(input.Source),
	})

	go s.execute(job, input, credentials, bin, lock)
	return s.view(job), nil
}

// execute waits for a process slot, runs GAM and records the outcome.
func (s *Runs) execute(job *run, input StartInput, credentials Credentials, bin string, lock *sync.Mutex) {
	defer lock.Unlock()
	defer s.unregister(job.id)
	defer close(job.finished)

	ctx, cancel := context.WithTimeout(s.base, s.settings.Timeout())
	defer cancel()

	job.mu.Lock()
	job.cancel = cancel
	job.mu.Unlock()

	if !s.acquire(ctx) {
		s.settle(job, models.RunCanceled, nil, "the run was canceled while it was queued")
		return
	}
	defer s.release()

	started := time.Now().UTC()
	job.mu.Lock()
	job.status = models.RunRunning
	job.startedAt = &started
	job.mu.Unlock()
	job.emit(RunEvent{Type: EventStatus, Status: models.RunRunning})

	process, err := gam.Start(ctx, gam.ExecOptions{
		Bin:  bin,
		Argv: input.Argv,
		Dir:  credentials.Project.ConfigDir,
		Env: s.paths.GamEnv(gam.EnvOptions{
			Section:     credentials.Section,
			OAuthFile:   credentials.OAuthToken,
			ServiceFile: credentials.ServiceAccount,
		}),
		OnChunk: job.chunk,
	})
	if err != nil {
		s.settle(job, models.RunFailed, nil, err.Error())
		return
	}

	job.mu.Lock()
	job.process = process
	canceled := job.canceled
	job.mu.Unlock()
	if canceled {
		process.Cancel()
	}

	code, waitErr := process.Wait()
	finished := time.Now().UTC()
	exit := code

	job.mu.Lock()
	job.finishedAt = &finished
	job.process = nil
	canceled = job.canceled
	job.mu.Unlock()

	switch {
	case ctx.Err() != nil && !canceled:
		s.settle(job, models.RunFailed, &exit, "the run exceeded the configured timeout")
	case canceled:
		s.settle(job, models.RunCanceled, &exit, "")
	case waitErr != nil && code < 0:
		s.settle(job, models.RunFailed, nil, waitErr.Error())
	case code == 0:
		s.settle(job, models.RunSucceeded, &exit, "")
	default:
		message := "gam exited with a non-zero status"
		if stderr := job.stderr.String(); strings.TrimSpace(stderr) != "" {
			message = firstLine(stderr)
		}
		s.settle(job, models.RunFailed, &exit, message)
	}
}

// settle stores the final state, emits the end event and releases the buffers.
func (s *Runs) settle(job *run, status models.RunStatus, exitCode *int, runError string) {
	now := time.Now().UTC()
	job.mu.Lock()
	if job.finishedAt == nil {
		job.finishedAt = &now
	}
	job.status = status
	job.exitCode = exitCode
	job.runError = runError
	stdout := job.stdout.String()
	stderr := job.stderr.String()
	truncated := job.stdout.Truncated() || job.stderr.Truncated()
	job.truncated = truncated
	duration := int64(0)
	if job.startedAt != nil {
		duration = job.finishedAt.Sub(*job.startedAt).Milliseconds()
	}
	job.mu.Unlock()

	updates := map[string]any{
		"status":      status,
		"exit_code":   exitCode,
		"stdout":      stdout,
		"stderr":      stderr,
		"truncated":   truncated,
		"error":       runError,
		"started_at":  job.startedAt,
		"finished_at": job.finishedAt,
		"duration_ms": duration,
	}
	if err := s.db.Model(&models.Run{}).Where("id = ?", job.id).Updates(updates).Error; err != nil {
		s.log.Error("cannot store the run result", "run", job.id, "error", err)
	}

	if status != models.RunCanceled {
		s.audit.Record(s.base, AuditEntry{
			Operator: job.operator, ClientIP: job.clientIP, Action: ActionRunStart,
			Project: job.project, Target: job.command,
			Detail: string(status) + " in " + (time.Duration(duration) * time.Millisecond).String(),
		})
	}
	job.emit(RunEvent{Type: EventEnd, Status: status, ExitCode: exitCode, Error: runError, Truncated: truncated})
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			if len(trimmed) > 240 {
				return trimmed[:240]
			}
			return trimmed
		}
	}
	return "gam exited with a non-zero status"
}
