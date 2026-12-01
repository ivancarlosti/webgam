package services

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// maxCredentialBytes bounds an uploaded credential file.
const maxCredentialBytes = 1 << 20

var (
	emailPattern    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	customerPattern = regexp.MustCompile(`^[A-Za-z0-9]{4,64}$`)
)

// CreateInput describes a new project.
type CreateInput struct {
	Slug       string `json:"slug"`
	AdminEmail string `json:"admin_email"`
	CustomerID string `json:"customer_id"`
}

// UpdateInput changes the mutable fields. A nil field is left alone.
type UpdateInput struct {
	AdminEmail *string `json:"admin_email"`
	CustomerID *string `json:"customer_id"`
	Enabled    *bool   `json:"enabled"`
}

// Credentials is what the runner needs to build the GAM environment.
type Credentials struct {
	Project        ProjectView
	Section        string
	ServiceAccount string
	OAuthToken     string
}

// CredentialKind names the file being uploaded.
type CredentialKind string

// The credential files a project can hold.
const (
	CredentialClientSecrets  CredentialKind = "client_secrets"
	CredentialServiceAccount CredentialKind = "service_account"
	CredentialOAuthToken     CredentialKind = "oauth_token"
)

// Create makes the project folder and its gam.cfg section.
func (p *Projects) Create(ctx context.Context, operator, clientIP string, input CreateInput) (ProjectView, error) {
	slug := gam.Slugify(input.Slug)
	if slug == "" || !gam.ValidSlug(slug) {
		return ProjectView{}, BadRequest(CodeInvalidRequest, "invalid project name %q", input.Slug)
	}
	if err := validateAdminEmail(input.AdminEmail); err != nil {
		return ProjectView{}, err
	}
	if err := validateCustomerID(input.CustomerID); err != nil {
		return ProjectView{}, err
	}
	if err := p.paths.EnsureProjectDir(slug); err != nil {
		return ProjectView{}, Unavailable(CodeUnavailable, "cannot create the project folder: %v", err)
	}

	cfg, err := gam.LoadCfg(p.paths.ConfigFile())
	if err != nil {
		return ProjectView{}, Unavailable(CodeUnavailable, "%v", err)
	}
	section := gam.SectionName(slug)
	if cfg.HasSection(section) {
		return ProjectView{}, Conflict(CodeInvalidRequest, "the section [%s] already exists", section)
	}
	if err := cfg.Set(section, "config_dir", p.paths.RelativeConfigDir(slug)); err != nil {
		return ProjectView{}, BadRequest(CodeInvalidRequest, "%v", err)
	}
	if input.AdminEmail != "" {
		if err := cfg.Set(section, "admin_email", strings.TrimSpace(input.AdminEmail)); err != nil {
			return ProjectView{}, BadRequest(CodeInvalidRequest, "%v", err)
		}
	}
	if input.CustomerID != "" {
		if err := cfg.Set(section, "customer_id", strings.TrimSpace(input.CustomerID)); err != nil {
			return ProjectView{}, BadRequest(CodeInvalidRequest, "%v", err)
		}
	}
	// The console never needs a browser or update checks.
	if _, ok := cfg.Get("DEFAULT", "no_browser"); !ok {
		if err := cfg.Set("DEFAULT", "no_browser", "true"); err != nil {
			return ProjectView{}, BadRequest(CodeInvalidRequest, "%v", err)
		}
	}
	if _, ok := cfg.Get("DEFAULT", "no_update_check"); !ok {
		if err := cfg.Set("DEFAULT", "no_update_check", "true"); err != nil {
			return ProjectView{}, BadRequest(CodeInvalidRequest, "%v", err)
		}
	}
	if err := cfg.Save(); err != nil {
		return ProjectView{}, Unavailable(CodeUnavailable, "cannot write gam.cfg: %v", err)
	}

	p.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionProjectEdit,
		Project: slug, Target: section, Detail: "created",
	})
	return p.Get(ctx, slug)
}

// Update writes the editable fields, gam.cfg being the source of truth for the
// Google side values.
func (p *Projects) Update(ctx context.Context, operator, clientIP, slug string, input UpdateInput) (ProjectView, error) {
	view, err := p.Get(ctx, slug)
	if err != nil {
		return ProjectView{}, err
	}
	if view.Unmanaged || view.Missing {
		return ProjectView{}, Conflict(CodeProjectUnknown, "the project is not managed; refresh the list first")
	}
	if input.AdminEmail != nil {
		if err := validateAdminEmail(*input.AdminEmail); err != nil {
			return ProjectView{}, err
		}
	}
	if input.CustomerID != nil {
		if err := validateCustomerID(*input.CustomerID); err != nil {
			return ProjectView{}, err
		}
	}

	section := p.Section(slug)
	cfg, err := gam.LoadCfg(p.paths.ConfigFile())
	if err != nil {
		return ProjectView{}, Unavailable(CodeUnavailable, "%v", err)
	}
	changed := false
	if input.AdminEmail != nil {
		if err := cfg.Set(section, "admin_email", strings.TrimSpace(*input.AdminEmail)); err != nil {
			return ProjectView{}, BadRequest(CodeInvalidRequest, "%v", err)
		}
		changed = true
	}
	if input.CustomerID != nil {
		if err := cfg.Set(section, "customer_id", strings.TrimSpace(*input.CustomerID)); err != nil {
			return ProjectView{}, BadRequest(CodeInvalidRequest, "%v", err)
		}
		changed = true
	}
	if changed {
		if err := cfg.Save(); err != nil {
			return ProjectView{}, Unavailable(CodeUnavailable, "cannot write gam.cfg: %v", err)
		}
	}
	if input.Enabled != nil {
		if err := p.db.WithContext(ctx).Model(&models.Project{}).
			Where("slug = ?", slug).Update("enabled", *input.Enabled).Error; err != nil {
			return ProjectView{}, As(err)
		}
	}
	p.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionProjectEdit,
		Project: slug, Target: section, Detail: "updated",
	})
	return p.Get(ctx, slug)
}

// Credentials resolves the files the runner will point GAM at. The project must
// exist, be managed, be enabled and carry a usable credential.
func (p *Projects) Credentials(ctx context.Context, slug string) (Credentials, error) {
	view, err := p.Get(ctx, slug)
	if err != nil {
		return Credentials{}, err
	}
	if view.Unmanaged || view.Missing {
		return Credentials{}, Conflict(CodeProjectUnknown, "the project folder is not ready; refresh the list first")
	}
	if !view.Enabled {
		return Credentials{}, Forbidden(CodeProjectDisabled, "the project is disabled")
	}
	credentials := Credentials{Project: view, Section: p.Section(slug)}
	if view.HasServiceAccount {
		credentials.ServiceAccount = filepath.Join(view.ConfigDir, ServiceAccountFile)
	}
	if view.HasOAuthToken {
		credentials.OAuthToken = filepath.Join(view.ConfigDir, OAuthTokenFile)
	}
	if credentials.ServiceAccount == "" && credentials.OAuthToken == "" {
		return Credentials{}, BadRequest(CodeInvalidRequest, "the project has no oauth2service.json or oauth2.txt")
	}
	return credentials, nil
}

// SaveCredential stores an uploaded credential file with 0600 permissions.
func (p *Projects) SaveCredential(ctx context.Context, operator, clientIP, slug string, kind CredentialKind, content []byte) (ProjectView, error) {
	if len(content) == 0 {
		return ProjectView{}, BadRequest(CodeInvalidRequest, "the file is empty")
	}
	if len(content) > maxCredentialBytes {
		return ProjectView{}, BadRequest(CodeInvalidRequest, "the file is larger than 1 MiB")
	}
	name, err := credentialFile(kind)
	if err != nil {
		return ProjectView{}, err
	}
	view, err := p.Get(ctx, slug)
	if err != nil {
		return ProjectView{}, err
	}
	if view.Missing {
		return ProjectView{}, Conflict(CodeProjectUnknown, "the section was removed from gam.cfg")
	}
	// Service account and client secrets are JSON documents; validate before
	// they reach GAM, which fails in obscure ways on a malformed file.
	if kind != CredentialOAuthToken {
		var document map[string]any
		if err := json.Unmarshal(content, &document); err != nil {
			return ProjectView{}, BadRequest(CodeInvalidRequest, "the file is not valid JSON: %v", err)
		}
		if kind == CredentialServiceAccount {
			for _, field := range []string{"type", "client_email", "private_key"} {
				if _, ok := document[field]; !ok {
					return ProjectView{}, BadRequest(CodeInvalidRequest, "the service account file is missing %q", field)
				}
			}
		}
	}
	if err := os.MkdirAll(view.ConfigDir, 0o750); err != nil {
		return ProjectView{}, Unavailable(CodeUnavailable, "cannot create %s: %v", view.ConfigDir, err)
	}
	target := filepath.Join(view.ConfigDir, name)
	if err := os.WriteFile(target, content, 0o600); err != nil {
		return ProjectView{}, Unavailable(CodeUnavailable, "cannot write %s: %v", target, err)
	}
	p.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionProjectCred,
		Project: slug, Target: name, Detail: "uploaded",
	})
	return p.Get(ctx, slug)
}

// DeleteCredential removes one credential file from the project folder.
func (p *Projects) DeleteCredential(ctx context.Context, operator, clientIP, slug string, kind CredentialKind) (ProjectView, error) {
	name, err := credentialFile(kind)
	if err != nil {
		return ProjectView{}, err
	}
	view, err := p.Get(ctx, slug)
	if err != nil {
		return ProjectView{}, err
	}
	target := filepath.Join(view.ConfigDir, name)
	if err := os.Remove(target); err != nil {
		if os.IsNotExist(err) {
			return ProjectView{}, NotFound(CodeNotFound, "%s does not exist", name)
		}
		return ProjectView{}, Unavailable(CodeUnavailable, "cannot remove %s: %v", target, err)
	}
	p.audit.Record(ctx, AuditEntry{
		Operator: operator, ClientIP: clientIP, Action: ActionProjectCred,
		Project: slug, Target: name, Detail: "deleted",
	})
	return p.Get(ctx, slug)
}

// credentialFile maps a kind onto the file GAM expects.
func credentialFile(kind CredentialKind) (string, error) {
	switch kind {
	case CredentialClientSecrets:
		return ClientSecretsFile, nil
	case CredentialServiceAccount:
		return ServiceAccountFile, nil
	case CredentialOAuthToken:
		return OAuthTokenFile, nil
	default:
		return "", BadRequest(CodeInvalidRequest, "unknown credential kind %q", kind)
	}
}

func validateAdminEmail(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if !emailPattern.MatchString(value) {
		return BadRequest(CodeInvalidRequest, "%q is not a valid email address", value)
	}
	return nil
}

func validateCustomerID(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if !customerPattern.MatchString(value) {
		return BadRequest(CodeInvalidRequest, "%q is not a valid customer id", value)
	}
	return nil
}
