package gam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
)

// ErrAlreadyInstalled is returned when the version directory already exists.
var ErrAlreadyInstalled = errors.New("gam: this version is already installed")

// InstallMeta is written next to the binary so the install can be audited even
// if the database is lost.
type InstallMeta struct {
	Version     string    `json:"version"`
	Asset       string    `json:"asset"`
	SHA256      string    `json:"sha256"`
	Source      string    `json:"source"`
	InstalledAt time.Time `json:"installed_at"`
}

// Updater downloads, verifies, extracts and activates GAM releases.
type Updater struct {
	Paths           *Paths
	Client          *ReleaseClient
	AllowUnverified bool
	HTTP            *http.Client
	Log             *slog.Logger
}

// NewUpdater builds an updater. HTTP has no overall timeout because a release
// is ~60 MB; the request inherits the caller's context instead.
func NewUpdater(paths *Paths, client *ReleaseClient, allowUnverified bool, log *slog.Logger) *Updater {
	return &Updater{
		Paths:           paths,
		Client:          client,
		AllowUnverified: allowUnverified,
		HTTP:            &http.Client{Transport: http.DefaultTransport},
		Log:             log,
	}
}

// Install downloads asset, verifies its sha256 digest, extracts the tree and
// activates it. Nothing is switched until `gam version` succeeds in the new
// tree, so a broken download can never take the instance down.
func (u *Updater) Install(ctx context.Context, release *Release, asset Asset, progress func(downloaded, total int64)) (models.GamInstall, error) {
	if err := u.Paths.EnsureBase(); err != nil {
		return models.GamInstall{}, err
	}
	final := u.Paths.InstallDir(release.Version)
	if _, err := os.Stat(final); err == nil {
		return models.GamInstall{}, ErrAlreadyInstalled
	}
	if asset.SHA256 == "" && !u.AllowUnverified {
		return models.GamInstall{}, fmt.Errorf("gam: release %s has no sha256 digest; refusing an unverified binary (set GAM_ALLOW_UNVERIFIED_UPDATE=true to override)", release.Version)
	}
	if asset.URL == "" {
		return models.GamInstall{}, errors.New("gam: the asset has no download URL")
	}

	tmpDir, err := os.MkdirTemp(u.Paths.TmpDir(), "install-*")
	if err != nil {
		return models.GamInstall{}, fmt.Errorf("gam: cannot create a scratch directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, filepath.Base(asset.Name))
	digest, err := u.download(ctx, asset, archivePath, progress)
	if err != nil {
		return models.GamInstall{}, err
	}
	if asset.SHA256 != "" && !strings.EqualFold(digest, asset.SHA256) {
		return models.GamInstall{}, fmt.Errorf("gam: sha256 mismatch for %s: expected %s, got %s", asset.Name, asset.SHA256, digest)
	}
	if asset.SHA256 == "" {
		u.Log.Warn("installing an unverified GAM release", "version", release.Version, "asset", asset.Name)
	}

	treeDir := filepath.Join(tmpDir, "tree")
	if err := ExtractTarXZ(archivePath, treeDir); err != nil {
		return models.GamInstall{}, err
	}
	binary := filepath.Join(treeDir, "gam")
	if info, err := os.Stat(binary); err != nil || info.IsDir() {
		return models.GamInstall{}, errors.New("gam: the archive does not contain a gam binary at its root")
	}
	if err := os.Chmod(binary, 0o755); err != nil {
		return models.GamInstall{}, fmt.Errorf("gam: cannot chmod the new gam binary: %w", err)
	}
	if err := u.smokeTest(ctx, binary); err != nil {
		return models.GamInstall{}, err
	}

	meta := InstallMeta{
		Version:     release.Version,
		Asset:       asset.Name,
		SHA256:      digest,
		Source:      "download",
		InstalledAt: time.Now().UTC(),
	}
	if payload, err := json.MarshalIndent(meta, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(treeDir, ".webgam-install.json"), payload, 0o600)
	}
	if err := os.MkdirAll(u.Paths.InstallsDir(), 0o700); err != nil {
		return models.GamInstall{}, fmt.Errorf("gam: cannot create the installs directory: %w", err)
	}
	if err := os.Rename(treeDir, final); err != nil {
		return models.GamInstall{}, fmt.Errorf("gam: cannot move the new install into place: %w", err)
	}
	if err := u.Activate(release.Version); err != nil {
		return models.GamInstall{}, err
	}
	u.Log.Info("GAM installed", "version", release.Version, "asset", asset.Name, "sha256", digest)
	return models.GamInstall{
		Version:     release.Version,
		Path:        final,
		SHA256:      digest,
		Source:      "download",
		Active:      true,
		Verified:    asset.SHA256 != "",
		Asset:       asset.Name,
		InstalledAt: meta.InstalledAt,
	}, nil
}
