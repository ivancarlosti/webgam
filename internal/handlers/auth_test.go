package handlers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

func TestSessionOpenMode(t *testing.T) {
	env := newAPIEnv(t, models.AuthNone)
	recorder := env.do(t, http.MethodGet, "/api/auth/session", nil, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body.String())
	}
	payload := decodeBody[struct {
		Mode          string                  `json:"mode"`
		Authenticated bool                    `json:"authenticated"`
		Open          bool                    `json:"open"`
		Defaults      services.SettingsValues `json:"defaults"`
		Locales       []string                `json:"locales"`
		Themes        []string                `json:"themes"`
	}](t, recorder)
	if payload.Mode != "none" || !payload.Authenticated || !payload.Open {
		t.Fatalf("unexpected session: %+v", payload)
	}
	if len(payload.Locales) != 7 || len(payload.Themes) != 3 {
		t.Fatalf("unexpected catalogues: %d locales, %d themes", len(payload.Locales), len(payload.Themes))
	}
	if payload.Defaults.MaxConcurrentRuns != 2 {
		t.Fatalf("defaults were not seeded: %+v", payload.Defaults)
	}
}

func TestHealthAndVersion(t *testing.T) {
	env := newAPIEnv(t, models.AuthNone)
	recorder := env.do(t, http.MethodGet, "/api/health", nil, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("health status = %d: %s", recorder.Code, recorder.Body.String())
	}
	health := decodeBody[map[string]any](t, recorder)
	if health["status"] != "ok" || health["database"] != "ok" {
		t.Fatalf("unexpected health: %v", health)
	}

	recorder = env.do(t, http.MethodGet, "/api/version", nil, "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("version status = %d", recorder.Code)
	}
	versionPayload := decodeBody[map[string]any](t, recorder)
	if versionPayload["version"] != "test" {
		t.Fatalf("unexpected version: %v", versionPayload)
	}
}

func TestAccountModeLoginFlow(t *testing.T) {
	env := newAPIEnv(t, models.AuthAccount)

	if recorder := env.do(t, http.MethodGet, "/api/projects", nil, "", nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous access must be 401, got %d", recorder.Code)
	}

	badLogin := env.do(t, http.MethodPost, "/api/auth/login", map[string]string{
		"login": "admin@example.com", "password": "wrong-password",
	}, "", nil)
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password must be 401, got %d", badLogin.Code)
	}

	login := env.do(t, http.MethodPost, "/api/auth/login", map[string]string{
		"login": "admin@example.com", "password": "this-is-a-long-password",
	}, "", nil)
	if login.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", login.Code, login.Body.String())
	}
	cookie := sessionCookie(login)
	if cookie == "" {
		t.Fatal("login did not set a session cookie")
	}
	if recorder := env.do(t, http.MethodGet, "/api/projects", nil, cookie, nil); recorder.Code != http.StatusOK {
		t.Fatalf("authenticated access failed: %d", recorder.Code)
	}

	logout := env.do(t, http.MethodPost, "/api/auth/logout", nil, cookie, nil)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", logout.Code)
	}
	expired := false
	for _, cookie := range logout.Result().Cookies() {
		if cookie.Name == services.SessionCookieName && cookie.MaxAge < 0 {
			expired = true
		}
	}
	if !expired {
		t.Fatal("logout must expire the cookie")
	}
}

func TestUnknownAPIRoute(t *testing.T) {
	env := newAPIEnv(t, models.AuthNone)
	recorder := env.do(t, http.MethodGet, "/api/does-not-exist", nil, "", nil)
	if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), "not_found") {
		t.Fatalf("unexpected response: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestSPAFallbackWithoutEmbeddedUI(t *testing.T) {
	env := newAPIEnv(t, models.AuthNone)
	recorder := env.do(t, http.MethodGet, "/projects", nil, "", nil)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when the SPA is not embedded, got %d", recorder.Code)
	}
}
