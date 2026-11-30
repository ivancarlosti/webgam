package services

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// ProjectView is a project plus the on-disk state the SPA needs.
type ProjectView struct {
	models.Project
	SectionExists     bool `json:"section_exists"`
	HasClientSecrets  bool `json:"has_client_secrets"`
	HasServiceAccount bool `json:"has_service_account"`
	HasToken          bool `json:"has_token"`
}

// ProjectInput is the create/update payload.
type ProjectInput struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Domain     string `json:"domain"`
	CustomerID string `json:"customer_id"`
	AdminEmail string `json:"admin_email"`
	AuthMode   string `json:"auth_mode"`
	Enabled    *bool  `json:"enabled"`
}

// Projects owns the GAM projects (gam.cfg sections plus their config_dir).
type Projects struct {
	db      *database.DB
	paths   *gam.Paths
	audit   *Audit
	log     *slog.Logger
	resolve func() (string, error)
}

// NewProjects builds the service. resolve returns the GAM binary to execute.
func NewProjects(db *database.DB, paths *gam.Paths, audit *Audit, log *slog.Logger, resolve func() (string, error)) *Projects {
	return &Projects{db: db, paths: paths, audit: audit, log: log, resolve: resolve}
}

var (
	slugPattern     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,31}$`)
	domainPattern   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	customerPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// reservedSections are names GAM itself owns.
var reservedSections = map[string]bool{"default": true, "global": true}

// List returns every project with its on-disk state.
func (p *Projects) List(ctx context.Context) ([]ProjectView, error) {
	var rows []models.Project
	if err := p.db.WithContext(ctx).Order("slug ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("projects: cannot list: %w", err)
	}
	cfg, _ := gam.LoadCfg(p.paths.ConfigFile())
	out := make([]ProjectView, 0, len(rows))
	for _, row := range rows {
		view := ProjectView{Project: row}
		if cfg != nil {
			view.SectionExists = cfg.HasSection(row.Slug)
		}
		view.HasClientSecrets, view.HasServiceAccount, view.HasToken = p.credentialFiles(row.ConfigDir)
		out = append(out, view)
	}
	return out, nil
}

// BySlug returns one project.
func (p *Projects) BySlug(ctx context.Context, slug string) (models.Project, error) {
	var row models.Project
	err := p.db.WithContext(ctx).Where("slug = ?", slug).First(&row).Error
	if err != nil {
		if isNotFound(err) {
			return models.Project{}, ErrNotFound
		}
		return models.Project{}, fmt.Errorf("projects: cannot load %q: %w", slug, err)
	}
	return row, nil
}

// View builds the API view of one project.
func (p *Projects) View(ctx context.Context, slug string) (ProjectView, error) {
	row, err := p.BySlug(ctx, slug)
	if err != nil {
		return ProjectView{}, err
	}
	cfg, _ := gam.LoadCfg(p.paths.ConfigFile())
	view := ProjectView{Project: row}
	if cfg != nil {
		view.SectionExists = cfg.HasSection(row.Slug)
	}
	view.HasClientSecrets, view.HasServiceAccount, view.HasToken = p.credentialFiles(row.ConfigDir)
	return view, nil
}

// validateInput normalises and validates the operator payload.
func validateInput(in ProjectInput, creating bool) (ProjectInput, error) {
	in.Slug = strings.TrimSpace(in.Slug)
	in.Name = strings.TrimSpace(in.Name)
	in.Domain = strings.ToLower(strings.TrimSpace(in.Domain))
	in.CustomerID = strings.TrimSpace(in.CustomerID)
	in.AdminEmail = strings.ToLower(strings.TrimSpace(in.AdminEmail))
	in.AuthMode = strings.TrimSpace(in.AuthMode)

	if creating {
		if !slugPattern.MatchString(in.Slug) {
			return in, Invalid("slug", "must start with a letter and use only letters, digits, `_` and `-` (max 32 characters)")
		}
		if reservedSections[strings.ToLower(in.Slug)] {
			return in, Invalid("slug", "%q is reserved by GAM", in.Slug)
		}
	}
	if in.Name == "" || len(in.Name) > 190 {
		return in, Invalid("name", "must be between 1 and 190 characters")
	}
	if in.Domain != "" && !domainPattern.MatchString(in.Domain) {
		return in, Invalid("domain", "must be a bare domain such as example.com")
	}
	if in.CustomerID != "" && !customerPattern.MatchString(in.CustomerID) {
		return in, Invalid("customer_id", "must be `my_customer` or a customer identifier")
	}
	if in.AdminEmail != "" && (!strings.Contains(in.AdminEmail, "@") || len(in.AdminEmail) > 190) {
		return in, Invalid("admin_email", "must be an e-mail address")
	}
	if in.AuthMode == "" {
		in.AuthMode = string(models.ProjectOAuth)
	}
	if !models.ProjectAuthMode(in.AuthMode).Valid() {
		return in, Invalid("auth_mode", "must be oauth2 or service_account")
	}
	return in, nil
}

// describe returns the audit detail of a project.
func describe(row models.Project) map[string]any {
	return map[string]any{
		"slug":        row.Slug,
		"domain":      row.Domain,
		"customer_id": row.CustomerID,
		"admin_email": row.AdminEmail,
		"auth_mode":   row.AuthMode,
		"enabled":     row.Enabled,
	}
}

func (p *Projects) touch(row *models.Project) {
	row.UpdatedAt = time.Now().UTC()
}
