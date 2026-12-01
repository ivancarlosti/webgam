package gam

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleCfg = `; managed by GAM, do not delete
[DEFAULT]
no_browser = false
no_update_check = true

; the acme project
[acme]
config_dir = /data/gam/projects/acme
admin_email = admin@acme.example
`

func loadSample(t *testing.T) (*Cfg, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gam.cfg")
	if err := os.WriteFile(path, []byte(sampleCfg), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := LoadCfg(path)
	if err != nil {
		t.Fatalf("LoadCfg: %v", err)
	}
	return cfg, path
}

func TestCfgReadsSectionsAndValues(t *testing.T) {
	cfg, _ := loadSample(t)
	if got := cfg.Sections(); len(got) != 2 || got[0] != "DEFAULT" || got[1] != "acme" {
		t.Fatalf("Sections() = %v", got)
	}
	if !cfg.HasSection("ACME") {
		t.Error("sections are case-insensitive")
	}
	value, ok := cfg.Get("acme", "config_dir")
	if !ok || value != "/data/gam/projects/acme" {
		t.Errorf("Get(config_dir) = %q, %v", value, ok)
	}
	if _, ok := cfg.Get("acme", "missing"); ok {
		t.Error("an unknown key must not be found")
	}
	if _, ok := cfg.Get("nope", "config_dir"); ok {
		t.Error("an unknown section must not be found")
	}
}

func TestCfgSetKeepsCommentsAndOrder(t *testing.T) {
	cfg, path := loadSample(t)
	if err := cfg.Set("DEFAULT", "no_browser", "true"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := cfg.Set("acme", "config_dir", "projects/acme"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := cfg.Set("acme", "customer_id", "C01abcd2e"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := cfg.Set("beta", "config_dir", "projects/beta"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	text := string(data)
	for _, needle := range []string{
		"; managed by GAM, do not delete",
		"; the acme project",
		"no_browser = true",
		"config_dir = projects/acme",
		"customer_id = C01abcd2e",
		"[beta]",
	} {
		if !strings.Contains(text, needle) {
			t.Errorf("saved file does not contain %q:\n%s", needle, text)
		}
	}
	if strings.Contains(text, "no_browser = false") {
		t.Errorf("the old value survived:\n%s", text)
	}
	if cfg.Dirty() {
		t.Error("Save must clear the dirty flag")
	}
}

func TestCfgMissingFileIsEmpty(t *testing.T) {
	cfg, err := LoadCfg(filepath.Join(t.TempDir(), "gam.cfg"))
	if err != nil {
		t.Fatalf("LoadCfg: %v", err)
	}
	if cfg.Exists() || len(cfg.Sections()) != 0 {
		t.Fatal("a missing file must load as an empty document")
	}
	if err := cfg.Set("acme", "config_dir", "projects/acme"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !cfg.Exists() {
		t.Fatal("Save must create the file")
	}
	info, err := os.Stat(cfg.Path())
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("gam.cfg mode = %o, want 600", mode)
	}
}

func TestCfgRejectsUnsafeInput(t *testing.T) {
	cfg, _ := loadSample(t)
	cases := map[string]func() error{
		"line break":    func() error { return cfg.Set("acme", "name", "a\nb") },
		"empty section": func() error { return cfg.Set("", "k", "v") },
		"bad key":       func() error { return cfg.Set("acme", "a b", "v") },
	}
	for name, call := range cases {
		if err := call(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSplitAssignmentHandlesComments(t *testing.T) {
	if _, _, ok := splitAssignment("; config_dir = /x"); ok {
		t.Error("a comment must not be read as an assignment")
	}
	key, value, ok := splitAssignment("  config_dir : /x/y  ")
	if !ok || key != "config_dir" || value != "/x/y" {
		t.Errorf("splitAssignment = %q, %q, %v", key, value, ok)
	}
	if _, ok := parseHeader("[acme]"); !ok {
		t.Error("parseHeader must accept [acme]")
	}
	if _, ok := parseHeader("[not closed"); ok {
		t.Error("parseHeader must reject an unterminated header")
	}
}
