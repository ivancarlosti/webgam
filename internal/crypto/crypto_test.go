package crypto

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseKeyAcceptsEveryDocumentedForm(t *testing.T) {
	raw := "0123456789abcdef0123456789abcdef"
	if key, err := ParseKey(raw); err != nil || string(key) != raw {
		t.Fatalf("raw key: %v", err)
	}
	hexForm := "3031323334353637383961626364656630313233343536373839616263646566"
	if key, err := ParseKey(hexForm); err != nil || string(key) != raw {
		t.Fatalf("hex key: %v", err)
	}
	base64Form := base64.StdEncoding.EncodeToString([]byte(raw))
	if key, err := ParseKey(base64Form); err != nil || string(key) != raw {
		t.Fatalf("base64 key: %v", err)
	}
	if _, err := ParseKey("too-short"); err == nil {
		t.Fatal("a short key must be rejected")
	}
	if _, err := ParseKey(""); err == nil {
		t.Fatal("an empty key must be rejected")
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	secret := `{"client_secret":"very secret"}`
	envelope, err := Encrypt(key, secret)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !strings.HasPrefix(envelope, envelopePrefix) {
		t.Fatalf("envelope has no version prefix: %q", envelope)
	}
	if strings.Contains(envelope, secret) {
		t.Fatal("the plaintext leaked into the envelope")
	}
	plain, err := Decrypt(key, envelope)
	if err != nil || plain != secret {
		t.Fatalf("decrypt: %q %v", plain, err)
	}
	otherKey := []byte("abcdef0123456789abcdef0123456789")
	if _, err := Decrypt(otherKey, envelope); err == nil {
		t.Fatal("a different key must not decrypt the envelope")
	}
	tampered := envelope[:len(envelope)-2] + "AA"
	if _, err := Decrypt(key, tampered); err == nil {
		t.Fatal("a tampered envelope must be rejected")
	}
	if _, err := Decrypt(key, "plain text"); err == nil {
		t.Fatal("a value without the prefix must be rejected")
	}
}

func TestSignAndVerify(t *testing.T) {
	key := DeriveKey([]byte("0123456789abcdef0123456789abcdef"), "session")
	signature := Sign(key, "payload")
	if !Verify(key, "payload", signature) {
		t.Fatal("valid signature rejected")
	}
	if Verify(key, "other", signature) {
		t.Fatal("signature accepted for another payload")
	}
	otherKey := DeriveKey([]byte("abcdef0123456789abcdef0123456789"), "session")
	if Verify(otherKey, "payload", signature) {
		t.Fatal("signature accepted with another key")
	}
	if !Equal(signature, signature) || Equal(signature, "x") {
		t.Fatal("constant-time comparison is wrong")
	}
}

func TestHashTokenIsDeterministic(t *testing.T) {
	first := HashToken("wg_abc")
	second := HashToken("wg_abc")
	if first != second || len(first) != 64 {
		t.Fatalf("unexpected hash: %q %q", first, second)
	}
	if HashToken("wg_abd") == first {
		t.Fatal("different tokens must hash differently")
	}
}

func TestRandomTokenIsUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		token := RandomToken(24)
		if seen[token] {
			t.Fatal("RandomToken repeated a value")
		}
		seen[token] = true
		if len(token) < 30 {
			t.Fatalf("token too short: %q", token)
		}
	}
}
