package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewAndSaveLoad(t *testing.T) {
	dir := t.TempDir()
	c, err := New("0.0.0.0:23456", "http://203.0.113.10:23456/")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.AppEnv != "production" || c.Timezone != "Asia/Shanghai" {
		t.Errorf("unexpected defaults: %+v", c)
	}
	if len(c.SessionSecret) < 64 || !isHex(c.SessionSecret) {
		t.Errorf("session secret must be >= 64 hex chars, got %d", len(c.SessionSecret))
	}
	if c.RecoveryToken != "" {
		t.Errorf("recovery token should default to empty")
	}
	if c.AppURL != "http://203.0.113.10:23456" {
		t.Errorf("AppURL = %q", c.AppURL)
	}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[0] != "127.0.0.1" || c.TrustedProxies[1] != "::1" {
		t.Errorf("TrustedProxies = %v", c.TrustedProxies)
	}
	if err := Save(dir, c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.ListenAddr != "0.0.0.0:23456" || loaded.SessionSecret != c.SessionSecret || loaded.AppURL != c.AppURL {
		t.Errorf("round-trip mismatch: %+v", loaded)
	}
	if _, err := Load(t.TempDir()); !errors.Is(err, ErrNotExist) {
		t.Errorf("Load missing = %v, want ErrNotExist", err)
	}
}

func TestConfigValidation(t *testing.T) {
	for _, bad := range []string{"", "localhost", "8080", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:70000", "127.0.0.1:abc", "example.com:80", "bad host:80"} {
		if err := ValidateListen(bad); err == nil {
			t.Errorf("ValidateListen(%q) accepted", bad)
		}
	}
	for _, good := range []string{"127.0.0.1:8080", "0.0.0.0:20000", "[::]:8080", "localhost:3000"} {
		if err := ValidateListen(good); err != nil {
			t.Errorf("ValidateListen(%q) rejected: %v", good, err)
		}
	}
	host, port, err := SplitListen("0.0.0.0:23456")
	if err != nil || host != "0.0.0.0" || port != 23456 {
		t.Errorf("SplitListen = (%q,%d,%v)", host, port, err)
	}
	for _, bad := range []string{"", "ftp://example.com", "javascript:alert(1)", "http://", "https://example.com/?a=1", "https://example.com/#x"} {
		if _, err := ValidateAppURL(bad); err == nil {
			t.Errorf("ValidateAppURL(%q) accepted", bad)
		}
	}
	u, err := ValidateAppURL(" https://example.com/jotty/ ")
	if err != nil || u != "https://example.com/jotty" {
		t.Errorf("ValidateAppURL valid = (%q,%v)", u, err)
	}
}

func TestSaveRejectsInvalidConfig(t *testing.T) {
	dir := t.TempDir()
	c := &Config{AppEnv: "production", AppURL: "http://example.com", ListenAddr: "bad", SessionSecret: strings.Repeat("a", 64), TrustedProxies: []string{"127.0.0.1"}, Timezone: "UTC"}
	if err := Save(dir, c); err == nil {
		t.Fatal("Save accepted invalid listen address")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		t.Fatal("invalid config should not have been written")
	}
}
