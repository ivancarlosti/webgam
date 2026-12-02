// Package models holds the GORM entities and the small enumerations shared by
// the API, the services and the SPA.
package models

// AuthMode is the way a visitor authenticates against the web UI.
type AuthMode string

const (
	// AuthNone is an open instance: every request is the administrator.
	AuthNone AuthMode = "none"
	// AuthAccount is a single local login with an optional reCAPTCHA.
	AuthAccount AuthMode = "account"
	// AuthKeycloak delegates the login to an OIDC provider.
	AuthKeycloak AuthMode = "keycloak"
)

// Valid reports whether the mode is one the server implements.
func (m AuthMode) Valid() bool {
	switch m {
	case AuthNone, AuthAccount, AuthKeycloak:
		return true
	default:
		return false
	}
}

// RunStatus is the lifecycle of one GAM execution.
type RunStatus string

const (
	RunQueued    RunStatus = "queued"
	RunRunning   RunStatus = "running"
	RunSucceeded RunStatus = "succeeded"
	RunFailed    RunStatus = "failed"
	RunCanceled  RunStatus = "canceled"
)

// Terminal reports whether no further transition is possible.
func (s RunStatus) Terminal() bool {
	switch s {
	case RunSucceeded, RunFailed, RunCanceled:
		return true
	default:
		return false
	}
}

// RunSource records who started a run.
type RunSource string

const (
	// SourceUI is a run started from the browser console.
	SourceUI RunSource = "ui"
	// SourceAPI is a run started with an API token.
	SourceAPI RunSource = "api"
)

// Valid reports whether the source is known.
func (s RunSource) Valid() bool {
	return s == SourceUI || s == SourceAPI
}

// BatchStatus is the lifecycle of one batch request.
type BatchStatus string

const (
	// BatchQueued means the batch was accepted and its items are not started.
	BatchQueued BatchStatus = "queued"
	// BatchRunning means at least one worker is alive.
	BatchRunning   BatchStatus = "running"
	BatchSucceeded BatchStatus = "succeeded"
	BatchFailed    BatchStatus = "failed"
	BatchCanceled  BatchStatus = "canceled"
	// BatchInterrupted is a batch the server found in flight at start-up: the
	// items that never finished cannot be resumed, so they are failed.
	BatchInterrupted BatchStatus = "interrupted"
)

// Terminal reports whether no further transition is possible.
func (s BatchStatus) Terminal() bool {
	switch s {
	case BatchSucceeded, BatchFailed, BatchCanceled, BatchInterrupted:
		return true
	default:
		return false
	}
}

// Valid reports whether the status is one the server implements.
func (s BatchStatus) Valid() bool {
	switch s {
	case BatchQueued, BatchRunning, BatchSucceeded, BatchFailed, BatchCanceled, BatchInterrupted:
		return true
	default:
		return false
	}
}

// BatchItemStatus is the lifecycle of one command inside a batch.
type BatchItemStatus string

const (
	BatchItemQueued    BatchItemStatus = "queued"
	BatchItemRunning   BatchItemStatus = "running"
	BatchItemSucceeded BatchItemStatus = "succeeded"
	BatchItemFailed    BatchItemStatus = "failed"
	BatchItemCanceled  BatchItemStatus = "canceled"
)

// Terminal reports whether the item will not run again unless the batch is
// retried.
func (s BatchItemStatus) Terminal() bool {
	return s == BatchItemSucceeded || s == BatchItemFailed || s == BatchItemCanceled
}

// ProjectAuthMode is how one GAM project authenticates against Google.
type ProjectAuthMode string

const (
	// ProjectOAuth uses a per-project oauth2.txt (interactive consent).
	ProjectOAuth ProjectAuthMode = "oauth2"
	// ProjectServiceAccount impersonates the admin with oauth2service.json.
	ProjectServiceAccount ProjectAuthMode = "service_account"
	// ProjectUnknown means no credential file was found in the project folder.
	ProjectUnknown ProjectAuthMode = "unknown"
)

// Themes are the values the UI accepts for the colour scheme.
var Themes = []string{"system", "light", "dark"}

// IsTheme reports whether value is a supported theme.
func IsTheme(value string) bool {
	for _, theme := range Themes {
		if value == theme {
			return true
		}
	}
	return false
}

// Locales are the languages the SPA ships with. ar-SA is right-to-left.
var Locales = []string{"en-US", "pt-BR", "es-ES", "fr-FR", "zh-CN", "hi-IN", "ar-SA"}

// IsLocale reports whether value is a supported locale.
func IsLocale(value string) bool {
	for _, locale := range Locales {
		if value == locale {
			return true
		}
	}
	return false
}

// RightToLeft reports whether the locale is written right to left.
func RightToLeft(locale string) bool {
	return locale == "ar-SA"
}
