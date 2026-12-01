package gam

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// versionPattern finds the release in `gam version` output.
var versionPattern = regexp.MustCompile(`(?i)\bGAM\s+v?(\d+\.\d+\.\d+)`)

// ParseVersion extracts the GAM release from the output of `gam version`.
func ParseVersion(output string) string {
	match := versionPattern.FindStringSubmatch(output)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

// Version runs `gam version` and returns the parsed release.
func (p *Paths) Version(ctx context.Context, timeout time.Duration) (string, error) {
	bin, err := p.ResolveBin()
	if err != nil {
		return "", err
	}
	stdout, stderr := NewBuffer(64*1024), NewBuffer(16*1024)
	code, err := Run(ctx, ExecOptions{
		Bin:  bin,
		Argv: []string{"version"},
		Dir:  p.Root,
		Env:  p.GamEnv(EnvOptions{}),
	}, stdout, stderr, timeout)
	if err != nil {
		return "", err
	}
	text := stdout.String()
	if code != 0 {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(text)
		}
		return "", fmt.Errorf("gam version exited with %d: %s", code, message)
	}
	version := ParseVersion(text)
	if version == "" {
		return "", fmt.Errorf("gam: cannot parse the version from: %s", strings.TrimSpace(text))
	}
	return version, nil
}
