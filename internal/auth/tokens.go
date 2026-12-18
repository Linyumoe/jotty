package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// NewSessionToken returns a random bearer token and its SHA-256 hex digest.
// Only the digest is stored in the sessions table.
func NewSessionToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken returns the hex SHA-256 digest of a bearer token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// RandomToken returns a URL-safe random token with n bytes of entropy.
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CSRFForSession derives the per-session CSRF token (hex HMAC-SHA256 of the session token hash).
func CSRFForSession(secret, tokenHash string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("jotty-csrf-v1:"))
	mac.Write([]byte(tokenHash))
	return hex.EncodeToString(mac.Sum(nil))
}

// ConstantTimeEqual compares two strings without leaking timing.
func ConstantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// SignValue returns raw.value.signature — an tamper-evident value for cookies
// such as the anonymous reaction visitor id (SPEC §3.5).
func SignValue(secret, raw string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("jotty-value-v1:"))
	mac.Write([]byte(raw))
	sig := hex.EncodeToString(mac.Sum(nil))
	return raw + "." + sig
}

// VerifySignedValue validates and unwraps a value produced by SignValue.
func VerifySignedValue(secret, signed string) (string, error) {
	i := strings.LastIndexByte(signed, '.')
	if i <= 0 {
		return "", errors.New("malformed signed value")
	}
	raw, sig := signed[:i], signed[i+1:]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("jotty-value-v1:"))
	mac.Write([]byte(raw))
	want := hex.EncodeToString(mac.Sum(nil))
	if len(sig) != len(want) || subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
		return "", errors.New("invalid signature")
	}
	return raw, nil
}
