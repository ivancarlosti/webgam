package gam

import "testing"

func TestRequiresRaw(t *testing.T) {
	cases := []struct {
		argv []string
		want bool
	}{
		{[]string{"info", "domain"}, false},
		{[]string{"user", "jane@example.com", "show", "calendars"}, false},
		{[]string{"user", "jane@example.com", "show", "delegates"}, false},
		{[]string{"print", "shareddrives"}, false},
		{[]string{"user", "jane@example.com", "delegate", "to", "boss@example.com"}, true},
		{[]string{"user", "jane@example.com", "delete", "groups"}, true},
		{[]string{"create", "shareddrive", "Archive", "returnidonly"}, true},
		// `select` is refused in both modes: it is not a raw-mode question.
		{[]string{"select", "acme"}, false},
	}
	for _, testCase := range cases {
		if got := RequiresRaw(testCase.argv); got != testCase.want {
			t.Errorf("RequiresRaw(%v) = %v, want %v", testCase.argv, got, testCase.want)
		}
	}
}
