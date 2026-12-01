package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
	"github.com/ivancarlosti/webgam/internal/version"
)

// sessionView tells the SPA how to render the login screen.
type sessionView struct {
	Mode          models.AuthMode    `json:"mode"`
	Authenticated bool               `json:"authenticated"`
	User          *services.Identity `json:"user"`
	Recaptcha     *recaptchaView     `json:"recaptcha,omitempty"`
	Keycloak      bool               `json:"keycloak"`
	Defaults      defaultsView       `json:"defaults"`
	App           appView            `json:"app"`
}

type recaptchaView struct {
	SiteKey string `json:"site_key"`
}

type defaultsView struct {
	Theme   string   `json:"theme"`
	Locale  string   `json:"locale"`
	Locales []string `json:"locales"`
	Themes  []string `json:"themes"`
}

type appView struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

func (s *Server) sessionPayload(identity *services.Identity) sessionView {
	values := s.settings.Values()
	out := sessionView{
		Mode:          s.auth.Mode(),
		Authenticated: identity != nil,
		User:          identity,
		Keycloak:      s.auth.Mode() == models.AuthKeycloak,
		Defaults: defaultsView{
			Theme:   values.DefaultTheme,
			Locale:  values.DefaultLocale,
			Locales: models.Locales,
			Themes:  models.Themes,
		},
		App: appView{Version: version.Version, Commit: version.Commit},
	}
	if s.auth.RecaptchaEnabled() {
		out.Recaptcha = &recaptchaView{SiteKey: s.auth.RecaptchaSiteKey()}
	}
	return out
}

// getSession answers "who am I" and, as a side effect, seeds the CSRF cookie.
func (s *Server) getSession(c *gin.Context) {
	if s.auth.Mode() == models.AuthNone {
		identity := s.auth.OpenIdentity()
		s.ok(c, s.sessionPayload(&identity))
		return
	}
	if value, err := c.Cookie(services.SessionCookie); err == nil {
		if identity, ok := s.auth.ParseSession(value); ok {
			s.ok(c, s.sessionPayload(&identity))
			return
		}
	}
	s.ok(c, s.sessionPayload(nil))
}

// loginRequest is the body of the account login.
type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	Captcha  string `json:"captcha"`
}

// loginAccount validates the local operator, with an optional reCAPTCHA and a
// per-address failure budget.
func (s *Server) loginAccount(c *gin.Context) {
	if !s.cfg.IsAccount() {
		s.fail(c, services.NotFound("not_found", "the local login is not enabled"))
		return
	}
	var body loginRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	ip := c.ClientIP()
	budgetKey := ip + "|" + strings.ToLower(strings.TrimSpace(body.Login))
	if blocked, wait := s.auth.Blocked(budgetKey); blocked {
		s.fail(c, services.NewError(http.StatusTooManyRequests, services.CodeRateLimited,
			"too many failed attempts; retry in %s", wait.Round(time.Second)))
		return
	}
	if s.auth.RecaptchaEnabled() {
		if err := s.auth.VerifyCaptcha(c.Request.Context(), body.Captcha, ip); err != nil {
			s.audit.Record(c.Request.Context(), services.AuditEntry{
				Operator: body.Login, ClientIP: ip,
				Action: services.ActionLoginFailed, Detail: "captcha",
			})
			s.fail(c, err)
			return
		}
	}
	if !s.auth.VerifyCredentials(body.Login, body.Password) {
		s.auth.RegisterFailure(budgetKey)
		s.audit.Record(c.Request.Context(), services.AuditEntry{
			Operator: body.Login, ClientIP: ip,
			Action: services.ActionLoginFailed, Detail: "wrong credentials",
		})
		s.fail(c, services.Unauthorized(services.CodeInvalidCredentials, "wrong login or password"))
		return
	}
	s.auth.ResetFailures(budgetKey)
	identity := s.auth.AccountIdentity()
	value, signed, err := s.auth.NewSession(identity)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.setSessionCookie(c, services.SessionCookie, value, int(s.auth.SessionTTL().Seconds()))
	s.audit.Record(c.Request.Context(), services.AuditEntry{
		Operator: signed.DisplayName(), ClientIP: ip, Action: services.ActionLogin, Detail: "account",
	})
	s.ok(c, s.sessionPayload(&signed))
}

// logout clears the session cookie. It is idempotent.
func (s *Server) logout(c *gin.Context) {
	if value, err := c.Cookie(services.SessionCookie); err == nil {
		if identity, ok := s.auth.ParseSession(value); ok {
			s.audit.Record(c.Request.Context(), services.AuditEntry{
				Operator: identity.DisplayName(), ClientIP: c.ClientIP(),
				Action: services.ActionLogout, Detail: identity.Method,
			})
		}
	}
	s.clearCookie(c, services.SessionCookie)
	s.noContent(c)
}
