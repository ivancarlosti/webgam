package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
)

// TestEndSessionQuery pins the parameters of the RP-initiated logout: the
// client always travels, the hints only when they are known, because Keycloak
// answers 400 for an unregistered post_logout_redirect_uri.
func TestEndSessionQuery(t *testing.T) {
	cases := []struct {
		name               string
		idTokenHint        string
		postLogoutRedirect string
		want               map[string]string
	}{
		{"client only", "", "", map[string]string{"client_id": "webgam"}},
		{"id_token_hint", "a.b.c", "", map[string]string{"client_id": "webgam", "id_token_hint": "a.b.c"}},
		{
			"post logout redirect", "a.b.c", "https://gam.example/",
			map[string]string{"client_id": "webgam", "id_token_hint": "a.b.c", "post_logout_redirect_uri": "https://gam.example/"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			query := endSessionQuery("webgam", testCase.idTokenHint, testCase.postLogoutRedirect)
			for key, want := range testCase.want {
				if got := query.Get(key); got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
			if len(query) != len(testCase.want) {
				t.Errorf("parameters = %v, want %d of them", query, len(testCase.want))
			}
		})
	}
}

// TestEndSessionQueryEncodesTheRedirect keeps the redirect inside one
// parameter: an unescaped '&' would truncate it and fail the URI comparison.
func TestEndSessionQueryEncodesTheRedirect(t *testing.T) {
	encoded := endSessionQuery("webgam", "", "https://gam.example/after?x=1&y=2").Encode()
	if !strings.Contains(encoded, "post_logout_redirect_uri=https%3A%2F%2Fgam.example%2Fafter%3Fx%3D1%26y%3D2") {
		t.Errorf("Encode() = %q", encoded)
	}
}

// TestEndSessionURLJoinsTheEndpoint covers providers whose end_session_endpoint
// already carries a query string.
func TestEndSessionURLJoinsTheEndpoint(t *testing.T) {
	cases := map[string]string{
		"https://sso.example/realms/test/protocol/openid-connect/logout":   "?",
		"https://sso.example/realms/test/protocol/openid-connect/logout?x": "&",
	}
	for endpoint, separator := range cases {
		client := NewKeycloak(config.Keycloak{
			Issuer: "https://sso.example/realms/test", ClientID: "webgam", ClientSecret: "secret",
		})
		client.discovery = Discovery{Issuer: "https://sso.example/realms/test", EndSessionEndpoint: endpoint}
		client.fetched = time.Now()
		got, err := client.EndSessionURL(context.Background(), "a.b.c", "")
		if err != nil {
			t.Fatalf("EndSessionURL() error = %v", err)
		}
		if !strings.HasPrefix(got, endpoint+separator+"client_id=webgam&id_token_hint=a.b.c") {
			t.Errorf("EndSessionURL() = %q", got)
		}
	}
}

// TestEndSessionURLNeedsTheEndpoint refuses to build a redirect when the
// provider publishes no end_session_endpoint, so the handler can fall back to
// the local logout instead of sending the browser nowhere.
func TestEndSessionURLNeedsTheEndpoint(t *testing.T) {
	client := NewKeycloak(config.Keycloak{
		Issuer: "https://sso.example/realms/test", ClientID: "webgam", ClientSecret: "secret",
	})
	client.discovery = Discovery{
		Issuer:                "https://sso.example/realms/test",
		AuthorizationEndpoint: "https://sso.example/auth",
		TokenEndpoint:         "https://sso.example/token",
	}
	client.fetched = time.Now()
	if _, err := client.EndSessionURL(context.Background(), "a.b.c", ""); err == nil {
		t.Fatal("EndSessionURL() accepted a document without end_session_endpoint")
	}
}
