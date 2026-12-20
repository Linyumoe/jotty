package server

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdminUpdateApplyReplacesBinaryAndRestarts(t *testing.T) {
	app, base, target, _, restarted := setupUpdateTest(t, "v0.29.1", "v0.30.0", []byte("new-binary-v0300"), "")
	owner, csrf := m4OwnerClient(t, base)
	if resp, _ := getPage(t, owner, base+"/admin/update"); resp.StatusCode != http.StatusOK {
		t.Fatalf("update page = %d", resp.StatusCode)
	}
	if resp, _ := postForm(t, owner, base+"/admin/update/apply", url.Values{}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("apply without CSRF = %d, want 403", resp.StatusCode)
	}
	if got, _ := os.ReadFile(target); string(got) != "old-binary" {
		t.Fatal("binary changed by a CSRF-rejected apply")
	}

	resp, body := postForm(t, owner, base+"/admin/update/apply", url.Values{"_csrf": {csrf}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("apply = %d body=%s", resp.StatusCode, truncateRunes(body, 300))
	}
	for _, want := range []string{"data-update-restarting", "v0.30.0", "正在重启服务"} {
		if !strings.Contains(body, want) {
			t.Errorf("restarting page missing %q", want)
		}
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "new-binary-v0300" {
		t.Fatalf("target after apply = %q err=%v", got, err)
	}
	bak, err := os.ReadFile(target + ".bak")
	if err != nil || string(bak) != "old-binary" {
		t.Fatalf("backup after apply = %q err=%v", bak, err)
	}
	select {
	case exe := <-restarted:
		if exe != target {
			t.Fatalf("restart exe = %q, want %q", exe, target)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("restart hook was not called")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".jotty-update-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
	var detail string
	err = app.DB().QueryRow(`SELECT detail FROM admin_logs WHERE action = 'update.apply' ORDER BY id DESC LIMIT 1`).Scan(&detail)
	if err != nil || !strings.Contains(detail, "v0.30.0") {
		t.Fatalf("admin log detail = %q err=%v", detail, err)
	}
	_, done := getPage(t, owner, base+"/admin/update?ok=update_done")
	if !strings.Contains(done, "更新完成") {
		t.Error("update_done flash missing")
	}

	app.version = "v0.30.0"
	resp, _ = postForm(t, owner, base+"/admin/update/apply", url.Values{"_csrf": {csrf}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/update?ok=update_latest" {
		t.Fatalf("second apply = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	select {
	case <-restarted:
		t.Fatal("second apply should not restart")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAdminUpdateApplyFailureKeepsBinary(t *testing.T) {
	asset := []byte("new-binary")
	_, base, target, _, restarted := setupUpdateTest(t, "v0.29.1", "v0.30.0", asset, strings.Repeat("0", 64))
	owner, csrf := m4OwnerClient(t, base)
	resp, body := postForm(t, owner, base+"/admin/update/apply", url.Values{"_csrf": {csrf}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("apply with bad checksum = %d, want 400", resp.StatusCode)
	}
	for _, want := range []string{"data-update-error", "SHA256 校验失败"} {
		if !strings.Contains(body, want) {
			t.Errorf("failure page missing %q", want)
		}
	}
	if got, _ := os.ReadFile(target); string(got) != "old-binary" {
		t.Fatalf("target changed on checksum failure: %q", got)
	}
	if _, err := os.Stat(target + ".bak"); !os.IsNotExist(err) {
		t.Fatal("backup should not exist after a failed apply")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".jotty-update-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
	select {
	case <-restarted:
		t.Fatal("failed apply must not restart")
	default:
	}

	app, base2, _, _, _ := setupUpdateTest(t, "v0.29.1", "v0.30.0", asset, "")
	owner2, csrf2 := m4OwnerClient(t, base2)
	app.updateApplyMu.Lock()
	resp, body = postForm(t, owner2, base2+"/admin/update/apply", url.Values{"_csrf": {csrf2}})
	app.updateApplyMu.Unlock()
	if resp.StatusCode != http.StatusConflict || !strings.Contains(body, "已有更新正在进行") {
		t.Fatalf("busy apply = %d body=%s", resp.StatusCode, truncateRunes(body, 200))
	}
}
