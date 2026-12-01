package httpapi

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

// oidcCookieTTL bounds the time spent at the identity provider.
const oidcCookieTTL = 10 * time.Minute

// callbackPath is where the provider sends the browser back.
const callbackPath = "/api/auth/keycloak/callback"

// redirectURI is the absolute callback URL registered at the provider.
func (s *Server) redirectURI() string {
	return strings.TrimRight(s.cfg.AppURL, "/") + callbackPath
}

// safeRedirect only allows same-origin paths, so the login cannot be used as an
// open redirect.
func safeRedirect(target string) string {
	if target == "" || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return "/"
	}
	if strings.ContainsAny(target, "\\\r\n") {
		return "/"
	}
	return target
}

// keycloakStart begins the authorisation code flow with PKCE.
func (s *Server) keycloakStart(c *gin.Context) {
	if s.auth.Mode() != models.AuthKeycloak {
		s.fail(c, services.NotFound("not_found", "the Keycloak login is not enabled"))
		return
	}
	client := s.auth.Keycloak()
	state, err := crypto.RandomToken(32)
	if err != nil {
		s.fail(c, services.Internal("cannot generate the state: %v", err))
		return
	}
	verifier, err := crypto.RandomToken(48)
	if err != nil {
		s.fail(c, services.Internal("cannot generate the PKCE verifier: %v", err))
		return
	}
	redirect := safeRedirect(c.Query("redirect"))
	cookie, err := s.auth.NewOIDCState(state, verifier, redirect)
	if err != nil {
		s.fail(c, err)
		return
	}
	target, err := client.AuthCodeURL(c.Request.Context(), s.redirectURI(), state, verifier)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.setSessionCookie(c, services.OIDCCookie, cookie, int(oidcCookieTTL.Seconds()))
	c.Redirect(http.StatusFound, target)
}

// keycloakCallback finishes the flow: it verifies the state cookie, exchanges
// the code server-side and turns the identity into a session cookie.
func (s *Server) keycloakCallback(c *gin.Context) {
	if s.auth.Mode() != models.AuthKeycloak {
		s.fail(c, services.NotFound("not_found", "the Keycloak login is not enabled"))
		return
	}
	if providerError := c.Query("error"); providerError != "" {
		s.authFailure(c, providerError)
		return
	}
	raw, err := c.Cookie(services.OIDCCookie)
	if err != nil {
		s.authFailure(c, "missing_state")
		return
	}
	state, ok := s.auth.ParseOIDCState(raw)
	if !ok {
		s.clearCookie(c, services.OIDCCookie)
		s.authFailure(c, "expired_state")
		return
	}
	s.clearCookie(c, services.OIDCCookie)
	fromProvider := c.Query("state")
	if subtle.ConstantTimeCompare([]byte(state.State), []byte(fromProvider)) != 1 {
		s.authFailure(c, "state_mismatch")
		return
	}
	code := c.Query("code")
	if code == "" {
		s.authFailure(c, "missing_code")
		return
	}
	identity, err := s.auth.Keycloak().Exchange(c.Request.Context(), code, state.Verifier, s.redirectURI())
	if err != nil {
		s.log.Warn("keycloak exchange failed", "error", err)
		s.authFailure(c, "exchange_failed")
		return
	}
	if !s.auth.Keycloak().Allowed(identity) {
		s.audit.Record(c.Request.Context(), services.AuditEntry{
			Operator: identity.DisplayName(), ClientIP: c.ClientIP(),
			Action: services.ActionLoginFailed, Detail: "not in the allow-list",
		})
		s.authFailure(c, "not_allowed")
		return
	}
	value, signed, err := s.auth.NewSession(identity)
	if err != nil {
		s.log.Error("cannot create the session", "error", err)
		s.authFailure(c, "session_failed")
		return
	}
	s.setSessionCookie(c, services.SessionCookie, value, int(s.auth.SessionTTL().Seconds()))
	s.audit.Record(c.Request.Context(), services.AuditEntry{
		Operator: signed.DisplayName(), ClientIP: c.ClientIP(),
		Action: services.ActionLogin, Detail: "keycloak",
	})
	c.Redirect(http.StatusFound, safeRedirect(state.Redirect))
}

// authFailure sends the browser back to the SPA with a machine-readable code.
func (s *Server) authFailure(c *gin.Context, reason string) {
	s.log.Info("login failed", "reason", reason, "ip", c.ClientIP())
	c.Redirect(http.StatusFound, "/?auth_error="+url.QueryEscape(reason))
}
