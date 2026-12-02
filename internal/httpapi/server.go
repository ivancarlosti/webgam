// Package httpapi is the HTTP layer: the JSON API behind the SPA, the token
// authenticated API for automation, the streaming endpoint for run output and
// the embedded SPA itself.
package httpapi

import (
	"crypto/subtle"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
	"github.com/ivancarlosti/webgam/internal/version"
)

// Cookie names. webgam_csrf is readable by the SPA on purpose: it is the
// double-submit half of the CSRF protection.
const (
	csrfCookie = "webgam_csrf"
	csrfHeader = "X-CSRF-Token"
)

// Deps are the collaborators of the HTTP layer.
type Deps struct {
	Config   *config.Config
	Log      *slog.Logger
	Auth     *services.Auth
	Projects *services.Projects
	Runs     *services.Runs
	Batches  *services.Batches
	Tokens   *services.Tokens
	Settings *services.Settings
	Audit    *services.Audit
	GAM      *services.GAMService
	Actions  *services.Actions
	Stats    *services.Stats
	UI       fs.FS
}

// Server holds the HTTP dependencies.
type Server struct {
	cfg      *config.Config
	log      *slog.Logger
	auth     *services.Auth
	projects *services.Projects
	runs     *services.Runs
	batches  *services.Batches
	tokens   *services.Tokens
	settings *services.Settings
	audit    *services.Audit
	gam      *services.GAMService
	actions  *services.Actions
	stats    *services.Stats
	ui       fs.FS
}

// New builds the server.
func New(deps Deps) *Server {
	return &Server{
		cfg:      deps.Config,
		log:      deps.Log,
		auth:     deps.Auth,
		projects: deps.Projects,
		runs:     deps.Runs,
		batches:  deps.Batches,
		tokens:   deps.Tokens,
		settings: deps.Settings,
		audit:    deps.Audit,
		gam:      deps.GAM,
		actions:  deps.Actions,
		stats:    deps.Stats,
		ui:       deps.UI,
	}
}

// Handler builds the router.
func (s *Server) Handler() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false
	if s.cfg.TrustProxy {
		if err := router.SetTrustedProxies(s.cfg.TrustedProxies.Strings()); err != nil {
			s.log.Warn("cannot register the trusted proxies", "error", err)
			_ = router.SetTrustedProxies(nil)
		}
	} else {
		_ = router.SetTrustedProxies(nil)
	}

	router.Use(s.requestID(), s.recoverPanic(), s.logRequests())
	router.GET("/healthz", s.health)

	api := router.Group("/api")
	api.Use(s.csrf())
	api.GET("/session", s.getSession)
	api.POST("/session", s.loginAccount)
	api.DELETE("/session", s.logout)
	api.GET("/auth/keycloak/start", s.keycloakStart)
	api.GET("/auth/keycloak/callback", s.keycloakCallback)
	api.GET("/auth/keycloak/logout", s.keycloakLogout)
	api.GET("/meta", s.meta)

	console := api.Group("")
	console.Use(s.requireSession())
	console.GET("/stats", s.dashboard)
	console.GET("/gam", s.gamInfo)
	console.POST("/gam/refresh", s.gamRefresh)
	console.GET("/projects", s.listProjects)
	console.POST("/projects", s.createProject)
	console.GET("/projects/:slug", s.getProject)
	console.PATCH("/projects/:slug", s.updateProject)
	console.DELETE("/projects/:slug", s.deleteProject)
	console.POST("/projects/:slug/verify", s.verifyProject)
	console.GET("/projects/:slug/limits", s.getProjectLimits)
	console.GET("/projects/:slug/actions", s.listActions)
	console.POST("/projects/:slug/actions/:action", s.runAction)
	console.GET("/projects/:slug/directory", s.getDirectory)
	console.PUT("/projects/:slug/credentials/:kind", s.uploadCredential)
	console.DELETE("/projects/:slug/credentials/:kind", s.deleteCredential)
	console.GET("/projects/:slug/batches", s.getProjectBatches)
	console.POST("/projects/:slug/batches", s.startBatch)
	console.GET("/runs", s.listRuns)
	console.POST("/runs", s.startRun)
	console.GET("/runs/:id", s.getRun)
	console.POST("/runs/:id/cancel", s.cancelRun)
	console.POST("/runs/:id/input", s.writeRun)
	console.GET("/runs/:id/stream", s.streamRun)
	console.GET("/runs/:id/output/:stream", s.downloadRunOutput)
	console.GET("/batches/:id", s.getBatch)
	console.POST("/batches/:id/cancel", s.cancelBatch)
	console.POST("/batches/:id/retry", s.retryBatch)
	console.GET("/settings", s.getSettings)
	console.PUT("/settings", s.putSettings)
	console.GET("/tokens", s.listTokens)
	console.POST("/tokens", s.createToken)
	console.PATCH("/tokens/:id", s.updateToken)
	console.POST("/tokens/:id/rotate", s.rotateToken)
	console.DELETE("/tokens/:id", s.deleteToken)
	console.GET("/audit", s.listAudit)

	machine := router.Group("/api/v1")
	machine.Use(s.requireToken())
	machine.GET("/health", s.apiHealth)
	machine.GET("/version", s.apiVersion)
	machine.GET("/projects", s.apiProjects)
	machine.GET("/projects/:slug", s.apiProject)
	machine.GET("/projects/:slug/limits", s.apiProjectLimits)
	machine.GET("/projects/:slug/actions", s.apiListActions)
	machine.POST("/projects/:slug/actions/:action", s.apiRunAction)
	machine.GET("/projects/:slug/batches", s.apiProjectBatches)
	machine.POST("/projects/:slug/batches", s.apiStartBatch)
	machine.GET("/runs", s.apiRuns)
	machine.POST("/runs", s.apiStartRun)
	machine.GET("/runs/:id", s.apiRun)
	machine.POST("/runs/:id/cancel", s.apiCancelRun)
	machine.POST("/runs/:id/input", s.apiWriteRun)
	machine.GET("/runs/:id/stream", s.apiStreamRun)
	machine.GET("/runs/:id/output/:stream", s.apiDownloadRunOutput)
	machine.GET("/batches/:id", s.apiBatch)
	machine.POST("/batches/:id/cancel", s.apiCancelBatch)
	machine.POST("/batches/:id/retry", s.apiRetryBatch)

	router.NoRoute(s.serveUI)
	return router
}

// ---- responses ----------------------------------------------------------

// apiError is the body of every failed call.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (s *Server) ok(c *gin.Context, payload any) {
	c.JSON(http.StatusOK, payload)
}

func (s *Server) created(c *gin.Context, payload any) {
	c.JSON(http.StatusCreated, payload)
}

func (s *Server) noContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

// fail turns any error into the JSON envelope, logging only the 5xx ones.
func (s *Server) fail(c *gin.Context, err error) {
	typed := services.As(err)
	if typed.Status >= http.StatusInternalServerError {
		s.log.Error("request failed",
			"method", c.Request.Method, "path", c.Request.URL.Path, "error", err)
	}
	c.AbortWithStatusJSON(typed.Status, gin.H{"error": apiError{Code: typed.Code, Message: typed.Message}})
}

// list is the pagination envelope of the collection endpoints.
type list[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

// ---- cookies ------------------------------------------------------------

func (s *Server) secureCookies() bool {
	return strings.HasPrefix(strings.ToLower(s.cfg.AppURL), "https://")
}

// setSessionCookie stores a credential cookie. HttpOnly is a literal here so the
// value is never reachable from JavaScript, whatever the caller passes in.
func (s *Server) setSessionCookie(c *gin.Context, name, value string, maxAge int) {
	s.writeCookie(c, name, value, "/", maxAge)
}

// idTokenPath scopes the logout token to the OIDC routes. It is only read by
// /start, /callback and /logout, so the console calls stay smaller.
const idTokenPath = "/api/auth/keycloak"

// writeCookie is setSessionCookie with an explicit Path.
func (s *Server) writeCookie(c *gin.Context, name, value, path string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

// setIDTokenCookie keeps the id_token of the login so the Logout link can send
// it back to the provider as id_token_hint.
func (s *Server) setIDTokenCookie(c *gin.Context, value string, maxAge int) {
	s.writeCookie(c, services.IDTokenCookie, value, idTokenPath, maxAge)
}

func (s *Server) clearIDTokenCookie(c *gin.Context) {
	s.writeCookie(c, services.IDTokenCookie, "", idTokenPath, -1)
}

// setCSRFCookie stores the double-submit token. Unlike the session cookie it is
// deliberately readable by same-origin JavaScript: the SPA copies it into the
// X-CSRF-Token header and the server compares the two. It carries no
// credential, so HttpOnly would break the mechanism without adding safety.
func (s *Server) setCSRFCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     csrfCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: false,
		Secure:   s.secureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearCookie(c *gin.Context, name string) {
	s.setSessionCookie(c, name, "", -1)
}

// ---- middleware ---------------------------------------------------------

func (s *Server) requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-Id")
		if id == "" || len(id) > 64 {
			generated, err := crypto.RandomToken(12)
			if err != nil {
				generated = "-"
			}
			id = generated
		}
		c.Set("request_id", id)
		c.Header("X-Request-Id", id)
		c.Next()
	}
}

func (s *Server) recoverPanic() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.log.Error("panic while serving", "path", c.Request.URL.Path, "panic", recovered)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"error": apiError{Code: "internal_error", Message: "the server hit an unexpected error"},
				})
			}
		}()
		c.Next()
	}
}

// csrf enforces the double-submit check on the cookie-authenticated API. The
// token API under /api/v1 is exempt: it never reads cookies, so a cross-site
// request cannot borrow the browser session.
func (s *Server) csrf() gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/v1/") {
			c.Next()
			return
		}
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			if _, err := c.Cookie(csrfCookie); err != nil {
				token, genErr := crypto.RandomToken(24)
				if genErr == nil {
					s.setCSRFCookie(c, token, int((12 * time.Hour).Seconds()))
				}
			}
			c.Next()
			return
		}
		cookie, err := c.Cookie(csrfCookie)
		header := c.GetHeader(csrfHeader)
		if err != nil || cookie == "" ||
			subtle.ConstantTimeCompare([]byte(cookie), []byte(header)) != 1 {
			s.fail(c, services.Forbidden("csrf_failed", "the CSRF token is missing or does not match"))
			return
		}
		c.Next()
	}
}

// ---- misc handlers ------------------------------------------------------

func (s *Server) health(c *gin.Context) {
	if err := s.stats.DatabaseStatus(c.Request.Context()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "database": false})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "database": true, "version": version.Version})
}

func (s *Server) meta(c *gin.Context) {
	s.ok(c, gin.H{
		"name":     "webgam",
		"version":  version.Version,
		"commit":   version.Commit,
		"locales":  models.Locales,
		"themes":   models.Themes,
		"database": s.cfg.Database.Name,
	})
}

// ---- the embedded SPA ---------------------------------------------------

// serveUI answers everything that is not an API route with the SPA. Unknown
// API paths get a JSON 404 instead of the HTML shell.
func (s *Server) serveUI(c *gin.Context) {
	requestPath := c.Request.URL.Path
	if strings.HasPrefix(requestPath, "/api/") {
		s.fail(c, services.NotFound("not_found", "unknown endpoint %s", requestPath))
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		c.Status(http.StatusMethodNotAllowed)
		return
	}
	if s.ui == nil {
		c.String(http.StatusServiceUnavailable, "the web UI was not built into this binary")
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+requestPath), "/")
	if name != "" && s.serveFile(c, name) {
		return
	}
	if !s.serveFile(c, "index.html") {
		c.String(http.StatusServiceUnavailable, "the web UI was not built into this binary")
	}
}

// serveFile writes one embedded file, choosing the cache policy by location.
func (s *Server) serveFile(c *gin.Context, name string) bool {
	file, err := s.ui.Open(name)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	contentType := mime.TypeByExtension(filepath.Ext(name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	if strings.HasPrefix(name, "assets/") {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Header("Cache-Control", "no-cache")
	}
	if seeker, ok := file.(io.ReadSeeker); ok {
		http.ServeContent(c.Writer, c.Request, name, info.ModTime(), seeker)
		return true
	}
	c.Header("Content-Length", strconv.FormatInt(info.Size(), 10))
	_, _ = io.Copy(c.Writer, file)
	return true
}

func (s *Server) logRequests() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		s.log.Debug("http",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration", time.Since(start).Round(time.Millisecond).String(),
			"request_id", c.GetString("request_id"),
			"ip", c.ClientIP(),
		)
	}
}
