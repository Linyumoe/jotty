package server

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/config"
)

func TestDetectRequestURL(t *testing.T) {
	app := &App{}
	app.cfg = &config.Config{TrustedProxies: []string{"127.0.0.1", "::1"}}

	// Trusted proxy: X-Forwarded-Proto + X-Forwarded-Host win over Host/TLS.
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/admin/site", nil)
	r.RemoteAddr = "127.0.0.1:4567"
	r.Host = "127.0.0.1:8080"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-Host", "notes.example.com")
	if got := app.detectRequestURL(r); got != "https://notes.example.com" {
		t.Fatalf("trusted proxy URL = %q, want https://notes.example.com", got)
	}

	// Untrusted peer: forwarded headers are ignored, request Host + TLS used.
	r2 := httptest.NewRequest(http.MethodGet, "http://app.local:28080/", nil)
	r2.RemoteAddr = "203.0.113.9:4567"
	r2.Host = "app.local:28080"
	r2.Header.Set("X-Forwarded-Proto", "https")
	r2.Header.Set("X-Forwarded-Host", "evil.example")
	if got := app.detectRequestURL(r2); got != "http://app.local:28080" {
		t.Fatalf("untrusted peer URL = %q, want http://app.local:28080", got)
	}

	// Direct TLS request (no proxy headers).
	r3 := httptest.NewRequest(http.MethodGet, "https://notes.example.com/", nil)
	r3.TLS = &tls.ConnectionState{}
	if got := app.detectRequestURL(r3); got != "https://notes.example.com" {
		t.Fatalf("TLS URL = %q, want https://notes.example.com", got)
	}
}

func TestAppURLWarnings(t *testing.T) {
	cases := []struct {
		name       string
		appURL     string
		currentURL string
		wantEmpty  bool
		wantSubstr string
	}{
		{"matching https", "https://notes.example.com", "https://notes.example.com", true, ""},
		{"http scheme", "http://notes.example.com", "http://notes.example.com", false, "http://"},
		{"plain http ip port", "http://203.0.113.10:20000", "http://203.0.113.10:20000", false, "IP"},
		{"private ip", "https://192.168.1.20", "https://192.168.1.20", false, "IP / 内网"},
		{"localhost", "http://localhost:8080", "http://localhost:8080", false, "localhost"},
		{"intranet host", "https://jotty", "https://jotty", false, "内网主机名"},
		{"host mismatch", "https://notes.example.com", "https://other.example.com", false, "不一致"},
		{"default port equivalent", "https://notes.example.com:443", "https://notes.example.com", true, ""},
		{"empty app url", "", "https://notes.example.com", true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := appURLWarnings(tc.appURL, tc.currentURL)
			if tc.wantEmpty {
				if len(got) != 0 {
					t.Fatalf("appURLWarnings(%q, %q) = %v, want none", tc.appURL, tc.currentURL, got)
				}
				return
			}
			joined := strings.Join(got, " | ")
			if joined == "" || !strings.Contains(joined, tc.wantSubstr) {
				t.Fatalf("appURLWarnings(%q, %q) = %v, want substring %q", tc.appURL, tc.currentURL, got, tc.wantSubstr)
			}
		})
	}
}
