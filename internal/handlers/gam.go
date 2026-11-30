package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/services"
)

func (s *Server) gamInfo(c *gin.Context) {
	c.JSON(http.StatusOK, s.Gam.Info(c.Request.Context(), true))
}

// gamUpdate detaches from the request context: an update takes minutes and a
// page reload must not abort a half-verified download.
func (s *Server) gamUpdate(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var body struct {
		Version string `json:"version"`
	}
	if !s.decodeJSON(c, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	install, err := s.Gam.Update(ctx, body.Version, operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, install)
}

func (s *Server) gamActivate(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var body struct {
		Version string `json:"version"`
	}
	if !s.decodeJSON(c, &body) {
		return
	}
	if body.Version == "" {
		s.fail(c, services.Invalid("version", "is required"))
		return
	}
	if err := s.Gam.Activate(c.Request.Context(), body.Version, operator(c).Display(), clientIP(c)); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) getSettings(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"values": s.Settings.Current(),
		"limits": gin.H{
			"max_concurrent_runs": s.Cfg.GAM.MaxConcurrentRuns,
			"max_output_kb":       s.Cfg.GAM.MaxOutputKB,
			"allow_raw_commands":  s.Cfg.GAM.AllowRawCommands,
			"update_check":        s.Cfg.GAM.UpdateCheckEnabled,
			"retention_days_max":  3650,
			"locales":             config.SupportedLocales,
			"themes":              config.SupportedThemes,
		},
	})
}

func (s *Server) updateSettings(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var input services.SettingsValues
	if !s.decodeJSON(c, &input) {
		return
	}
	before := s.Settings.Current()
	values, err := s.Settings.Update(c.Request.Context(), input)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.Audit.Log(c.Request.Context(), services.Entry{
		Operator: operator(c).Display(), ClientIP: clientIP(c), Action: services.ActionSettingsUpdate,
		Detail: map[string]any{"before": before, "after": values},
	})
	c.JSON(http.StatusOK, values)
}
