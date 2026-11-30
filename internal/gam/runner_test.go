package gam

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestPaths(t *testing.T) *Paths {
	t.Helper()
	paths, err := NewPaths(filepath.Join(t.TempDir(), "data"), "/bin/true")
	if err != nil {
		t.Fatalf("paths: %v", err)
	}
	if err := paths.EnsureBase(); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	return paths
}

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-gam.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return path
}

type collector struct {
	mu     sync.Mutex
	stdout strings.Builder
	stderr strings.Builder
}

func (c *collector) sink(stream, chunk string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if stream == "stderr" {
		c.stderr.WriteString(chunk)
		return
	}
	c.stdout.WriteString(chunk)
}

func (c *collector) text() (string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stdout.String(), c.stderr.String()
}

func TestRunnerCapturesBothStreams(t *testing.T) {
	paths := newTestPaths(t)
	script := writeScript(t, `echo "out line"; echo "err line" >&2; exit 0`)
	var out collector
	proc, err := Start(context.Background(), ExecOptions{
		Bin: script, Argv: nil, Dir: paths.TmpDir(), Env: paths.GamEnv(EnvOptions{}), OnChunk: out.sink,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	code, waitErr := proc.Wait()
	if code != 0 || waitErr != nil {
		t.Fatalf("unexpected exit: %d %v", code, waitErr)
	}
	stdout, stderr := out.text()
	if !strings.Contains(stdout, "out line") {
		t.Fatalf("stdout missing the line: %q", stdout)
	}
	if !strings.Contains(stderr, "err line") {
		t.Fatalf("stderr missing the line: %q", stderr)
	}
	if strings.Contains(stdout, "err line") {
		t.Fatalf("stderr leaked into stdout: %q", stdout)
	}
}

func TestRunnerExitCode(t *testing.T) {
	paths := newTestPaths(t)
	var out collector
	proc, err := Start(context.Background(), ExecOptions{
		Bin: "/bin/sh", Argv: []string{"-c", "exit 7"}, Dir: paths.TmpDir(),
		Env: paths.GamEnv(EnvOptions{}), OnChunk: out.sink,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if code, _ := proc.Wait(); code != 7 {
		t.Fatalf("exit code = %d, want 7", code)
	}
}

func TestRunnerInteractiveInput(t *testing.T) {
	paths := newTestPaths(t)
	script := writeScript(t, `printf "code: "; read line; echo "got:$line"`)
	var out collector
	proc, err := Start(context.Background(), ExecOptions{
		Bin: script, Dir: paths.TmpDir(), Env: paths.GamEnv(EnvOptions{}),
		Interactive: true, OnChunk: out.sink,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		stdout, _ := out.text()
		if strings.Contains(stdout, "code:") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := proc.WriteLine("123456"); err != nil {
		t.Fatalf("write: %v", err)
	}
	code, _ := proc.Wait()
	if code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	stdout, _ := out.text()
	if !strings.Contains(stdout, "got:123456") {
		t.Fatalf("input was not delivered: %q", stdout)
	}
}

func TestRunnerCancelKillsTheGroup(t *testing.T) {
	paths := newTestPaths(t)
	script := writeScript(t, `sleep 30`)
	ctx, cancel := context.WithCancel(context.Background())
	proc, err := Start(ctx, ExecOptions{
		Bin: script, Dir: paths.TmpDir(), Env: paths.GamEnv(EnvOptions{}),
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	cancel()

	done := make(chan int, 1)
	go func() {
		code, _ := proc.Wait()
		done <- code
	}()
	select {
	case code := <-done:
		if code == 0 {
			t.Fatalf("a cancelled process must not exit 0")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the process group was not killed")
	}
}

func TestRunnerTimeout(t *testing.T) {
	paths := newTestPaths(t)
	script := writeScript(t, `sleep 30`)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	proc, err := Start(ctx, ExecOptions{Bin: script, Dir: paths.TmpDir(), Env: paths.GamEnv(EnvOptions{})})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	code, _ := proc.Wait()
	if code == 0 {
		t.Fatal("a timed out process must not exit 0")
	}
	if ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("expected a deadline, got %v", ctx.Err())
	}
}

func TestGamEnvIsPinnedToSection(t *testing.T) {
	paths := newTestPaths(t)
	env := paths.GamEnv(EnvOptions{Section: "acme", ConfigDir: paths.ProjectConfigDir("acme")})
	joined := strings.Join(env, "\n")
	for _, want := range []string{
		"GAMCFGDIR=" + paths.Root,
		"GAMCFGSECTION=acme",
		"GAMUSERCONFIGDIR=" + paths.ProjectConfigDir("acme"),
		"OAUTHFILE=" + filepath.Join(paths.ProjectConfigDir("acme"), "oauth2.txt"),
		"OAUTHSERVICEFILE=" + filepath.Join(paths.ProjectConfigDir("acme"), "oauth2service.json"),
		"PYTHONUNBUFFERED=1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("environment is missing %q", want)
		}
	}
}

func TestWriteLineRejectsMultiline(t *testing.T) {
	paths := newTestPaths(t)
	proc, err := Start(context.Background(), ExecOptions{
		Bin: "/bin/sh", Argv: []string{"-c", "sleep 2"}, Dir: paths.TmpDir(), Env: paths.GamEnv(EnvOptions{}),
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer proc.Stop()
	if err := proc.WriteLine("a\nb"); err == nil {
		t.Fatal("multiline input must be rejected")
	}
	if _, err := proc.Wait(); err != nil {
		t.Fatalf("wait: %v", err)
	}
}
