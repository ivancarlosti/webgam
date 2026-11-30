package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ivancarlosti/webgam/internal/models"
)

func TestCredentialsUpload(t *testing.T) {
	env := newTestEnv(t, defaultFakeGam)
	ctx := context.Background()
	project := env.createProject(t, "acme")

	secrets := []byte(`{"installed":{"client_id":"id.apps.googleusercontent.com","client_secret":"secret","redirect_uris":["http://localhost"]}}`)
	view, err := env.Projects.SaveCredentials(ctx, "acme", CredentialClientSecrets, secrets, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("save client secrets: %v", err)
	}
	if !view.HasClientSecrets {
		t.Fatal("has_client_secrets should be true")
	}
	if view.AuthMode != string(models.ProjectOAuth) {
		t.Fatalf("auth_mode = %q", view.AuthMode)
	}
	if view.AuthState != string(models.AuthStatePending) {
		t.Fatalf("auth_state = %q, want pending", view.AuthState)
	}
	info, err := os.Stat(filepath.Join(project.ConfigDir, "client_secrets.json"))
	if err != nil {
		t.Fatalf("client_secrets.json missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("client_secrets.json permissions = %o", info.Mode().Perm())
	}

	if _, err := env.Projects.SaveCredentials(ctx, "acme", CredentialClientSecrets, []byte(`{"installed":{"client_id":"only"}}`), "tester", "127.0.0.1"); err == nil {
		t.Fatal("an incomplete client file must be rejected")
	}
	if _, err := env.Projects.SaveCredentials(ctx, "acme", "unknown", secrets, "tester", "127.0.0.1"); err == nil {
		t.Fatal("an unknown credential kind must be rejected")
	}

	serviceAccount := []byte(`{"type":"service_account","client_email":"sa@acme.iam.gserviceaccount.com","private_key":"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\n"}`)
	view, err = env.Projects.SaveCredentials(ctx, "acme", CredentialServiceAccount, serviceAccount, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("save service account: %v", err)
	}
	if !view.HasServiceAccount || view.AuthMode != string(models.ProjectServiceAccount) {
		t.Fatalf("unexpected view: %+v", view)
	}
	if view.AuthState != string(models.AuthStateReady) {
		t.Fatalf("auth_state = %q, want ready (admin_email is set)", view.AuthState)
	}
}
