package services

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ivancarlosti/webgam/internal/models"
)

// credentialFiles reports which credential files exist in a config_dir.
func (p *Projects) credentialFiles(configDir string) (clientSecrets, serviceAccount, token bool) {
	if configDir == "" {
		return false, false, false
	}
	exists := func(name string) bool {
		info, err := os.Stat(filepath.Join(configDir, name))
		return err == nil && !info.IsDir()
	}
	return exists("client_secrets.json"), exists("oauth2service.json"), exists("oauth2.txt")
}

// authState derives readiness from the files on disk.
func (p *Projects) authState(row models.Project) models.ProjectAuthState {
	hasSecrets, hasService, hasToken := p.credentialFiles(row.ConfigDir)
	switch {
	case hasToken:
		return models.AuthStateReady
	case hasService && row.AdminEmail != "":
		return models.AuthStateReady
	case hasSecrets || hasService:
		return models.AuthStatePending
	default:
		return models.AuthStateNone
	}
}

// writeFileAtomic writes a small secret file with 0600 permissions.
func writeFileAtomic(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return fmt.Errorf("cannot create a temporary file: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return fmt.Errorf("cannot write %s: %w", name, err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("cannot chmod %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("cannot sync %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cannot close %s: %w", name, err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("cannot replace %s: %w", path, err)
	}
	return nil
}
