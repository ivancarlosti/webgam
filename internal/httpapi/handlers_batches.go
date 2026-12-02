package httpapi

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

// batchID reads the :id parameter of a batch.
func batchID(c *gin.Context) (uint, error) {
	value, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || value == 0 {
		return 0, services.BadRequest(services.CodeInvalidRequest, "invalid batch id")
	}
	return uint(value), nil
}

// startBatch queues several commands for one project from the console.
func (s *Server) startBatch(c *gin.Context) { s.batchStart(c, models.SourceUI) }

// apiStartBatch queues several commands from an API token.
func (s *Server) apiStartBatch(c *gin.Context) { s.batchStart(c, models.SourceAPI) }

func (s *Server) batchStart(c *gin.Context, source models.RunSource) {
	var body services.BatchInput
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	actor := currentActor(c)
	view, err := s.batches.Create(c.Request.Context(), actor.operator, actor.clientIP,
		strings.TrimSpace(c.Param("slug")), body, source)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.created(c, view)
}

// getProjectBatches lists the batches of one project.
func (s *Server) getProjectBatches(c *gin.Context) { s.projectBatches(c) }

// apiProjectBatches lists the batches of one project to an API client.
func (s *Server) apiProjectBatches(c *gin.Context) { s.projectBatches(c) }

func (s *Server) projectBatches(c *gin.Context) {
	limit := queryInt(c, "limit", 20)
	offset := queryInt(c, "offset", 0)
	views, total, err := s.batches.List(c.Request.Context(), strings.TrimSpace(c.Param("slug")), limit, offset)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, list[services.BatchView]{Items: views, Total: total, Limit: limit, Offset: offset})
}

// getBatch returns one batch with its items.
func (s *Server) getBatch(c *gin.Context) { s.oneBatch(c) }

// apiBatch returns one batch to an API client.
func (s *Server) apiBatch(c *gin.Context) { s.oneBatch(c) }

func (s *Server) oneBatch(c *gin.Context) {
	id, err := batchID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	view, err := s.batches.Get(c.Request.Context(), id)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// cancelBatch stops a batch from the console.
func (s *Server) cancelBatch(c *gin.Context) { s.batchCancel(c) }

// apiCancelBatch stops a batch from an API token.
func (s *Server) apiCancelBatch(c *gin.Context) { s.batchCancel(c) }

func (s *Server) batchCancel(c *gin.Context) {
	id, err := batchID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	actor := currentActor(c)
	view, err := s.batches.Cancel(c.Request.Context(), actor.operator, actor.clientIP, id)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// retryBatch queues the failed commands of a finished batch again.
func (s *Server) retryBatch(c *gin.Context) { s.batchRetry(c) }

// apiRetryBatch retries a batch from an API token.
func (s *Server) apiRetryBatch(c *gin.Context) { s.batchRetry(c) }

func (s *Server) batchRetry(c *gin.Context) {
	id, err := batchID(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	// The body is optional: a retry with no body repeats the failed commands
	// only, which is what an operator wants after fixing a permission.
	var body struct {
		FailedOnly *bool `json:"failed_only"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
			return
		}
	}
	failedOnly := true
	if body.FailedOnly != nil {
		failedOnly = *body.FailedOnly
	}
	actor := currentActor(c)
	view, err := s.batches.Retry(c.Request.Context(), actor.operator, actor.clientIP, id, failedOnly)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.created(c, view)
}
