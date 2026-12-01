package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
	"github.com/ivancarlosti/webgam/internal/version"
)

// dashboard is the summary shown on the home page.
func (s *Server) dashboard(c *gin.Context) {
	summary, err := s.stats.Dashboard(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, summary)
}

// gamInfo reports the binary status, using the cache unless refresh is asked.
func (s *Server) gamInfo(c *gin.Context) {
	refresh := c.Query("refresh") == "1" || c.Query("refresh") == "true"
	s.ok(c, s.gam.Info(c.Request.Context(), refresh))
}

// gamRefresh forces a fresh `gam version` probe.
func (s *Server) gamRefresh(c *gin.Context) {
	s.ok(c, s.gam.Info(c.Request.Context(), true))
}

// getSettings returns the effective values and the environment defaults.
func (s *Server) getSettings(c *gin.Context) {
	s.ok(c, gin.H{
		"values":   s.settings.Values(),
		"defaults": s.settings.Defaults(),
		"locales":  models.Locales,
		"themes":   models.Themes,
	})
}

// putSettings validates and applies new values.
func (s *Server) putSettings(c *gin.Context) {
	var body services.Values
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	values, err := s.settings.Update(c.Request.Context(), body)
	if err != nil {
		s.fail(c, err)
		return
	}
	actor := currentActor(c)
	s.audit.Record(c.Request.Context(), services.AuditEntry{
		Operator: actor.operator, ClientIP: actor.clientIP,
		Action: services.ActionSettingsSet, Target: "settings", Detail: "updated",
	})
	s.ok(c, gin.H{"values": values, "defaults": s.settings.Defaults()})
}

// getToken returns the active token, without its secret.
func (s *Server) getToken(c *gin.Context) {
	token, err := s.tokens.Active(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, gin.H{
		"token":            s.tokens.View(token),
		"has_token":        token != nil,
		"global_allowlist": s.cfg.API.IPAllowlist.Strings(),
	})
}

// tokenResponse carries the one and only copy of a freshly minted secret.
type tokenResponse struct {
	Token  services.TokenView `json:"token"`
	Secret string             `json:"secret"`
}

// createToken mints the singleton token.
func (s *Server) createToken(c *gin.Context) {
	var body struct {
		Name string `json:"name"`
	}
	_ = c.ShouldBindJSON(&body)
	actor := currentActor(c)
	token, secret, err := s.tokens.Create(c.Request.Context(), actor.operator, actor.clientIP, body.Name)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.created(c, tokenResponse{Token: s.tokens.View(token), Secret: secret})
}

// rotateToken replaces the secret, keeping the name and the allow-list.
func (s *Server) rotateToken(c *gin.Context) {
	actor := currentActor(c)
	token, secret, err := s.tokens.Rotate(c.Request.Context(), actor.operator, actor.clientIP)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, tokenResponse{Token: s.tokens.View(token), Secret: secret})
}

// deleteToken revokes the active token for good.
func (s *Server) deleteToken(c *gin.Context) {
	actor := currentActor(c)
	if err := s.tokens.Revoke(c.Request.Context(), actor.operator, actor.clientIP); err != nil {
		s.fail(c, err)
		return
	}
	s.noContent(c)
}

// putTokenNetwork replaces the per-token IP allow-list.
func (s *Server) putTokenNetwork(c *gin.Context) {
	var body struct {
		AllowedCIDRs []string `json:"allowed_cidrs"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	actor := currentActor(c)
	token, err := s.tokens.SetNetwork(c.Request.Context(), actor.operator, actor.clientIP, body.AllowedCIDRs)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, s.tokens.View(token))
}

// listAudit returns the audit trail, newest first.
func (s *Server) listAudit(c *gin.Context) {
	filter := services.AuditFilter{
		Action:  strings.TrimSpace(c.Query("action")),
		Project: strings.TrimSpace(c.Query("project")),
		Limit:   queryInt(c, "limit", 50),
		Offset:  queryInt(c, "offset", 0),
	}
	rows, total, err := s.audit.List(c.Request.Context(), filter)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, list[models.AuditLog]{
		Items: rows, Total: total, Limit: filter.Limit, Offset: filter.Offset,
	})
}

// apiHealth answers the liveness probe of an API client.
func (s *Server) apiHealth(c *gin.Context) {
	status := http.StatusOK
	database := true
	if err := s.stats.DatabaseStatus(c.Request.Context()); err != nil {
		status, database = http.StatusServiceUnavailable, false
	}
	c.JSON(status, gin.H{
		"status":   map[bool]string{true: "ok", false: "degraded"}[database],
		"database": database,
		"running":  s.runs.Running(),
		"version":  version.Version,
	})
}

// apiVersion reports the build metadata.
func (s *Server) apiVersion(c *gin.Context) {
	s.ok(c, version.Current())
}
