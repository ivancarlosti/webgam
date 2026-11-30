// Package services implements the application logic behind the HTTP handlers.
package services

import (
	"errors"
	"fmt"
	"net/http"
)

// Sentinel errors handlers translate into HTTP status codes.
var (
	// ErrNotFound means the resource does not exist (404).
	ErrNotFound = errors.New("not found")
	// ErrConflict means the resource already exists or is in use (409).
	ErrConflict = errors.New("conflict")
	// ErrBusy means another run is using the project (409).
	ErrBusy = errors.New("a command is already running in this project")
	// ErrUnauthorized means the credentials are wrong (401).
	ErrUnauthorized = errors.New("invalid credentials")
	// ErrForbidden means the action is not permitted (403).
	ErrForbidden = errors.New("action not allowed")
	// ErrTooManyRuns means the global concurrency limit is reached (429).
	ErrTooManyRuns = errors.New("the maximum number of concurrent GAM runs is reached")
)

// ValidationError carries the offending field so the SPA can highlight it.
type ValidationError struct {
	Field   string
	Message string
}

// Error implements error.
func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

// Invalid builds a ValidationError.
func Invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// AsValidation extracts a ValidationError.
func AsValidation(err error) (*ValidationError, bool) {
	var target *ValidationError
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

// HTTPStatus maps a service error to a status code.
func HTTPStatus(err error) int {
	switch {
	case err == nil:
		return http.StatusOK
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	case errors.Is(err, ErrBusy):
		return http.StatusConflict
	case errors.Is(err, ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrTooManyRuns):
		return http.StatusTooManyRequests
	}
	if _, ok := AsValidation(err); ok {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}
