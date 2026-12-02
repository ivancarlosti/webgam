package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

// downloadRunOutput streams one artifact of a run to the console.
func (s *Server) downloadRunOutput(c *gin.Context) { s.downloadOutput(c) }

// apiDownloadRunOutput streams one artifact of a run to an API client.
func (s *Server) apiDownloadRunOutput(c *gin.Context) { s.downloadOutput(c) }

// downloadOutput answers GET /runs/:id/output/:stream. The stream is validated
// against an allow-list and the path is built from the numeric id, so the
// request never reaches the filesystem as a string.
func (s *Server) downloadOutput(c *gin.Context) {
	id, err := runID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	stream, err := services.ParseOutputStream(c.Param("stream"))
	if err != nil {
		s.fail(c, err)
		return
	}
	out, err := s.runs.Output(c.Request.Context(), id, stream)
	if err != nil {
		s.fail(c, err)
		return
	}
	defer out.Close()

	actor := currentActor(c)
	s.audit.Record(c.Request.Context(), services.AuditEntry{
		Operator: actor.operator, ClientIP: actor.clientIP, Action: services.ActionRunDownload,
		Target: fmt.Sprintf("run %d %s", id, stream),
		Detail: strconv.FormatInt(out.Size, 10) + " bytes",
	})

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", out.Name))
	c.Header("Cache-Control", "no-store")
	// A caller must be able to tell a complete artifact from a truncated one
	// without downloading it first.
	c.Header("X-Output-Source", outputSource(out))
	c.Header("X-Output-Complete", strconv.FormatBool(out.Complete))
	// ServeContent streams the file, honours HEAD, If-Modified-Since and the
	// Range header, and never buffers the body in memory.
	http.ServeContent(c.Writer, c.Request, out.Name, out.ModTime, out.Reader)
}

// outputSource names where the bytes come from.
func outputSource(out *services.Output) string {
	if out.FromArtifact {
		return "artifact"
	}
	return "transcript"
}
