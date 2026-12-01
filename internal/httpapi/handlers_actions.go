package httpapi

import (
	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
)

// listActions returns the preprogrammed recipes of one project.
func (s *Server) listActions(c *gin.Context) { s.actionList(c) }

// apiListActions is the same list for an API token.
func (s *Server) apiListActions(c *gin.Context) { s.actionList(c) }

func (s *Server) actionList(c *gin.Context) {
	views, err := s.actions.List(c.Request.Context(), c.Param("slug"))
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, list[services.ActionView]{Items: views, Total: int64(len(views))})
}

// runAction starts an action from the console.
func (s *Server) runAction(c *gin.Context) { s.actionRun(c, models.SourceUI) }

// apiRunAction starts an action from an API token.
func (s *Server) apiRunAction(c *gin.Context) { s.actionRun(c, models.SourceAPI) }

// actionRun renders the recipe and starts the multi-step run. An empty body is
// valid for the recipes that take no parameter.
func (s *Server) actionRun(c *gin.Context, source models.RunSource) {
	var body services.ActionRunInput
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
			return
		}
	}
	actor := currentActor(c)
	view, err := s.actions.Run(c.Request.Context(), actor.operator, actor.clientIP,
		c.Param("slug"), c.Param("action"), body, source)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.created(c, view)
}
