package config

import "testing"

// TestReaderSizeParsesByteBudgets covers GAM_RUN_OUTPUT_MAX_BYTES, which does
// not fit an int on a 32 bit build.
func TestReaderSizeParsesByteBudgets(t *testing.T) {
	t.Setenv("BUDGET", "268435456")
	r := &reader{}
	if got := r.size("BUDGET", 1, 0, 4<<30); got != 268435456 {
		t.Errorf("size = %d", got)
	}
	if len(r.problems) != 0 {
		t.Fatalf("unexpected problems: %v", r.problems)
	}

	t.Setenv("BUDGET", "0")
	if got := (&reader{}).size("BUDGET", 1, 0, 4<<30); got != 0 {
		t.Errorf("a zero budget must parse, got %d", got)
	}

	t.Setenv("BUDGET", "not-a-number")
	broken := &reader{}
	if got := broken.size("BUDGET", 7, 0, 4<<30); got != 7 {
		t.Errorf("a broken value must fall back to the default, got %d", got)
	}
	if len(broken.problems) != 1 {
		t.Errorf("the problem must be reported: %v", broken.problems)
	}

	t.Setenv("BUDGET", "999999999999")
	outOfRange := &reader{}
	if got := outOfRange.size("BUDGET", 7, 0, 4<<30); got != 7 {
		t.Errorf("an out of range value must fall back, got %d", got)
	}
	if len(outOfRange.problems) != 1 {
		t.Errorf("the problem must be reported: %v", outOfRange.problems)
	}
}
