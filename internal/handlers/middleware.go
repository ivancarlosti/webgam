package handlers

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

// identityKey is the Gin context key of the authenticated identity.
const identityKey = "webgam.identity"

// requestLogger writes one structured line per request to slog.
func (s *Server) requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		status := c.Writer.Status()
		if c.Request.URL.Path == "/api/health" && status < http.StatusBadRequest {
			return
		}
		level := slogLevelFor(status)
		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "errors", c.Errors.String())
		}
		s.Log.Log(c.Request.Context(), level, "http request", attrs...)
	}
}

func slogLevelFor(status int) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

// securityHeaders hardens every response. The CSP allows exactly the reCAPTCHA
// origins the login page may need and nothing else.
func (s *Server) securityHeaders() gin.HandlerFunc {
	csp := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self' https://www.google.com/recaptcha/ https://www.gstatic.com/recaptcha/",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data:",
		"font-src 'self' data:",
		"connect-src 'self' https://www.google.com",
		"frame-src https://www.google.com",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
	return func(c *gin.Context) {
		header := c.Writer.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		header.Set("Content-Security-Policy", csp)
		if strings.HasPrefix(strings.ToLower(s.Cfg.AppURL), "https://") {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// authenticate resolves the caller: a bearer token first, then the signed
// session cookie. `none` mode is always authenticated.
func (s *Server) authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.Auth.Open() {
			c.Set(identityKey, services.OpenIdentity())
			c.Next()
			return
		}
		if header := c.GetHeader("Authorization"); header != "" {
			scheme, raw, found := strings.Cut(header, " ")
			if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(raw) == "" {
				s.fail(c, fmt.Errorf("%w: malformed Authorization header", services.ErrUnauthorized))
				c.Abort()
				return
			}
			token, ok := s.Tokens.Authenticate(c.Request.Context(), strings.TrimSpace(raw))
			if !ok {
				s.fail(c, fmt.Errorf("%w: invalid or revoked API token", services.ErrUnauthorized))
				c.Abort()
				return
			}
			c.Set(identityKey, services.Identity{Authenticated: true, Kind: "token", Name: token.Name, Email: ""})
			c.Next()
			return
		}
		if identity, ok := s.Auth.ParseSession(services.SessionCookieFromRequest(c.Request)); ok {
			c.Set(identityKey, identity)
			c.Next()
			return
		}
		s.fail(c, fmt.Errorf("%w: sign in to continue", services.ErrUnauthorized))
		c.Abort()
	}
}

// operator returns the identity resolved by the middleware.
func operator(c *gin.Context) services.Identity {
	value, ok := c.Get(identityKey)
	if !ok {
		return services.Identity{}
	}
	identity, ok := value.(services.Identity)
	if !ok {
		return services.Identity{}
	}
	return identity
}

// requireSession is used by handlers that must never run for an anonymous
// caller even if a route is misconfigured.
func (s *Server) requireSession(c *gin.Context) bool {
	if !operator(c).Authenticated {
		s.fail(c, services.ErrUnauthorized)
		return false
	}
	return true
}
