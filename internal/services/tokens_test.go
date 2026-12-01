package services

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ivancarlosti/webgam/internal/crypto"
	"github.com/ivancarlosti/webgam/internal/models"
)

// tokenErr unwraps the API error of a helper that must have failed.
func tokenErr(t *testing.T, err error) *Error {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("error %v is not a *services.Error", err)
	}
	return apiErr
}

func TestParseLabels(t *testing.T) {
	labels, err := ParseLabels([]string{" CI , Build ", "ci", "", "monitoring"})
	if err != nil {
		t.Fatalf("ParseLabels: %v", err)
	}
	want := []string{"ci", "build", "monitoring"}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("ParseLabels = %v, want %v", labels, want)
	}

	if empty, err := ParseLabels(nil); err != nil || len(empty) != 0 {
		t.Errorf("ParseLabels(nil) = %v, %v; want an empty list", empty, err)
	}

	if _, err := ParseLabels([]string{"has space"}); tokenErr(t, err).Code != CodeInvalidRequest {
		t.Errorf("a label with a space must be %s", CodeInvalidRequest)
	}
	if _, err := ParseLabels([]string{strings.Repeat("a", maxTokenLabel+1)}); tokenErr(t, err).Code != CodeInvalidRequest {
		t.Errorf("an oversized label must be %s", CodeInvalidRequest)
	}

	tooMany := make([]string, 0, maxTokenLabels+1)
	for i := 0; i <= maxTokenLabels; i++ {
		tooMany = append(tooMany, fmt.Sprintf("label%d", i))
	}
	apiErr := tokenErr(t, mustError(ParseLabels(tooMany)))
	if apiErr.Code != CodeInvalidRequest || apiErr.Status != http.StatusBadRequest {
		t.Errorf("more than %d labels = %d %s, want 400 %s", maxTokenLabels, apiErr.Status, apiErr.Code, CodeInvalidRequest)
	}
}

// mustError adapts a two-value helper to the error-only shape tokenErr expects.
func mustError(_ []string, err error) error {
	return err
}

func TestNormalizeName(t *testing.T) {
	name, err := NormalizeName("  ci-runner  ", "wg_AbCdEfGhIj")
	if err != nil || name != "ci-runner" {
		t.Fatalf("NormalizeName = %q, %v", name, err)
	}

	derived, err := NormalizeName("   ", "wg_AbCdEfGhIj")
	if err != nil {
		t.Fatalf("NormalizeName with an empty name: %v", err)
	}
	if derived != "token-AbCd" {
		t.Errorf("derived name = %q, want %q", derived, "token-AbCd")
	}

	// The limit counts runes, so a multi-byte name of the right length passes.
	accented := strings.Repeat("é", maxTokenName)
	if _, err := NormalizeName(accented, "wg_AbCdEfGh"); err != nil {
		t.Errorf("a name of %d runes must be accepted: %v", maxTokenName, err)
	}
	if _, err := NormalizeName(accented+"é", "wg_AbCdEfGh"); tokenErr(t, err).Code != CodeInvalidRequest {
		t.Errorf("an oversized name must be %s", CodeInvalidRequest)
	}
}

func TestParseCIDRs(t *testing.T) {
	cidrs, err := parseCIDRs([]string{" 10.0.0.5/8 ", "2001:db8::1/32", ""})
	if err != nil {
		t.Fatalf("parseCIDRs: %v", err)
	}
	want := []string{"10.0.0.0/8", "2001:db8::/32"}
	if strings.Join(cidrs, "|") != strings.Join(want, "|") {
		t.Fatalf("parseCIDRs = %v, want %v", cidrs, want)
	}

	if empty, err := parseCIDRs(nil); err != nil || len(empty) != 0 {
		t.Errorf("parseCIDRs(nil) = %v, %v; want an empty list", empty, err)
	}

	for _, bad := range []string{"10.0.0.0/33", "::ffff:10.0.0.0/120", "not-an-address"} {
		apiErr := tokenErr(t, mustCIDRError(bad))
		if apiErr.Code != CodeInvalidRequest || apiErr.Status != http.StatusBadRequest {
			t.Errorf("parseCIDRs(%q) = %d %s, want 400 %s", bad, apiErr.Status, apiErr.Code, CodeInvalidRequest)
		}
	}
}

// mustCIDRError runs parseCIDRs for a single invalid entry.
func mustCIDRError(entry string) error {
	_, err := parseCIDRs([]string{entry})
	return err
}

func TestDescribeCIDRs(t *testing.T) {
	if got := describeCIDRs(nil); got != "any address" {
		t.Errorf("describeCIDRs(nil) = %q", got)
	}
	if got := describeCIDRs([]string{"10.0.0.0/8", "2001:db8::/32"}); got != "10.0.0.0/8, 2001:db8::/32" {
		t.Errorf("describeCIDRs = %q", got)
	}
}

func TestTokenView(t *testing.T) {
	service := &Tokens{}
	token := &models.APIToken{
		ID:           7,
		Name:         "ci",
		Prefix:       "wg_AbCdEfGh",
		CreatedBy:    "admin",
		AllowedCIDRs: "10.0.0.0/8\n2001:db8::/32",
	}
	token.SetLabels([]string{"ci", "build"})

	view := service.View(token)
	if view.Labels == nil || strings.Join(view.Labels, "|") != "ci|build" {
		t.Errorf("View labels = %v, want [ci build]", view.Labels)
	}
	if strings.Join(view.AllowedCIDRs, "|") != "10.0.0.0/8|2001:db8::/32" {
		t.Errorf("View allowed CIDRs = %v", view.AllowedCIDRs)
	}
	if !view.HasAllowlist || !view.Active || view.ID != 7 {
		t.Errorf("View = %+v, want an active token with an allow-list", view)
	}

	revoked := time.Now().UTC()
	token.RevokedAt = &revoked
	if service.View(token).Active {
		t.Error("a revoked token must not be reported as active")
	}

	zero := service.View(nil)
	if zero.Active || zero.Labels == nil || zero.AllowedCIDRs == nil {
		t.Errorf("View(nil) = %+v, want empty lists and active false", zero)
	}

	broken := service.View(&models.APIToken{AllowedCIDRs: "10.0.0.0/99"})
	if broken.HasAllowlist || len(broken.AllowedCIDRs) != 0 {
		t.Errorf("View of an unreadable allow-list = %+v, want no allow-list", broken)
	}
}

func TestNewSecret(t *testing.T) {
	service := &Tokens{}
	secret, prefix, hash, err := service.newSecret()
	if err != nil {
		t.Fatalf("newSecret: %v", err)
	}
	if !strings.HasPrefix(secret, TokenPrefix) {
		t.Fatalf("secret %q does not start with %q", secret, TokenPrefix)
	}
	if prefix != TokenPrefix+secret[len(TokenPrefix):len(TokenPrefix)+prefixLength] {
		t.Errorf("prefix = %q, want the first %d characters of %q", prefix, prefixLength, secret)
	}
	if hash != crypto.HashToken(secret) {
		t.Errorf("the stored hash is not the digest of the secret")
	}
	if len(hash) != 64 {
		t.Errorf("hash = %q, want a sha256 hex digest", hash)
	}

	other, _, _, err := service.newSecret()
	if err != nil {
		t.Fatalf("newSecret: %v", err)
	}
	if other == secret {
		t.Error("two calls returned the same secret")
	}
}
