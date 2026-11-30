package gam

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

func (u *Updater) smokeTest(ctx context.Context, binary string) error {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	var mu sync.Mutex
	var output strings.Builder
	proc, err := Start(ctx, ExecOptions{
		Bin:  binary,
		Argv: []string{"version"},
		Dir:  u.Paths.TmpDir(),
		Env:  u.Paths.GamEnv(EnvOptions{}),
		OnChunk: func(stream, chunk string) {
			mu.Lock()
			if output.Len() < 32<<10 {
				output.WriteString(chunk)
			}
			mu.Unlock()
		},
	})
	if err != nil {
		return fmt.Errorf("gam: the new binary cannot start: %w", err)
	}
	code, waitErr := proc.Wait()
	mu.Lock()
	text := output.String()
	mu.Unlock()
	if code != 0 {
		return fmt.Errorf("gam: the new binary failed `gam version` (exit %d): %s", code, tailText(text, 400))
	}
	if waitErr != nil && code == 0 {
		return fmt.Errorf("gam: the new binary did not exit cleanly: %w", waitErr)
	}
	if version := ParseGAMVersion(text); version == "" {
		return fmt.Errorf("gam: the new binary did not report a GAM version: %s", tailText(text, 400))
	}
	u.Log.Info("new GAM binary passed the smoke test")
	return nil
}

type countingReader struct {
	reader   io.Reader
	read     int64
	total    int64
	report   func(downloaded, total int64)
	lastSeen time.Time
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	c.read += int64(n)
	if c.report != nil && (time.Since(c.lastSeen) > 500*time.Millisecond || err == io.EOF) {
		c.lastSeen = time.Now()
		c.report(c.read, c.total)
	}
	return n, err
}

func tailText(text string, max int) string {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) <= max {
		return trimmed
	}
	return "…" + trimmed[len(trimmed)-max:]
}
