package gam

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCfgPreservesCommentsAndOtherSections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gam.cfg")
	original := "# managed by webgam\n[DEFAULT]\nadmin_email = 'default@example.com'\n\n[acme]\nconfig_dir = '/old/acme'\ncustomer_id = 'C1'\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	cfg, err := LoadCfg(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := cfg.Set("acme", "config_dir", "/new/acme"); err != nil {
		t.Fatalf("set existing: %v", err)
	}
	if err := cfg.Set("acme", "no_browser", "true"); err != nil {
		t.Fatalf("set new key: %v", err)
	}
	if err := cfg.Set("beta", "config_dir", "/new/beta"); err != nil {
		t.Fatalf("set new section: %v", err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"# managed by webgam",
		"admin_email = 'default@example.com'",
		"config_dir = '/new/acme'",
		"customer_id = 'C1'",
		"no_browser = true",
		"[beta]",
		"config_dir = '/new/beta'",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("gam.cfg lost %q:\n%s", want, text)
		}
	}

	reloaded, err := LoadCfg(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if sections := reloaded.Sections(); len(sections) != 2 || sections[0] != "acme" || sections[1] != "beta" {
		t.Fatalf("unexpected sections: %v", sections)
	}
	if value, ok := reloaded.Get("acme", "config_dir"); !ok || value != "/new/acme" {
		t.Fatalf("unexpected acme config_dir: %q (ok=%v)", value, ok)
	}
}

func TestCfgRemoveSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gam.cfg")
	content := "[DEFAULT]\nno_browser = true\n\n[acme]\nconfig_dir = '/a'\n\n[beta]\nconfig_dir = '/b'\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := LoadCfg(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	cfg.RemoveSection("acme")
	if err := cfg.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	reloaded, err := LoadCfg(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.HasSection("acme") {
		t.Fatal("acme should be gone")
	}
	if !reloaded.HasSection("beta") || !reloaded.HasSection("DEFAULT") {
		t.Fatal("the other sections must survive")
	}
	if _, ok := reloaded.Get("beta", "config_dir"); !ok {
		t.Fatal("beta lost its keys")
	}
}

func TestCfgMissingFileIsEmpty(t *testing.T) {
	cfg, err := LoadCfg(filepath.Join(t.TempDir(), "absent.cfg"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cfg.Sections()) != 0 {
		t.Fatalf("expected no sections, got %v", cfg.Sections())
	}
	if err := cfg.Set("acme", "config_dir", "/tmp/acme"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(cfg.Path())
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("gam.cfg must be 0600, got %o", info.Mode().Perm())
	}
}

func TestFormatValue(t *testing.T) {
	cases := map[string]string{
		"true":         "true",
		"42":           "42",
		"/data/x":      "'/data/x'",
		"admin@x.test": "'admin@x.test'",
		"it's":         `"it's"`,
	}
	for input, want := range cases {
		if got := FormatValue(input); got != want {
			t.Errorf("FormatValue(%q) = %q, want %q", input, got, want)
		}
	}
}
