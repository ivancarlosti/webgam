package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/services"
)

// TestSettingsPayloadCarriesTheFormOptions guards the regression behind the
// blanked selects: a save answers the same shape as a read, options included.
func TestSettingsPayloadCarriesTheFormOptions(t *testing.T) {
	server := &Server{settings: services.NewSettings(nil, &config.Config{})}
	payload := server.settingsPayload(services.Values{DefaultTheme: "dark"})
	for _, key := range []string{"values", "defaults", "locales", "themes"} {
		if _, ok := payload[key]; !ok {
			t.Errorf("the payload has no %q: %v", key, payload)
		}
	}
	values, ok := payload["values"].(services.Values)
	if !ok || values.DefaultTheme != "dark" {
		t.Errorf("values = %#v", payload["values"])
	}
}

func TestSafeRedirect(t *testing.T) {
	cases := map[string]string{
		"":                    "/",
		"/":                   "/",
		"/runs/12":            "/runs/12",
		"https://evil.test":   "/",
		"//evil.test":         "/",
		"javascript:alert(1)": "/",
		"/ok\\path":           "/",
	}
	for input, want := range cases {
		if got := safeRedirect(input); got != want {
			t.Errorf("safeRedirect(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBearerSecret(t *testing.T) {
	cases := []struct {
		authorization string
		apiToken      string
		want          string
	}{
		{"Bearer wg_abc", "", "wg_abc"},
		{"bearer   wg_abc  ", "", "wg_abc"},
		{"", "wg_xyz", "wg_xyz"},
		{"Basic dXNlcg==", "", ""},
		{"", "", ""},
	}
	for _, testCase := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/runs", nil)
		if testCase.authorization != "" {
			c.Request.Header.Set("Authorization", testCase.authorization)
		}
		if testCase.apiToken != "" {
			c.Request.Header.Set("X-API-Token", testCase.apiToken)
		}
		if got := bearerSecret(c); got != testCase.want {
			t.Errorf("bearerSecret(%q, %q) = %q, want %q",
				testCase.authorization, testCase.apiToken, got, testCase.want)
		}
	}
}

func TestQueryInt(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/api/runs?limit=25&offset=nope", nil)
	if got := queryInt(c, "limit", 50); got != 25 {
		t.Errorf("limit = %d, want 25", got)
	}
	if got := queryInt(c, "offset", 7); got != 7 {
		t.Errorf("offset = %d, want the fallback 7", got)
	}
	if got := queryInt(c, "missing", 3); got != 3 {
		t.Errorf("missing = %d, want the fallback 3", got)
	}
}

// newTestRouter mounts only the CSRF middleware, which needs nothing but a
// configuration value.
func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	server := &Server{cfg: &config.Config{AppURL: "https://webgam.example"}}
	router := gin.New()
	router.Use(server.csrf())
	handler := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	router.GET("/api/session", handler)
	router.POST("/api/session", handler)
	router.POST("/api/v1/runs", handler)
	return router
}

func TestCSRFRequiresMatchingHeader(t *testing.T) {
	router := newTestRouter(t)

	// A safe request seeds the cookie.
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/session", nil))
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != csrfCookie || cookies[0].Value == "" {
		t.Fatalf("the CSRF cookie was not seeded: %v", cookies)
	}
	if !cookies[0].Secure || cookies[0].HttpOnly {
		t.Errorf("the CSRF cookie must be Secure and readable by the SPA")
	}

	// The same request without the header is a cross-site request.
	request := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader("{}"))
	request.AddCookie(cookies[0])
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 without the header", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "csrf_failed") {
		t.Errorf("unexpected body: %s", recorder.Body.String())
	}

	// A wrong header is rejected too.
	request = httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader("{}"))
	request.AddCookie(cookies[0])
	request.Header.Set(csrfHeader, "not-the-cookie")
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 with a wrong header", recorder.Code)
	}

	// The matching header passes.
	request = httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader("{}"))
	request.AddCookie(cookies[0])
	request.Header.Set(csrfHeader, cookies[0].Value)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 with a valid CSRF pair", recorder.Code)
	}
}

func TestCSRFExemptsTheTokenAPI(t *testing.T) {
	router := newTestRouter(t)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/runs", strings.NewReader("{}")))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: the token API must not need a CSRF token", recorder.Code)
	}
}
