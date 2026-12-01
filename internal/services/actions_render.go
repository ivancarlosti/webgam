package services

import (
	"regexp"
	"strings"
	"time"
	"unicode"
)

// placeholderPattern matches {{name}} inside a recipe argv.
var placeholderPattern = regexp.MustCompile(`\{\{([a-zA-Z0-9_.]+)\}\}`)

// Patterns accepted by the typed parameters.
var (
	drivePattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{3,119}$`)
	calendarPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@+-]*(,[A-Za-z0-9][A-Za-z0-9_.@+-]*)*$`)
)

// actionByID finds a recipe. The catalog is small and static, so a linear scan
// is cheaper than maintaining an index.
func actionByID(id string) (Action, bool) {
	for _, action := range actionsCatalog {
		if action.ID == id {
			return action, true
		}
	}
	return Action{}, false
}

// actionHasParam reports whether the recipe declares a parameter.
func actionHasParam(action Action, name string) bool {
	for _, param := range action.Params {
		if param.Name == name {
			return true
		}
	}
	return false
}

// actionValues validates the submitted parameters and adds the derived ones:
// the local part and the domain of the user, and the run stamp.
func actionValues(action Action, submitted map[string]string) (map[string]string, error) {
	for name := range submitted {
		if !actionHasParam(action, name) {
			return nil, BadRequest(CodeInvalidRequest, "unknown parameter %q", name)
		}
	}
	values := make(map[string]string, len(action.Params)+3)
	for _, param := range action.Params {
		value, err := actionValue(param, submitted[param.Name])
		if err != nil {
			return nil, err
		}
		values[param.Name] = value
	}
	if user, ok := values["user"]; ok && user != "" {
		local, domain := splitEmail(user)
		values["user.local"] = local
		values["user.domain"] = domain
	}
	values["stamp"] = time.Now().UTC().Format("20060102-150405")
	return values, nil
}

// actionValue trims, defaults and validates one parameter.
func actionValue(param ActionParam, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		value = strings.TrimSpace(param.Default)
	}
	if value == "" {
		if param.Required {
			return "", BadRequest(CodeInvalidRequest, "%s is required", param.Name)
		}
		return "", nil
	}
	if len(value) > 200 {
		return "", BadRequest(CodeInvalidRequest, "%s is longer than 200 characters", param.Name)
	}
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", BadRequest(CodeInvalidRequest, "%s contains a control character", param.Name)
	}
	if strings.HasPrefix(value, "-") {
		return "", BadRequest(CodeInvalidRequest, "%s cannot start with '-'", param.Name)
	}
	switch param.Kind {
	case ParamEmail, ParamUser, ParamGroup:
		if !emailPattern.MatchString(value) {
			return "", BadRequest(CodeInvalidRequest, "%s is not an email address", param.Name)
		}
	case ParamDrive:
		if !drivePattern.MatchString(value) {
			return "", BadRequest(CodeInvalidRequest, "%s is not a Drive ID", param.Name)
		}
	case ParamCalendar:
		if !calendarPattern.MatchString(value) {
			return "", BadRequest(CodeInvalidRequest, "%s is not a calendar ID", param.Name)
		}
	}
	return value, nil
}

// renderArgv fills in the placeholders of one step. {{captured.x}} stays in
// place for the runner; anything else unknown is an error, never a literal
// placeholder handed to GAM.
func renderArgv(argv []string, values map[string]string, captures map[string]bool) ([]string, error) {
	out := make([]string, len(argv))
	for index, token := range argv {
		missing := ""
		out[index] = placeholderPattern.ReplaceAllStringFunc(token, func(match string) string {
			key := placeholderPattern.FindStringSubmatch(match)[1]
			if name, ok := strings.CutPrefix(key, "captured."); ok {
				if captures[name] {
					return match
				}
				missing = key
				return match
			}
			value, ok := values[key]
			if !ok || value == "" {
				missing = key
				return match
			}
			return value
		})
		if missing != "" {
			return nil, BadRequest(CodeInvalidRequest, "the value of %q is missing", missing)
		}
	}
	return out, nil
}

// splitEmail returns the local part and the domain of an address.
func splitEmail(address string) (string, string) {
	index := strings.LastIndex(address, "@")
	if index <= 0 || index == len(address)-1 {
		return "", ""
	}
	return address[:index], address[index+1:]
}
