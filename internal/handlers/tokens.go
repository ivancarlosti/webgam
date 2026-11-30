package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

func (s *Server) listTokens(c *gin.Context) {
	rows, err := s.Tokens.List(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tokens": rows})
}

func (s *Server) createToken(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !s.decodeJSON(c, &body) {
		return
	}
	issued, err := s.Tokens.Create(c.Request.Context(), body.Name, operator(c).Display())
	if err != nil {
		s.fail(c, err)
		return
	}
	s.Audit.Log(c.Request.Context(), services.Entry{
		Operator: operator(c).Display(), ClientIP: clientIP(c), Action: services.ActionTokenCreate,
		Target: issued.Name, Detail: map[string]any{"id": issued.ID, "prefix": issued.Prefix},
	})
	c.JSON(http.StatusCreated, issued)
}

func (s *Server) revokeToken(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	if err := s.Tokens.Revoke(c.Request.Context(), id); err != nil {
		s.fail(c, err)
		return
	}
	s.Audit.Log(c.Request.Context(), services.Entry{
		Operator: operator(c).Display(), ClientIP: clientIP(c), Action: services.ActionTokenRevoke,
		Target: "token", Detail: map[string]any{"id": id},
	})
	c.Status(http.StatusNoContent)
}

func (s *Server) listAudit(c *gin.Context) {
	limit, offset := pageParams(c)
	filter := services.AuditFilter{
		Project:  c.Query("project"),
		Action:   c.Query("action"),
		Operator: c.Query("operator"),
		Limit:    limit,
		Offset:   offset,
	}
	rows, total, err := s.Audit.List(c.Request.Context(), filter)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"entries": rows, "total": total, "limit": filter.Limit, "offset": filter.Offset})
}
