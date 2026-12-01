package services

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm/clause"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Credential file names inside a project folder.
const (
	ClientSecretsFile  = "client_secrets.json"
	ServiceAccountFile = "oauth2service.json"
	OAuthTokenFile     = "oauth2.txt"
)

// ProjectView is one project as the API and the UI see it.
type ProjectView struct {
	Slug              string                 `json:"slug"`
	Name              string                 `json:"name"`
	AdminEmail        string                 `json:"admin_email"`
	CustomerID        string                 `json:"customer_id"`
	ConfigDir         string                 `json:"config_dir"`
	AuthMode          models.ProjectAuthMode `json:"auth_mode"`
	HasClientSecrets  bool                   `json:"has_client_secrets"`
	HasServiceAccount bool                   `json:"has_service_account"`
	HasOAuthToken     bool                   `json:"has_oauth_token"`
	Enabled           bool                   `json:"enabled"`
	Managed           bool                   `json:"managed"`
	Missing           bool                   `json:"missing"`
	Unmanaged         bool                   `json:"unmanaged"`
	Warnings          []string               `json:"warnings"`
	LastSeenAt        *time.Time             `json:"last_seen_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

// Projects reads the mounted folder and keeps the database cache in sync.
type Projects struct {
	db       *database.DB
	paths    *gam.Paths
	settings *Settings
	audit    *Audit
	log      *slog.Logger

	mu       sync.RWMutex
	sections map[string]string // slug -> gam.cfg section
	// busy reports whether a run is in flight for a slug. It is injected after
	// construction because Runs already depends on Projects; a direct
	// dependency the other way would be an import cycle.
	busy func(string) bool
}

// NewProjects returns the project service.
func NewProjects(db *database.DB, paths *gam.Paths, settings *Settings, audit *Audit, log *slog.Logger) *Projects {
	return &Projects{
		db:       db,
		paths:    paths,
		settings: settings,
		audit:    audit,
		log:      log,
		sections: map[string]string{},
	}
}

// SetBusyChecker wires the run service into the delete guard. Without it Delete
// assumes the project is idle, which is only true in tests.
func (p *Projects) SetBusyChecker(busy func(string) bool) {
	p.mu.Lock()
	p.busy = busy
	p.mu.Unlock()
}

// Paths exposes the mounted folder layout.
func (p *Projects) Paths() *gam.Paths { return p.paths }

// discovery is the raw result of scanning the mount.
type discovery struct {
	views    []ProjectView
	sections map[string]string
}

// List scans the mount and returns every project, missing ones included.
func (p *Projects) List(ctx context.Context) ([]ProjectView, error) {
	found, err := p.discover()
	if err != nil {
		return nil, err
	}
	return p.persist(ctx, found)
}

// Get returns one project.
func (p *Projects) Get(ctx context.Context, slug string) (ProjectView, error) {
	projects, err := p.List(ctx)
	if err != nil {
		return ProjectView{}, err
	}
	for _, project := range projects {
		if project.Slug == slug {
			return project, nil
		}
	}
	return ProjectView{}, NotFound(CodeProjectUnknown, "unknown project %q", slug)
}

// Section returns the gam.cfg section name of a slug.
func (p *Projects) Section(slug string) string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if section, ok := p.sections[slug]; ok {
		return section
	}
	return slug
}

// discover reads gam.cfg and the projects folder without touching the database.
func (p *Projects) discover() (discovery, error) {
	cfg, err := gam.LoadCfg(p.paths.ConfigFile())
	if err != nil {
		return discovery{}, As(err)
	}
	found := discovery{sections: map[string]string{}}
	seen := map[string]bool{}

	for _, section := range cfg.Sections() {
		if strings.EqualFold(section, "DEFAULT") {
			continue
		}
		slug := strings.ToLower(strings.TrimSpace(section))
		if !gam.ValidSlug(slug) {
			slug = gam.Slugify(section)
		}
		if slug == "" || seen[slug] {
			p.log.Warn("ignoring a gam.cfg section that is not a valid slug", "section", section)
			continue
		}
		seen[slug] = true
		found.sections[slug] = section
		found.views = append(found.views, p.viewFor(cfg, slug, section))
	}

	entries, err := os.ReadDir(p.paths.ProjectsDir())
	if err != nil && !os.IsNotExist(err) {
		return discovery{}, As(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		slug := entry.Name()
		if !gam.ValidSlug(slug) || seen[slug] {
			continue
		}
		seen[slug] = true
		found.views = append(found.views, ProjectView{
			Slug:      slug,
			Name:      slug,
			ConfigDir: p.paths.ProjectDir(slug),
			AuthMode:  models.ProjectUnknown,
			Enabled:   true,
			Unmanaged: true,
			Warnings:  []string{"this folder has no section in gam.cfg"},
		})
	}

	sort.Slice(found.views, func(i, j int) bool { return found.views[i].Slug < found.views[j].Slug })
	return found, nil
}

// viewFor builds the view of one section.
func (p *Projects) viewFor(cfg *gam.Cfg, slug, section string) ProjectView {
	view := ProjectView{Slug: slug, Name: section, Managed: true, Enabled: true}
	raw, _ := cfg.Get(section, "config_dir")
	dir, err := p.paths.ResolveConfigDir(slug, raw)
	if err != nil {
		view.Warnings = append(view.Warnings, err.Error())
		dir = p.paths.ProjectDir(slug)
	}
	view.ConfigDir = dir
	view.AdminEmail, _ = cfg.Get(section, "admin_email")
	if view.AdminEmail == "" {
		view.AdminEmail, _ = cfg.Get(section, "admin")
	}
	view.CustomerID, _ = cfg.Get(section, "customer_id")
	if view.CustomerID == "" {
		view.CustomerID, _ = cfg.Get(section, "domain")
	}
	view.HasClientSecrets = fileExists(filepath.Join(dir, ClientSecretsFile))
	view.HasServiceAccount = fileExists(filepath.Join(dir, ServiceAccountFile))
	view.HasOAuthToken = fileExists(filepath.Join(dir, OAuthTokenFile))
	switch {
	case view.HasServiceAccount:
		view.AuthMode = models.ProjectServiceAccount
	case view.HasOAuthToken:
		view.AuthMode = models.ProjectOAuth
	default:
		view.AuthMode = models.ProjectUnknown
		view.Warnings = append(view.Warnings, "no credential file was found in the project folder")
	}
	return view
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// persist writes the scan result to the database and merges the cached state
// (enabled, timestamps) into the returned views.
func (p *Projects) persist(ctx context.Context, found discovery) ([]ProjectView, error) {
	now := time.Now().UTC()
	managed := make([]models.Project, 0, len(found.views))
	for _, view := range found.views {
		if view.Unmanaged {
			continue
		}
		managed = append(managed, models.Project{
			Slug:       view.Slug,
			Name:       view.Name,
			AdminEmail: view.AdminEmail,
			CustomerID: view.CustomerID,
			ConfigDir:  view.ConfigDir,
			Missing:    false,
			LastSeenAt: &now,
			UpdatedAt:  now,
		})
	}
	if len(managed) > 0 {
		err := p.db.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name", "admin_email", "customer_id", "config_dir",
				"missing", "last_seen_at", "updated_at",
			}),
		}).Create(&managed).Error
		if err != nil {
			return nil, As(err)
		}
	}

	slugs := make([]string, 0, len(managed))
	for _, row := range managed {
		slugs = append(slugs, row.Slug)
	}
	missing := p.db.WithContext(ctx).Model(&models.Project{}).Where("missing = ?", false)
	if len(slugs) > 0 {
		missing = missing.Where("slug NOT IN ?", slugs)
	}
	if err := missing.Update("missing", true).Error; err != nil {
		return nil, As(err)
	}

	var rows []models.Project
	if err := p.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, As(err)
	}
	index := make(map[string]models.Project, len(rows))
	for _, row := range rows {
		index[row.Slug] = row
	}

	p.mu.Lock()
	p.sections = found.sections
	p.mu.Unlock()

	views := make([]ProjectView, 0, len(found.views)+len(rows))
	seen := make(map[string]bool, len(found.views))
	for _, view := range found.views {
		seen[view.Slug] = true
		if row, ok := index[view.Slug]; ok && !view.Unmanaged {
			view.Enabled = row.Enabled
			view.LastSeenAt = row.LastSeenAt
			view.UpdatedAt = row.UpdatedAt
		}
		views = append(views, view)
	}
	for _, row := range rows {
		if seen[row.Slug] {
			continue
		}
		views = append(views, ProjectView{
			Slug:       row.Slug,
			Name:       row.Name,
			AdminEmail: row.AdminEmail,
			CustomerID: row.CustomerID,
			ConfigDir:  row.ConfigDir,
			AuthMode:   models.ProjectUnknown,
			Enabled:    row.Enabled,
			Managed:    true,
			Missing:    true,
			Warnings:   []string{"the section was removed from gam.cfg"},
			LastSeenAt: row.LastSeenAt,
			UpdatedAt:  row.UpdatedAt,
		})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Slug < views[j].Slug })
	return views, nil
}
