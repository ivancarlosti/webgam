package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Update changes an existing project. The slug (the GAM section name) is
// immutable: renaming it would orphan the credentials directory.
func (p *Projects) Update(ctx context.Context, slug string, in ProjectInput, operator, ip string) (ProjectView, error) {
	row, err := p.BySlug(ctx, slug)
	if err != nil {
		return ProjectView{}, err
	}
	if strings.TrimSpace(in.Slug) != "" && in.Slug != slug {
		return ProjectView{}, Invalid("slug", "cannot be changed; the section name is the project identity")
	}
	in.Slug = slug
	in, err = validateInput(in, false)
	if err != nil {
		return ProjectView{}, err
	}
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	row.Name = in.Name
	row.Domain = in.Domain
	row.CustomerID = in.CustomerID
	row.AdminEmail = in.AdminEmail
	row.AuthMode = in.AuthMode
	p.touch(&row)

	cfg, err := gam.LoadCfg(p.paths.ConfigFile())
	if err != nil {
		return ProjectView{}, err
	}
	if err := p.writeSection(cfg, row); err != nil {
		return ProjectView{}, err
	}
	if err := cfg.Save(); err != nil {
		return ProjectView{}, err
	}
	if err := p.db.WithContext(ctx).Save(&row).Error; err != nil {
		return ProjectView{}, fmt.Errorf("projects: cannot save the project: %w", err)
	}
	p.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionProjectUpdate,
		Project: row.Slug, Target: row.Name, Detail: describe(row),
	})
	return p.View(ctx, row.Slug)
}

// Delete removes the section and the database row. Credential and work files
// stay on disk on purpose: deleting them would be unrecoverable.
func (p *Projects) Delete(ctx context.Context, slug, operator, ip string) error {
	row, err := p.BySlug(ctx, slug)
	if err != nil {
		return err
	}
	cfg, err := gam.LoadCfg(p.paths.ConfigFile())
	if err != nil {
		return err
	}
	cfg.RemoveSection(row.Slug)
	if err := cfg.Save(); err != nil {
		return err
	}
	if err := p.db.WithContext(ctx).Delete(&models.Project{}, row.ID).Error; err != nil {
		return fmt.Errorf("projects: cannot delete the project: %w", err)
	}
	if err := p.db.WithContext(ctx).Where("project_slug = ?", row.Slug).Delete(&models.Job{}).Error; err != nil {
		p.log.Error("cannot delete the jobs of a removed project", "project", row.Slug, "error", err)
	}
	p.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionProjectDelete,
		Project: row.Slug, Target: row.Name, Detail: describe(row),
	})
	return nil
}
