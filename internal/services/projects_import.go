package services

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// ImportSections adopts every gam.cfg section that has no project row yet. It is
// how an existing GAM installation is brought under management.
func (p *Projects) ImportSections(ctx context.Context, operator, ip string) ([]ProjectView, error) {
	cfg, err := gam.LoadCfg(p.paths.ConfigFile())
	if err != nil {
		return nil, err
	}
	var existing []models.Project
	if err := p.db.WithContext(ctx).Find(&existing).Error; err != nil {
		return nil, fmt.Errorf("projects: cannot list: %w", err)
	}
	known := make(map[string]bool, len(existing))
	for _, row := range existing {
		known[strings.ToLower(row.Slug)] = true
	}
	var imported []string
	for _, section := range cfg.Sections() {
		if known[strings.ToLower(section)] {
			continue
		}
		// A corrupt gam.cfg must never create a project whose slug escapes the
		// per-project directory, so the same slug rules apply to imports.
		if !slugPattern.MatchString(section) || reservedSections[strings.ToLower(section)] {
			p.log.Warn("skipping a gam.cfg section with an unusable name", "section", section)
			continue
		}
		configDir := p.absoluteConfigDir(section, cfg)
		adminEmail, _ := cfg.Get(section, "admin_email")
		customerID, _ := cfg.Get(section, "customer_id")
		hasSecrets, hasService, _ := p.credentialFiles(configDir)
		authMode := string(models.ProjectOAuth)
		if hasService {
			authMode = string(models.ProjectServiceAccount)
		}
		row := models.Project{
			Slug:       section,
			Name:       section,
			CustomerID: customerID,
			AdminEmail: strings.ToLower(strings.TrimSpace(adminEmail)),
			AuthMode:   authMode,
			AuthState:  string(models.AuthStateNone),
			ConfigDir:  configDir,
			DriveDir:   p.paths.ProjectWorkDir(section),
			Enabled:    true,
			CreatedBy:  operator,
			CreatedAt:  nowUTC(),
		}
		row.UpdatedAt = row.CreatedAt
		row.AuthState = string(p.authState(row))
		if err := p.paths.EnsureProject(section); err != nil {
			return nil, err
		}
		if err := p.db.WithContext(ctx).Create(&row).Error; err != nil {
			return nil, fmt.Errorf("projects: cannot import %q: %w", section, err)
		}
		if hasSecrets && !hasService {
			p.log.Info("imported a project with client secrets only", "project", section)
		}
		imported = append(imported, section)
	}
	if len(imported) > 0 {
		p.audit.Log(ctx, Entry{
			Operator: operator, ClientIP: ip, Action: ActionSectionsImport,
			Target: strings.Join(imported, ","), Detail: map[string]any{"sections": imported},
		})
	}
	return p.List(ctx)
}

// writeSection mirrors the project into gam.cfg. Credentials are pinned with
// absolute paths so GAM can never fall back to a different config_dir.
func (p *Projects) writeSection(cfg *gam.Cfg, row models.Project) error {
	values := [][2]string{
		{"config_dir", row.ConfigDir},
		{"oauth2file", filepath.Join(row.ConfigDir, "oauth2.txt")},
		{"oauth2servicefile", filepath.Join(row.ConfigDir, "oauth2service.json")},
		{"no_browser", "true"},
	}
	if row.DriveDir != "" {
		values = append(values, [2]string{"drive_dir", row.DriveDir})
	}
	if row.AdminEmail != "" {
		values = append(values, [2]string{"admin_email", row.AdminEmail})
	}
	if row.CustomerID != "" {
		values = append(values, [2]string{"customer_id", row.CustomerID})
	}
	for _, pair := range values {
		if err := cfg.Set(row.Slug, pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}

// absoluteConfigDir resolves the config_dir of an imported section.
func (p *Projects) absoluteConfigDir(section string, cfg *gam.Cfg) string {
	if value, ok := cfg.Get(section, "config_dir"); ok && strings.TrimSpace(value) != "" {
		if filepath.IsAbs(value) {
			return filepath.Clean(value)
		}
		return filepath.Join(p.paths.Root, value)
	}
	return p.paths.ProjectConfigDir(section)
}
