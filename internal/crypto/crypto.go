// Package crypto wraps the primitives webgam needs: an AES-256-GCM envelope for
// stored secrets, an HMAC key derivation for session cookies and OAuth state,
// random tokens and constant-time comparisons.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// envelopePrefix marks a ciphertext produced by this package, so a plaintext
// value accidentally stored in a secret column is rejected instead of used.
const envelopePrefix = "v1:"

// ErrInvalidKey is returned when the master key has none of the accepted forms.
var ErrInvalidKey = errors.New("crypto: the key must be 32 raw bytes, 64 hex characters or base64 of 32 bytes")

// ParseKey accepts the three documented representations of the master key.
func ParseKey(raw string) ([]byte, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, ErrInvalidKey
	}
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	if decoded, err := base64.RawStdEncoding.DecodeString(value); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	if decoded, err := hex.DecodeString(value); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	if len(value) == 32 {
		return []byte(value), nil
	}
	return nil, ErrInvalidKey
}

// DeriveKey returns a 32-byte sub-key bound to label. Domain separation keeps
// the session signer and the OAuth state signer from ever producing the same
// MAC for the same input.
func DeriveKey(master []byte, label string) []byte {
	mac := hmac.New(sha256.New, master)
	mac.Write([]byte("webgam/" + label))
	return mac.Sum(nil)
}

// Encrypt seals plaintext with AES-256-GCM and returns `v1:` + base64(nonce|ct).
func Encrypt(key []byte, plaintext string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("crypto: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("crypto: gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("crypto: nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return envelopePrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Decrypt opens a value produced by Encrypt.
func Decrypt(key []byte, envelope string) (string, error) {
	if !strings.HasPrefix(envelope, envelopePrefix) {
		return "", errors.New("crypto: value is not a v1 envelope")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(envelope, envelopePrefix))
	if err != nil {
		return "", fmt.Errorf("crypto: envelope is not base64: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("crypto: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("crypto: gcm: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("crypto: envelope is truncated")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("crypto: cannot open envelope: %w", err)
	}
	return string(plain), nil
}

// RandomToken returns n random bytes encoded as URL-safe base64.
func RandomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand never fails on Linux, but losing randomness silently is
		// worse than crashing the process.
		panic("crypto: cannot read random bytes: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

// Sign returns base64url(HMAC-SHA256(value)) for the given key.
func Sign(key []byte, value string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Verify checks a signature produced by Sign in constant time.
func Verify(key []byte, value, signature string) bool {
	expected := Sign(key, value)
	return hmac.Equal([]byte(expected), []byte(signature))
}

// HashToken returns the hex SHA-256 of a bearer token; the database stores only
// this hash.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Equal compares two strings without leaking the position of the first
// difference.
func Equal(a, b string) bool {
	return hmac.Equal([]byte(a), []byte(b))
}
