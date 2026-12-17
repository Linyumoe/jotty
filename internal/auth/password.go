// Package auth holds password hashing (argon2id PHC), sessions helpers and input validation.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters mandated by SPEC: m=64MB, t=2, p=2.
const (
	argonMemory  = 64 * 1024
	argonTime    = 2
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

var b64 = base64.RawStdEncoding

// HashPassword returns a PHC-encoded argon2id hash.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword checks password against a PHC hash in constant time.
// It returns (ok, needsRehash).
func VerifyPassword(password, encoded string) (bool, bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, false
	}
	var ver int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &ver); err != nil || ver != argon2.Version {
		return false, false
	}
	var memory, timeCost uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return false, false
	}
	if memory == 0 || memory > 1024*1024 || timeCost == 0 || threads == 0 {
		return false, false
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, false
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, false
	}
	got := argon2.IDKey([]byte(password), salt, timeCost, memory, threads, uint32(len(want)))
	ok := subtle.ConstantTimeCompare(got, want) == 1
	needsRehash := memory != argonMemory || timeCost != argonTime || int(threads) != argonThreads || len(want) != argonKeyLen || len(salt) != argonSaltLen
	return ok, ok && needsRehash
}

// ValidatePassword enforces 8–72 characters (runes) per SPEC.
func ValidatePassword(p string) error {
	n := len([]rune(p))
	if n < 8 {
		return errors.New("密码至少 8 个字符")
	}
	if n > 72 {
		return errors.New("密码不能超过 72 个字符")
	}
	return nil
}

// ValidateUsername enforces 2–20 characters: Chinese, letters, digits, underscore, hyphen.
func ValidateUsername(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	n := len([]rune(u))
	if n < 2 || n > 20 {
		return "", errors.New("用户名需为 2–20 个字符")
	}
	for _, r := range u {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || (r >= 0x4E00 && r <= 0x9FFF)
		if !ok {
			return "", errors.New("用户名只能包含中英文、数字、下划线和连字符")
		}
	}
	return u, nil
}

// ValidateDisplayName trims and enforces 1–40 characters.
func ValidateDisplayName(raw string) (string, error) {
	d := strings.TrimSpace(raw)
	n := len([]rune(d))
	if n < 1 || n > 40 {
		return "", errors.New("显示名需为 1–40 个字符")
	}
	return d, nil
}

// NormalizeDisplayName trims and collapses internal whitespace runs to single spaces.
func NormalizeDisplayName(raw string) string {
	return strings.Join(strings.Fields(raw), " ")
}

// ValidateTitleName trims/collapses whitespace and enforces 1–12 runes, forbidding
// angle brackets, line breaks, control characters and zero-width characters.
func ValidateTitleName(raw string) (string, error) {
	// Reject line breaks, controls and invisible characters before whitespace collapsing.
	for _, r := range raw {
		if r == '<' || r == '>' || r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' || r == '\u2060' {
			return "", errors.New("头衔名称不能包含 < > 或不可见字符")
		}
		if r < 0x20 || r == 0x7f || r == '\u0085' || r == '\u2028' || r == '\u2029' {
			return "", errors.New("头衔名称不能包含换行或控制字符")
		}
	}
	s := strings.Join(strings.Fields(raw), " ")
	if len([]rune(s)) < 1 || len([]rune(s)) > 12 {
		return "", errors.New("头衔名称需为 1–12 个字符")
	}
	return s, nil
}

// GeneratePassword returns a random password of n characters without ambiguous glyphs.
func GeneratePassword(n int) (string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, n)
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i, b := range buf {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out), nil
}

// ParseInt parses a base-10 int with fallback.
func ParseInt(s string, fallback int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fallback
	}
	return v
}
