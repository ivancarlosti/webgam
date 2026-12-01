package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

// streamRun streams one run to the browser.
func (s *Server) streamRun(c *gin.Context) { s.stream(c) }

// apiStreamRun streams one run to an API client.
func (s *Server) apiStreamRun(c *gin.Context) { s.stream(c) }

// stream writes Server-Sent Events: one frame per run event, with the sequence
// as the SSE id so a reconnecting client can resume with `?since=`.
func (s *Server) stream(c *gin.Context) {
	id, err := runID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	since := int64(queryInt(c, "since", 0))
	events, err := s.runs.Stream(c.Request.Context(), id, since)
	if err != nil {
		s.fail(c, err)
		return
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		s.fail(c, services.Unavailable(services.CodeUnavailable,
			"streaming is not supported by this connection"))
		return
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	// Tell reconnecting EventSource clients to retry quickly but not instantly.
	fmt.Fprint(c.Writer, "retry: 2000\n\n")
	flusher.Flush()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case event, open := <-events:
			if !open {
				return
			}
			payload, err := json.Marshal(event)
			if err != nil {
				s.log.Warn("cannot encode a run event", "run", id, "error", err)
				continue
			}
			if _, err := fmt.Fprintf(c.Writer, "id: %d\nevent: %s\ndata: %s\n\n",
				event.Sequence, event.Type, payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
