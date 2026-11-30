package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// health is public so the container healthcheck and load balancers can use it.
// It reports the database and GAM state without leaking any secret.
func (s *Server) health(c *gin.Context) {
	ctx := c.Request.Context()
	status := http.StatusOK
	body := gin.H{
		"status":   "ok",
		"database": "ok",
		"uptime_s": int64(time.Since(s.Started).Seconds()),
	}
	if err := s.DB.Ping(ctx); err != nil {
		status = http.StatusServiceUnavailable
		body["status"] = "degraded"
		body["database"] = "unavailable"
	}
	if _, err := s.Gam.Version(ctx); err != nil {
		body["gam"] = "unavailable"
	} else {
		body["gam"] = "ok"
	}
	c.JSON(status, body)
}

// version reports the build metadata of the binary.
func (s *Server) version(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"version": s.Info.Version,
		"commit":  s.Info.Commit,
		"go":      s.Info.Go,
		"started": s.Started,
	})
}

// dashboard returns the counters of the home page.
func (s *Server) dashboard(c *gin.Context) {
	stats, err := s.Stats.Load(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	gamVersion, _ := s.Gam.Version(c.Request.Context())
	c.JSON(http.StatusOK, gin.H{
		"stats":       stats,
		"gam_version": gamVersion,
		"version":     s.Info.Version,
	})
}
