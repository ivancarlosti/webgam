package services

import (
	"strings"
	"testing"

	"github.com/ivancarlosti/webgam/internal/gam"
)

// placeholderNames returns the placeholders of one argv.
func placeholderNames(argv []string) []string {
	var found []string
	for _, token := range argv {
		for _, match := range placeholderPattern.FindAllStringSubmatch(token, -1) {
			found = append(found, match[1])
		}
	}
	return found
}

// guardCheck applies the structural half of the command guard to a template,
// with every placeholder replaced by a harmless value. Strict-mode refusal is
// covered separately by actionRequiresRaw.
func guardCheck(argv []string) error {
	substituted := make([]string, len(argv))
	for index, token := range argv {
		substituted[index] = placeholderPattern.ReplaceAllString(token, "sample")
	}
	return gam.Validate(substituted, true)
}

func TestCatalogIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, action := range actionsCatalog {
		if action.ID == "" || seen[action.ID] {
			t.Errorf("action %q: the id is empty or duplicated", action.ID)
		}
		seen[action.ID] = true
		if action.Title == "" || action.Summary == "" || action.Category == "" {
			t.Errorf("action %q: title, summary and category are mandatory", action.ID)
		}
		if action.MinTimeoutSeconds <= 0 {
			t.Errorf("action %q: min_timeout_seconds must be positive", action.ID)
		}
		if len(action.Steps) == 0 || len(action.Steps) > maxSteps {
			t.Errorf("action %q: %d steps", action.ID, len(action.Steps))
		}

		captures := map[string]bool{}
		allowed := map[string]bool{"stamp": true, "user.local": true, "user.domain": true}
		for _, param := range action.Params {
			allowed[param.Name] = true
			switch param.Kind {
			case ParamEmail, ParamUser, ParamGroup, ParamDrive, ParamCalendar, ParamText:
			default:
				t.Errorf("action %q: parameter %q has an unknown kind %q", action.ID, param.Name, param.Kind)
			}
		}

		used := map[string]bool{}
		for index, step := range action.Steps {
			if len(step.Argv) == 0 {
				t.Errorf("action %q: step %d has no argv", action.ID, index+1)
			}
			if step.Title == "" {
				t.Errorf("action %q: step %d has no title", action.ID, index+1)
			}
			if step.DelaySeconds < 0 || step.DelaySeconds > maxStepDelay {
				t.Errorf("action %q: step %d has a %ds delay", action.ID, index+1, step.DelaySeconds)
			}
			if (step.Capture == "") != (step.CapturePattern == "") {
				t.Errorf("action %q: step %d needs both a capture name and a pattern", action.ID, index+1)
			}
			if err := guardCheck(step.Argv); err != nil {
				t.Errorf("action %q: step %d is not a valid argv: %v", action.ID, index+1, err)
			}
			for _, name := range placeholderNames(step.Argv) {
				if strings.HasPrefix(name, "captured.") {
					if !captures[strings.TrimPrefix(name, "captured.")] {
						t.Errorf("action %q: step %d uses %q before it is captured", action.ID, index+1, name)
					}
					continue
				}
				if !allowed[name] {
					t.Errorf("action %q: step %d uses the unknown placeholder %q", action.ID, index+1, name)
				}
				used[name] = true
			}
			if step.Capture != "" {
				captures[step.Capture] = true
			}
		}
		for _, param := range action.Params {
			if !used[param.Name] {
				t.Errorf("action %q: parameter %q is never used", action.ID, param.Name)
			}
		}
	}
}

func TestCatalogMatchesTheCommandGuard(t *testing.T) {
	for _, action := range actionsCatalog {
		requiresRaw := actionRequiresRaw(action)
		readOnly := action.Category == CategoryInspect
		if readOnly && requiresRaw {
			t.Errorf("action %q is read-only but needs GAM_ALLOW_RAW_COMMANDS", action.ID)
		}
		if !readOnly && !requiresRaw {
			t.Errorf("action %q changes data but the guard would allow it in strict mode", action.ID)
		}
	}
}

// TestDriveListingIsItsOwnRecipe locks the split of inspect-user: the Drive
// sweep is the one step that prints unbounded output, so it lives in a recipe
// with its own timeout instead of dragging the whole account check with it.
func TestDriveListingIsItsOwnRecipe(t *testing.T) {
	var user, drive *Action
	for index := range actionsCatalog {
		switch actionsCatalog[index].ID {
		case "inspect-user":
			user = &actionsCatalog[index]
		case "inspect-drive":
			drive = &actionsCatalog[index]
		}
	}
	if user == nil || drive == nil {
		t.Fatal("both inspect-user and inspect-drive must exist")
	}
	hasFilelist := func(action *Action) bool {
		for _, step := range action.Steps {
			for _, token := range step.Argv {
				if token == "filelist" {
					return true
				}
			}
		}
		return false
	}
	if hasFilelist(user) {
		t.Error("inspect-user must not list Drive files")
	}
	if !hasFilelist(drive) {
		t.Error("inspect-drive must list Drive files")
	}
	if drive.Category != CategoryInspect {
		t.Errorf("inspect-drive category = %q, want the read-only category", drive.Category)
	}
	if drive.MinTimeoutSeconds < 300 {
		t.Errorf("inspect-drive min_timeout_seconds = %d, want at least 300", drive.MinTimeoutSeconds)
	}
}

// TestUserAndGroupParamsUseThePickerKinds locks the split that lets the SPA
// attach the directory: a value the operator types as a person or a group is
// declared as such, not as free text.
func TestUserAndGroupParamsUseThePickerKinds(t *testing.T) {
	want := map[string]string{
		"user":     ParamUser,
		"target":   ParamUser,
		"delegate": ParamUser,
		"group":    ParamGroup,
	}
	for _, action := range actionsCatalog {
		for _, param := range action.Params {
			if kind, ok := want[param.Name]; ok && param.Kind != kind {
				t.Errorf("action %q: parameter %q has kind %q, want %q",
					action.ID, param.Name, param.Kind, kind)
			}
		}
	}
}

// TestDirectoryRecipe pins the two listings the pickers depend on and the fact
// that they are read-only, so they stay available in strict mode.
func TestDirectoryRecipe(t *testing.T) {
	action, ok := actionByID("list-users-groups")
	if !ok {
		t.Fatal("list-users-groups is missing from the catalogue")
	}
	if action.Category != CategoryInspect {
		t.Errorf("category = %q, want %q", action.Category, CategoryInspect)
	}
	if actionRequiresRaw(action) {
		t.Error("the directory listing must run in strict mode")
	}
	want := [][]string{
		{"print", "users", "fields", "primaryEmail,fullname"},
		{"print", "groups", "fields", "email,name"},
	}
	if len(action.Steps) != len(want) {
		t.Fatalf("%d steps, want %d", len(action.Steps), len(want))
	}
	for index, argv := range want {
		if strings.Join(action.Steps[index].Argv, " ") != strings.Join(argv, " ") {
			t.Errorf("step %d argv = %v, want %v", index+1, action.Steps[index].Argv, argv)
		}
	}
}
