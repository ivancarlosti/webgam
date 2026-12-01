package services

import (
	"context"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Parameter kinds a recipe can declare. The kind decides how the value is
// validated before it becomes an argv token. ParamUser and ParamGroup are
// validated like an address and tell the UI to offer the project directory.
const (
	ParamEmail    = "email"
	ParamUser     = "user"
	ParamGroup    = "group"
	ParamDrive    = "drive"
	ParamCalendar = "calendar"
	ParamText     = "text"
)

// ActionParam is one input of a preprogrammed action.
type ActionParam struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Kind        string `json:"kind"`
	Required    bool   `json:"required"`
	Default     string `json:"default,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Help        string `json:"help,omitempty"`
}

// ActionStep is one GAM invocation of a recipe. Argv still carries the
// placeholders; the service renders them when the action runs.
type ActionStep struct {
	Title           string
	Argv            []string
	DelaySeconds    int
	ContinueOnError bool
	Capture         string
	CapturePattern  string
	CaptureHint     string
}

// Action is a preprogrammed recipe: a small amount of declarative data, so
// adding one never means writing new Go logic.
type Action struct {
	ID          string
	Category    string
	Title       string
	Summary     string
	Destructive bool
	// MinTimeoutSeconds is the smallest GAM_TIMEOUT_SECONDS the recipe needs.
	MinTimeoutSeconds int
	Params            []ActionParam
	Steps             []ActionStep
}

// ActionStepView is a step as the UI sees it: the title and the wait, never the
// argv, because the argv only becomes real when the operator submits.
type ActionStepView struct {
	Title        string `json:"title"`
	DelaySeconds int    `json:"delay_seconds,omitempty"`
}

// ActionView is one recipe for one project, with the reason it cannot run.
type ActionView struct {
	ID                string           `json:"id"`
	Category          string           `json:"category"`
	Title             string           `json:"title"`
	Summary           string           `json:"summary"`
	Destructive       bool             `json:"destructive"`
	Params            []ActionParam    `json:"params"`
	Steps             []ActionStepView `json:"steps"`
	RequiresRaw       bool             `json:"requires_raw"`
	MinTimeoutSeconds int              `json:"min_timeout_seconds"`
	TimeoutOK         bool             `json:"timeout_ok"`
	Available         bool             `json:"available"`
	BlockedCode       string           `json:"blocked_code,omitempty"`
	BlockedReason     string           `json:"blocked_reason,omitempty"`
}

// ActionRunInput is the body of an action request.
type ActionRunInput struct {
	Params    map[string]string `json:"params"`
	Confirmed bool              `json:"confirmed"`
}

// Actions lists and starts the preprogrammed recipes of a project.
type Actions struct {
	projects *Projects
	runs     *Runs
	settings *Settings
	gam      *GAMService
}

// NewActions returns the actions service.
func NewActions(projects *Projects, runs *Runs, settings *Settings, gamService *GAMService) *Actions {
	return &Actions{projects: projects, runs: runs, settings: settings, gam: gamService}
}

// List returns every recipe with its availability for one project.
func (a *Actions) List(ctx context.Context, slug string) ([]ActionView, error) {
	view, err := a.projects.Get(ctx, slug)
	if err != nil {
		return nil, err
	}
	timeout := int(a.settings.Timeout().Seconds())
	views := make([]ActionView, 0, len(actionsCatalog))
	for _, action := range actionsCatalog {
		item := ActionView{
			ID:                action.ID,
			Category:          action.Category,
			Title:             action.Title,
			Summary:           action.Summary,
			Destructive:       action.Destructive,
			Params:            action.Params,
			Steps:             stepViews(action.Steps),
			RequiresRaw:       actionRequiresRaw(action),
			MinTimeoutSeconds: action.MinTimeoutSeconds,
			TimeoutOK:         timeout >= action.MinTimeoutSeconds,
			Available:         true,
		}
		if code, reason, blocked := a.blocked(ctx, view, action); blocked {
			item.Available = false
			item.BlockedCode = code
			item.BlockedReason = reason
		}
		views = append(views, item)
	}
	return views, nil
}

// Run renders one recipe and hands it to the runner as a multi-step run.
func (a *Actions) Run(ctx context.Context, operator, clientIP, slug, actionID string,
	input ActionRunInput, source models.RunSource) (*RunView, error) {
	action, ok := actionByID(actionID)
	if !ok {
		return nil, NotFound(CodeActionUnknown, "unknown action %q", actionID)
	}
	view, err := a.projects.Get(ctx, slug)
	if err != nil {
		return nil, err
	}
	if code, reason, blocked := a.blocked(ctx, view, action); blocked {
		return nil, actionBlockedError(code, reason)
	}
	if action.Destructive && !input.Confirmed {
		return nil, BadRequest(CodeInvalidRequest, "this action changes data outside the console; confirm it explicitly")
	}
	values, err := actionValues(action, input.Params)
	if err != nil {
		return nil, err
	}
	captures := map[string]bool{}
	for _, step := range action.Steps {
		if step.Capture != "" {
			captures[step.Capture] = true
		}
	}
	steps := make([]RunStep, 0, len(action.Steps))
	for _, step := range action.Steps {
		argv, renderErr := renderArgv(step.Argv, values, captures)
		if renderErr != nil {
			return nil, renderErr
		}
		steps = append(steps, RunStep{
			Title:           step.Title,
			Argv:            argv,
			DelaySeconds:    step.DelaySeconds,
			ContinueOnError: step.ContinueOnError,
			Capture:         step.Capture,
			CapturePattern:  step.CapturePattern,
			CaptureHint:     step.CaptureHint,
		})
	}
	return a.runs.Start(ctx, StartInput{
		ProjectSlug: slug,
		Steps:       steps,
		Action:      action.ID,
		Operator:    operator,
		ClientIP:    clientIP,
		Source:      source,
	})
}

// stepViews drops the argv of every step.
func stepViews(steps []ActionStep) []ActionStepView {
	out := make([]ActionStepView, len(steps))
	for index, step := range steps {
		out[index] = ActionStepView{Title: step.Title, DelaySeconds: step.DelaySeconds}
	}
	return out
}

// actionRequiresRaw reports whether the recipe needs GAM_ALLOW_RAW_COMMANDS. It
// asks the real command guard, so the answer cannot drift from the runner.
func actionRequiresRaw(action Action) bool {
	for _, step := range action.Steps {
		if gam.RequiresRaw(step.Argv) {
			return true
		}
	}
	return false
}

// blocked explains why a recipe cannot run in this project right now.
func (a *Actions) blocked(ctx context.Context, view ProjectView, action Action) (string, string, bool) {
	switch {
	case view.Unmanaged || view.Missing:
		return CodeProjectUnknown, "the project folder is not ready; refresh the list first", true
	case !view.Enabled:
		return CodeProjectDisabled, "the project is disabled", true
	}
	if info := a.gam.Info(ctx, false); !info.Available || info.Error != "" {
		reason := info.Error
		if reason == "" {
			reason = "the GAM binary was not found"
		}
		return CodeGamMissing, reason, true
	}
	if !a.settings.AllowRawCommands() && actionRequiresRaw(action) {
		return CodeActionBlocked, "this action needs GAM_ALLOW_RAW_COMMANDS=true", true
	}
	return "", "", false
}

// actionBlockedError turns a blocked reason into the matching HTTP error.
func actionBlockedError(code, reason string) error {
	switch code {
	case CodeProjectDisabled:
		return Forbidden(code, "%s", reason)
	case CodeGamMissing:
		return Unavailable(code, "%s", reason)
	default:
		return Conflict(code, "%s", reason)
	}
}
