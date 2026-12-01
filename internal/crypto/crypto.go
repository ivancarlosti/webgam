// Package crypto holds the small primitives the server needs: random tokens,
// their hashes, and the HMAC used to sign session cookies.
package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// ErrEmptySecret is returned when a token secret is empty.
var ErrEmptySecret = errors.New("crypto: empty secret")

// RandomToken returns n random bytes encoded with unpadded base64url, which is
// safe to put in a URL, a header or a cookie.
func RandomToken(n int) (string, error) {
	if n <= 0 {
		return "", errors.New("crypto: token size must be positive")
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashToken is the only representation of an API token that is ever stored:
// the plaintext exists once, in the response that created it.
func HashToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// EqualHash compares two hex digests without leaking their contents through
// timing. Both sides are hashes, so the comparison length is constant.
func EqualHash(a, b string) bool {
	return hmac.Equal([]byte(a), []byte(b))
}

// Sign returns the base64url HMAC-SHA256 of value under key.
func Sign(key []byte, value string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// VerifySignature reports whether signature is a valid signature of value.
func VerifySignature(key []byte, value, signature string) bool {
	expected, err := base64.RawURLEncoding.DecodeString(Sign(key, value))
	if err != nil {
		return false
	}
	got, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	return hmac.Equal(expected, got)
}

// SignedValue joins a payload and its signature with a dot.
func SignedValue(key []byte, payload string) string {
	return payload + "." + Sign(key, payload)
}

// VerifySignedValue splits a value produced by SignedValue and checks the
// signature. It returns the payload and whether the signature is valid.
func VerifySignedValue(key []byte, value string) (string, bool) {
	index := strings.LastIndex(value, ".")
	if index <= 0 || index == len(value)-1 {
		return "", false
	}
	payload, signature := value[:index], value[index+1:]
	if !VerifySignature(key, payload, signature) {
		return "", false
	}
	return payload, true
}
