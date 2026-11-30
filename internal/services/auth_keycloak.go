package services

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

// discover reads the realm's OIDC discovery document.
func (a *Auth) discover(ctx context.Context) (*oidcDiscovery, error) {
	issuer := a.cfg.Keycloak.Issuer()
	if issuer == "" {
		return nil, ErrNotFound
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, fmt.Errorf("auth: cannot build the discovery request: %w", err)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("auth: cannot reach the OIDC provider: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("auth: cannot read the discovery document: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("auth: the OIDC discovery endpoint returned %d", resp.StatusCode)
	}
	var doc oidcDiscovery
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("auth: cannot decode the discovery document: %w", err)
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.UserinfoEndpoint == "" {
		return nil, fmt.Errorf("auth: the OIDC discovery document is incomplete")
	}
	return &doc, nil
}

// KeycloakAuthURL builds the authorization-code URL with PKCE (S256).
func (a *Auth) KeycloakAuthURL(ctx context.Context, state, verifier string) (string, error) {
	doc, err := a.discover(ctx)
	if err != nil {
		return "", err
	}
	challenge := sha256.Sum256([]byte(verifier))
	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", a.cfg.Keycloak.ClientID)
	params.Set("redirect_uri", a.cfg.Keycloak.RedirectURI)
	params.Set("scope", "openid email profile")
	params.Set("state", state)
	params.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	params.Set("code_challenge_method", "S256")
	separator := "?"
	if strings.Contains(doc.AuthorizationEndpoint, "?") {
		separator = "&"
	}
	return doc.AuthorizationEndpoint + separator + params.Encode(), nil
}

// KeycloakExchange swaps the authorization code for an access token and reads
// the user's e-mail from the userinfo endpoint. The ID token is deliberately not
// trusted for identity: only the TLS-protected token exchange and userinfo call
// are.
func (a *Auth) KeycloakExchange(ctx context.Context, code, verifier string) (Identity, error) {
	if strings.TrimSpace(code) == "" {
		return Identity{}, fmt.Errorf("%w: the provider returned no code", ErrUnauthorized)
	}
	doc, err := a.discover(ctx)
	if err != nil {
		return Identity{}, err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", a.cfg.Keycloak.RedirectURI)
	form.Set("client_id", a.cfg.Keycloak.ClientID)
	form.Set("client_secret", a.cfg.Keycloak.ClientSecret)
	form.Set("code_verifier", verifier)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, fmt.Errorf("auth: cannot build the token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("auth: cannot reach the token endpoint: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Identity{}, fmt.Errorf("auth: cannot read the token response: %w", err)
	}
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return Identity{}, fmt.Errorf("auth: cannot decode the token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK || token.AccessToken == "" {
		message := token.Error
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return Identity{}, fmt.Errorf("auth: the token exchange failed: %s", message)
	}

	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, doc.UserinfoEndpoint, nil)
	if err != nil {
		return Identity{}, fmt.Errorf("auth: cannot build the userinfo request: %w", err)
	}
	userReq.Header.Set("Authorization", "Bearer "+token.AccessToken)
	userResp, err := a.http.Do(userReq)
	if err != nil {
		return Identity{}, fmt.Errorf("auth: cannot reach the userinfo endpoint: %w", err)
	}
	defer userResp.Body.Close()
	userBody, err := io.ReadAll(io.LimitReader(userResp.Body, 1<<20))
	if err != nil {
		return Identity{}, fmt.Errorf("auth: cannot read the userinfo response: %w", err)
	}
	if userResp.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("auth: the userinfo endpoint returned %d", userResp.StatusCode)
	}
	var user struct {
		Subject           string `json:"sub"`
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
		Name              string `json:"name"`
		EmailVerified     bool   `json:"email_verified"`
	}
	if err := json.Unmarshal(userBody, &user); err != nil {
		return Identity{}, fmt.Errorf("auth: cannot decode the userinfo response: %w", err)
	}
	email := strings.TrimSpace(user.Email)
	if email == "" {
		return Identity{}, fmt.Errorf("%w: the provider returned no e-mail address", ErrUnauthorized)
	}
	if !a.cfg.IsKeycloakAllowed(email) {
		return Identity{}, fmt.Errorf("%w: %s is not in KEYCLOAK_ACCOUNTS", ErrForbidden, email)
	}
	name := user.Name
	if name == "" {
		name = user.PreferredUsername
	}
	if name == "" {
		name = email
	}
	return Identity{Authenticated: true, Kind: "keycloak", Name: name, Email: email}, nil
}
