package models

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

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
