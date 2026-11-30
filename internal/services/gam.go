package services

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Gam exposes the binary lifecycle to the API.
type Gam struct {
	paths    *gam.Paths
	client   *gam.ReleaseClient
	updater  *gam.Updater
	db       *database.DB
	settings *Settings
	audit    *Audit
	log      *slog.Logger

	mu        sync.Mutex
	version   string
	versionAt time.Time
	busy      bool
	progress  UpdateProgress
}

// UpdateProgress is the state of an in-flight update.
type UpdateProgress struct {
	Version    string    `json:"version"`
	Downloaded int64     `json:"downloaded"`
	Total      int64     `json:"total"`
	StartedAt  time.Time `json:"started_at"`
}

// InstallView describes one installed tree.
type InstallView struct {
	Version     string    `json:"version"`
	Path        string    `json:"path"`
	SHA256      string    `json:"sha256"`
	Asset       string    `json:"asset"`
	Source      string    `json:"source"`
	Active      bool      `json:"active"`
	Verified    bool      `json:"verified"`
	InstalledAt time.Time `json:"installed_at"`
}

// GamInfo is the payload of GET /api/gam.
type GamInfo struct {
	Binary          string          `json:"binary"`
	Version         string          `json:"version"`
	ActiveVersion   string          `json:"active_version"`
	Arch            string          `json:"arch"`
	GLIBC           string          `json:"glibc"`
	Installs        []InstallView   `json:"installs"`
	Latest          *gam.Release    `json:"latest,omitempty"`
	UpdateAvailable bool            `json:"update_available"`
	UpdateCheck     bool            `json:"update_check_enabled"`
	Updating        bool            `json:"updating"`
	Progress        *UpdateProgress `json:"progress,omitempty"`
	Error           string          `json:"error,omitempty"`
}

// NewGam builds the service.
func NewGam(paths *gam.Paths, client *gam.ReleaseClient, updater *gam.Updater, db *database.DB, settings *Settings, audit *Audit, log *slog.Logger) *Gam {
	return &Gam{paths: paths, client: client, updater: updater, db: db, settings: settings, audit: audit, log: log}
}

// Version returns the GAM version in use, cached for five minutes.
func (g *Gam) Version(ctx context.Context) (string, error) {
	g.mu.Lock()
	if g.version != "" && time.Since(g.versionAt) < 5*time.Minute {
		version := g.version
		g.mu.Unlock()
		return version, nil
	}
	g.mu.Unlock()

	version, err := g.detectVersion(ctx)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	g.version = version
	g.versionAt = time.Now()
	g.mu.Unlock()
	return version, nil
}

func (g *Gam) detectVersion(ctx context.Context) (string, error) {
	if active := g.updater.ActiveVersion(); active != "" {
		return active, nil
	}
	bin, err := g.paths.ResolveBin()
	if err != nil {
		return "", err
	}
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var output strings.Builder
	proc, err := gam.Start(runCtx, gam.ExecOptions{
		Bin:  bin,
		Argv: []string{"version"},
		Dir:  g.paths.TmpDir(),
		Env:  g.paths.GamEnv(gam.EnvOptions{}),
		OnChunk: func(stream, chunk string) {
			if output.Len() < 16<<10 {
				output.WriteString(chunk)
			}
		},
	})
	if err != nil {
		return "", err
	}
	code, _ := proc.Wait()
	if code != 0 {
		return "", fmt.Errorf("gam: `gam version` exited with %d", code)
	}
	if version := gam.ParseGAMVersion(output.String()); version != "" {
		return version, nil
	}
	return "", fmt.Errorf("gam: cannot determine the GAM version")
}

// HostGLIBC returns the configured or detected glibc level.
func (g *Gam) HostGLIBC() string {
	if value := g.settings.cfg.GAM.GLIBC; value != "" {
		return value
	}
	value, err := gam.HostGLIBC()
	if err != nil {
		return ""
	}
	return value
}

// Bin returns the executable the runner would use.
func (g *Gam) Bin() (string, error) { return g.paths.ResolveBin() }

// Info builds the GAM page payload. The GitHub lookup is skipped when updates
// are disabled or when includeLatest is false.
func (g *Gam) Info(ctx context.Context, includeLatest bool) GamInfo {
	info := GamInfo{Arch: gam.PlatformArch(runtime.GOARCH), GLIBC: g.HostGLIBC()}
	info.UpdateCheck = g.settings.Current().UpdateCheckEnabled
	if bin, err := g.paths.ResolveBin(); err == nil {
		info.Binary = bin
	}
	if version, err := g.Version(ctx); err != nil {
		info.Error = err.Error()
	} else {
		info.Version = version
	}
	active := g.updater.ActiveVersion()
	info.ActiveVersion = active
	activeName := active
	if activeName == "" {
		// No runtime install: the image binary is the active one.
		activeName = info.Version
	}
	info.Installs = []InstallView{}
	seen := map[string]bool{}
	installs, err := g.updater.ScanInstalls()
	if err == nil {
		for _, install := range installs {
			seen[install.Version] = true
			info.Installs = append(info.Installs, InstallView{
				Version: install.Version, Path: g.paths.InstallDir(install.Version),
				SHA256: install.SHA256, Asset: install.Asset, Source: install.Source,
				Active: install.Version == activeName, Verified: install.SHA256 != "",
				InstalledAt: install.InstalledAt,
			})
		}
	}
	// The image-provided version lives in the database, not in installs/.
	var rows []models.GamInstall
	if err := g.db.WithContext(ctx).Find(&rows).Error; err == nil {
		for _, row := range rows {
			if seen[row.Version] {
				continue
			}
			info.Installs = append(info.Installs, InstallView{
				Version: row.Version, Path: row.Path, SHA256: row.SHA256, Asset: row.Asset,
				Source: row.Source, Active: row.Version == activeName,
				Verified: row.SHA256 != "", InstalledAt: row.InstalledAt,
			})
		}
	}
	g.mu.Lock()
	info.Updating = g.busy
	if g.busy {
		progress := g.progress
		info.Progress = &progress
	}
	g.mu.Unlock()

	if includeLatest && info.UpdateCheck {
		release, err := g.client.Latest(ctx)
		if err != nil {
			info.Error = err.Error()
			return info
		}
		info.Latest = release
		info.UpdateAvailable = gam.CompareVersions(release.Version, info.Version) > 0
	}
	return info
}
