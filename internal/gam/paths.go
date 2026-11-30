// Package gam integrates the GAM CLI: filesystem layout, gam.cfg editing, safe
// argument handling, process execution, release discovery and updates.
package gam

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Paths owns the on-disk layout under /data/gam:
//
//	<root>/gam.cfg                       shared config, one [section] per project
//	<root>/current -> installs/<version> active GAM tree (gam, lib, cacerts.pem)
//	<root>/installs/<version>/            downloaded GAM trees
//	<root>/projects/<slug>/config/        GAM config_dir: client_secrets.json,
//	                                      oauth2.txt, oauth2service.json
//	<root>/projects/<slug>/work/          cwd of every run (GAM output files)
//	<root>/tmp/                           scratch space for runners and updates
type Paths struct {
	// Root is GAMCFGDIR and HOME of every GAM process.
	Root string
	// Bin is the image-provided binary, used when <root>/current is absent.
	Bin string
}

// NewPaths validates and returns the layout.
func NewPaths(root, bin string) (*Paths, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("gam: root must be absolute (got %q)", root)
	}
	return &Paths{Root: filepath.Clean(root), Bin: bin}, nil
}

// ConfigFile returns the shared gam.cfg path.
func (p *Paths) ConfigFile() string { return filepath.Join(p.Root, "gam.cfg") }

// InstallsDir returns <root>/installs.
func (p *Paths) InstallsDir() string { return filepath.Join(p.Root, "installs") }

// InstallDir returns the tree of one version.
func (p *Paths) InstallDir(version string) string {
	return filepath.Join(p.InstallsDir(), sanitizeVersion(version))
}

// CurrentLink returns <root>/current.
func (p *Paths) CurrentLink() string { return filepath.Join(p.Root, "current") }

// ProjectsDir returns <root>/projects.
func (p *Paths) ProjectsDir() string { return filepath.Join(p.Root, "projects") }

// ProjectConfigDir is the GAM config_dir of one project.
func (p *Paths) ProjectConfigDir(slug string) string {
	return filepath.Join(p.ProjectsDir(), slug, "config")
}

// ProjectWorkDir is the working directory of one project's runs.
func (p *Paths) ProjectWorkDir(slug string) string {
	return filepath.Join(p.ProjectsDir(), slug, "work")
}

// TmpDir is the scratch directory.
func (p *Paths) TmpDir() string { return filepath.Join(p.Root, "tmp") }

// CacheDir is GAM's discovery cache (cache_dir in gam.cfg).
func (p *Paths) CacheDir() string { return filepath.Join(p.Root, "cache") }

// DownloadsDir is GAM's drive_dir: where `gam download` writes files.
func (p *Paths) DownloadsDir() string { return filepath.Join(p.Root, "downloads") }

// EnsureBase creates the directory skeleton with 0700 permissions.
func (p *Paths) EnsureBase() error {
	for _, dir := range []string{
		p.Root, p.InstallsDir(), p.ProjectsDir(), p.TmpDir(), p.CacheDir(), p.DownloadsDir(),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("gam: cannot create %s: %w", dir, err)
		}
	}
	return nil
}

// EnsureProject creates the per-project directories.
func (p *Paths) EnsureProject(slug string) error {
	for _, dir := range []string{p.ProjectConfigDir(slug), p.ProjectWorkDir(slug)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("gam: cannot create %s: %w", dir, err)
		}
	}
	return nil
}

// ResolveBin returns the executable to run, preferring a runtime install.
func (p *Paths) ResolveBin() (string, error) {
	candidates := []string{filepath.Join(p.CurrentLink(), "gam"), p.Bin}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", errors.New("gam: no executable found; install a GAM release from the GAM page or set GAM_BIN")
}

// EnvOptions describes the environment of one GAM invocation.
type EnvOptions struct {
	// Section pins GAMCFGSECTION. Empty only for bootstrap commands.
	Section string
	// ConfigDir pins the per-project credentials directory.
	ConfigDir string
}

// GamEnv builds the process environment. Every inherited GAM* variable is
// dropped first so a stray variable can never point the runner at another
// project's credentials. The section itself is pinned with GAMCFGSECTION, which
// also makes GAM refuse a `select` that would switch projects mid-run.
func (p *Paths) GamEnv(opts EnvOptions) []string {
	env := make([]string, 0, len(os.Environ())+14)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch {
		case strings.HasPrefix(name, "GAM"), name == "OAUTHFILE", name == "OAUTHSERVICEFILE":
			continue
		default:
			env = append(env, entry)
		}
	}
	env = append(env,
		"HOME="+p.Root,
		"TMPDIR="+p.TmpDir(),
		"GAMCFGDIR="+p.Root,
		"PYTHONUNBUFFERED=1",
		"PYTHONIOENCODING=utf-8",
		"TERM=dumb",
		"NO_COLOR=1",
		"TZ=UTC",
	)
	if opts.Section != "" {
		env = append(env, "GAMCFGSECTION="+opts.Section)
	}
	if opts.ConfigDir != "" {
		env = append(env,
			"GAMUSERCONFIGDIR="+opts.ConfigDir,
			"OAUTHFILE="+filepath.Join(opts.ConfigDir, "oauth2.txt"),
			"OAUTHSERVICEFILE="+filepath.Join(opts.ConfigDir, "oauth2service.json"),
		)
	}
	return env
}

func sanitizeVersion(version string) string {
	cleaned := strings.TrimSpace(version)
	cleaned = strings.TrimPrefix(cleaned, "v")
	var b strings.Builder
	for _, r := range cleaned {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '+' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
