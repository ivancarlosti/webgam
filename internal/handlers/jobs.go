package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

func (s *Server) listJobs(c *gin.Context) {
	rows, err := s.Jobs.List(c.Request.Context(), c.Query("project"))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"jobs": rows})
}

func (s *Server) listProjectJobs(c *gin.Context) {
	slug := c.Param("slug")
	if _, err := s.Projects.BySlug(c.Request.Context(), slug); err != nil {
		s.fail(c, err)
		return
	}
	rows, err := s.Jobs.List(c.Request.Context(), slug)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"jobs": rows})
}

func (s *Server) getJob(c *gin.Context) {
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	job, err := s.Jobs.ByID(c.Request.Context(), id)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (s *Server) createJob(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	var input services.JobInput
	if !s.decodeJSON(c, &input) {
		return
	}
	job, err := s.Jobs.Create(c.Request.Context(), c.Param("slug"), input, operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, job)
}

func (s *Server) updateJob(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	var input services.JobInput
	if !s.decodeJSON(c, &input) {
		return
	}
	job, err := s.Jobs.Update(c.Request.Context(), id, input, operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, job)
}

func (s *Server) deleteJob(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	if err := s.Jobs.Delete(c.Request.Context(), id, operator(c).Display(), clientIP(c)); err != nil {
		s.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) runJobNow(c *gin.Context) {
	if !s.requireSession(c) {
		return
	}
	id, ok := s.pathID(c, "id")
	if !ok {
		return
	}
	run, err := s.Jobs.RunNow(c.Request.Context(), id, operator(c).Display(), clientIP(c))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, run)
}
