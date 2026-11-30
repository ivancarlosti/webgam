package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

type startRunRequest struct {
	Project     string   `json:"project"`
	Command     string   `json:"command"`
	Argv        []string `json:"argv"`
	Interactive bool     `json:"interactive"`
}

// startRun accepts either a raw command line (tokenised without a shell) or an
// explicit argv array.
func (s *Server) startRun(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var req startRunRequest
	if !s.decodeJSON(c, &req) {
		return
	}
	project, err := s.Projects.BySlug(c.Request.Context(), req.Project)
	if err != nil {
		s.fail(c, err)
		return
	}
	argv := req.Argv
	if len(argv) == 0 {
		parsed, err := splitCommand(req.Command)
		if err != nil {
			s.fail(c, err)
			return
		}
		argv = parsed
	}
	run, err := s.Runs.Start(c.Request.Context(), services.StartInput{
		Project:     project,
		Argv:        argv,
		Source:      models.SourceConsole,
		Operator:    operator(c).Display(),
		ClientIP:    clientIP(c),
		Interactive: req.Interactive,
	})
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, run)
}

func (s *Server) listRuns(c *gin.Context) {
	limit, offset := pageParams(c)
	rows, total, err := s.Runs.List(c.Request.Context(), services.ListFilter{
		Project: c.Query("project"),
		Status:  c.Query("status"),
		Source:  c.Query("source"),
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"runs": rows, "total": total, "limit": limit, "offset": offset})
}

func (s *Server) getRun(c *gin.Context) {
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	run, err := s.Runs.Get(c.Request.Context(), id)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

func (s *Server) runInput(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	var body struct {
		Line string `json:"line"`
	}
	if !s.decodeJSON(c, &body) {
		return
	}
	if err := s.Runs.Input(c.Request.Context(), id, body.Line, operator(c).Display(), clientIP(c)); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) cancelRun(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	if err := s.Runs.Cancel(c.Request.Context(), id, operator(c).Display(), clientIP(c)); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// streamRun is the SSE endpoint. The browser receives the full transcript first
// and then every chunk; `end` closes the stream.
func (s *Server) streamRun(c *gin.Context) {
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	events, cancel, err := s.Runs.Stream(c.Request.Context(), id)
	if err != nil {
		s.fail(c, err)
		return
	}
	defer cancel()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return
	}
	flusher.Flush()

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case event, open := <-events:
			if !open {
				return
			}
			payload, err := json.Marshal(event)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event.Type, payload); err != nil {
				return
			}
			flusher.Flush()
			if event.Type == "end" {
				return
			}
		}
	}
}

// splitCommand tokenises without a shell and turns the error into 400.
func splitCommand(command string) ([]string, error) {
	argv, err := gam.SplitCommand(command)
	if err != nil {
		return nil, services.Invalid("command", "%v", err)
	}
	return argv, nil
}
