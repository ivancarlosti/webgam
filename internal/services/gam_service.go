package services

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
)

// gamInfoTTL is how long the binary check is reused.
const gamInfoTTL = 10 * time.Minute

// verifyTimeout bounds one credential check.
const verifyTimeout = 2 * time.Minute

// GAMInfo is the JSON shape of the binary status.
type GAMInfo struct {
	Available bool      `json:"available"`
	Path      string    `json:"path"`
	Version   string    `json:"version"`
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error"`
	Cached    bool      `json:"cached"`
}

// VerifyResult is the outcome of a project credential check.
type VerifyResult struct {
	OK       bool   `json:"ok"`
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Error    string `json:"error"`
}

// GAMService reports on the binary and proves that a project can talk to
// Google. Both are cached because spawning GAM is expensive.
type GAMService struct {
	paths    *gam.Paths
	projects *Projects
	settings *Settings
	audit    *Audit
	log      *slog.Logger

	mu      sync.Mutex
	info    GAMInfo
	checked time.Time

	// dirMu guards dirCache, the short-lived directory listings behind the
	// parameter pickers. The cache is per project and bounded by directoryTTL.
	dirMu    sync.Mutex
	dirCache map[string]directoryCacheEntry
}

// NewGAM returns the binary service.
func NewGAM(paths *gam.Paths, projects *Projects, settings *Settings, audit *Audit, log *slog.Logger) *GAMService {
	return &GAMService{paths: paths, projects: projects, settings: settings, audit: audit, log: log}
}

// Info returns the binary status, re-running `gam version` when refresh is set
// or when the cached answer is older than ten minutes.
func (s *GAMService) Info(ctx context.Context, refresh bool) GAMInfo {
	s.mu.Lock()
	cached, at := s.info, s.checked
	s.mu.Unlock()
	if !refresh && !at.IsZero() && time.Since(at) < gamInfoTTL {
		cached.Cached = true
		return cached
	}

	info := GAMInfo{CheckedAt: time.Now().UTC()}
	bin, err := s.paths.ResolveBin()
	if err != nil {
		info.Error = err.Error()
		s.store(info)
		return info
	}
	info.Path = bin
	info.Available = true
	version, err := s.paths.Version(ctx, 30*time.Second)
	if err != nil {
		info.Error = err.Error()
		s.store(info)
		return info
	}
	info.Version = version
	s.store(info)
	return info
}

func (s *GAMService) store(info GAMInfo) {
	s.mu.Lock()
	s.info, s.checked = info, info.CheckedAt
	s.mu.Unlock()
}

// Verify runs `gam info domain` for one project. It is the only way to be sure
// that the credential files, the section and the network all work.
func (s *GAMService) Verify(ctx context.Context, operator, clientIP, slug string) (VerifyResult, error) {
	credentials, err := s.projects.Credentials(ctx, slug)
	if err != nil {
		return VerifyResult{}, err
	}
	bin, err := s.paths.ResolveBin()
	if err != nil {
		return VerifyResult{}, Unavailable(CodeGamMissing, "%v", err)
	}
	timeout := s.settings.Timeout()
	if timeout > verifyTimeout {
		timeout = verifyTimeout
	}

	stdout, stderr := gam.NewBuffer(256*1024), gam.NewBuffer(256*1024)
	code, runErr := gam.Run(ctx, gam.ExecOptions{
		Bin:  bin,
		Argv: []string{"info", "domain"},
		Dir:  credentials.Project.ConfigDir,
		Env: s.paths.GamEnv(gam.EnvOptions{
			Section:     credentials.Section,
			OAuthFile:   credentials.OAuthToken,
			ServiceFile: credentials.ServiceAccount,
		}),
	}, stdout, stderr, timeout)

	result := VerifyResult{
		OK:       code == 0 && runErr == nil,
		ExitCode: code,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}
	switch {
	case runErr != nil:
		result.Error = runErr.Error()
	case code != 0:
		result.Error = firstLine(stderr.String())
	}
	s.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionProjectVerify,
		Project: slug, Target: "gam info domain", Detail: result.Error,
	})
	return result, nil
}
