package handlers

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/services"
)

type sessionResponse struct {
	Mode          string                  `json:"mode"`
	Authenticated bool                    `json:"authenticated"`
	Open          bool                    `json:"open"`
	Operator      *services.Identity      `json:"operator,omitempty"`
	Captcha       captchaView             `json:"captcha"`
	Keycloak      keycloakView            `json:"keycloak"`
	Defaults      services.SettingsValues `json:"defaults"`
	Version       versionInfo             `json:"version"`
	GamVersion    string                  `json:"gam_version"`
	Locales       []string                `json:"locales"`
	Themes        []string                `json:"themes"`
}

type captchaView struct {
	Enabled bool   `json:"enabled"`
	SiteKey string `json:"site_key,omitempty"`
}

type keycloakView struct {
	Enabled bool `json:"enabled"`
}

type versionInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Go      string `json:"go"`
}

// currentIdentity resolves the caller without the protected middleware.
func (s *Server) currentIdentity(c *gin.Context) services.Identity {
	if s.Auth.Open() {
		return services.OpenIdentity()
	}
	identity, _ := s.Auth.ParseSession(services.SessionCookieFromRequest(c.Request))
	return identity
}

// session is intentionally public: the login page needs the mode, the captcha
// site key and the defaults before anybody is authenticated.
func (s *Server) session(c *gin.Context) {
	identity := s.currentIdentity(c)
	siteKey, captchaEnabled := s.Auth.Captcha()
	response := sessionResponse{
		Mode:          string(s.Auth.Mode()),
		Authenticated: identity.Authenticated,
		Open:          s.Auth.Open(),
		Captcha:       captchaView{Enabled: captchaEnabled, SiteKey: siteKey},
		Keycloak:      keycloakView{Enabled: s.Auth.KeycloakEnabled()},
		Defaults:      s.Settings.Current(),
		Version:       versionInfo{Version: s.Info.Version, Commit: s.Info.Commit, Go: s.Info.Go},
		Locales:       config.SupportedLocales,
		Themes:        config.SupportedThemes,
	}
	if identity.Authenticated {
		copyIdentity := identity
		response.Operator = &copyIdentity
	}
	if version, err := s.Gam.Version(c.Request.Context()); err == nil {
		response.GamVersion = version
	}
	c.JSON(http.StatusOK, response)
}

type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Captcha  string `json:"captcha"`
}

// login handles the account mode (and accepts anything in none mode).
func (s *Server) login(c *gin.Context) {
	var req loginRequest
	if !s.decodeJSON(c, &req) {
		return
	}
	identity, err := s.Auth.Login(c.Request.Context(), req.Login, req.Password, req.Captcha, c.ClientIP())
	if err != nil {
		s.Audit.Log(c.Request.Context(), services.Entry{
			Operator: req.Login, ClientIP: c.ClientIP(),
			Action: services.ActionLoginFailed, Err: err,
		})
		s.fail(c, err)
		return
	}
	s.Auth.SetSessionCookie(c.Writer, identity)
	s.Audit.Log(c.Request.Context(), services.Entry{
		Operator: identity.Display(), ClientIP: c.ClientIP(), Action: services.ActionLogin,
		Detail: map[string]any{"mode": string(s.Auth.Mode()), "kind": identity.Kind},
	})
	c.JSON(http.StatusOK, gin.H{"authenticated": true, "operator": identity})
}

// logout clears the session cookie.
func (s *Server) logout(c *gin.Context) {
	identity := s.currentIdentity(c)
	s.Auth.ClearSessionCookie(c.Writer)
	if identity.Authenticated {
		s.Audit.Log(c.Request.Context(), services.Entry{
			Operator: identity.Display(), ClientIP: c.ClientIP(), Action: services.ActionLogout,
		})
	}
	c.Status(http.StatusNoContent)
}

// keycloakStart redirects to the OIDC provider with a fresh state and PKCE.
func (s *Server) keycloakStart(c *gin.Context) {
	if !s.Auth.KeycloakEnabled() {
		s.fail(c, fmt.Errorf("%w: keycloak is not the configured authentication mode", services.ErrNotFound))
		return
	}
	state := crypto.RandomToken(24)
	verifier := crypto.RandomToken(32)
	target, err := s.Auth.KeycloakAuthURL(c.Request.Context(), state, verifier)
	if err != nil {
		s.logWarn(c, "cannot start the OIDC flow", err)
		s.fail(c, fmt.Errorf("%w: the OIDC provider is unreachable", services.ErrNotFound))
		return
	}
	s.Auth.SetOAuthState(c.Writer, state, verifier)
	c.Redirect(http.StatusFound, target)
}

// keycloakCallback validates the state, exchanges the code and opens a session.
func (s *Server) keycloakCallback(c *gin.Context) {
	expected, verifier, ok := s.Auth.ReadOAuthState(c.Request)
	s.Auth.ClearOAuthState(c.Writer)
	state := c.Query("state")
	if !ok || !crypto.Equal(state, expected) {
		s.Audit.Log(c.Request.Context(), services.Entry{
			ClientIP: c.ClientIP(), Action: services.ActionLoginFailed,
			Err: fmt.Errorf("OIDC state mismatch or expired"),
		})
		c.Redirect(http.StatusFound, "/login?error=state")
		return
	}
	identity, err := s.Auth.KeycloakExchange(c.Request.Context(), c.Query("code"), verifier)
	if err != nil {
		s.Audit.Log(c.Request.Context(), services.Entry{
			ClientIP: c.ClientIP(), Action: services.ActionLoginFailed, Err: err,
		})
		c.Redirect(http.StatusFound, "/login?error=oidc")
		return
	}
	s.Auth.SetSessionCookie(c.Writer, identity)
	s.Audit.Log(c.Request.Context(), services.Entry{
		Operator: identity.Display(), ClientIP: c.ClientIP(), Action: services.ActionLogin,
		Detail: map[string]any{"mode": "keycloak"},
	})
	c.Redirect(http.StatusFound, "/")
}
