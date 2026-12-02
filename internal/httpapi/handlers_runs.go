package httpapi

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

// startRunRequest is the body shared by the console and the token API.
type startRunRequest struct {
	Project     string   `json:"project"`
	Command     string   `json:"command"`
	Argv        []string `json:"argv"`
	Interactive bool     `json:"interactive"`
	// TimeoutSeconds overrides the configured timeout, within the ceiling.
	TimeoutSeconds int `json:"timeout_seconds"`
	// MaxOutputBytes overrides the artifact budget, within the ceiling.
	MaxOutputBytes int64 `json:"max_output_bytes"`
}

// tokens returns the argv to run, preferring an explicit list.
func (r startRunRequest) tokens() ([]string, error) {
	if len(r.Argv) > 0 {
		return r.Argv, nil
	}
	line := strings.TrimSpace(r.Command)
	if line == "" {
		return nil, services.BadRequest(services.CodeInvalidRequest, "the command is empty")
	}
	argv, err := gam.Split(line)
	if err != nil {
		return nil, services.BadRequest(services.CodeInvalidRequest, "%s", strings.TrimPrefix(err.Error(), "gam: "))
	}
	return argv, nil
}

// runID reads the :id parameter.
func runID(c *gin.Context) (uint, error) {
	value, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || value == 0 {
		return 0, services.BadRequest(services.CodeInvalidRequest, "invalid run id")
	}
	return uint(value), nil
}

// startRun launches a command from the console.
func (s *Server) startRun(c *gin.Context) { s.start(c, models.SourceUI) }

// apiStartRun launches a command from an API token.
func (s *Server) apiStartRun(c *gin.Context) { s.start(c, models.SourceAPI) }

func (s *Server) start(c *gin.Context, source models.RunSource) {
	var body startRunRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	argv, err := body.tokens()
	if err != nil {
		s.fail(c, err)
		return
	}
	actor := currentActor(c)
	view, err := s.runs.Start(c.Request.Context(), services.StartInput{
		ProjectSlug:    strings.TrimSpace(body.Project),
		Argv:           argv,
		Operator:       actor.operator,
		ClientIP:       actor.clientIP,
		Source:         source,
		Interactive:    body.Interactive,
		TimeoutSeconds: body.TimeoutSeconds,
		MaxOutputBytes: body.MaxOutputBytes,
	})
	if err != nil {
		s.fail(c, err)
		return
	}
	s.created(c, view)
}

// listRuns returns the history, newest first.
func (s *Server) listRuns(c *gin.Context) { s.list(c) }

// apiRuns is the history for automation.
func (s *Server) apiRuns(c *gin.Context) { s.list(c) }

func (s *Server) list(c *gin.Context) {
	filter := services.RunFilter{
		Project: strings.TrimSpace(c.Query("project")),
		Status:  strings.TrimSpace(c.Query("status")),
		Since:   queryUint(c, "since", 0),
		Limit:   queryInt(c, "limit", 50),
		Offset:  queryInt(c, "offset", 0),
	}
	views, total, err := s.runs.List(c.Request.Context(), filter)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, list[services.RunView]{
		Items: views, Total: total, Limit: filter.Limit, Offset: filter.Offset,
	})
}

// getRun returns one run, live or stored.
func (s *Server) getRun(c *gin.Context) { s.one(c) }

// apiRun returns one run for automation.
func (s *Server) apiRun(c *gin.Context) { s.one(c) }

func (s *Server) one(c *gin.Context) {
	id, err := runID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	view, err := s.runs.Get(c.Request.Context(), id)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// cancelRun stops a live run from the console.
func (s *Server) cancelRun(c *gin.Context) { s.cancel(c) }

// apiCancelRun stops a live run from an API token.
func (s *Server) apiCancelRun(c *gin.Context) { s.cancel(c) }

func (s *Server) cancel(c *gin.Context) {
	id, err := runID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	actor := currentActor(c)
	view, err := s.runs.Cancel(c.Request.Context(), actor.operator, actor.clientIP, id)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// writeRun forwards a line of input to an interactive run.
func (s *Server) writeRun(c *gin.Context) { s.write(c) }

// apiWriteRun forwards input from an API token.
func (s *Server) apiWriteRun(c *gin.Context) { s.write(c) }

func (s *Server) write(c *gin.Context) {
	id, err := runID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	var body struct {
		Input string `json:"input"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	if err := s.runs.Write(c.Request.Context(), id, body.Input); err != nil {
		s.fail(c, err)
		return
	}
	s.noContent(c)
}

// queryInt reads an integer query parameter with a fallback.
func queryInt(c *gin.Context, name string, fallback int) int {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

// queryUint reads a non negative integer query parameter with a fallback.
func queryUint(c *gin.Context, name string, fallback uint) uint {
	value := queryInt(c, name, int(fallback))
	if value < 0 {
		return fallback
	}
	return uint(value)
}
