package gam

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrRejected marks an argument vector the guard refuses to run.
var ErrRejected = errors.New("gam: command rejected")

const (
	// maxTokens bounds a single command line.
	maxTokens = 128
	// maxTokenLength bounds one argument.
	maxTokenLength = 1024
)

// familiesAllowedInStrictMode lists the command families the console accepts
// when GAM_ALLOW_RAW_COMMANDS is false.
var familiesAllowedInStrictMode = map[string]bool{
	"print": true, "info": true, "show": true, "get": true, "version": true,
	"oauthinfo": true, "whatis": true, "check": true,
	"user": true, "users": true, "group": true, "groups": true,
	"ou": true, "org": true, "orgs": true, "alias": true,
	"domain": true, "domains": true, "license": true, "licenses": true,
	"calendar": true, "drive": true, "gmail": true, "chrome": true,
	"mobile": true, "report": true, "reports": true,
}

// destructiveVerbs are refused in strict mode even inside an allowed family.
var destructiveVerbs = map[string]bool{
	"delete": true, "remove": true, "purge": true, "wipe": true, "empty": true,
	"clear": true, "reset": true, "rename": true, "suspend": true,
	"unsuspend": true, "archive": true, "transfer": true, "move": true,
	"update": true, "create": true, "add": true, "change": true, "modify": true,
	"set": true, "unset": true, "disable": true, "enable": true,
	// Granting delegation hands over mailbox access; `show delegates` is a
	// different token and stays allowed.
	"delegate": true,
}

// Split tokenises a command line the way a shell would for quoting, without
// ever invoking a shell: no globbing, no expansion, no substitution.
func Split(line string) ([]string, error) {
	var (
		tokens  []string
		current strings.Builder
		single  bool
		double  bool
		escape  bool
		started bool
	)
	for _, r := range line {
		switch {
		case escape:
			current.WriteRune(r)
			escape, started = false, true
		case r == '\\' && !single:
			escape, started = true, true
		case r == '\'' && !double:
			single, started = !single, true
		case r == '"' && !single:
			double, started = !double, true
		case unicode.IsSpace(r) && !single && !double:
			if started {
				tokens = append(tokens, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}
	if escape {
		current.WriteRune('\\')
	}
	if single || double {
		return nil, fmt.Errorf("%w: unbalanced quotes", ErrRejected)
	}
	if started {
		tokens = append(tokens, current.String())
	}
	return tokens, nil
}

// Join renders an argv for display, quoting the tokens that need it.
func Join(argv []string) string {
	parts := make([]string, 0, len(argv))
	for _, token := range argv {
		if strings.ContainsAny(token, " \t\"'\\") {
			parts = append(parts, "'"+strings.ReplaceAll(token, "'", `'\''`)+"'")
			continue
		}
		parts = append(parts, token)
	}
	return strings.Join(parts, " ")
}

// RequiresRaw reports whether argv is refused while GAM_ALLOW_RAW_COMMANDS is
// false. It runs the real guard, so the answer cannot drift from it.
func RequiresRaw(argv []string) bool {
	return Validate(argv, false) != nil && Validate(argv, true) == nil
}

// Validate is the guard in front of every execution.
func Validate(argv []string, allowRaw bool) error {
	if len(argv) == 0 {
		return fmt.Errorf("%w: the command is empty", ErrRejected)
	}
	if len(argv) > maxTokens {
		return fmt.Errorf("%w: at most %d arguments", ErrRejected, maxTokens)
	}
	for _, token := range argv {
		if token == "" {
			return fmt.Errorf("%w: an argument is empty", ErrRejected)
		}
		if len(token) > maxTokenLength {
			return fmt.Errorf("%w: an argument is longer than %d bytes", ErrRejected, maxTokenLength)
		}
		if !utf8.ValidString(token) {
			return fmt.Errorf("%w: an argument is not valid UTF-8", ErrRejected)
		}
		if strings.IndexFunc(token, unicode.IsControl) >= 0 {
			return fmt.Errorf("%w: an argument contains a control character", ErrRejected)
		}
	}

	first := strings.ToLower(argv[0])
	if strings.HasPrefix(first, "-") {
		return fmt.Errorf("%w: the command must start with a GAM command, not an option", ErrRejected)
	}
	// The section is pinned through GAMCFGSECTION: `select` would defeat both
	// the pin and the credential isolation between projects.
	if first == "select" {
		return fmt.Errorf("%w: `select` is managed by webgam", ErrRejected)
	}
	// `config ... save` rewrites gam.cfg behind the editor's back.
	if first == "config" {
		for _, token := range argv[1:] {
			if strings.EqualFold(token, "save") {
				return fmt.Errorf("%w: `config save` is not allowed", ErrRejected)
			}
		}
	}
	if allowRaw {
		return nil
	}
	if !familiesAllowedInStrictMode[first] {
		return fmt.Errorf("%w: %q is outside the read-only allow-list", ErrRejected, argv[0])
	}
	for _, token := range argv[1:] {
		if destructiveVerbs[strings.ToLower(token)] {
			return fmt.Errorf("%w: %q is not allowed while GAM_ALLOW_RAW_COMMANDS is false", ErrRejected, token)
		}
	}
	return nil
}
