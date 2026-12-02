package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// DeleteInput controls what happens to the project folder. The folder is kept
// by default: it holds the Google credentials, and deleting a project is about
// the section and the cached row, not about the files.
type DeleteInput struct {
	DeleteFiles bool `json:"delete_files"`
}

// Delete removes a disabled project from gam.cfg and from the cache. The order
// matters: the section is written first, so a crash mid-way leaves a Missing row
// the operator can delete again, never a section pointing at a folder the
// console already forgot.
func (p *Projects) Delete(ctx context.Context, operator, clientIP, slug string, input DeleteInput) error {
	view, err := p.Get(ctx, slug)
	if err != nil {
		return err
	}
	if view.Unmanaged {
		return Conflict(CodeProjectUnknown, "the folder has no section in gam.cfg; refresh the list first")
	}
	// A Missing project is the leftover of an interrupted delete: the section is
	// already gone, so the row can go too.
	if !view.Missing {
		if view.Enabled {
			return Conflict(CodeProjectEnabled, "disable the project before deleting it")
		}
		if p.busyNow(slug) {
			return Conflict(CodeProjectBusy, "the project is running a command")
		}
		section := p.Section(slug)
		cfg, cfgErr := gam.LoadCfg(p.paths.ConfigFile())
		if cfgErr != nil {
			return Unavailable(CodeUnavailable, "%v", cfgErr)
		}
		if !cfg.RemoveSection(section) {
			return Conflict(CodeProjectUnknown, "the section [%s] is no longer in gam.cfg", section)
		}
		if saveErr := cfg.Save(); saveErr != nil {
			return Unavailable(CodeUnavailable, "cannot write gam.cfg: %v", saveErr)
		}
	}

	if input.DeleteFiles {
		if purgeErr := p.purgeProjectFolder(view.ConfigDir); purgeErr != nil {
			return purgeErr
		}
		p.removeRunArtifacts(ctx, slug)
	}

	if deleteErr := p.db.WithContext(ctx).Where("slug = ?", slug).Delete(&models.Project{}).Error; deleteErr != nil {
		return As(deleteErr)
	}
	p.mu.Lock()
	delete(p.sections, slug)
	p.mu.Unlock()

	detail := "deleted"
	if view.Missing {
		detail = "deleted, the section was already gone"
	}
	if input.DeleteFiles {
		detail += ", files removed"
	}
	p.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionProjectDelete,
		Project: slug, Target: view.ConfigDir, Detail: detail,
	})
	return nil
}

// busyNow asks the runner whether the project is executing something.
func (p *Projects) busyNow(slug string) bool {
	p.mu.RLock()
	checker := p.busy
	p.mu.RUnlock()
	return checker != nil && checker(slug)
}

// removeRunArtifacts deletes the spooled output of the runs of a project. It is
// only called when the operator asked for the files to go as well: the history
// rows stay, so the console can still explain what ran.
func (p *Projects) removeRunArtifacts(ctx context.Context, slug string) {
	ids := make([]uint, 0, 32)
	if err := p.db.WithContext(ctx).Model(&models.Run{}).
		Where("project_slug = ?", slug).Pluck("id", &ids).Error; err != nil {
		p.log.Warn("cannot list the runs of a deleted project", "project", slug, "error", err)
		return
	}
	for _, id := range ids {
		if err := os.RemoveAll(p.paths.RunDir(id)); err != nil {
			p.log.Warn("cannot remove the artifacts of a run", "run", id, "error", err)
		}
	}
}

// purgeProjectFolder removes a project folder. It refuses anything the layout
// depends on: only a folder strictly inside GAM_CONFIG_DIR that is not the
// mount root, the projects parent, the cache or the scratch space.
func (p *Projects) purgeProjectFolder(dir string) error {
	target := filepath.Clean(dir)
	root := filepath.Clean(p.paths.Root)
	prefix := root
	if !strings.HasSuffix(prefix, string(os.PathSeparator)) {
		prefix += string(os.PathSeparator)
	}
	if target == root || !strings.HasPrefix(target, prefix) {
		return Conflict(CodeProjectUnknown, "%s is not inside %s", target, root)
	}
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == "." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return Conflict(CodeProjectUnknown, "%s is not inside %s", target, root)
	}
	switch relative {
	case "projects", "cache", "tmp", "runs", "gam.cfg":
		return Conflict(CodeProjectUnknown, "%s belongs to the GAM layout and cannot be removed here", target)
	}
	if err := os.RemoveAll(target); err != nil {
		return Unavailable(CodeUnavailable, "cannot remove %s: %v", target, err)
	}
	return nil
}
