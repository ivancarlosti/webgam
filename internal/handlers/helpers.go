package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ivancarlosti/webgam/internal/services"
)

// errorBody is the single error envelope of the API.
type errorBody struct {
	Code  string `json:"code"`
	Error string `json:"error"`
	Field string `json:"field,omitempty"`
}

// fail maps a service error to a status code and a stable code string.
func (s *Server) fail(c *gin.Context, err error) {
	status := services.HTTPStatus(err)
	body := errorBody{Code: "internal_error", Error: "internal server error"}
	switch status {
	case http.StatusBadRequest:
		body = errorBody{Code: "validation_error", Error: err.Error()}
	case http.StatusUnauthorized:
		body = errorBody{Code: "unauthorized", Error: err.Error()}
	case http.StatusForbidden:
		body = errorBody{Code: "forbidden", Error: err.Error()}
	case http.StatusNotFound:
		body = errorBody{Code: "not_found", Error: "not found"}
	case http.StatusConflict:
		body = errorBody{Code: "conflict", Error: err.Error()}
	case http.StatusTooManyRequests:
		body = errorBody{Code: "too_many_runs", Error: err.Error()}
	default:
		s.Log.Error("request failed", "method", c.Request.Method, "path", c.Request.URL.Path, "error", err)
	}
	if validation, ok := services.AsValidation(err); ok {
		body.Field = validation.Field
		body.Error = validation.Message
		body.Code = "validation_error"
	}
	c.AbortWithStatusJSON(status, body)
}

// decodeJSON binds and validates a JSON body, answering 400 on failure.
func (s *Server) decodeJSON(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, errorBody{Code: "invalid_json", Error: "the request body is not valid JSON"})
		return false
	}
	return true
}

// pathID parses a numeric route parameter.
func (s *Server) pathID(c *gin.Context, name string) (uint, bool) {
	raw := c.Param(name)
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || value == 0 {
		s.fail(c, services.Invalid(name, "must be a positive integer"))
		return 0, false
	}
	return uint(value), true
}

// pageParams reads ?limit and ?offset with sane bounds.
func pageParams(c *gin.Context) (int, int) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// clientIP is what every audit entry records.
func clientIP(c *gin.Context) string { return c.ClientIP() }

// logWarn logs a non-fatal problem with request context.
func (s *Server) logWarn(c *gin.Context, message string, err error) {
	s.Log.Warn(message, "path", c.Request.URL.Path, "error", err)
}
