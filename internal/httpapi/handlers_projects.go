package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

// maxUploadBytes matches the service limit for a credential file.
const maxUploadBytes = 1 << 20

// listProjects returns every project found on the mount.
func (s *Server) listProjects(c *gin.Context) {
	views, err := s.projects.List(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, gin.H{"items": views, "total": len(views)})
}

// getProject returns one project.
func (s *Server) getProject(c *gin.Context) {
	view, err := s.projects.Get(c.Request.Context(), c.Param("slug"))
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// getProjectLimits reports the budgets a caller may use for one project, so a
// client can plan a long run or a batch before starting anything.
func (s *Server) getProjectLimits(c *gin.Context) { s.projectLimits(c) }

// apiProjectLimits is the same endpoint for an API token.
func (s *Server) apiProjectLimits(c *gin.Context) { s.projectLimits(c) }

func (s *Server) projectLimits(c *gin.Context) {
	view, err := s.projects.Get(c.Request.Context(), c.Param("slug"))
	if err != nil {
		s.fail(c, err)
		return
	}
	limits := s.settings.Limits()
	limits.ProjectSlug = view.Slug
	s.ok(c, limits)
}

// createProject creates the folder and the gam.cfg section.
func (s *Server) createProject(c *gin.Context) {
	var body services.CreateInput
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	actor := currentActor(c)
	view, err := s.projects.Create(c.Request.Context(), actor.operator, actor.clientIP, body)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.created(c, view)
}

// updateProject changes the mutable fields of one project.
func (s *Server) updateProject(c *gin.Context) {
	var body services.UpdateInput
	if err := c.ShouldBindJSON(&body); err != nil {
		s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
		return
	}
	actor := currentActor(c)
	view, err := s.projects.Update(c.Request.Context(), actor.operator, actor.clientIP, c.Param("slug"), body)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// deleteProject removes a disabled project: its gam.cfg section, its cached row
// and, only when asked, its folder. The run history and the audit trail stay.
func (s *Server) deleteProject(c *gin.Context) {
	var body services.DeleteInput
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			s.fail(c, services.BadRequest(services.CodeInvalidRequest, "cannot read the request body"))
			return
		}
	}
	actor := currentActor(c)
	if err := s.projects.Delete(c.Request.Context(), actor.operator, actor.clientIP, c.Param("slug"), body); err != nil {
		s.fail(c, err)
		return
	}
	s.noContent(c)
}

// verifyProject runs `gam info domain`, the only honest connectivity check.
func (s *Server) verifyProject(c *gin.Context) {
	actor := currentActor(c)
	result, err := s.gam.Verify(c.Request.Context(), actor.operator, actor.clientIP, c.Param("slug"))
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, result)
}

// uploadCredential writes one credential file. The body is either the raw file
// or {"content": "..."} so the SPA can post text it read itself.
func (s *Server) uploadCredential(c *gin.Context) {
	kind := services.CredentialKind(c.Param("kind"))
	content, err := readUpload(c)
	if err != nil {
		s.fail(c, err)
		return
	}
	actor := currentActor(c)
	view, err := s.projects.SaveCredential(c.Request.Context(), actor.operator, actor.clientIP,
		c.Param("slug"), kind, content)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// readUpload reads at most one MiB and rejects anything that is not text.
func readUpload(c *gin.Context) ([]byte, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes+1024)
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return nil, services.BadRequest(services.CodeInvalidRequest, "cannot read the uploaded file")
	}
	if strings.HasPrefix(c.GetHeader("Content-Type"), "application/json") {
		var body struct {
			Content string `json:"content"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, services.BadRequest(services.CodeInvalidRequest, "cannot read the uploaded file")
		}
		raw = []byte(body.Content)
	}
	if len(raw) == 0 {
		return nil, services.BadRequest(services.CodeInvalidRequest, "the uploaded file is empty")
	}
	if len(raw) > maxUploadBytes {
		return nil, services.BadRequest(services.CodeInvalidRequest, "the uploaded file is larger than 1 MiB")
	}
	return raw, nil
}

// deleteCredential removes one credential file from a project.
func (s *Server) deleteCredential(c *gin.Context) {
	actor := currentActor(c)
	view, err := s.projects.DeleteCredential(c.Request.Context(), actor.operator, actor.clientIP,
		c.Param("slug"), services.CredentialKind(c.Param("kind")))
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}

// ---- token API ----------------------------------------------------------

// apiProjects is the read-only project list for automation.
func (s *Server) apiProjects(c *gin.Context) {
	views, err := s.projects.List(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, list[services.ProjectView]{Items: views, Total: int64(len(views))})
}

// apiProject is one project for automation.
func (s *Server) apiProject(c *gin.Context) {
	view, err := s.projects.Get(c.Request.Context(), c.Param("slug"))
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, view)
}
