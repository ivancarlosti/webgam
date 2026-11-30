// Package models holds the GORM models and the small enumerations shared by the
// API, the services and the SPA.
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

// ProjectAuthMode is how one GAM project authenticates against Google.
type ProjectAuthMode string

const (
	// ProjectOAuth keeps a per-project oauth2.txt (interactive consent).
	ProjectOAuth ProjectAuthMode = "oauth2"
	// ProjectServiceAccount impersonates the admin with oauth2service.json.
	ProjectServiceAccount ProjectAuthMode = "service_account"
)

// Valid reports whether the value is a supported project auth mode.
func (m ProjectAuthMode) Valid() bool {
	return m == ProjectOAuth || m == ProjectServiceAccount
}

// ProjectAuthState is the readiness of the project credentials.
type ProjectAuthState string

const (
	AuthStateNone    ProjectAuthState = "none"
	AuthStatePending ProjectAuthState = "pending"
	AuthStateReady   ProjectAuthState = "ready"
	AuthStateError   ProjectAuthState = "error"
)

// RunStatus is the lifecycle of one GAM execution.
type RunStatus string

const (
	RunQueued    RunStatus = "queued"
	RunRunning   RunStatus = "running"
	RunSucceeded RunStatus = "succeeded"
	RunFailed    RunStatus = "failed"
	RunCanceled  RunStatus = "canceled"
	RunTimeout   RunStatus = "timeout"
)

// Terminal reports whether the status can no longer change.
func (s RunStatus) Terminal() bool {
	switch s {
	case RunSucceeded, RunFailed, RunCanceled, RunTimeout:
		return true
	default:
		return false
	}
}

// RunSource tells where a run came from.
type RunSource string

const (
	SourceConsole RunSource = "console"
	SourceJob     RunSource = "job"
	SourceSetup   RunSource = "setup"
	SourceSystem  RunSource = "system"
)
