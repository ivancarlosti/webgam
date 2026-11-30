package gam

import (
	"errors"
	"reflect"
	"testing"
)

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{"simple", "print users", []string{"print", "users"}},
		{"extra spaces", "  print   users  ", []string{"print", "users"}},
		{"single quotes", "print users query 'orgUnitPath=/Sales Team'", []string{"print", "users", "query", "orgUnitPath=/Sales Team"}},
		{"double quotes", `update user "a b@example.com" aliases "x@example.com"`, []string{"update", "user", "a b@example.com", "aliases", "x@example.com"}},
		{"escaped space", `print users query org\ unit`, []string{"print", "users", "query", "org unit"}},
		{"double quote escape", `user 'a"b'`, []string{"user", `a"b`}},
		{"empty quoted token", `print ""`, []string{"print", ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SplitCommand(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SplitCommand(%q) = %#v, want %#v", tc.input, got, tc.want)
			}
		})
	}
}

func TestSplitCommandErrors(t *testing.T) {
	for _, input := range []string{"", "   ", "print 'unterminated", `print "unterminated`} {
		if _, err := SplitCommand(input); err == nil {
			t.Errorf("SplitCommand(%q) should fail", input)
		}
	}
}

func TestValidateArgv(t *testing.T) {
	if err := ValidateArgv([]string{"print", "users"}, true); err != nil {
		t.Fatalf("print users should be allowed: %v", err)
	}
	if err := ValidateArgv([]string{"select", "other"}, true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("select must be forbidden, got %v", err)
	}
	if err := ValidateArgv([]string{"config", "save"}, true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("config save must be forbidden, got %v", err)
	}
	if err := ValidateArgv([]string{"config", "nosave"}, true); err != nil {
		t.Fatalf("config nosave should be allowed: %v", err)
	}
	if err := ValidateArgv([]string{""}, true); !errors.Is(err, ErrBadCommand) {
		t.Fatalf("empty argument must be rejected, got %v", err)
	}
	if err := ValidateArgv([]string{"print", "users\nrm"}, true); !errors.Is(err, ErrBadCommand) {
		t.Fatalf("control characters must be rejected, got %v", err)
	}
	if err := ValidateArgv([]string{"-x"}, true); !errors.Is(err, ErrBadCommand) {
		t.Fatalf("a leading dash must be rejected, got %v", err)
	}
	if err := ValidateArgv([]string{"print", "users"}, false); err != nil {
		t.Fatalf("print must be allowed in read-only mode: %v", err)
	}
	if err := ValidateArgv([]string{"update", "user"}, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("update must be forbidden in read-only mode, got %v", err)
	}
}

func TestNormalizeOutput(t *testing.T) {
	input := "\x1b[31mred\x1b[0m\r\nline2\rline3\x00"
	want := "red\nline2\nline3"
	if got := NormalizeOutput(input); got != want {
		t.Fatalf("NormalizeOutput = %q, want %q", got, want)
	}
}
