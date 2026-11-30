package gam

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var glibcFromLDD = detectGLIBC

var glibcVersionPattern = regexp.MustCompile(`(?i)glibc\s*(?:release\s*version\s*)?([0-9]+\.[0-9]+)`)

// HostGLIBC reports the glibc version of the running host, e.g. "2.36".
// PyInstaller binaries are dynamically linked against glibc, which is why the
// runtime image cannot be Alpine.
func HostGLIBC() (string, error) {
	return detectGLIBC()
}

func detectGLIBC() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// ldd is a shell script on Debian, but it is a fixed binary here: the
	// argument list is constant and no user input reaches it.
	out, err := exec.CommandContext(ctx, "ldd", "--version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("gam: cannot run `ldd --version`: %w", err)
	}
	if match := glibcVersionPattern.FindStringSubmatch(string(out)); match != nil {
		return match[1], nil
	}
	return "", fmt.Errorf("gam: cannot parse the glibc version from %q", firstLine(string(out)))
}

// ParseGAMVersion extracts the version from `gam version` output. GAM prints
// "GAM 7.53.01" (older builds "GAM 6.x.y") among the config dump.
func ParseGAMVersion(output string) string {
	pattern := regexp.MustCompile(`(?m)^GAM\s+([0-9][0-9A-Za-z.\-]*)`)
	if match := pattern.FindStringSubmatch(output); match != nil {
		return match[1]
	}
	return ""
}

func firstLine(text string) string {
	if line, _, found := strings.Cut(text, "\n"); found {
		return strings.TrimSpace(line)
	}
	return strings.TrimSpace(text)
}
