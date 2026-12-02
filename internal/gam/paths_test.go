package gam

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newTestPaths builds a Paths rooted in a temporary folder.
func newTestPaths(t *testing.T) *Paths {
	t.Helper()
	paths, err := NewPaths(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewPaths: %v", err)
	}
	return paths
}

// TestRunPathsStayInsideTheMount pins the artifact layout: the id decides the
// folder, and nothing a caller sends can move it.
func TestRunPathsStayInsideTheMount(t *testing.T) {
	paths := newTestPaths(t)
	runDir := filepath.Join(paths.Root, "runs", "42")
	if got := paths.RunDir(42); got != runDir {
		t.Errorf("RunDir = %q, want %q", got, runDir)
	}
	cases := map[string]string{
		paths.RunStdoutPath(42): filepath.Join(runDir, "stdout.log"),
		paths.RunStderrPath(42): filepath.Join(runDir, "stderr.log"),
		paths.RunEventsPath(42): filepath.Join(runDir, "events.jsonl"),
		paths.RunTempDir(42):    filepath.Join(runDir, "tmp"),
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if !paths.Contains(got) {
			t.Errorf("%q must stay inside %q", got, paths.Root)
		}
	}
}

// TestEnsureRunDirCreatesTheArtifactFolders checks the modes and that the paths
// are usable immediately.
func TestEnsureRunDirCreatesTheArtifactFolders(t *testing.T) {
	paths := newTestPaths(t)
	if err := paths.EnsureRunDir(7); err != nil {
		t.Fatalf("EnsureRunDir: %v", err)
	}
	for _, dir := range []string{paths.RunDir(7), paths.RunTempDir(7)} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", dir)
		}
		if mode := info.Mode().Perm(); mode != 0o750 {
			t.Errorf("%s has mode %o, want 750", dir, mode)
		}
	}
}

// TestEnsureBaseCreatesTheRunsFolder keeps the artifact root created at start-up.
func TestEnsureBaseCreatesTheRunsFolder(t *testing.T) {
	paths := newTestPaths(t)
	if err := paths.EnsureBase(); err != nil {
		t.Fatalf("EnsureBase: %v", err)
	}
	if info, err := os.Stat(paths.RunsDir()); err != nil || !info.IsDir() {
		t.Fatalf("the runs folder was not created: %v", err)
	}
}

// TestGamEnvUsesTheRunTempDir makes sure a per-run scratch folder actually wins:
// the parent TMPDIR is dropped instead of being passed twice.
func TestGamEnvUsesTheRunTempDir(t *testing.T) {
	paths := newTestPaths(t)
	t.Setenv("TMPDIR", "/var/tmp/parent")
	t.Setenv("HOME", "/home/parent")
	runTemp := paths.RunTempDir(7)
	env := paths.GamEnv(EnvOptions{Section: "acme", TempDir: runTemp})

	values := map[string][]string{}
	for _, entry := range env {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			continue
		}
		values[name] = append(values[name], value)
	}
	if got := values["TMPDIR"]; len(got) != 1 || got[0] != runTemp {
		t.Errorf("TMPDIR = %v, want exactly [%s]", got, runTemp)
	}
	if got := values["HOME"]; len(got) != 1 || got[0] != paths.Root {
		t.Errorf("HOME = %v, want exactly [%s]", got, paths.Root)
	}
	if got := values["GAMCFGDIR"]; len(got) != 1 || got[0] != paths.Root {
		t.Errorf("GAMCFGDIR = %v", got)
	}
	if got := values["GAMCFGSECTION"]; len(got) != 1 || got[0] != "acme" {
		t.Errorf("GAMCFGSECTION = %v", got)
	}
}

// TestGamEnvFallsBackToTheSharedTempDir covers the runs without an artifact.
func TestGamEnvFallsBackToTheSharedTempDir(t *testing.T) {
	paths := newTestPaths(t)
	t.Setenv("TMPDIR", "/var/tmp/parent")
	env := paths.GamEnv(EnvOptions{})
	found := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, "TMPDIR=") {
			found = strings.TrimPrefix(entry, "TMPDIR=")
		}
	}
	if found != paths.TempDir() {
		t.Errorf("TMPDIR = %q, want %q", found, paths.TempDir())
	}
}
