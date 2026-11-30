package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

func waitForRun(t *testing.T, env *apiEnv, id uint) models.Run {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		run, err := env.Runs.Get(context.Background(), id)
		if err != nil {
			t.Fatalf("get run: %v", err)
		}
		if models.RunStatus(run.Status).Terminal() {
			return run
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("run %d did not finish", id)
	return models.Run{}
}

func TestProjectAPI(t *testing.T) {
	env := newAPIEnv(t, models.AuthNone)

	created := env.do(t, http.MethodPost, "/api/projects", map[string]any{
		"slug": "acme", "name": "Acme", "domain": "acme.test",
		"admin_email": "admin@acme.test", "auth_mode": "oauth2",
	}, "", nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	project := decodeBody[services.ProjectView](t, created)
	if project.Slug != "acme" || !project.SectionExists {
		t.Fatalf("unexpected project: %+v", project)
	}

	if duplicate := env.do(t, http.MethodPost, "/api/projects", map[string]any{"slug": "acme", "name": "Dup"}, "", nil); duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate must be 409, got %d", duplicate.Code)
	}

	list := env.do(t, http.MethodGet, "/api/projects", nil, "", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list: %d", list.Code)
	}
	listed := decodeBody[struct {
		Projects []services.ProjectView `json:"projects"`
	}](t, list)
	if len(listed.Projects) != 1 {
		t.Fatalf("expected one project, got %d", len(listed.Projects))
	}

	updated := env.do(t, http.MethodPut, "/api/projects/acme", map[string]any{
		"name": "Acme Corp", "domain": "acme.test", "admin_email": "admin@acme.test", "auth_mode": "service_account",
	}, "", nil)
	if updated.Code != http.StatusOK {
		t.Fatalf("update: %d %s", updated.Code, updated.Body.String())
	}
	if view := decodeBody[services.ProjectView](t, updated); view.Name != "Acme Corp" {
		t.Fatalf("update not applied: %+v", view)
	}

	credentials := env.do(t, http.MethodPost, "/api/projects/acme/credentials",
		multipartUpload(t, services.CredentialServiceAccount, []byte(`{"type":"service_account","client_email":"sa@acme.iam.gserviceaccount.com","private_key":"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\n"}`)),
		"", nil)
	if credentials.Code != http.StatusOK {
		t.Fatalf("credentials: %d %s", credentials.Code, credentials.Body.String())
	}
	if view := decodeBody[services.ProjectView](t, credentials); !view.HasServiceAccount {
		t.Fatalf("service account not stored: %+v", view)
	}

	verified := env.do(t, http.MethodPost, "/api/projects/acme/verify", nil, "", nil)
	if verified.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", verified.Code, verified.Body.String())
	}
	if result := decodeBody[services.VerifyResult](t, verified); !result.OK || result.Version != "7.53.01" || result.Section != "acme" {
		t.Fatalf("unexpected verify result: %+v", result)
	}

	if imported := env.do(t, http.MethodPost, "/api/projects/import", nil, "", nil); imported.Code != http.StatusOK {
		t.Fatalf("import: %d", imported.Code)
	}

	if deleted := env.do(t, http.MethodDelete, "/api/projects/acme", nil, "", nil); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", deleted.Code)
	}
	if missing := env.do(t, http.MethodGet, "/api/projects/acme", nil, "", nil); missing.Code != http.StatusNotFound {
		t.Fatalf("deleted project must be 404, got %d", missing.Code)
	}
}
