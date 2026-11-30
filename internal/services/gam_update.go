package services

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"gorm.io/gorm/clause"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Update downloads and activates a release. Only one update runs at a time.
func (g *Gam) Update(ctx context.Context, version, operator, ip string) (InstallView, error) {
	g.mu.Lock()
	if g.busy {
		g.mu.Unlock()
		return InstallView{}, fmt.Errorf("%w: another update is already running", ErrConflict)
	}
	g.busy = true
	g.progress = UpdateProgress{Version: version, StartedAt: nowUTC()}
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.busy = false
		g.progress = UpdateProgress{}
		g.mu.Unlock()
	}()

	release, err := g.resolveRelease(ctx, version)
	if err != nil {
		g.auditUpdate(ctx, operator, ip, version, err)
		return InstallView{}, err
	}
	asset, err := gam.SelectAsset(release, runtime.GOARCH, g.HostGLIBC())
	if err != nil {
		g.auditUpdate(ctx, operator, ip, release.Version, err)
		return InstallView{}, err
	}
	installed, err := g.updater.Install(ctx, release, asset, func(downloaded, total int64) {
		g.mu.Lock()
		g.progress.Downloaded = downloaded
		g.progress.Total = total
		g.progress.Version = release.Version
		g.mu.Unlock()
	})
	if err != nil {
		if errors.Is(err, gam.ErrAlreadyInstalled) {
			g.auditUpdate(ctx, operator, ip, release.Version, err)
			return InstallView{}, fmt.Errorf("%w: GAM %s is already installed; activate it from the list", ErrConflict, release.Version)
		}
		g.auditUpdate(ctx, operator, ip, release.Version, err)
		return InstallView{}, err
	}
	g.recordInstall(ctx, installed)
	g.mu.Lock()
	g.version = installed.Version
	g.versionAt = nowUTC()
	g.mu.Unlock()
	g.auditUpdate(ctx, operator, ip, installed.Version, nil)
	return InstallView{
		Version: installed.Version, Path: installed.Path, SHA256: installed.SHA256,
		Asset: installed.Asset, Source: installed.Source, Active: true,
		Verified: installed.Verified, InstalledAt: installed.InstalledAt,
	}, nil
}

func (g *Gam) resolveRelease(ctx context.Context, version string) (*gam.Release, error) {
	if version == "" || version == "latest" {
		return g.client.Latest(ctx)
	}
	return g.client.ByTag(ctx, version)
}

// Activate switches to an already installed version (rollback or roll forward).
func (g *Gam) Activate(ctx context.Context, version, operator, ip string) error {
	if err := g.updater.Activate(version); err != nil {
		return Invalid("version", "%v", err)
	}
	if err := g.db.WithContext(ctx).Model(&models.GamInstall{}).Where("1 = 1").Update("active", false).Error; err != nil {
		g.log.Warn("cannot clear the active flag", "error", err)
	}
	if err := g.db.WithContext(ctx).Model(&models.GamInstall{}).Where("version = ?", version).Update("active", true).Error; err != nil {
		g.log.Warn("cannot set the active flag", "error", err)
	}
	g.mu.Lock()
	g.version = version
	g.versionAt = nowUTC()
	g.mu.Unlock()
	g.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionGamActivate,
		Target: version, Detail: map[string]any{"version": version},
	})
	return nil
}

// recordInstall upserts the install row and clears the previous active flag.
func (g *Gam) recordInstall(ctx context.Context, install models.GamInstall) {
	install.Active = true
	install.InstalledAt = nowUTC()
	if err := g.db.WithContext(ctx).Model(&models.GamInstall{}).Where("1 = 1").Update("active", false).Error; err != nil {
		g.log.Warn("cannot clear the active flag", "error", err)
	}
	err := g.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "version"}},
		DoUpdates: clause.AssignmentColumns([]string{"path", "sha256", "source", "active", "verified", "asset", "installed_at"}),
	}).Create(&install).Error
	if err != nil {
		g.log.Error("cannot record the GAM install", "version", install.Version, "error", err)
	}
}

// RegisterBundled records the version baked into the image, so the GAM page
// lists it even before any runtime update.
func (g *Gam) RegisterBundled(ctx context.Context, version, sha256 string) {
	if version == "" {
		return
	}
	g.recordInstall(ctx, models.GamInstall{
		Version:  version,
		Path:     g.paths.Bin,
		SHA256:   sha256,
		Source:   "image",
		Verified: sha256 != "",
		Asset:    "image",
	})
	g.mu.Lock()
	g.version = version
	g.versionAt = nowUTC()
	g.mu.Unlock()
}

func (g *Gam) auditUpdate(ctx context.Context, operator, ip, version string, cause error) {
	entry := Entry{
		Operator: operator, ClientIP: ip, Action: ActionGamUpdate,
		Target: version, Detail: map[string]any{"version": version},
	}
	if cause != nil {
		entry.Err = cause
	}
	g.audit.Log(ctx, entry)
}
