package services

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/crypto"
)

// sessionPayload is the signed cookie body.
type sessionPayload struct {
	Kind  string `json:"k"`
	Name  string `json:"n"`
	Email string `json:"e"`
	Exp   int64  `json:"x"`
}

// SessionCookie builds the Set-Cookie value for an identity.
func (a *Auth) SessionCookie(identity Identity) string {
	payload, _ := json.Marshal(sessionPayload{
		Kind:  identity.Kind,
		Name:  identity.Name,
		Email: identity.Email,
		Exp:   time.Now().Add(a.cfg.SessionTTL).Unix(),
	})
	body := base64.RawURLEncoding.EncodeToString(payload)
	return body + "." + crypto.Sign(a.key, body)
}

// ParseSession validates a cookie value and returns the identity.
func (a *Auth) ParseSession(value string) (Identity, bool) {
	body, signature, found := strings.Cut(value, ".")
	if !found || body == "" || signature == "" {
		return Identity{}, false
	}
	if !crypto.Verify(a.key, body, signature) {
		return Identity{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return Identity{}, false
	}
	var payload sessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return Identity{}, false
	}
	if payload.Exp < time.Now().Unix() {
		return Identity{}, false
	}
	return Identity{
		Authenticated: true,
		Kind:          payload.Kind,
		Name:          payload.Name,
		Email:         payload.Email,
	}, true
}

// SetSessionCookie writes the session cookie.
func (a *Auth) SetSessionCookie(w http.ResponseWriter, identity Identity) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    a.SessionCookie(identity),
		Path:     "/",
		MaxAge:   a.SessionMaxAge(),
		HttpOnly: true,
		Secure:   a.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie expires the session cookie.
func (a *Auth) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

// SessionCookieFromRequest reads the session cookie.
func SessionCookieFromRequest(r *http.Request) string {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// oauthStateCookie is the short-lived, signed OAuth state cookie.
const oauthStateCookie = "webgam_oauth"

type oauthState struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Exp      int64  `json:"x"`
}

// SetOAuthState stores state + PKCE verifier in a signed cookie.
func (a *Auth) SetOAuthState(w http.ResponseWriter, state, verifier string) {
	payload, _ := json.Marshal(oauthState{State: state, Verifier: verifier, Exp: time.Now().Add(10 * time.Minute).Unix()})
	body := base64.RawURLEncoding.EncodeToString(payload)
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookie,
		Value:    body + "." + crypto.Sign(a.key, body),
		Path:     "/api/auth",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   a.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}

// ReadOAuthState validates and consumes the OAuth state cookie.
func (a *Auth) ReadOAuthState(r *http.Request) (string, string, bool) {
	cookie, err := r.Cookie(oauthStateCookie)
	if err != nil {
		return "", "", false
	}
	body, signature, found := strings.Cut(cookie.Value, ".")
	if !found || !crypto.Verify(a.key, body, signature) {
		return "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", "", false
	}
	var state oauthState
	if err := json.Unmarshal(raw, &state); err != nil {
		return "", "", false
	}
	if state.Exp < time.Now().Unix() || state.State == "" || state.Verifier == "" {
		return "", "", false
	}
	return state.State, state.Verifier, true
}

// ClearOAuthState expires the state cookie.
func (a *Auth) ClearOAuthState(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookie,
		Value:    "",
		Path:     "/api/auth",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	})
}
