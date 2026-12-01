package services

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/ivancarlosti/webgam/internal/crypto"
)

// oidcStateTTL bounds the time between "sign in" and the callback.
const oidcStateTTL = 10 * time.Minute

// NewSession signs an identity into a cookie value. The plaintext identity
// travels in the cookie but is authenticated, and it expires on its own.
func (a *Auth) NewSession(identity Identity) (string, Identity, error) {
	identity.ExpiresAt = time.Now().UTC().Add(a.cfg.SessionTTL).Truncate(time.Second)
	payload, err := json.Marshal(identity)
	if err != nil {
		return "", Identity{}, Internal("cannot encode the session: %v", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	return crypto.SignedValue(a.cfg.EncryptionKey, encoded), identity, nil
}

// ParseSession verifies the signature and the expiry.
func (a *Auth) ParseSession(value string) (Identity, bool) {
	if value == "" {
		return Identity{}, false
	}
	payload, ok := crypto.VerifySignedValue(a.cfg.EncryptionKey, value)
	if !ok {
		return Identity{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return Identity{}, false
	}
	var identity Identity
	if err := json.Unmarshal(raw, &identity); err != nil {
		return Identity{}, false
	}
	if identity.Method == "" || !time.Now().UTC().Before(identity.ExpiresAt) {
		return Identity{}, false
	}
	return identity, true
}

// OIDCState is what travels between the two legs of the authorisation code
// flow: the anti-forgery state, the PKCE verifier and where to land afterwards.
type OIDCState struct {
	State     string    `json:"state"`
	Verifier  string    `json:"verifier"`
	Redirect  string    `json:"redirect"`
	ExpiresAt time.Time `json:"exp"`
}

// NewOIDCState signs the state cookie.
func (a *Auth) NewOIDCState(state, verifier, redirect string) (string, error) {
	payload, err := json.Marshal(OIDCState{
		State:     state,
		Verifier:  verifier,
		Redirect:  redirect,
		ExpiresAt: time.Now().UTC().Add(oidcStateTTL).Truncate(time.Second),
	})
	if err != nil {
		return "", Internal("cannot encode the OIDC state: %v", err)
	}
	return crypto.SignedValue(a.cfg.EncryptionKey, base64.RawURLEncoding.EncodeToString(payload)), nil
}

// ParseOIDCState verifies and decodes the state cookie.
func (a *Auth) ParseOIDCState(value string) (OIDCState, bool) {
	payload, ok := crypto.VerifySignedValue(a.cfg.EncryptionKey, value)
	if !ok {
		return OIDCState{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return OIDCState{}, false
	}
	var state OIDCState
	if err := json.Unmarshal(raw, &state); err != nil {
		return OIDCState{}, false
	}
	if !time.Now().UTC().Before(state.ExpiresAt) {
		return OIDCState{}, false
	}
	return state, true
}
