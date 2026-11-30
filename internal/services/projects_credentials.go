package services

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ivancarlosti/webgam/internal/models"
)

// Credential upload kinds.
const (
	CredentialClientSecrets  = "client_secrets"
	CredentialServiceAccount = "service_account"
)

// SaveCredentials validates and stores one credential JSON file in the
// project's config_dir. Files are written with 0600 and never echoed back.
func (p *Projects) SaveCredentials(ctx context.Context, slug, kind string, content []byte, operator, ip string) (ProjectView, error) {
	row, err := p.BySlug(ctx, slug)
	if err != nil {
		return ProjectView{}, err
	}
	if len(content) == 0 {
		return ProjectView{}, Invalid("file", "the uploaded file is empty")
	}
	if len(content) > 256<<10 {
		return ProjectView{}, Invalid("file", "the file is larger than 256 KiB")
	}
	var payload map[string]any
	if err := json.Unmarshal(content, &payload); err != nil {
		return ProjectView{}, Invalid("file", "the uploaded file is not valid JSON")
	}

	var target, label string
	switch kind {
	case CredentialClientSecrets:
		if !hasOAuthClient(payload) {
			return ProjectView{}, Invalid("file", "expected an OAuth client file with an `installed` or `web` object containing client_id and client_secret")
		}
		target, label = filepath.Join(row.ConfigDir, "client_secrets.json"), "client_secrets.json"
		row.AuthMode = string(models.ProjectOAuth)
	case CredentialServiceAccount:
		if !hasServiceAccount(payload) {
			return ProjectView{}, Invalid("file", "expected a service-account key with type=service_account, client_email and private_key")
		}
		target, label = filepath.Join(row.ConfigDir, "oauth2service.json"), "oauth2service.json"
		row.AuthMode = string(models.ProjectServiceAccount)
	default:
		return ProjectView{}, Invalid("kind", "must be client_secrets or service_account")
	}

	if err := writeFileAtomic(target, content); err != nil {
		return ProjectView{}, err
	}
	row.AuthState = string(p.authState(row))
	p.touch(&row)
	if err := p.db.WithContext(ctx).Save(&row).Error; err != nil {
		return ProjectView{}, fmt.Errorf("projects: cannot save the project: %w", err)
	}
	detail := map[string]any{"kind": kind, "file": label}
	if kind == CredentialServiceAccount {
		if email, ok := payload["client_email"].(string); ok {
			detail["client_email"] = email
		}
	}
	p.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionCredentials,
		Project: row.Slug, Target: label, Detail: detail,
	})
	return p.View(ctx, row.Slug)
}

func hasOAuthClient(payload map[string]any) bool {
	for _, key := range []string{"installed", "web"} {
		if client, ok := payload[key].(map[string]any); ok {
			_, hasID := client["client_id"]
			_, hasSecret := client["client_secret"]
			if hasID && hasSecret {
				return true
			}
		}
	}
	return false
}

func hasServiceAccount(payload map[string]any) bool {
	kind, _ := payload["type"].(string)
	email, _ := payload["client_email"].(string)
	key, _ := payload["private_key"].(string)
	return strings.EqualFold(kind, "service_account") && email != "" && key != ""
}
