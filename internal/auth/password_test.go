package auth

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("Passw0rd!234")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	ok, needsRehash := VerifyPassword("Passw0rd!234", hash)
	if !ok || needsRehash {
		t.Fatalf("VerifyPassword correct = (%v,%v), want (true,false)", ok, needsRehash)
	}
	if ok, _ := VerifyPassword("wrong-password", hash); ok {
		t.Fatal("VerifyPassword accepted a wrong password")
	}
	if ok, _ := VerifyPassword("Passw0rd!234", "not-a-hash"); ok {
		t.Fatal("VerifyPassword accepted malformed hash")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("1234567"); err == nil {
		t.Fatal("7-char password accepted")
	}
	if err := ValidatePassword(strings.Repeat("a", 73)); err == nil {
		t.Fatal("73-char password accepted")
	}
	if err := ValidatePassword("12345678"); err != nil {
		t.Fatalf("8-char password rejected: %v", err)
	}
	if err := ValidatePassword("密码密码密码密码"); err != nil {
		t.Fatalf("8-rune password rejected: %v", err)
	}
	if err := ValidatePassword("short"); err == nil {
		t.Fatal("short password accepted")
	}
}

func TestValidateUsername(t *testing.T) {
	good := []string{"ab", "linyu", "jotty_a1b2", "小记", "user_name-1"}
	for _, u := range good {
		if got, err := ValidateUsername(u); err != nil || got == "" {
			t.Errorf("ValidateUsername(%q) = (%q,%v), want ok", u, got, err)
		}
	}
	bad := []string{"a", strings.Repeat("a", 21), "bad name", "bad/name", "bad<script>", ""}
	for _, u := range bad {
		if _, err := ValidateUsername(u); err == nil {
			t.Errorf("ValidateUsername(%q) accepted invalid username", u)
		}
	}
}

func TestValidateDisplayNameAndTitleName(t *testing.T) {
	if n, err := ValidateDisplayName(strings.Repeat("名", 41)); err == nil {
		t.Errorf("41-rune display name accepted: %q", n)
	}
	if _, err := ValidateDisplayName("正常名字"); err != nil {
		t.Errorf("valid display name rejected: %v", err)
	}
	if _, err := ValidateTitleName(strings.Repeat("衔", 13)); err == nil {
		t.Error("13-rune title accepted")
	}
	for _, bad := range []string{"<b>", "a\u200bb", "a\nb", ""} {
		if _, err := ValidateTitleName(bad); err == nil {
			t.Errorf("title %q accepted", bad)
		}
	}
	if n, err := ValidateTitleName("早鸟"); err != nil || n != "早鸟" {
		t.Errorf("ValidateTitleName(早鸟) = (%q,%v)", n, err)
	}
}

func TestGeneratePassword(t *testing.T) {
	p, err := GeneratePassword(16)
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}
	if utf8.RuneCountInString(p) != 16 {
		t.Fatalf("length = %d, want 16", utf8.RuneCountInString(p))
	}
	if err := ValidatePassword(p); err != nil {
		t.Fatalf("generated password invalid: %v", err)
	}
	p2, _ := GeneratePassword(16)
	if p == p2 {
		t.Fatal("two generated passwords are identical")
	}
}

func TestTokensAndCSRF(t *testing.T) {
	token, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 32 || HashToken(token) != hash {
		t.Fatalf("unexpected token/hash lengths: %d/%d", len(token), len(hash))
	}
	a := CSRFForSession("secret", hash)
	b := CSRFForSession("secret", hash)
	c := CSRFForSession("other", hash)
	if a == "" || a != b {
		t.Fatal("CSRF token is not deterministic")
	}
	if a == c {
		t.Fatal("CSRF token must depend on the session secret")
	}
	if !ConstantTimeEqual(a, b) || ConstantTimeEqual(a, c) {
		t.Fatal("ConstantTimeEqual mismatch")
	}
}
