package models

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

// TestBatchTableNames pins the physical names the services and the migration
// depend on.
func TestBatchTableNames(t *testing.T) {
	parsed, err := schema.Parse(&Batch{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("schema.Parse: %v", err)
	}
	if parsed.Table != "batches" {
		t.Errorf("Batch maps to %q, want batches", parsed.Table)
	}
	for field, column := range map[string]string{
		"ProjectSlug":    "project_slug",
		"TimeoutSeconds": "timeout_seconds",
		"MaxOutputBytes": "max_output_bytes",
		"StopOnError":    "stop_on_error",
	} {
		found := parsed.LookUpField(field)
		if found == nil {
			t.Fatalf("%s is missing from the schema", field)
		}
		if found.DBName != column {
			t.Errorf("%s maps to %q, want %q", field, found.DBName, column)
		}
	}

	items, err := schema.Parse(&BatchItem{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("schema.Parse: %v", err)
	}
	if items.Table != "batch_items" {
		t.Errorf("BatchItem maps to %q, want batch_items", items.Table)
	}
	for field, column := range map[string]string{
		"BatchID":  "batch_id",
		"ArgvJSON": "argv_json",
		"RunID":    "run_id",
		"Attempts": "attempts",
	} {
		found := items.LookUpField(field)
		if found == nil {
			t.Fatalf("%s is missing from the schema", field)
		}
		if found.DBName != column {
			t.Errorf("%s maps to %q, want %q", field, found.DBName, column)
		}
	}
}

// TestRunProgressColumns pins the columns the services address by name in the
// update of a settled run.
func TestRunProgressColumns(t *testing.T) {
	parsed, err := schema.Parse(&Run{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("schema.Parse: %v", err)
	}
	for field, column := range map[string]string{
		"OutputTruncated": "output_truncated",
		"OutputComplete":  "output_complete",
		"BytesStdout":     "bytes_stdout",
		"LinesStderr":     "lines_stderr",
		"LastOutputAt":    "last_output_at",
		"TimeoutSeconds":  "timeout_seconds",
		"MaxOutputBytes":  "max_output_bytes",
		"BatchID":         "batch_id",
	} {
		found := parsed.LookUpField(field)
		if found == nil {
			t.Fatalf("%s is missing from the schema", field)
		}
		if found.DBName != column {
			t.Errorf("%s maps to %q, want %q", field, found.DBName, column)
		}
	}
}

// TestAPITokenColumnNames pins the physical names the services address in SQL.
// GORM would split AllowedCIDRs into allowed_c_id_rs, so the tag has to be
// explicit and the startup migration depends on it.
func TestAPITokenColumnNames(t *testing.T) {
	parsed, err := schema.Parse(&APIToken{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("schema.Parse: %v", err)
	}
	want := map[string]string{
		"AllowedCIDRs": "allowed_cidrs",
		"Labels":       "labels",
		"RevokedAt":    "revoked_at",
	}
	for field, column := range want {
		f := parsed.LookUpField(field)
		if f == nil {
			t.Fatalf("%s is missing from the schema", field)
		}
		if f.DBName != column {
			t.Errorf("%s maps to %q, want %q", field, f.DBName, column)
		}
	}
}
