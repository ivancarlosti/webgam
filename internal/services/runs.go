package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

const (
	// maxSubscribers bounds the listeners on one run.
	maxSubscribers = 32
	// queuePoll is how often a queued run retries the global budget.
	queuePoll = 200 * time.Millisecond
	// minRunTimeoutSeconds is the shortest timeout a caller may request.
	minRunTimeoutSeconds = 5
	// maxRunTimeoutSecondsHard bounds GAM_RUN_TIMEOUT_MAX itself, so a typo
	// cannot turn a run into a process that never ends.
	maxRunTimeoutSecondsHard = 24 * 60 * 60
	// minRunOutputBytes is the smallest artifact budget a caller may request.
	minRunOutputBytes = 1024
)

// RunStep is one GAM invocation of a multi-step action. The action service
// renders the argv; the runner adds the delays, the capture and the transcript.
type RunStep struct {
	// Title names the step in the transcript and in the history page.
	Title string
	// Argv is the validated argument vector of this step.
	Argv []string
	// DelaySeconds pauses before the step: some Google APIs need a moment
	// before the resource they just created accepts the next call.
	DelaySeconds int
	// ContinueOnError keeps going when the step fails; the run is still
	// reported as failed, but the remaining steps run.
	ContinueOnError bool
	// Capture names a value read from this step's stdout. Later steps refer to
	// it as {{captured.<name>}}.
	Capture string
	// CapturePattern is the regular expression, with one capture group, used to
	// read Capture from the step output.
	CapturePattern string
	// CaptureHint explains what to do when the value cannot be read.
	CaptureHint string
}

// StartInput describes a run to start. A single command sets Argv; an action
// sets Steps and Action instead.
type StartInput struct {
	ProjectSlug string
	Argv        []string
	Steps       []RunStep
	Action      string
	Operator    string
	ClientIP    string
	Source      models.RunSource
	// Interactive keeps stdin available for prompts through Write.
	Interactive bool
	// TimeoutSeconds overrides the configured timeout for this run. The value
	// is clamped to the deployment ceiling, and 0 means "use the default".
	TimeoutSeconds int
	// MaxOutputBytes overrides the artifact budget of this run. The value is
	// clamped to the deployment ceiling, and 0 means "use the default".
	MaxOutputBytes int64
	// BatchID records the batch that queued the run, when there is one.
	BatchID uint
}

// RunView is the JSON shape of a run.
type RunView struct {
	ID          uint                   `json:"id"`
	ProjectSlug string                 `json:"project_slug"`
	Command     string                 `json:"command"`
	Argv        []string               `json:"argv"`
	Action      string                 `json:"action"`
	Steps       []models.RunStepRecord `json:"steps"`
	Status      models.RunStatus       `json:"status"`
	ExitCode    *int                   `json:"exit_code"`
	Stdout      string                 `json:"stdout"`
	Stderr      string                 `json:"stderr"`
	// Truncated keeps its 1.x meaning; the two flags below separate the memory
	// budget from the artifact budget.
	Truncated       bool             `json:"truncated"`
	OutputTruncated bool             `json:"output_truncated"`
	OutputComplete  bool             `json:"output_complete"`
	BytesStdout     int64            `json:"bytes_stdout"`
	BytesStderr     int64            `json:"bytes_stderr"`
	LinesStdout     int64            `json:"lines_stdout"`
	LinesStderr     int64            `json:"lines_stderr"`
	LastOutputAt    *time.Time       `json:"last_output_at"`
	TimeoutSeconds  int              `json:"timeout_seconds"`
	MaxOutputBytes  int64            `json:"max_output_bytes"`
	BatchID         *uint            `json:"batch_id"`
	Interactive     bool             `json:"interactive"`
	Error           string           `json:"error"`
	Operator        string           `json:"operator"`
	ClientIP        string           `json:"client_ip"`
	Source          models.RunSource `json:"source"`
	StartedAt       *time.Time       `json:"started_at"`
	FinishedAt      *time.Time       `json:"finished_at"`
	DurationMS      int64            `json:"duration_ms"`
	CreatedAt       time.Time        `json:"created_at"`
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
	// EventMeta carries transcript lines the server writes itself: the command
	// of each step, the wait between steps and the captured values.
	EventMeta   = "meta"
	EventStatus = "status"
	EventEnd    = "end"
)

// Run limits.
const (
	// maxSteps bounds one action.
	maxSteps = 16
	// maxStepDelay bounds the pause before one step.
	maxStepDelay = 300
)

// run is the in-memory state of a live run.
type run struct {
	id          uint
	project     string
	command     string
	argv        []string
	action      string
	steps       []RunStep
	patterns    []*regexp.Regexp
	operator    string
	clientIP    string
	source      models.RunSource
	interactive bool
	createdAt   time.Time
	// timeout and maxOutput bound this run; batchID links it to its batch.
	timeout   time.Duration
	maxOutput int64
	batchID   uint
	// artifact spools the output and the event log; nil when disabled.
	artifact *runArtifact
	// replay bounds the in-memory event history of this run.
	replay int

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
	// pendingOut/pendingErr hold the output not yet published; flushTimer is
	// the coalescing timer that drains them into one event per stream.
	pendingOut strings.Builder
	pendingErr strings.Builder
	flushTimer *time.Timer
	startedAt  *time.Time
	finishedAt *time.Time
	canceled   bool
	process    *gam.Process
	cancel     context.CancelFunc
	finished   chan struct{}
	once       sync.Once
	// Progress counters: bytes and lines of each stream, the time of the last
	// output and whether the artifact will hold everything.
	bytesOut   int64
	bytesErr   int64
	linesOut   int64
	linesErr   int64
	partialOut bool
	partialErr bool
	lastOutput *time.Time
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
	// perProject counts the runs in flight for each slug. A counter instead of
	// a mutex is what allows GAM_PROJECT_MAX_CONCURRENT_RUNS above 1.
	perProject map[string]int

	gateMu  sync.Mutex
	running int
}

// NewRuns returns the runner. base bounds the lifetime of every process: when
// the server shuts down it cancels this context and the children are killed.
func NewRuns(base context.Context, db *database.DB, paths *gam.Paths, projects *Projects, settings *Settings, audit *Audit, log *slog.Logger) *Runs {
	return &Runs{
		base:       base,
		db:         db,
		paths:      paths,
		projects:   projects,
		settings:   settings,
		audit:      audit,
		log:        log,
		active:     map[uint]*run{},
		perProject: map[string]int{},
	}
}

// tryAcquireProject reserves one of the run slots of a project. The limit is
// read at every attempt, so a settings change applies to the next run.
func (s *Runs) tryAcquireProject(slug string) bool {
	limit := s.settings.ProjectMaxConcurrentRuns()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.perProject[slug] >= limit {
		return false
	}
	s.perProject[slug]++
	return true
}

// releaseProject gives a slot back.
func (s *Runs) releaseProject(slug string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if count := s.perProject[slug]; count > 1 {
		s.perProject[slug] = count - 1
		return
	}
	delete(s.perProject, slug)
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

// Busy reports whether the project has a run in flight. Deleting a project
// needs this: a live process still holds the section and the credential files.
func (s *Runs) Busy(slug string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.perProject[slug] > 0
}

// resolveTimeout applies the per-run override and the deployment ceiling.
func (s *Runs) resolveTimeout(requested int) (time.Duration, error) {
	if requested < 0 {
		return 0, BadRequest(CodeInvalidRequest, "the timeout must not be negative")
	}
	if requested > 0 && requested < minRunTimeoutSeconds {
		return 0, BadRequest(CodeInvalidRequest, "the timeout must be at least %d seconds", minRunTimeoutSeconds)
	}
	if requested > maxRunTimeoutSecondsHard {
		return 0, BadRequest(CodeInvalidRequest, "the timeout must be at most %d seconds", maxRunTimeoutSecondsHard)
	}
	timeout := s.settings.Timeout()
	if requested > 0 {
		timeout = time.Duration(requested) * time.Second
	}
	// A caller asking for more than the operator allows is clamped instead of
	// rejected: the run is still wanted, only smaller than requested.
	if ceiling := s.settings.RunTimeoutMax(); timeout > ceiling {
		timeout = ceiling
	}
	return timeout, nil
}

// resolveOutputBudget applies the per-run artifact override.
func (s *Runs) resolveOutputBudget(requested int64) (int64, error) {
	if requested < 0 {
		return 0, BadRequest(CodeInvalidRequest, "max_output_bytes must not be negative")
	}
	ceiling := s.settings.RunOutputMaxBytes()
	if requested == 0 {
		return ceiling, nil
	}
	if requested < minRunOutputBytes {
		return 0, BadRequest(CodeInvalidRequest,
			"max_output_bytes must be at least %d", minRunOutputBytes)
	}
	if ceiling == 0 {
		return 0, BadRequest(CodeInvalidRequest,
			"run output artifacts are disabled on this server; remove max_output_bytes")
	}
	if requested > ceiling {
		return ceiling, nil
	}
	return requested, nil
}

// Start validates, queues and launches a run.
func (s *Runs) Start(ctx context.Context, input StartInput) (*RunView, error) {
	if !input.Source.Valid() {
		return nil, BadRequest(CodeInvalidRequest, "unknown run source %q", input.Source)
	}
	if len(input.Action) > 64 {
		return nil, BadRequest(CodeInvalidRequest, "the action name is longer than 64 characters")
	}
	steps, patterns, err := s.prepareSteps(input)
	if err != nil {
		return nil, err
	}
	timeout, err := s.resolveTimeout(input.TimeoutSeconds)
	if err != nil {
		return nil, err
	}
	budget, err := s.resolveOutputBudget(input.MaxOutputBytes)
	if err != nil {
		return nil, err
	}
	credentials, err := s.projects.Credentials(ctx, input.ProjectSlug)
	if err != nil {
		return nil, err
	}
	bin, err := s.paths.ResolveBin()
	if err != nil {
		return nil, Unavailable(CodeGamMissing, "%v", err)
	}

	if !s.tryAcquireProject(input.ProjectSlug) {
		return nil, Conflict(CodeProjectBusy,
			"%s already has %d run(s) in flight, the limit for one project",
			input.ProjectSlug, s.settings.ProjectMaxConcurrentRuns())
	}

	now := time.Now().UTC()
	row := models.Run{
		ProjectSlug:    input.ProjectSlug,
		Action:         input.Action,
		Status:         models.RunQueued,
		Interactive:    input.Interactive,
		Operator:       input.Operator,
		ClientIP:       input.ClientIP,
		Source:         input.Source,
		CreatedAt:      now,
		TimeoutSeconds: int(timeout / time.Second),
		MaxOutputBytes: budget,
	}
	if input.BatchID > 0 {
		batchID := input.BatchID
		row.BatchID = &batchID
	}
	row.SetArgv(steps[0].Argv)
	row.Command = summarizeCommand(input.Action, steps)
	records := make([]models.RunStepRecord, len(steps))
	for index, step := range steps {
		records[index] = models.RunStepRecord{
			Title:   step.Title,
			Argv:    step.Argv,
			Command: gam.Join(step.Argv),
		}
	}
	row.SetSteps(records)
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		s.releaseProject(input.ProjectSlug)
		return nil, As(err)
	}

	job := &run{
		id:          row.ID,
		project:     input.ProjectSlug,
		command:     row.Command,
		argv:        steps[0].Argv,
		action:      input.Action,
		steps:       steps,
		patterns:    patterns,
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
		timeout:     timeout,
		maxOutput:   budget,
		batchID:     input.BatchID,
		replay:      s.settings.ReplayEvents(),
	}
	// The artifact is opened before the process starts so a client can already
	// tail an empty file, and so a failure to spool downgrades the run instead
	// of failing it.
	job.artifact = openRunArtifact(s.paths, s.log, job.id, budget)
	s.mu.Lock()
	s.active[job.id] = job
	s.mu.Unlock()

	s.audit.Record(ctx, AuditEntry{
		Operator: input.Operator, ClientIP: input.ClientIP, Action: ActionRunStart,
		Project: input.ProjectSlug, Target: row.Command, Detail: string(input.Source),
	})

	go s.execute(job, credentials, bin)
	return s.view(job), nil
}

// prepareSteps normalises a single command into a one-step run and applies the
// command guard to every step before anything reaches the database.
func (s *Runs) prepareSteps(input StartInput) ([]RunStep, []*regexp.Regexp, error) {
	steps := input.Steps
	if len(steps) == 0 {
		steps = []RunStep{{Argv: input.Argv}}
	}
	if len(steps) > maxSteps {
		return nil, nil, BadRequest(CodeInvalidRequest, "an action has at most %d steps", maxSteps)
	}
	if input.Interactive && len(steps) > 1 {
		return nil, nil, BadRequest(CodeInvalidRequest, "an action cannot be interactive")
	}
	allowRaw := s.settings.AllowRawCommands()
	patterns := make([]*regexp.Regexp, len(steps))
	for index, step := range steps {
		label := stepLabel(index, step.Title)
		if err := gam.Validate(step.Argv, allowRaw); err != nil {
			return nil, nil, BadRequest(CodeGamRejected, "%s: %s", label, strings.TrimPrefix(err.Error(), "gam: "))
		}
		if step.DelaySeconds < 0 || step.DelaySeconds > maxStepDelay {
			return nil, nil, BadRequest(CodeInvalidRequest, "%s: the delay must be between 0 and %d seconds", label, maxStepDelay)
		}
		if step.Capture == "" {
			continue
		}
		pattern, err := regexp.Compile(step.CapturePattern)
		if err != nil {
			return nil, nil, BadRequest(CodeInvalidRequest, "%s: invalid capture pattern: %v", label, err)
		}
		if pattern.NumSubexp() < 1 {
			return nil, nil, BadRequest(CodeInvalidRequest, "%s: the capture pattern needs one group", label)
		}
		patterns[index] = pattern
	}
	return steps, patterns, nil
}

// summarizeCommand is the one-line description shown in the run history.
func summarizeCommand(action string, steps []RunStep) string {
	if len(steps) == 1 {
		return gam.Join(steps[0].Argv)
	}
	if action != "" {
		return fmt.Sprintf("%s (%d steps)", action, len(steps))
	}
	return fmt.Sprintf("%d steps", len(steps))
}

// stepLabel names a step in an error message.
func stepLabel(index int, title string) string {
	if title == "" {
		return fmt.Sprintf("step %d", index+1)
	}
	return fmt.Sprintf("step %d (%s)", index+1, title)
}

// execute waits for a process slot, runs every step of the job and records the
// outcome. The timeout of the run bounds the whole action, delays included: a
// multi-step recipe is one unit of work, not a sequence of unbounded commands.
func (s *Runs) execute(job *run, credentials Credentials, bin string) {
	defer s.releaseProject(job.project)
	defer s.unregister(job.id)
	defer close(job.finished)

	ctx, cancel := context.WithTimeout(s.base, job.timeout)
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
	job.flushPendingLocked()
	job.emitLocked(RunEvent{Type: EventStatus, Status: models.RunRunning})
	job.mu.Unlock()

	// A per-run scratch folder keeps the temporary files of two runs apart. It
	// only exists when the run has an artifact folder anyway.
	tempDir := ""
	if job.artifact != nil {
		tempDir = s.paths.RunTempDir(job.id)
		defer s.clearTempDir(job.id)
	}
	env := s.paths.GamEnv(gam.EnvOptions{
		Section:     credentials.Section,
		OAuthFile:   credentials.OAuthToken,
		ServiceFile: credentials.ServiceAccount,
		TempDir:     tempDir,
	})
	captured := map[string]string{}
	var lastCode int
	failed := ""

	for index, step := range job.steps {
		label := stepLabel(index, step.Title)
		if step.DelaySeconds > 0 {
			job.meta(fmt.Sprintf("waiting %ds before %s\n", step.DelaySeconds, label))
			if !sleepCtx(ctx, time.Duration(step.DelaySeconds)*time.Second) {
				s.abandon(job, ctx, index > 0, lastCode)
				return
			}
		}
		argv, resolveErr := resolveStepArgv(step.Argv, captured)
		if resolveErr != nil {
			s.settle(job, models.RunFailed, nil, fmt.Sprintf("%s: %v", label, resolveErr))
			return
		}
		if validateErr := gam.Validate(argv, s.settings.AllowRawCommands()); validateErr != nil {
			s.settle(job, models.RunFailed, nil,
				fmt.Sprintf("%s: %s", label, strings.TrimPrefix(validateErr.Error(), "gam: ")))
			return
		}
		if len(job.steps) > 1 {
			job.meta(fmt.Sprintf("\n\u25b8 %s\n$ gam %s\n", label, gam.Join(argv)))
		}

		output := &stepOutput{}
		process, startErr := gam.Start(ctx, gam.ExecOptions{
			Bin:  bin,
			Argv: argv,
			Dir:  credentials.Project.ConfigDir,
			Env:  env,
			OnChunk: func(stream, chunk string) {
				job.chunk(stream, chunk)
				output.append(stream, chunk)
			},
		})
		if startErr != nil {
			s.settle(job, models.RunFailed, nil, startErr.Error())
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
		lastCode = code

		job.mu.Lock()
		job.process = nil
		canceled = job.canceled
		job.mu.Unlock()

		switch {
		case ctx.Err() != nil && !canceled:
			s.settle(job, models.RunFailed, &lastCode, "the run exceeded the configured timeout")
			return
		case canceled:
			s.settle(job, models.RunCanceled, &lastCode, "")
			return
		case waitErr != nil && code < 0:
			s.settle(job, models.RunFailed, nil, waitErr.Error())
			return
		}

		if step.Capture != "" {
			value := captureValue(job.patterns[index], output.stdoutText())
			switch {
			case value != "":
				captured[step.Capture] = value
				job.meta(fmt.Sprintf("captured %s = %s\n", step.Capture, value))
			case code == 0:
				hint := step.CaptureHint
				if hint == "" {
					hint = "the expected value was not found in the output"
				}
				s.settle(job, models.RunFailed, &lastCode, fmt.Sprintf("%s: %s", label, hint))
				return
			}
		}

		if code == 0 {
			continue
		}
		message := fmt.Sprintf("%s: %s", label, stepFailureMessage(output.stderrText()))
		if failed == "" {
			failed = message
		}
		if !step.ContinueOnError {
			s.settle(job, models.RunFailed, &lastCode, message)
			return
		}
		job.meta(fmt.Sprintf("step failed, continuing: %s\n", message))
	}

	if failed != "" {
		s.settle(job, models.RunFailed, &lastCode, failed)
		return
	}
	s.settle(job, models.RunSucceeded, &lastCode, "")
}

// abandon settles a run whose context ended while it was waiting between steps.
func (s *Runs) abandon(job *run, ctx context.Context, hasCode bool, lastCode int) {
	job.mu.Lock()
	canceled := job.canceled
	job.mu.Unlock()
	exit := codePointer(hasCode, lastCode)
	switch {
	case canceled:
		s.settle(job, models.RunCanceled, exit, "")
	case ctx.Err() != nil:
		s.settle(job, models.RunFailed, exit, "the run exceeded the configured timeout")
	default:
		s.settle(job, models.RunCanceled, exit, "the run was canceled while waiting")
	}
}

// codePointer keeps the exit code of the last step that actually ran.
func codePointer(set bool, code int) *int {
	if !set {
		return nil
	}
	value := code
	return &value
}

// stepFailureMessage picks the most useful line of a failed step.
func stepFailureMessage(stderr string) string {
	if strings.TrimSpace(stderr) != "" {
		return firstLine(stderr)
	}
	return "gam exited with a non-zero status"
}

// sleepCtx waits for d, returning false when the context ends first.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// capturedPattern matches a placeholder filled in at run time.
var capturedPattern = regexp.MustCompile(`\{\{captured\.([a-zA-Z0-9_]+)\}\}`)

// resolveStepArgv replaces the values captured by the previous steps. A missing
// value aborts the step instead of running GAM with a literal placeholder.
func resolveStepArgv(argv []string, captured map[string]string) ([]string, error) {
	out := make([]string, len(argv))
	for index, token := range argv {
		missing := ""
		out[index] = capturedPattern.ReplaceAllStringFunc(token, func(match string) string {
			name := capturedPattern.FindStringSubmatch(match)[1]
			value, ok := captured[name]
			if !ok || value == "" {
				missing = name
				return match
			}
			return value
		})
		if missing != "" {
			return nil, fmt.Errorf("the value {{captured.%s}} was not captured", missing)
		}
	}
	return out, nil
}

// captureValue returns the first capture group of pattern in text.
func captureValue(pattern *regexp.Regexp, text string) string {
	if pattern == nil {
		return ""
	}
	match := pattern.FindStringSubmatch(text)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(match[1])
}

// stepOutput keeps the output of one step: capture patterns and failure
// messages must see that step only, never the whole transcript.
type stepOutput struct {
	mu     sync.Mutex
	stdout strings.Builder
	stderr strings.Builder
}

func (o *stepOutput) append(stream, text string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if stream == "stderr" {
		o.stderr.WriteString(text)
		return
	}
	o.stdout.WriteString(text)
}

func (o *stepOutput) stdoutText() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.stdout.String()
}

func (o *stepOutput) stderrText() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.stderr.String()
}

// settle stores the final state, emits the end event and releases the buffers.
func (s *Runs) settle(job *run, status models.RunStatus, exitCode *int, runError string) {
	now := time.Now().UTC()
	job.mu.Lock()
	// Publish what is still buffered before the end event so the transcript a
	// listener already received ends with the whole output.
	job.flushPendingLocked()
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
	// The artifact decides whether the download endpoint holds everything: a
	// stream that hit its budget makes the artifact incomplete, not the run.
	complete := job.artifact.complete()
	linesOut := countedLines(job.linesOut, job.partialOut)
	linesErr := countedLines(job.linesErr, job.partialErr)
	duration := int64(0)
	if job.startedAt != nil {
		duration = job.finishedAt.Sub(*job.startedAt).Milliseconds()
	}
	bytesOut, bytesErr := job.bytesOut, job.bytesErr
	lastOutput := job.lastOutput
	startedAt, finishedAt := job.startedAt, job.finishedAt
	job.mu.Unlock()

	// The files can be closed as soon as the process is gone: nothing writes to
	// them any more, and a reader gets a consistent size.
	job.artifact.close()

	updates := map[string]any{
		"status":           status,
		"exit_code":        exitCode,
		"stdout":           stdout,
		"stderr":           stderr,
		"truncated":        truncated,
		"output_truncated": truncated,
		"output_complete":  complete,
		"bytes_stdout":     bytesOut,
		"bytes_stderr":     bytesErr,
		"lines_stdout":     linesOut,
		"lines_stderr":     linesErr,
		"last_output_at":   lastOutput,
		"error":            runError,
		"started_at":       startedAt,
		"finished_at":      finishedAt,
		"duration_ms":      duration,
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

// countedLines turns the newline counter into the line count a caller expects:
// the complete lines plus the unfinished one GAM is still writing.
func countedLines(lines int64, partial bool) int64 {
	if partial {
		return lines + 1
	}
	return lines
}

// clearTempDir removes the scratch folder of a run, leaving the artifacts.
func (s *Runs) clearTempDir(id uint) {
	dir := s.paths.RunTempDir(id)
	if err := os.RemoveAll(dir); err != nil {
		s.log.Warn("cannot remove the scratch folder of a run", "run", id, "error", err)
	}
}

// Wait blocks until the run reaches a terminal state and returns its view. It is
// the primitive a batch worker needs to follow the run it queued. The final read
// outlives the cancel of the caller: the state of the run is the answer, even
// when the caller stopped waiting for it.
func (s *Runs) Wait(ctx context.Context, id uint) (RunView, error) {
	read := context.WithoutCancel(ctx)
	job := s.live(id)
	if job == nil {
		return s.Get(read, id)
	}
	select {
	case <-ctx.Done():
		select {
		case <-job.finished:
		default:
			return RunView{}, Unavailable(CodeUnavailable, "the wait for run %d ended", id)
		}
	case <-job.finished:
	}
	return s.Get(read, id)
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
