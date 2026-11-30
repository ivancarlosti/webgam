package services

import (
	"context"
	"fmt"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Create registers a project and its gam.cfg section.
func (p *Projects) Create(ctx context.Context, in ProjectInput, operator, ip string) (ProjectView, error) {
	in, err := validateInput(in, true)
	if err != nil {
		return ProjectView{}, err
	}
	var count int64
	if err := p.db.WithContext(ctx).Model(&models.Project{}).Where("slug = ?", in.Slug).Count(&count).Error; err != nil {
		return ProjectView{}, fmt.Errorf("projects: cannot check the slug: %w", err)
	}
	if count > 0 {
		return ProjectView{}, fmt.Errorf("%w: a project with slug %q already exists", ErrConflict, in.Slug)
	}
	cfg, err := gam.LoadCfg(p.paths.ConfigFile())
	if err != nil {
		return ProjectView{}, err
	}
	if cfg.HasSection(in.Slug) {
		return ProjectView{}, fmt.Errorf("%w: gam.cfg already has a [%s] section; import it instead", ErrConflict, in.Slug)
	}
	if err := p.paths.EnsureProject(in.Slug); err != nil {
		return ProjectView{}, err
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	row := models.Project{
		Slug:       in.Slug,
		Name:       in.Name,
		Domain:     in.Domain,
		CustomerID: in.CustomerID,
		AdminEmail: in.AdminEmail,
		AuthMode:   in.AuthMode,
		AuthState:  string(models.AuthStatePending),
		ConfigDir:  p.paths.ProjectConfigDir(in.Slug),
		DriveDir:   p.paths.ProjectWorkDir(in.Slug),
		Enabled:    enabled,
		CreatedBy:  operator,
		CreatedAt:  nowUTC(),
	}
	row.UpdatedAt = row.CreatedAt
	if err := p.writeSection(cfg, row); err != nil {
		return ProjectView{}, err
	}
	if err := cfg.Save(); err != nil {
		return ProjectView{}, err
	}
	if err := p.db.WithContext(ctx).Create(&row).Error; err != nil {
		cfg.RemoveSection(row.Slug)
		_ = cfg.Save()
		return ProjectView{}, fmt.Errorf("projects: cannot store the project: %w", err)
	}
	p.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionProjectCreate,
		Project: row.Slug, Target: row.Name, Detail: describe(row),
	})
	return p.View(ctx, row.Slug)
}
