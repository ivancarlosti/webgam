package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ivancarlosti/webgam/internal/gam"
)

func TestPurgeProjectFolderRefusesTheLayout(t *testing.T) {
	root := t.TempDir()
	paths, err := gam.NewPaths(root, "")
	if err != nil {
		t.Fatalf("gam.NewPaths: %v", err)
	}
	projects := &Projects{paths: paths}

	layout := []string{root, paths.ProjectsDir(), filepath.Join(root, "cache"), filepath.Join(root, "tmp")}
	for _, dir := range layout {
		if mkErr := os.MkdirAll(dir, 0o750); mkErr != nil {
			t.Fatalf("mkdir %s: %v", dir, mkErr)
		}
		if purgeErr := projects.purgeProjectFolder(dir); purgeErr == nil {
			t.Errorf("purgeProjectFolder(%q) must be refused", dir)
		}
		if _, statErr := os.Stat(dir); statErr != nil {
			t.Errorf("%s was removed by a refused purge", dir)
		}
	}

	outside := t.TempDir()
	if purgeErr := projects.purgeProjectFolder(outside); purgeErr == nil {
		t.Errorf("purgeProjectFolder(%q) outside the mount must be refused", outside)
	}

	projectDir := paths.ProjectDir("acme")
	if mkErr := os.MkdirAll(projectDir, 0o750); mkErr != nil {
		t.Fatalf("mkdir %s: %v", projectDir, mkErr)
	}
	credential := filepath.Join(projectDir, ServiceAccountFile)
	if writeErr := os.WriteFile(credential, []byte("{}"), 0o600); writeErr != nil {
		t.Fatalf("write: %v", writeErr)
	}
	if purgeErr := projects.purgeProjectFolder(projectDir); purgeErr != nil {
		t.Fatalf("purgeProjectFolder(%q): %v", projectDir, purgeErr)
	}
	if _, statErr := os.Stat(projectDir); !os.IsNotExist(statErr) {
		t.Errorf("%s still exists after the purge", projectDir)
	}
}
