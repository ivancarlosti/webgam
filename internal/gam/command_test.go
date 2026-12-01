package gam

import (
	"errors"
	"strings"
	"testing"
)

func TestSplitHandlesQuoting(t *testing.T) {
	cases := map[string][]string{
		"print users":                        {"print", "users"},
		`print users "primary email"`:        {"print", "users", "primary email"},
		`print 'a b' c`:                      {"print", "a b", "c"},
		`print users "name with \"quotes\""`: {"print", "users", `name with "quotes"`},
		`  print   users  `:                  {"print", "users"},
		`print users "two  spaces"`:          {"print", "users", "two  spaces"},
	}
	for line, want := range cases {
		got, err := Split(line)
		if err != nil {
			t.Fatalf("Split(%q): %v", line, err)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("Split(%q) = %v, want %v", line, got, want)
		}
	}
	if _, err := Split(`print "unbalanced`); err == nil {
		t.Error("unbalanced quotes must be rejected")
	}
}

func TestJoinRoundTrips(t *testing.T) {
	argv := []string{"print", "users", "primary email"}
	back, err := Split(Join(argv))
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if strings.Join(back, "|") != strings.Join(argv, "|") {
		t.Errorf("round trip = %v, want %v", back, argv)
	}
}

func TestValidateRejectsDangerousCommands(t *testing.T) {
	cases := [][]string{
		{},
		{"select", "other", "verify"},
		{"config", "no_browser", "true", "save"},
		{"--config", "/tmp/evil.cfg", "print", "users"},
		{"print", "users\x00"},
		{"print", "users\nrm -rf /"},
		{strings.Repeat("a", 2000)},
	}
	for _, argv := range cases {
		if err := Validate(argv, true); err == nil {
			t.Errorf("Validate(%q) must fail", argv)
		}
	}
}

func TestValidateAcceptsNormalCommands(t *testing.T) {
	for _, argv := range [][]string{
		{"print", "users", "fields", "primaryEmail"},
		{"version"},
		{"oauth", "info"},
		{"user", "someone@example.com", "show", "profile"},
	} {
		if err := Validate(argv, true); err != nil {
			t.Errorf("Validate(%q) = %v", argv, err)
		}
	}
}

func TestValidateStrictMode(t *testing.T) {
	if err := Validate([]string{"print", "users"}, false); err != nil {
		t.Errorf("a read-only command must pass: %v", err)
	}
	if err := Validate([]string{"user", "a@b.c", "delete", "true"}, false); err == nil {
		t.Error("a destructive verb must be refused in strict mode")
	}
	if err := Validate([]string{"unknowncmd"}, false); err == nil {
		t.Error("a command outside the allow-list must be refused in strict mode")
	}
}

func TestValidateWrapsErrRejected(t *testing.T) {
	err := Validate(nil, true)
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("expected ErrRejected, got %v", err)
	}
}
