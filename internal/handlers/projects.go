package handlers

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

func (s *Server) listProjects(c *gin.Context) {
	rows, err := s.Projects.List(c.Request.Context())
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"projects": rows})
}

func (s *Server) createProject(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var input services.ProjectInput
	if !s.decodeJSON(c, &input) {
		return
	}
	view, err := s.Projects.Create(c.Request.Context(), input, operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, view)
}

func (s *Server) getProject(c *gin.Context) {
	view, err := s.Projects.View(c.Request.Context(), c.Param("slug"))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *Server) updateProject(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var input services.ProjectInput
	if !s.decodeJSON(c, &input) {
		return
	}
	view, err := s.Projects.Update(c.Request.Context(), c.Param("slug"), input, operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *Server) deleteProject(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	if err := s.Projects.Delete(c.Request.Context(), c.Param("slug"), operator(c).Display(), clientIP(c)); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) verifyProject(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	result, err := s.Projects.Verify(c.Request.Context(), c.Param("slug"), operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	status := http.StatusOK
	if !result.OK {
		status = http.StatusUnprocessableEntity
	}
	c.JSON(status, result)
}

// uploadCredentials accepts a multipart upload (`file` plus `kind`). The JSON
// content is validated before it is written with 0600 into the config_dir.
func (s *Server) uploadCredentials(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
		s.fail(c, services.Invalid("file", "expected a multipart form with a `file` field"))
		return
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		s.fail(c, services.Invalid("file", "the `file` field is missing"))
		return
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, 300<<10))
	if err != nil {
		s.fail(c, services.Invalid("file", "the upload could not be read"))
		return
	}
	view, err := s.Projects.SaveCredentials(
		c.Request.Context(), c.Param("slug"), c.PostForm("kind"), content,
		operator(c).Display(), clientIP(c),
	)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *Server) importSections(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	rows, err := s.Projects.ImportSections(c.Request.Context(), operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"projects": rows})
}
