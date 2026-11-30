// Package handlers exposes the HTTP API and serves the embedded SPA.
package handlers

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/services"
	"github.com/ivancarlosti/webgam/internal/version"
)

// Server carries every dependency of the HTTP layer.
type Server struct {
	Cfg      *config.Config
	Log      *slog.Logger
	DB       *database.DB
	Auth     *services.Auth
	Settings *services.Settings
	Audit    *services.Audit
	Tokens   *services.Tokens
	Projects *services.Projects
	Runs     *services.Runs
	Jobs     *services.Jobs
	Gam      *services.Gam
	Stats    *services.StatsService
	Web      fs.FS
	Info     version.Info
	Started  time.Time
}

// New builds the Gin engine with every middleware and route.
func New(s *Server) *gin.Engine {
	if s.Cfg.LogLevel == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	engine.RedirectTrailingSlash = false
	if s.Cfg.TrustProxy {
		_ = engine.SetTrustedProxies(nil)
	} else {
		_ = engine.SetTrustedProxies([]string{})
	}
	engine.Use(gin.Recovery(), s.requestLogger(), s.securityHeaders())

	api := engine.Group("/api")
	{
		api.GET("/health", s.health)
		api.GET("/version", s.version)
		api.GET("/auth/session", s.session)

		auth := api.Group("/auth")
		{
			auth.POST("/login", s.login)
			auth.POST("/logout", s.logout)
			auth.GET("/keycloak", s.keycloakStart)
			auth.GET("/callback", s.keycloakCallback)
		}

		protected := api.Group("")
		protected.Use(s.authenticate())
		{
			protected.GET("/dashboard", s.dashboard)

			protected.GET("/projects", s.listProjects)
			protected.POST("/projects", s.createProject)
			protected.POST("/projects/import", s.importSections)
			protected.GET("/projects/:slug", s.getProject)
			protected.PUT("/projects/:slug", s.updateProject)
			protected.DELETE("/projects/:slug", s.deleteProject)
			protected.POST("/projects/:slug/verify", s.verifyProject)
			protected.POST("/projects/:slug/credentials", s.uploadCredentials)
			protected.GET("/projects/:slug/jobs", s.listProjectJobs)
			protected.POST("/projects/:slug/jobs", s.createJob)

			protected.GET("/runs", s.listRuns)
			protected.POST("/runs", s.startRun)
			protected.GET("/runs/:id", s.getRun)
			protected.GET("/runs/:id/stream", s.streamRun)
			protected.POST("/runs/:id/input", s.runInput)
			protected.POST("/runs/:id/cancel", s.cancelRun)

			protected.GET("/jobs", s.listJobs)
			protected.GET("/jobs/:id", s.getJob)
			protected.PUT("/jobs/:id", s.updateJob)
			protected.DELETE("/jobs/:id", s.deleteJob)
			protected.POST("/jobs/:id/run", s.runJobNow)

			protected.GET("/gam", s.gamInfo)
			protected.POST("/gam/update", s.gamUpdate)
			protected.POST("/gam/activate", s.gamActivate)

			protected.GET("/settings", s.getSettings)
			protected.PUT("/settings", s.updateSettings)

			protected.GET("/tokens", s.listTokens)
			protected.POST("/tokens", s.createToken)
			protected.DELETE("/tokens/:id", s.revokeToken)

			protected.GET("/audit", s.listAudit)
		}
	}

	engine.NoRoute(s.serveSPA)
	engine.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"code": "method_not_allowed", "error": "method not allowed"})
	})
	return engine
}

// serveSPA serves the embedded Vite build and falls back to index.html so the
// client-side router owns every non-API path. Unknown API paths stay 404 JSON.
func (s *Server) serveSPA(c *gin.Context) {
	path := strings.TrimPrefix(c.Request.URL.Path, "/")
	if strings.HasPrefix(path, "api/") || path == "api" {
		c.JSON(http.StatusNotFound, gin.H{"code": "not_found", "error": "unknown API route"})
		return
	}
	if s.Web == nil {
		c.String(http.StatusServiceUnavailable, "the web interface is not embedded in this build")
		return
	}
	if path == "" {
		path = "index.html"
	}
	if path == "index.html" {
		s.serveIndex(c)
		return
	}
	if fs.ValidPath(path) {
		if info, err := fs.Stat(s.Web, path); err == nil && !info.IsDir() {
			// Vite's hashed assets are immutable; the root files (theme.js,
			// logo.svg) are stable names that may be replaced by an upgrade.
			if strings.HasPrefix(path, "assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				c.Header("Cache-Control", "public, max-age=3600")
			}
			c.FileFromFS(path, http.FS(s.Web))
			return
		}
	}
	s.serveIndex(c)
}

// serveIndex writes index.html directly. http.FileServer redirects any
// `/index.html` request to `./`, which would loop on the SPA entry point.
func (s *Server) serveIndex(c *gin.Context) {
	index, err := fs.ReadFile(s.Web, "index.html")
	if err != nil {
		c.String(http.StatusServiceUnavailable, "the web interface is not embedded in this build")
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", index)
}
