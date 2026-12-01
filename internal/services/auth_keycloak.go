package services

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
)

// discoveryTTL is how long the OIDC document is cached.
const discoveryTTL = time.Hour

// Discovery is the subset of the OIDC discovery document used by the server.
type Discovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

// KeycloakClient talks to the OIDC provider. Only the browser talks to it
// directly: the token exchange happens server side, so the client secret never
// reaches the SPA.
type KeycloakClient struct {
	cfg  config.Keycloak
	http *http.Client

	mu        sync.Mutex
	discovery Discovery
	fetched   time.Time
}

// NewKeycloak returns the OIDC client.
func NewKeycloak(cfg config.Keycloak) *KeycloakClient {
	return &KeycloakClient{cfg: cfg, http: &http.Client{Timeout: 15 * time.Second}}
}

// Enabled reports whether the provider is configured.
func (k *KeycloakClient) Enabled() bool { return k.cfg.Enabled() }

// ClientID is the public client identifier.
func (k *KeycloakClient) ClientID() string { return k.cfg.ClientID }

// Discover loads (and caches) /.well-known/openid-configuration.
func (k *KeycloakClient) Discover(ctx context.Context) (Discovery, error) {
	if !k.Enabled() {
		return Discovery{}, Unavailable(CodeUnavailable, "Keycloak is not configured")
	}
	k.mu.Lock()
	cached, fetched := k.discovery, k.fetched
	k.mu.Unlock()
	if cached.Issuer != "" && time.Since(fetched) < discoveryTTL {
		return cached, nil
	}

	endpoint := strings.TrimRight(k.cfg.Issuer, "/") + "/.well-known/openid-configuration"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Discovery{}, Internal("cannot build the discovery request: %v", err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := k.http.Do(request)
	if err != nil {
		return Discovery{}, Unavailable(CodeUnavailable, "cannot reach the OIDC provider: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Discovery{}, Unavailable(CodeUnavailable, "the OIDC discovery endpoint answered %s", response.Status)
	}
	var document Discovery
	if err := json.NewDecoder(io.LimitReader(response.Body, 256*1024)).Decode(&document); err != nil {
		return Discovery{}, Unavailable(CodeUnavailable, "cannot read the OIDC discovery document: %v", err)
	}
	if document.AuthorizationEndpoint == "" || document.TokenEndpoint == "" {
		return Discovery{}, Unavailable(CodeUnavailable, "the OIDC discovery document is incomplete")
	}
	k.mu.Lock()
	k.discovery, k.fetched = document, time.Now()
	k.mu.Unlock()
	return document, nil
}

// PKCEChallenge is the S256 code challenge of a verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthCodeURL builds the authorisation redirect with PKCE.
func (k *KeycloakClient) AuthCodeURL(ctx context.Context, redirectURI, state, verifier string) (string, error) {
	document, err := k.Discover(ctx)
	if err != nil {
		return "", err
	}
	query := url.Values{}
	query.Set("client_id", k.cfg.ClientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("response_type", "code")
	query.Set("scope", "openid profile email")
	query.Set("state", state)
	query.Set("code_challenge", PKCEChallenge(verifier))
	query.Set("code_challenge_method", "S256")
	separator := "?"
	if strings.Contains(document.AuthorizationEndpoint, "?") {
		separator = "&"
	}
	return document.AuthorizationEndpoint + separator + query.Encode(), nil
}

// EndSessionURL builds the RP-initiated logout redirect. The id_token_hint is
// what makes Keycloak end the session without asking for a confirmation, while
// the post-logout redirect is only sent when the operator configured it: an
// unknown URI makes Keycloak answer 400 instead of logging out.
func (k *KeycloakClient) EndSessionURL(ctx context.Context, idTokenHint, postLogoutRedirect string) (string, error) {
	document, err := k.Discover(ctx)
	if err != nil {
		return "", err
	}
	if document.EndSessionEndpoint == "" {
		return "", Unavailable(CodeUnavailable, "the OIDC provider publishes no end_session_endpoint")
	}
	separator := "?"
	if strings.Contains(document.EndSessionEndpoint, "?") {
		separator = "&"
	}
	return document.EndSessionEndpoint + separator + endSessionQuery(k.cfg.ClientID, idTokenHint, postLogoutRedirect).Encode(), nil
}

// endSessionQuery is the parameter set of the logout request. client_id alone
// lets the provider find the browser session; the id_token_hint is what
// suppresses its confirmation screen.
func endSessionQuery(clientID, idTokenHint, postLogoutRedirect string) url.Values {
	query := url.Values{}
	if clientID != "" {
		query.Set("client_id", clientID)
	}
	if idTokenHint != "" {
		query.Set("id_token_hint", idTokenHint)
	}
	if postLogoutRedirect != "" {
		query.Set("post_logout_redirect_uri", postLogoutRedirect)
	}
	return query
}

// oidcClaims are the claims read from the userinfo endpoint or the id_token.
type oidcClaims struct {
	Sub               string `json:"sub"`
	PreferredUsername string `json:"preferred_username"`
	Email             string `json:"email"`
	Name              string `json:"name"`
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	IDToken          string `json:"id_token"`
	TokenType        string `json:"token_type"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// Exchange redeems the authorisation code with the PKCE verifier and returns
// the identity of the user together with the raw id_token, which the handler
// keeps for the RP-initiated logout.
func (k *KeycloakClient) Exchange(ctx context.Context, code, verifier, redirectURI string) (Identity, string, error) {
	document, err := k.Discover(ctx)
	if err != nil {
		return Identity{}, "", err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", k.cfg.ClientID)
	form.Set("client_secret", k.cfg.ClientSecret)
	form.Set("code_verifier", verifier)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, document.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, "", Internal("cannot build the token request: %v", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := k.http.Do(request)
	if err != nil {
		return Identity{}, "", Unavailable(CodeUnavailable, "cannot reach the OIDC provider: %v", err)
	}
	defer response.Body.Close()

	var tokens tokenResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 1024*1024)).Decode(&tokens); err != nil {
		return Identity{}, "", Unavailable(CodeUnavailable, "cannot read the token answer: %v", err)
	}
	if response.StatusCode != http.StatusOK || tokens.Error != "" {
		return Identity{}, "", Forbidden(CodeInvalidCredentials, "the OIDC code exchange failed: %s",
			firstNonEmpty(tokens.ErrorDescription, tokens.Error, response.Status))
	}

	claims, err := k.claims(ctx, document, tokens)
	if err != nil {
		return Identity{}, "", err
	}
	identity := Identity{
		Subject:  claims.Sub,
		Username: claims.PreferredUsername,
		Email:    claims.Email,
		Name:     claims.Name,
		Method:   "keycloak",
	}
	if identity.Subject == "" && identity.Email == "" {
		return Identity{}, "", Unavailable(CodeUnavailable, "the OIDC provider returned no subject")
	}
	if !k.Allowed(identity) {
		return Identity{}, "", Forbidden(CodeForbidden, "this account is not allowed to sign in")
	}
	return identity, tokens.IDToken, nil
}

// claims prefers the userinfo endpoint, fetched with the access token over TLS,
// and falls back to the id_token payload for providers without one.
func (k *KeycloakClient) claims(ctx context.Context, document Discovery, tokens tokenResponse) (oidcClaims, error) {
	if document.UserinfoEndpoint != "" && tokens.AccessToken != "" {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, document.UserinfoEndpoint, nil)
		if err == nil {
			request.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
			request.Header.Set("Accept", "application/json")
			if response, err := k.http.Do(request); err == nil {
				defer response.Body.Close()
				if response.StatusCode == http.StatusOK {
					var claims oidcClaims
					if err := json.NewDecoder(io.LimitReader(response.Body, 256*1024)).Decode(&claims); err == nil &&
						(claims.Sub != "" || claims.Email != "") {
						return claims, nil
					}
				}
			}
		}
	}
	return decodeIDToken(tokens.IDToken)
}

// decodeIDToken reads the claims of the (already TLS-protected) id_token. The
// signature is not re-verified: the token was just received from the provider's
// token endpoint over a verified TLS connection.
func decodeIDToken(raw string) (oidcClaims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) < 2 {
		return oidcClaims{}, Unavailable(CodeUnavailable, "the OIDC provider returned no id_token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return oidcClaims{}, Unavailable(CodeUnavailable, "cannot decode the id_token: %v", err)
	}
	var claims oidcClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return oidcClaims{}, Unavailable(CodeUnavailable, "cannot read the id_token: %v", err)
	}
	return claims, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return "unknown error"
}

// Allowed checks the allow-list against the subject, the email and the
// username. An empty list lets every authenticated user in.
func (k *KeycloakClient) Allowed(identity Identity) bool {
	if len(k.cfg.Accounts) == 0 {
		return true
	}
	for _, allowed := range k.cfg.Accounts {
		needle := strings.TrimSpace(allowed)
		if needle == "" {
			continue
		}
		if strings.EqualFold(identity.Subject, needle) ||
			strings.EqualFold(identity.Email, needle) ||
			strings.EqualFold(identity.Username, needle) {
			return true
		}
	}
	return false
}
