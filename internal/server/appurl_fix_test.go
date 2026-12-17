package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/ops"
)

// SPEC v3.9 #32: the one-click "改为 https://当前域名" button must really persist
// app_url (no click-only animation), and the page must stay on the same shell.
func TestAdminSiteAppURLOneClick(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28124", "http://127.0.0.1:28124", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	_, loginPage := getPage(t, c, base+"/login")
	csrf := mustCSRF(t, loginPage)
	if resp, _ := postForm(t, c, base+"/login", url.Values{
		"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/admin"},
	}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}

	// Shell markers: admin pages carry data-shell="admin", front pages "app".
	if _, body := getPage(t, c, base+"/admin/site"); !strings.Contains(body, `data-shell="admin"`) ||
		!strings.Contains(body, `id="admin-content"`) {
		t.Fatalf("admin page missing admin shell markers")
	}
	if _, body := getPage(t, c, base+"/"); !strings.Contains(body, `data-shell="app"`) ||
		!strings.Contains(body, `id="app-main"`) {
		t.Fatalf("front page missing app shell markers")
	}

	// Without CSRF the one-click endpoint is rejected.
	if resp, _ := postForm(t, c, base+"/admin/site/app-url", url.Values{"app_url": {"https://notes.example.com"}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("app-url POST without CSRF = %d, want 403", resp.StatusCode)
	}

	_, sitePage := getPage(t, c, base+"/admin/site")
	siteCSRF := mustCSRF(t, sitePage)
	resp, body := postForm(t, c, base+"/admin/site/app-url", url.Values{
		"_csrf": {siteCSRF}, "app_url": {"https://notes.example.com"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("app-url POST = %d body=%q", resp.StatusCode, body)
	}
	var out struct {
		OK       bool     `json:"ok"`
		AppURL   string   `json:"appUrl"`
		Message  string   `json:"message"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode json: %v (%q)", err, body)
	}
	if !out.OK || out.AppURL != "https://notes.example.com" || out.Message == "" {
		t.Fatalf("unexpected response: %+v", out)
	}

	// It must be persisted: config.json and the re-rendered page both show it.
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.AppURL != "https://notes.example.com" {
		t.Fatalf("config app_url = %q, want https://notes.example.com", cfg.AppURL)
	}
	if _, page := getPage(t, c, base+"/admin/site"); !strings.Contains(page, `value="https://notes.example.com"`) {
		t.Fatalf("site page input does not show the saved app_url")
	}

	// An invalid URL is refused with JSON and leaves the stored value untouched.
	if resp, body := postForm(t, c, base+"/admin/site/app-url", url.Values{
		"_csrf": {siteCSRF}, "app_url": {"javascript:alert(1)"},
	}); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"ok":false`) {
		t.Fatalf("invalid app_url POST = %d body=%q", resp.StatusCode, body)
	}
	cfg2, err := config.Load(dir)
	if err != nil || cfg2.AppURL != "https://notes.example.com" {
		t.Fatalf("app_url changed after a rejected request: %v %q", err, cfg2.AppURL)
	}
}
