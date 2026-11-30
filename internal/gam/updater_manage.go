package gam

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ActiveVersion returns the version of the active install, or "" when the
// runtime symlink is absent.
func (u *Updater) ActiveVersion() string {
	target, err := filepath.EvalSymlinks(u.Paths.CurrentLink())
	if err != nil {
		return ""
	}
	return filepath.Base(target)
}

// Activate flips <root>/current to installs/<version> atomically.
func (u *Updater) Activate(version string) error {
	target := u.Paths.InstallDir(version)
	if info, err := os.Stat(filepath.Join(target, "gam")); err != nil || info.IsDir() {
		return fmt.Errorf("gam: version %s is not installed under %s", version, target)
	}
	tmp := u.Paths.CurrentLink() + ".tmp"
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return fmt.Errorf("gam: cannot create the current symlink: %w", err)
	}
	if err := os.Rename(tmp, u.Paths.CurrentLink()); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("gam: cannot switch the current symlink: %w", err)
	}
	return nil
}

// ScanInstalls lists every installed tree with its sidecar metadata.
func (u *Updater) ScanInstalls() ([]InstallMeta, error) {
	entries, err := os.ReadDir(u.Paths.InstallsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("gam: cannot list installs: %w", err)
	}
	var out []InstallMeta
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		meta := InstallMeta{Version: entry.Name(), Source: "unknown"}
		if payload, err := os.ReadFile(filepath.Join(u.Paths.InstallsDir(), entry.Name(), ".webgam-install.json")); err == nil {
			_ = json.Unmarshal(payload, &meta)
			if meta.Version == "" {
				meta.Version = entry.Name()
			}
		}
		out = append(out, meta)
	}
	return out, nil
}
