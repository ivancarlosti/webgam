package services

import (
	"strings"
	"testing"
)

func TestActionValuesDerivesAndValidates(t *testing.T) {
	action, ok := actionByID("inspect-user")
	if !ok {
		t.Fatal("inspect-user is missing from the catalog")
	}
	values, err := actionValues(action, map[string]string{"user": "  Jane.Doe@Example.com "})
	if err != nil {
		t.Fatalf("actionValues: %v", err)
	}
	if values["user"] != "Jane.Doe@Example.com" {
		t.Errorf("the value was not trimmed: %q", values["user"])
	}
	if values["user.local"] != "Jane.Doe" || values["user.domain"] != "Example.com" {
		t.Errorf("derived values = %q / %q", values["user.local"], values["user.domain"])
	}
	if values["stamp"] == "" {
		t.Error("the stamp must be set")
	}

	cases := map[string]map[string]string{
		"missing required": {},
		"unknown param":    {"user": "jane@example.com", "extra": "x"},
		"not an email":     {"user": "jane"},
		"option injection": {"user": "-user@example.com"},
		"control char":     {"user": "jane@example.com\n--admin"},
		"too long":         {"user": strings.Repeat("a", 190) + "@example.com"},
	}
	for name, params := range cases {
		if _, err := actionValues(action, params); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// TestActionValuesUserAndGroupKinds pins the picker kinds to the same address
// validation as a plain email: the UI suggests values, the server still proves
// each one is an address.
func TestActionValuesUserAndGroupKinds(t *testing.T) {
	action, ok := actionByID("add-user-to-group")
	if !ok {
		t.Fatal("add-user-to-group is missing from the catalog")
	}
	values, err := actionValues(action, map[string]string{
		"user": "jane@example.com", "group": "team@example.com",
	})
	if err != nil {
		t.Fatalf("actionValues: %v", err)
	}
	if values["user"] != "jane@example.com" || values["group"] != "team@example.com" {
		t.Errorf("values = %q / %q", values["user"], values["group"])
	}
	bad := []map[string]string{
		{"user": "jane", "group": "team@example.com"},
		{"user": "jane@example.com", "group": "team"},
		{"user": "jane@example.com", "group": "-team@example.com"},
	}
	for _, params := range bad {
		if _, err := actionValues(action, params); err == nil {
			t.Errorf("%v: expected an error", params)
		}
	}
}

func TestActionValuesKinds(t *testing.T) {
	drive, ok := actionByID("move-drive-shared")
	if !ok {
		t.Fatal("move-drive-shared is missing")
	}
	if _, err := actionValues(drive, map[string]string{
		"user": "jane@example.com", "shared_drive": "not a drive id",
	}); err == nil {
		t.Error("a shared drive id with spaces must be refused")
	}
	values, err := actionValues(drive, map[string]string{
		"user": "jane@example.com", "shared_drive": "0AJAbc123",
	})
	if err != nil {
		t.Fatalf("actionValues: %v", err)
	}
	if values["shared_drive"] != "0AJAbc123" {
		t.Errorf("shared_drive = %q", values["shared_drive"])
	}

	calendar, ok := actionByID("transfer-calendars")
	if !ok {
		t.Fatal("transfer-calendars is missing")
	}
	if _, err := actionValues(calendar, map[string]string{
		"user": "jane@example.com", "target": "boss@example.com", "calendar": "a b",
	}); err == nil {
		t.Error("a calendar id with a space must be refused")
	}
	if _, err := actionValues(calendar, map[string]string{
		"user": "jane@example.com", "target": "boss@example.com",
		"calendar": "abc123@group.calendar.google.com",
	}); err != nil {
		t.Errorf("a real calendar id must be accepted: %v", err)
	}
}

func TestRenderArgv(t *testing.T) {
	values := map[string]string{
		"user":        "jane@example.com",
		"group":       "team@example.com",
		"user.local":  "jane",
		"user.domain": "example.com",
	}
	argv, err := renderArgv([]string{"update", "group", "{{group}}", "add", "member", "{{user}}"}, values, nil)
	if err != nil {
		t.Fatalf("renderArgv: %v", err)
	}
	want := []string{"update", "group", "team@example.com", "add", "member", "jane@example.com"}
	if strings.Join(argv, " ") != strings.Join(want, " ") {
		t.Errorf("renderArgv = %v", argv)
	}

	argv, err = renderArgv([]string{"drivefilename", "Archive {{user.local}} ({{user.domain}})"}, values, nil)
	if err != nil {
		t.Fatalf("renderArgv: %v", err)
	}
	if argv[1] != "Archive jane (example.com)" {
		t.Errorf("renderArgv = %q", argv[1])
	}

	if _, err := renderArgv([]string{"user", "{{nobody}}"}, values, nil); err == nil {
		t.Error("an unknown placeholder must be refused")
	}
	if _, err := renderArgv([]string{"{{captured.drive_id}}"}, values, nil); err == nil {
		t.Error("a capture that the recipe never declares must be refused")
	}
	argv, err = renderArgv([]string{"shareddriveparentid", "{{captured.drive_id}}"}, values,
		map[string]bool{"drive_id": true})
	if err != nil {
		t.Fatalf("renderArgv: %v", err)
	}
	if argv[1] != "{{captured.drive_id}}" {
		t.Errorf("the capture placeholder must be left for the runner: %q", argv[1])
	}
}

func TestSplitEmail(t *testing.T) {
	cases := map[string][2]string{
		"jane@example.com":     {"jane", "example.com"},
		"jane.doe@example.com": {"jane.doe", "example.com"},
		"jane":                 {"", ""},
		"@example.com":         {"", ""},
		"jane@":                {"", ""},
	}
	for input, want := range cases {
		local, domain := splitEmail(input)
		if local != want[0] || domain != want[1] {
			t.Errorf("splitEmail(%q) = %q, %q", input, local, domain)
		}
	}
}
