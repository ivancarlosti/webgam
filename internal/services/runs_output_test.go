package services

import (
	"io"
	"os"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
)

// TestParseOutputStreamAcceptsOnlyTheTwoStreams keeps the value away from the
// filesystem.
func TestParseOutputStreamAcceptsOnlyTheTwoStreams(t *testing.T) {
	cases := map[string]OutputStream{
		"stdout":   OutputStreamStdout,
		"STDOUT":   OutputStreamStdout,
		"stderr":   OutputStreamStderr,
		" Stderr ": OutputStreamStderr,
	}
	for raw, want := range cases {
		got, err := ParseOutputStream(raw)
		if err != nil {
			t.Fatalf("ParseOutputStream(%q): %v", raw, err)
		}
		if got != want {
			t.Errorf("ParseOutputStream(%q) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{"", "..", "../gam.cfg", "events", "process"} {
		if _, err := ParseOutputStream(raw); err == nil {
			t.Errorf("ParseOutputStream(%q) must be rejected", raw)
		}
	}
}

// TestOpenOutputPrefersTheArtifact covers the R2 path: the file wins when it
// exists, and the headers carry what the caller needs.
func TestOpenOutputPrefersTheArtifact(t *testing.T) {
	paths, err := gam.NewPaths(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewPaths: %v", err)
	}
	if err := paths.EnsureRunDir(3); err != nil {
		t.Fatalf("EnsureRunDir: %v", err)
	}
	if err := os.WriteFile(paths.RunStdoutPath(3), []byte("whole export\n"), 0o640); err != nil {
		t.Fatalf("write: %v", err)
	}
	finished := time.Now().UTC()
	view := &RunView{ID: 3, Stdout: "truncated", OutputComplete: true, FinishedAt: &finished}

	out, err := openOutput(paths, view, OutputStreamStdout)
	if err != nil {
		t.Fatalf("openOutput: %v", err)
	}
	defer out.Close()
	if !out.FromArtifact || !out.Complete {
		t.Errorf("FromArtifact = %v, Complete = %v, want true/true", out.FromArtifact, out.Complete)
	}
	if out.Size != 13 {
		t.Errorf("Size = %d, want 13", out.Size)
	}
	if out.Name != "run-3-stdout.log" {
		t.Errorf("Name = %q", out.Name)
	}
	if !out.ModTime.Equal(finished) {
		t.Errorf("ModTime = %s, want the finish time %s", out.ModTime, finished)
	}
	body, err := io.ReadAll(out.Reader)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(body) != "whole export\n" {
		t.Errorf("body = %q", body)
	}
}

// TestOpenOutputFallsBackToTheTranscript covers the runs that predate the
// artifacts: the endpoint keeps answering instead of returning a 404.
func TestOpenOutputFallsBackToTheTranscript(t *testing.T) {
	paths, err := gam.NewPaths(t.TempDir(), "")
	if err != nil {
		t.Fatalf("NewPaths: %v", err)
	}
	view := &RunView{ID: 4, Stdout: "kept in the row\n", Stderr: "boom\n", CreatedAt: time.Now().UTC()}

	out, err := openOutput(paths, view, OutputStreamStderr)
	if err != nil {
		t.Fatalf("openOutput: %v", err)
	}
	defer out.Close()
	if out.FromArtifact {
		t.Error("there is no artifact for this run")
	}
	if out.Complete {
		t.Error("a transcript from the ring buffer is not complete")
	}
	body, err := io.ReadAll(out.Reader)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(body) != "boom\n" {
		t.Errorf("body = %q", body)
	}
	if out.Name != "run-4-stderr.log" {
		t.Errorf("Name = %q", out.Name)
	}
}

// TestOutputCloseWithoutAFileIsSafe covers the fallback that has no handle.
func TestOutputCloseWithoutAFileIsSafe(t *testing.T) {
	if err := (*Output)(nil).Close(); err != nil {
		t.Errorf("nil Close = %v", err)
	}
	if err := (&Output{}).Close(); err != nil {
		t.Errorf("Close without a handle = %v", err)
	}
}
