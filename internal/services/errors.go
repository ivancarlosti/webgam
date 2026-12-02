// Package services implements the business logic: authentication, GAM project
// discovery, the API token, the run queue and the audit trail.
package services

import (
	"errors"
	"fmt"
	"net/http"
)

// Error is an error that carries the HTTP status and a stable machine readable
// code, so the SPA can translate the message instead of printing English.
type Error struct {
	Status  int
	Code    string
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string { return e.Message }

// WithMessage returns a copy carrying a different human readable message.
func (e *Error) WithMessage(format string, args ...any) *Error {
	return &Error{Status: e.Status, Code: e.Code, Message: fmt.Sprintf(format, args...)}
}

// NewError builds an Error.
func NewError(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

// BadRequest is a 400.
func BadRequest(code, format string, args ...any) *Error {
	return NewError(http.StatusBadRequest, code, format, args...)
}

// Unauthorized is a 401.
func Unauthorized(code, format string, args ...any) *Error {
	return NewError(http.StatusUnauthorized, code, format, args...)
}

// Forbidden is a 403.
func Forbidden(code, format string, args ...any) *Error {
	return NewError(http.StatusForbidden, code, format, args...)
}

// NotFound is a 404.
func NotFound(code, format string, args ...any) *Error {
	return NewError(http.StatusNotFound, code, format, args...)
}

// Conflict is a 409.
func Conflict(code, format string, args ...any) *Error {
	return NewError(http.StatusConflict, code, format, args...)
}

// Unavailable is a 503.
func Unavailable(code, format string, args ...any) *Error {
	return NewError(http.StatusServiceUnavailable, code, format, args...)
}

// Internal is a 500.
func Internal(format string, args ...any) *Error {
	return NewError(http.StatusInternalServerError, "internal_error", format, args...)
}

// Well known error codes shared with the SPA.
const (
	CodeUnauthorized       = "unauthorized"
	CodeForbidden          = "forbidden"
	CodeIPNotAllowed       = "ip_not_allowed"
	CodeNotFound           = "not_found"
	CodeInvalidRequest     = "invalid_request"
	CodeInvalidCredentials = "invalid_credentials"
	CodeCaptchaFailed      = "captcha_failed"
	CodeRateLimited        = "rate_limited"
	CodeTokenExists        = "token_exists"
	CodeTokenMissing       = "token_missing"
	CodeProjectUnknown     = "project_unknown"
	CodeProjectDisabled    = "project_disabled"
	CodeProjectEnabled     = "project_enabled"
	CodeProjectBusy        = "project_busy"
	CodeActionUnknown      = "action_unknown"
	CodeActionBlocked      = "action_blocked"
	CodeRunFinished        = "run_finished"
	CodeBatchFinished      = "batch_finished"
	CodeGamMissing         = "gam_missing"
	CodeGamRejected        = "gam_rejected"
	CodeUnavailable        = "unavailable"
)

// As converts any error into an *Error, defaulting to 500.
func As(err error) *Error {
	if err == nil {
		return nil
	}
	var typed *Error
	if errors.As(err, &typed) {
		return typed
	}
	return &Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: err.Error()}
}
