package server

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestAdminUpdatePageCheckAndAccess(t *testing.T) {
	app, base, _, fake, _ := setupUpdateTest(t, "v0.29.1", "v0.30.0", []byte("new-binary-v0300"), "")
	owner, csrf := m4OwnerClient(t, base)

	resp, body := getPage(t, owner, base+"/admin/update")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/update = %d", resp.StatusCode)
	}
	for _, want := range []string{
		"v0.29.1", "v0.30.0", "发现新版本 v0.30.0", "一键更新到 v0.30.0",
		`action="/admin/update/apply"`, `action="/admin/update/check"`, "Big release notes for v0.30.0",
		`href="/admin/update"`, `data-update-apply`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("update page missing %q", want)
		}
	}
	if strings.Contains(formSnippet(body, "data-update-apply"), "disabled") {
		t.Error("apply button should be enabled when an update is available and the dir is writable")
	}
	if fake.hits.Load() != 1 {
		t.Errorf("first page load should query latest release once, hits=%d", fake.hits.Load())
	}
	if _, _ = getPage(t, owner, base+"/admin/update"); fake.hits.Load() != 1 {
		t.Errorf("cached page load should not hit the API again, hits=%d", fake.hits.Load())
	}
	resp, _ = postForm(t, owner, base+"/admin/update/check", url.Values{"_csrf": {csrf}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/update?ok=update_checked" {
		t.Fatalf("POST check = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if fake.hits.Load() != 2 {
		t.Errorf("manual check should force one lookup, hits=%d", fake.hits.Load())
	}
	_, checked := getPage(t, owner, base+"/admin/update?ok=update_checked")
	if !strings.Contains(checked, "已检查更新") {
		t.Error("update page missing flash after manual check")
	}
	if resp, _ := postForm(t, owner, base+"/admin/update/check", url.Values{}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST check without CSRF = %d, want 403", resp.StatusCode)
	}
	if fake.hits.Load() != 2 {
		t.Errorf("CSRF-rejected check must not hit the API, hits=%d", fake.hits.Load())
	}

	m4CreateUser(t, app, "updatemember", "Update Member", "MemberPass123")
	member, memberCSRF := m5MemberClient(t, base, "updatemember", "MemberPass123")
	if resp, _ := getPage(t, member, base+"/admin/update"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member GET /admin/update = %d, want 403", resp.StatusCode)
	}
	if resp, _ := postForm(t, member, base+"/admin/update/apply", url.Values{"_csrf": {memberCSRF}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member POST apply = %d, want 403", resp.StatusCode)
	}
	guest := newClient(t, false)
	if resp, _ := getPage(t, guest, base+"/admin/update"); resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), "/login?next=") {
		t.Fatalf("guest GET /admin/update = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestAdminUpdateUpToDateDevAndUnsupportedPlatform(t *testing.T) {
	_, base, _, fake, _ := setupUpdateTest(t, "v0.30.0", "v0.30.0", []byte("x"), "")
	owner, csrf := m4OwnerClient(t, base)
	if _, body := getPage(t, owner, base+"/admin/update"); !strings.Contains(body, "已是最新版本") || strings.Contains(body, `data-update-apply`) {
		t.Error("up-to-date page should say so and hide the apply form")
	}
	resp, _ := postForm(t, owner, base+"/admin/update/apply", url.Values{"_csrf": {csrf}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/update?ok=update_latest" {
		t.Fatalf("apply on latest = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if fake.hits.Load() < 1 {
		t.Error("expected at least one release lookup")
	}

	_, base2, target2, fake2, restarted2 := setupUpdateTest(t, "dev", "v0.30.0", []byte("new-binary"), "")
	owner2, csrf2 := m4OwnerClient(t, base2)
	_, body2 := getPage(t, owner2, base2+"/admin/update")
	if !strings.Contains(body2, "开发版本") || strings.Contains(body2, "data-update-apply") {
		t.Error("dev update page should explain that the build is not supported")
	}
	if fake2.hits.Load() != 0 {
		t.Errorf("dev build should not query GitHub, hits=%d", fake2.hits.Load())
	}
	resp, body2 = postForm(t, owner2, base2+"/admin/update/apply", url.Values{"_csrf": {csrf2}})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body2, "只有正式 Release 版本") {
		t.Fatalf("dev apply = %d", resp.StatusCode)
	}
	if got, _ := os.ReadFile(target2); string(got) != "old-binary" {
		t.Error("dev apply changed the target binary")
	}
	select {
	case <-restarted2:
		t.Fatal("dev apply should not restart")
	default:
	}

	app3, base3, target3, _, restarted3 := setupUpdateTest(t, "v0.29.1", "v0.30.0", []byte("new-binary"), "")
	app3.updateCanRestart = false
	owner3, csrf3 := m4OwnerClient(t, base3)
	_, body3 := getPage(t, owner3, base3+"/admin/update")
	if !strings.Contains(body3, "data-update-platform") || !strings.Contains(formSnippet(body3, "data-update-apply"), "disabled") {
		t.Error("unsupported platform should show a notice and disable the apply button")
	}
	resp, body3 = postForm(t, owner3, base3+"/admin/update/apply", url.Values{"_csrf": {csrf3}})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body3, "不支持进程内自动重启") {
		t.Fatalf("unsupported platform apply = %d", resp.StatusCode)
	}
	if got, _ := os.ReadFile(target3); string(got) != "old-binary" {
		t.Error("unsupported apply changed the target binary")
	}
	select {
	case <-restarted3:
		t.Fatal("unsupported apply should not restart")
	default:
	}
}
