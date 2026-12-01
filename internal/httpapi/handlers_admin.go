package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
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

// settingsPayload is the body of both settings endpoints. A save answers the
// same shape as a read, because the form draws its theme and language options
// from this payload: a shorter reply would empty both selects.
func (s *Server) settingsPayload(values services.Values) gin.H {
	return gin.H{
		"values":   values,
		"defaults": s.settings.Defaults(),
		"locales":  models.Locales,
		"themes":   models.Themes,
	}
}

// getSettings returns the effective values, the environment defaults and the
// options the form needs.
func (s *Server) getSettings(c *gin.Context) {
	s.ok(c, s.settingsPayload(s.settings.Values()))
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
	s.ok(c, s.settingsPayload(values))
}

// listTokens returns every token, never its secret. Revoked rows are included
// with `active: false`; only the freshly minted secret of a rotate or create is
// ever returned.
func (s *Server) listTokens(c *gin.Context) {
	rows, err := s.tokens.List(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	items := make([]services.TokenView, 0, len(rows))
	for i := range rows {
		items = append(items, s.tokens.View(&rows[i]))
	}
	s.ok(c, gin.H{"items": items, "total": len(items)})
}

// tokenResponse carries the only copy of a freshly minted secret.
type tokenResponse struct {
	Token  services.TokenView `json:"token"`
	Secret string             `json:"secret"`
}

// tokenID reads the :id parameter.
func tokenID(c *gin.Context) (uint, error) {
	value, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || value == 0 {
		return 0, services.BadRequest(services.CodeInvalidRequest, "invalid token id")
	}
	return uint(value), nil
}

// createToken mints a new token. The body is optional: without one the name is
// derived from the prefix and the token accepts every address.
func (s *Server) createToken(c *gin.Context) {
	var body services.CreateTokenInput
	if err := c.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	actor := currentActor(c)
	token, secret, err := s.tokens.Create(c.Request.Context(), actor.operator, actor.clientIP, body)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.created(c, tokenResponse{Token: s.tokens.View(token), Secret: secret})
}

// updateToken edits the name, the labels and the allow-list of one token.
func (s *Server) updateToken(c *gin.Context) {
	id, err := tokenID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	var body services.UpdateTokenInput
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	actor := currentActor(c)
	token, err := s.tokens.Update(c.Request.Context(), actor.operator, actor.clientIP, id, body)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, s.tokens.View(token))
}

// rotateToken replaces the secret, keeping the name, labels and allow-list.
func (s *Server) rotateToken(c *gin.Context) {
	id, err := tokenID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	actor := currentActor(c)
	token, secret, err := s.tokens.Rotate(c.Request.Context(), actor.operator, actor.clientIP, id)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, tokenResponse{Token: s.tokens.View(token), Secret: secret})
}

// deleteToken revokes one token for good.
func (s *Server) deleteToken(c *gin.Context) {
	id, err := tokenID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	actor := currentActor(c)
	if err := s.tokens.Revoke(c.Request.Context(), actor.operator, actor.clientIP, id); err != nil {
		s.fail(c, err)
		return
	}
	s.noContent(c)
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
