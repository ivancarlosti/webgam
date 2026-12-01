package httpapi

import "github.com/gin-gonic/gin"

// getDirectory returns the users and groups of one project, for the parameter
// pickers of the preprogrammed actions. ?refresh=1 bypasses the five-minute
// cache. A partial listing comes back with an `error` string instead of a 5xx:
// the form keeps working, only without suggestions.
func (s *Server) getDirectory(c *gin.Context) {
	refresh := c.Query("refresh") == "1" || c.Query("refresh") == "true"
	directory, err := s.gam.ListDirectory(c.Request.Context(), c.Param("slug"), refresh)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.ok(c, directory)
}
