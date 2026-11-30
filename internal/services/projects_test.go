package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ivancarlosti/webgam/internal/gam"
)

func TestProjectLifecycle(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	ctx := context.Background()

	project := env.createProject(t, "acme")

	cfg, err := gam.LoadCfg(env.Paths.ConfigFile())
	if err != nil {
		t.Fatalf("load gam.cfg: %v", err)
	}
	if !cfg.HasSection("acme") {
		t.Fatal("the section was not written")
	}
	for key, want := range map[string]string{
		"config_dir":        env.Paths.ProjectConfigDir("acme"),
		"oauth2file":        filepath.Join(env.Paths.ProjectConfigDir("acme"), "oauth2.txt"),
		"oauth2servicefile": filepath.Join(env.Paths.ProjectConfigDir("acme"), "oauth2service.json"),
		"admin_email":       "admin@acme.example.com",
		"no_browser":        "true",
	} {
		if got, ok := cfg.Get("acme", key); !ok || got != want {
			t.Errorf("gam.cfg [acme] %s = %q (ok=%v), want %q", key, got, ok, want)
		}
	}
	if project.ConfigDir != env.Paths.ProjectConfigDir("acme") {
		t.Fatalf("project config_dir = %q", project.ConfigDir)
	}

	if _, err := env.Projects.Create(ctx, ProjectInput{Slug: "acme", Name: "dup"}, "tester", "127.0.0.1"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate slug should conflict, got %v", err)
	}

	rows, err := env.Projects.List(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatalf("list: %v (%d rows)", err, len(rows))
	}
	if !rows[0].SectionExists {
		t.Fatal("section_exists should be true")
	}

	updated, err := env.Projects.Update(ctx, "acme", ProjectInput{
		Name: "Acme", Domain: "acme.test", CustomerID: "my_customer",
		AdminEmail: "admin@acme.test", AuthMode: "service_account",
	}, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.AdminEmail != "admin@acme.test" || updated.AuthMode != "service_account" {
		t.Fatalf("update not applied: %+v", updated.Project)
	}
	cfg, _ = gam.LoadCfg(env.Paths.ConfigFile())
	if value, _ := cfg.Get("acme", "admin_email"); value != "admin@acme.test" {
		t.Fatalf("gam.cfg not updated: %q", value)
	}

	if _, err := env.Projects.Verify(ctx, "acme", "tester", "127.0.0.1"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	result, err := env.Projects.Verify(ctx, "acme", "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !result.OK || result.Version != "7.53.01" || result.Section != "acme" {
		t.Fatalf("unexpected verify result: %+v", result)
	}
	if result.Status != "ok" {
		t.Fatalf("unexpected verify status: %q", result.Status)
	}

	if err := env.Projects.Delete(ctx, "acme", "tester", "127.0.0.1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	cfg, _ = gam.LoadCfg(env.Paths.ConfigFile())
	if cfg.HasSection("acme") {
		t.Fatal("the section was not removed")
	}
	if _, err := env.Projects.BySlug(ctx, "acme"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted project should be gone, got %v", err)
	}
}

func TestProjectValidation(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	cases := []ProjectInput{
		{Slug: "1bad", Name: "x"},
		{Slug: "default", Name: "x"},
		{Slug: "ok", Name: ""},
		{Slug: "ok", Name: "x", Domain: "not a domain"},
		{Slug: "ok", Name: "x", AdminEmail: "nope"},
	}
	for _, input := range cases {
		if _, err := env.Projects.Create(context.Background(), input, "tester", "127.0.0.1"); err == nil {
			t.Errorf("input %+v should be rejected", input)
		}
	}
}

func TestImportSections(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	ctx := context.Background()

	content := "[DEFAULT]\nno_browser = true\n\n[legacy]\nconfig_dir = '/srv/gam/legacy'\nadmin_email = 'Admin@Legacy.test'\n"
	if err := os.WriteFile(env.Paths.ConfigFile(), []byte(content), 0o600); err != nil {
		t.Fatalf("write gam.cfg: %v", err)
	}
	rows, err := env.Projects.ImportSections(ctx, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(rows) != 1 || rows[0].Slug != "legacy" {
		t.Fatalf("unexpected import result: %+v", rows)
	}
	if rows[0].ConfigDir != "/srv/gam/legacy" {
		t.Fatalf("config_dir not adopted: %q", rows[0].ConfigDir)
	}
	if rows[0].AdminEmail != "admin@legacy.test" {
		t.Fatalf("admin_email not normalised: %q", rows[0].AdminEmail)
	}
	again, err := env.Projects.ImportSections(ctx, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if len(again) != 1 {
		t.Fatalf("import is not idempotent: %d rows", len(again))
	}
}

func TestVerifyWithoutBinary(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	project := env.createProject(t, "acme")
	env.Projects.resolve = func() (string, error) { return "", errors.New("gam: no executable found") }
	result, err := env.Projects.Verify(context.Background(), project.Slug, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("verify should report rather than fail: %v", err)
	}
	if result.OK || result.Status != "error" {
		t.Fatalf("unexpected result: %+v", result)
	}
	view, _ := env.Projects.View(context.Background(), project.Slug)
	if view.LastVerifyStatus != "error" {
		t.Fatalf("last_verify_status = %q", view.LastVerifyStatus)
	}
}
