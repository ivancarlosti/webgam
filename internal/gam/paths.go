// Package gam wraps the GAM binary: where its configuration lives, how gam.cfg
// is edited without losing comments, which argv is allowed, and how a process
// is started and streamed.
package gam

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ErrBinaryMissing means no executable GAM was found.
var ErrBinaryMissing = errors.New("gam: the GAM binary was not found")

// slugPattern is the only shape accepted for a project folder. A slug becomes a
// path segment and a gam.cfg section name.
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// ValidSlug reports whether value can be used as a project slug.
func ValidSlug(value string) bool {
	return slugPattern.MatchString(value)
}

var nonSlugChars = regexp.MustCompile(`[^a-z0-9_-]+`)

// Slugify turns a folder or project name into a valid slug.
func Slugify(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	lower = strings.ReplaceAll(lower, " ", "-")
	lower = nonSlugChars.ReplaceAllString(lower, "-")
	lower = strings.Trim(lower, "-_")
	if len(lower) > 32 {
		lower = lower[:32]
	}
	lower = strings.TrimRight(lower, "-_")
	if lower == "" || !slugPattern.MatchString(lower) {
		return ""
	}
	return lower
}

// Paths owns the layout of the mounted folder.
//
//	/data/gam/                (Root, GAMCFGDIR)
//	/data/gam/gam.cfg
//	/data/gam/projects/<slug>/
//	/data/gam/cache/          (GAM cache)
//	/data/gam/tmp/            (scratch space)
//	/data/gam/runs/<id>/      (stdout, stderr, event log of one run)
type Paths struct {
	// Root is the absolute path of the mounted configuration folder.
	Root string
	// bin is the configured override for the GAM binary, possibly empty.
	bin string
}

// NewPaths normalises the configured folder and binary override.
func NewPaths(root, bin string) (*Paths, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("gam: the configuration folder is empty")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("gam: cannot resolve %q: %w", root, err)
	}
	paths := &Paths{Root: filepath.Clean(absolute)}
	if bin != "" {
		absoluteBin, err := filepath.Abs(bin)
		if err != nil {
			return nil, fmt.Errorf("gam: cannot resolve %q: %w", bin, err)
		}
		paths.bin = filepath.Clean(absoluteBin)
	}
	return paths, nil
}

// ConfigFile is gam.cfg.
func (p *Paths) ConfigFile() string { return filepath.Join(p.Root, "gam.cfg") }

// ProjectsDir holds one folder per project.
func (p *Paths) ProjectsDir() string { return filepath.Join(p.Root, "projects") }

// ProjectDir is the folder of one project.
func (p *Paths) ProjectDir(slug string) string { return filepath.Join(p.ProjectsDir(), slug) }

// RelativeConfigDir is the value stored in gam.cfg for a project: relative, so
// the mount can move without rewriting every section.
func (p *Paths) RelativeConfigDir(slug string) string { return filepath.Join("projects", slug) }

// EnsureProjectDir creates the folder of one project.
func (p *Paths) EnsureProjectDir(slug string) error {
	if !ValidSlug(slug) {
		return fmt.Errorf("gam: %q is not a valid project name", slug)
	}
	dir := p.ProjectDir(slug)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("gam: cannot create %s: %w", dir, err)
	}
	return nil
}

// SectionName is the gam.cfg section that belongs to a slug.
func SectionName(slug string) string { return strings.ToLower(strings.TrimSpace(slug)) }

// CacheDir is where GAM keeps its cache.
func (p *Paths) CacheDir() string { return filepath.Join(p.Root, "cache") }

// TempDir is the scratch space handed to GAM through TMPDIR.
func (p *Paths) TempDir() string { return filepath.Join(p.Root, "tmp") }

// RunsDir holds the artifacts of every run.
func (p *Paths) RunsDir() string { return filepath.Join(p.Root, "runs") }

// RunDir is the artifact folder of one run.
func (p *Paths) RunDir(id uint) string {
	return filepath.Join(p.RunsDir(), strconv.FormatUint(uint64(id), 10))
}

// RunStdoutPath is the stdout artifact of one run.
func (p *Paths) RunStdoutPath(id uint) string { return filepath.Join(p.RunDir(id), "stdout.log") }

// RunStderrPath is the stderr artifact of one run.
func (p *Paths) RunStderrPath(id uint) string { return filepath.Join(p.RunDir(id), "stderr.log") }

// RunEventsPath is the append-only event log of one run, used to replay a
// stream once the memory window is gone.
func (p *Paths) RunEventsPath(id uint) string { return filepath.Join(p.RunDir(id), "events.jsonl") }

// RunTempDir is the scratch folder of one run, handed to GAM as TMPDIR.
func (p *Paths) RunTempDir(id uint) string { return filepath.Join(p.RunDir(id), "tmp") }

// EnsureRunDir creates the artifact folder of one run with the permissions the
// server uses everywhere: readable by the process group, not by others.
func (p *Paths) EnsureRunDir(id uint) error {
	for _, dir := range []string{p.RunDir(id), p.RunTempDir(id)} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("gam: cannot create %s: %w", dir, err)
		}
	}
	return nil
}

// EnsureBase creates the folders the server owns.
func (p *Paths) EnsureBase() error {
	for _, dir := range []string{p.Root, p.ProjectsDir(), p.CacheDir(), p.TempDir(), p.RunsDir()} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("gam: cannot create %s: %w", dir, err)
		}
	}
	return nil
}

// Contains reports whether path stays inside Root.
func (p *Paths) Contains(path string) bool {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(p.Root, absolute)
	if err != nil {
		return false
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(relative)
}

// ResolveConfigDir maps a gam.cfg config_dir value onto an absolute path and
// refuses anything outside the mounted folder. An empty value means the default
// project folder.
func (p *Paths) ResolveConfigDir(slug, configured string) (string, error) {
	configured = strings.TrimSpace(configured)
	var candidate string
	switch {
	case configured == "":
		candidate = p.ProjectDir(slug)
	case filepath.IsAbs(configured):
		candidate = configured
	default:
		candidate = filepath.Join(p.Root, configured)
	}
	candidate = filepath.Clean(candidate)
	if !p.Contains(candidate) {
		return "", fmt.Errorf("gam: config_dir %q escapes %s", configured, p.Root)
	}
	return candidate, nil
}

// ResolveBin returns the executable to run. Discovery order: GAM_BIN, the
// image location, then PATH.
func (p *Paths) ResolveBin() (string, error) {
	candidates := make([]string, 0, 4)
	if p.bin != "" {
		candidates = append(candidates, p.bin)
	}
	candidates = append(candidates, "/opt/gam/current/gam", "/opt/gam/gam")
	if found, err := exec.LookPath("gam"); err == nil {
		candidates = append(candidates, found)
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		return candidate, nil
	}
	return "", ErrBinaryMissing
}

// EnvOptions selects the project section and credential files pinned for a run.
type EnvOptions struct {
	Section     string
	OAuthFile   string
	ServiceFile string
	// TempDir overrides the shared scratch space with a per-run folder, so two
	// runs cannot see each other's temporary files.
	TempDir string
}

// pinned lists the variables that must never leak in from the parent process:
// the server decides the section, the credential files, the scratch folder and
// the terminal, not the caller.
var pinned = map[string]bool{
	"GAMCFGDIR":                      true,
	"GAMCFGSECTION":                  true,
	"GAMUSERCONFIGDIR":               true,
	"OAUTHFILE":                      true,
	"OAUTHSERVICEFILE":               true,
	"GOOGLE_APPLICATION_CREDENTIALS": true,
	"HOME":                           true,
	"TMPDIR":                         true,
	"TERM":                           true,
	"NO_COLOR":                       true,
	"LANG":                           true,
	"TZ":                             true,
}

// GamEnv builds the environment of one GAM process.
func (p *Paths) GamEnv(opts EnvOptions) []string {
	tempDir := p.TempDir()
	if opts.TempDir != "" {
		tempDir = opts.TempDir
	}
	env := make([]string, 0, len(os.Environ())+12)
	for _, entry := range os.Environ() {
		name, _, found := strings.Cut(entry, "=")
		if !found || pinned[name] {
			continue
		}
		env = append(env, entry)
	}
	env = append(env,
		"GAMCFGDIR="+p.Root,
		"GAMUSERCONFIGDIR="+p.Root,
		"HOME="+p.Root,
		"TMPDIR="+tempDir,
		"TERM=dumb",
		"NO_COLOR=1",
		"LANG=C.UTF-8",
		"TZ=UTC",
	)
	if opts.Section != "" {
		env = append(env, "GAMCFGSECTION="+opts.Section)
	}
	if opts.OAuthFile != "" {
		env = append(env, "OAUTHFILE="+opts.OAuthFile)
	}
	if opts.ServiceFile != "" {
		env = append(env, "OAUTHSERVICEFILE="+opts.ServiceFile)
	}
	return env
}
