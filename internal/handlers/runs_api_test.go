package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/ivancarlosti/webgam/internal/models"
)

func TestRunAPI(t *testing.T) {
	env := newAPIEnv(t, models.AuthNone)
	if created := env.do(t, http.MethodPost, "/api/projects", map[string]any{
		"slug": "acme", "name": "Acme", "admin_email": "admin@acme.test",
	}, "", nil); created.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", created.Code, created.Body.String())
	}

	started := env.do(t, http.MethodPost, "/api/runs", map[string]any{"project": "acme", "command": "env"}, "", nil)
	if started.Code != http.StatusAccepted {
		t.Fatalf("start run: %d %s", started.Code, started.Body.String())
	}
	run := decodeBody[models.Run](t, started)
	if len(run.Argv) != 1 || run.Argv[0] != "env" {
		t.Fatalf("unexpected argv: %#v", run.Argv)
	}
	final := waitForRun(t, env, run.ID)
	if final.Status != string(models.RunSucceeded) || !strings.Contains(final.Output, "SECTION=acme") {
		t.Fatalf("unexpected run: %+v", final)
	}

	detail := env.do(t, http.MethodGet, fmt.Sprintf("/api/runs/%d", run.ID), nil, "", nil)
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "SECTION=acme") {
		t.Fatalf("detail: %d %s", detail.Code, detail.Body.String())
	}

	stream := env.do(t, http.MethodGet, fmt.Sprintf("/api/runs/%d/stream", run.ID), nil, "", nil)
	if stream.Code != http.StatusOK {
		t.Fatalf("stream: %d", stream.Code)
	}
	if contentType := stream.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("unexpected stream content type: %q", contentType)
	}
	body := stream.Body.String()
	if !strings.Contains(body, "event: snapshot") || !strings.Contains(body, "event: end") {
		t.Fatalf("unexpected stream body: %q", body)
	}

	forbidden := env.do(t, http.MethodPost, "/api/runs", map[string]any{"project": "acme", "command": "select other"}, "", nil)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("select must be 403, got %d %s", forbidden.Code, forbidden.Body.String())
	}

	cancellable := env.do(t, http.MethodPost, "/api/runs", map[string]any{"project": "acme", "command": "slow"}, "", nil)
	if cancellable.Code != http.StatusAccepted {
		t.Fatalf("start slow run: %d %s", cancellable.Code, cancellable.Body.String())
	}
	slow := decodeBody[models.Run](t, cancellable)
	busy := env.do(t, http.MethodPost, "/api/runs", map[string]any{"project": "acme", "command": "env"}, "", nil)
	if busy.Code != http.StatusConflict {
		t.Fatalf("second run must be 409, got %d", busy.Code)
	}
	if cancelled := env.do(t, http.MethodPost, fmt.Sprintf("/api/runs/%d/cancel", slow.ID), nil, "", nil); cancelled.Code != http.StatusNoContent {
		t.Fatalf("cancel: %d", cancelled.Code)
	}
	if final := waitForRun(t, env, slow.ID); final.Status != string(models.RunCanceled) {
		t.Fatalf("status = %q, want canceled", final.Status)
	}

	runs := env.do(t, http.MethodGet, "/api/runs?project=acme", nil, "", nil)
	if runs.Code != http.StatusOK {
		t.Fatalf("list runs: %d", runs.Code)
	}
}

func TestTokenAPI(t *testing.T) {
	env := newAPIEnv(t, models.AuthAccount)
	login := env.do(t, http.MethodPost, "/api/auth/login", map[string]string{
		"login": "admin@example.com", "password": "this-is-a-long-password",
	}, "", nil)
	cookie := sessionCookie(login)
	if cookie == "" {
		t.Fatalf("login failed: %d %s", login.Code, login.Body.String())
	}

	created := env.do(t, http.MethodPost, "/api/tokens", map[string]string{"name": "ci"}, cookie, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create token: %d %s", created.Code, created.Body.String())
	}
	issued := decodeBody[struct {
		ID    uint   `json:"id"`
		Token string `json:"token"`
	}](t, created)
	if !strings.HasPrefix(issued.Token, "wg_") {
		t.Fatalf("unexpected token: %q", issued.Token)
	}

	bearer := map[string]string{"Authorization": "Bearer " + issued.Token}
	if recorder := env.do(t, http.MethodGet, "/api/projects", nil, "", bearer); recorder.Code != http.StatusOK {
		t.Fatalf("token auth failed: %d", recorder.Code)
	}
	if recorder := env.do(t, http.MethodGet, "/api/projects", nil, "", map[string]string{"Authorization": "Bearer wg_invalid"}); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token must be 401, got %d", recorder.Code)
	}
	if recorder := env.do(t, http.MethodGet, "/api/projects", nil, "", nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous access must be 401, got %d", recorder.Code)
	}

	if revoked := env.do(t, http.MethodDelete, fmt.Sprintf("/api/tokens/%d", issued.ID), nil, cookie, nil); revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", revoked.Code)
	}
	if recorder := env.do(t, http.MethodGet, "/api/projects", nil, "", bearer); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token must be 401, got %d", recorder.Code)
	}
}
