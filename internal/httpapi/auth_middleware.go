package httpapi

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/netutil"
	"github.com/ivancarlosti/webgam/internal/services"
)

// actor is who is making the current call.
type actor struct {
	operator string
	clientIP string
	source   models.RunSource
}

// currentActor reads what the session or token middleware stored.
func currentActor(c *gin.Context) actor {
	ip := c.ClientIP()
	if identity, ok := c.Get("identity"); ok {
		return actor{operator: identity.(services.Identity).DisplayName(), clientIP: ip, source: models.SourceUI}
	}
	if token, ok := c.Get("token"); ok {
		operator := "api"
		if stored := token.(*models.APIToken); stored != nil && stored.Name != "" {
			operator = "api:" + stored.Name
		}
		return actor{operator: operator, clientIP: ip, source: models.SourceAPI}
	}
	return actor{operator: "anonymous", clientIP: ip, source: models.SourceUI}
}

// requireSession guards the console API. With AUTH_METHOD=none every visitor is
// the open identity, which is the documented behaviour of an open instance.
func (s *Server) requireSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.auth.Mode() == models.AuthNone {
			c.Set("identity", s.auth.OpenIdentity())
			c.Next()
			return
		}
		if value, err := c.Cookie(services.SessionCookie); err == nil {
			if identity, ok := s.auth.ParseSession(value); ok {
				c.Set("identity", identity)
				c.Next()
				return
			}
		}
		s.fail(c, services.Unauthorized(services.CodeUnauthorized, "sign in to continue"))
	}
}

// requireToken guards the automation API: a bearer secret plus the global and
// per-token IP allow-lists.
func (s *Server) requireToken() gin.HandlerFunc {
	return func(c *gin.Context) {
		secret := bearerSecret(c)
		if secret == "" {
			s.fail(c, services.Unauthorized(services.CodeUnauthorized, "an API token is required"))
			return
		}
		ip := c.ClientIP()
		addr, ok := netutil.ParseAddr(ip)
		if !ok || !s.cfg.API.IPAllowlist.Allows(addr) {
			s.fail(c, services.Forbidden(services.CodeIPNotAllowed,
				"this address is not allowed to use the API"))
			return
		}
		token, err := s.tokens.Authenticate(c.Request.Context(), secret, ip)
		if err != nil {
			s.fail(c, err)
			return
		}
		c.Set("token", token)
		s.tokens.Touch(c.Request.Context(), token, ip)
		c.Next()
	}
}

// bearerSecret reads the token from the Authorization header or, for clients
// that cannot set one, from X-API-Token.
func bearerSecret(c *gin.Context) string {
	header := c.GetHeader("Authorization")
	if header != "" {
		if len(header) > 7 && strings.EqualFold(header[:7], "bearer ") {
			return strings.TrimSpace(header[7:])
		}
		return ""
	}
	return strings.TrimSpace(c.GetHeader("X-API-Token"))
}
