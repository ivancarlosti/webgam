package gam

import (
	"errors"
	"fmt"
	"strings"
)

// ErrBadCommand marks a command that will never be executed.
var ErrBadCommand = errors.New("gam: invalid command")

// ErrForbidden marks a command that is valid GAM but must never be proxied.
var ErrForbidden = errors.New("gam: command is not allowed")

// SplitCommand tokenises a command line the way a POSIX shell would, but
// without ever invoking a shell: quotes and backslashes group characters, no
// expansion, no substitution, no redirection.
func SplitCommand(input string) ([]string, error) {
	var (
		tokens  []string
		current strings.Builder
		state   byte // 0 = bare, '\'' = single, '"' = double
		started bool
	)
	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch state {
		case '\'':
			if r == '\'' {
				state = 0
				continue
			}
			current.WriteRune(r)
		case '"':
			switch r {
			case '"':
				state = 0
			case '\\':
				if i+1 < len(runes) {
					i++
					current.WriteRune(runes[i])
				}
			default:
				current.WriteRune(r)
			}
		default:
			switch r {
			case ' ', '\t', '\n', '\r':
				if started {
					tokens = append(tokens, current.String())
					current.Reset()
					started = false
				}
			case '\'':
				state = '\''
				started = true
			case '"':
				state = '"'
				started = true
			case '\\':
				if i+1 < len(runes) {
					i++
					current.WriteRune(runes[i])
					started = true
				}
			default:
				current.WriteRune(r)
				started = true
			}
		}
	}
	if state != 0 {
		return nil, fmt.Errorf("%w: unterminated quote", ErrBadCommand)
	}
	if started {
		tokens = append(tokens, current.String())
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("%w: the command is empty", ErrBadCommand)
	}
	for i, token := range tokens {
		if strings.Contains(token, "\x00") {
			return nil, fmt.Errorf("%w: null byte in argument %d", ErrBadCommand, i)
		}
	}
	return tokens, nil
}

// readOnlyCommands are the GAM verbs accepted when raw commands are disabled.
var readOnlyCommands = map[string]bool{
	"version": true, "print": true, "info": true, "show": true,
	"report": true, "reports": true, "check": true, "whatis": true,
	"oauthinfo": true,
}

// ValidateArgv rejects the argv webgam must never execute:
//
//   - `select`, because the section is pinned through GAMCFGSECTION and any
//     switch would escape the project;
//   - `config … save`, because GAM would overwrite the shared gam.cfg with a
//     single section and desynchronise every other project;
//   - control characters, empty arguments and a leading dash.
//
// When allowRaw is false only the read-only verbs above are accepted.
func ValidateArgv(argv []string, allowRaw bool) error {
	if len(argv) == 0 {
		return fmt.Errorf("%w: the command is empty", ErrBadCommand)
	}
	for i, arg := range argv {
		if arg == "" {
			return fmt.Errorf("%w: argument %d is empty", ErrBadCommand, i)
		}
		for _, r := range arg {
			if r < 0x20 || r == 0x7f {
				return fmt.Errorf("%w: control character in argument %d", ErrBadCommand, i)
			}
		}
	}
	switch argv[0] {
	case "select":
		return fmt.Errorf("%w: `select` is refused; the project section is pinned by GAMCFGSECTION", ErrForbidden)
	case "config":
		for _, arg := range argv[1:] {
			if arg == "save" {
				return fmt.Errorf("%w: `config save` would rewrite the shared gam.cfg", ErrForbidden)
			}
		}
	}
	if strings.HasPrefix(argv[0], "-") {
		return fmt.Errorf("%w: the first argument must be a GAM command", ErrBadCommand)
	}
	if !allowRaw && !readOnlyCommands[argv[0]] {
		return fmt.Errorf("%w: %q is not in the read-only allow-list", ErrForbidden, argv[0])
	}
	return nil
}
