package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

// newLogoutServer mounts only the logout handler: the test drives it directly,
// with no database or audit store behind it.
func newLogoutServer(t *testing.T, mode models.AuthMode, issuer, postLogout string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		AppURL:     "https://webgam.example",
		AuthMethod: mode,
		Keycloak: config.Keycloak{
			Issuer: issuer, ClientID: "webgam", ClientSecret: "secret", PostLogoutRedirect: postLogout,
		},
	}
	server := &Server{
		cfg:  cfg,
		auth: services.NewAuth(cfg),
		log:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	router := gin.New()
	router.GET("/api/auth/keycloak/logout", server.keycloakLogout)
	return router
}

// clearedCookies maps the Set-Cookie headers of a response by name.
func clearedCookies(t *testing.T, recorder *httptest.ResponseRecorder) map[string]*http.Cookie {
	t.Helper()
	cookies := map[string]*http.Cookie{}
	for _, cookie := range recorder.Result().Cookies() {
		cookies[cookie.Name] = cookie
	}
	return cookies
}

func TestKeycloakLogoutNeedsTheKeycloakMode(t *testing.T) {
	router := newLogoutServer(t, models.AuthAccount, "", "")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/auth/keycloak/logout", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 outside AUTH_METHOD=keycloak", recorder.Code)
	}
}

// TestKeycloakLogoutRedirectsToTheProvider is the regression: the endpoint must
// carry the id_token of the login to the end_session_endpoint, or Keycloak
// keeps the SSO session alive.
func TestKeycloakLogoutRedirectsToTheProvider(t *testing.T) {
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":                 provider.URL,
			"authorization_endpoint": provider.URL + "/auth",
			"token_endpoint":         provider.URL + "/token",
			"end_session_endpoint":   provider.URL + "/logout",
		})
	}))
	defer provider.Close()

	router := newLogoutServer(t, models.AuthKeycloak, provider.URL, "https://webgam.example/")
	request := httptest.NewRequest(http.MethodGet, "/api/auth/keycloak/logout", nil)
	request.AddCookie(&http.Cookie{Name: services.SessionCookie, Value: "not-a-signed-session"})
	request.AddCookie(&http.Cookie{Name: services.IDTokenCookie, Value: "header.payload.signature"})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", recorder.Code)
	}
	location, err := url.Parse(recorder.Header().Get("Location"))
	if err != nil {
		t.Fatalf("Location = %q: %v", recorder.Header().Get("Location"), err)
	}
	if location.Scheme+"://"+location.Host+location.Path != provider.URL+"/logout" {
		t.Errorf("Location = %q, want the end_session_endpoint", location)
	}
	query := location.Query()
	for key, want := range map[string]string{
		"client_id":                "webgam",
		"id_token_hint":            "header.payload.signature",
		"post_logout_redirect_uri": "https://webgam.example/",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}

	cookies := clearedCookies(t, recorder)
	for name, path := range map[string]string{
		services.SessionCookie: "/",
		services.OIDCCookie:    "/",
		services.IDTokenCookie: "/api/auth/keycloak",
	} {
		cookie, ok := cookies[name]
		if !ok {
			t.Fatalf("cookie %q was not cleared: %v", name, cookies)
		}
		if cookie.MaxAge >= 0 {
			t.Errorf("cookie %q still lives (Max-Age %d)", name, cookie.MaxAge)
		}
		if cookie.Path != path {
			t.Errorf("cookie %q path = %q, want %q", name, cookie.Path, path)
		}
		if !cookie.HttpOnly {
			t.Errorf("cookie %q must stay HttpOnly", name)
		}
	}
}

// TestKeycloakLogoutSurvivesAnUnreachableProvider keeps the local logout
// working when discovery fails, which is the best that can be done offline.
func TestKeycloakLogoutSurvivesAnUnreachableProvider(t *testing.T) {
	router := newLogoutServer(t, models.AuthKeycloak, "http://127.0.0.1:1/realms/test", "")
	request := httptest.NewRequest(http.MethodGet, "/api/auth/keycloak/logout", nil)
	request.AddCookie(&http.Cookie{Name: services.IDTokenCookie, Value: "header.payload.signature"})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "/" {
		t.Errorf("Location = %q, want the local fallback", location)
	}
	cookies := clearedCookies(t, recorder)
	for _, name := range []string{services.SessionCookie, services.OIDCCookie, services.IDTokenCookie} {
		if _, ok := cookies[name]; !ok {
			t.Errorf("cookie %q was not cleared: %v", name, cookies)
		}
	}
}
