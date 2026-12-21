package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/store"
)

func bootViewer(t *testing.T, page string) map[string]any {
	t.Helper()
	m := bootJSONRe.FindStringSubmatch(page)
	if len(m) < 2 {
		t.Fatal("boot JSON script not found")
	}
	var boot map[string]any
	if err := json.Unmarshal([]byte(m[1]), &boot); err != nil {
		t.Fatalf("boot JSON decode: %v", err)
	}
	viewer, _ := boot["viewer"].(map[string]any)
	if viewer == nil {
		t.Fatal("boot JSON has no viewer object")
	}
	return viewer
}

// cardByID returns the rendered timeline card (<article id="note-N">…</article>)
// for one note id.
func cardByID(t *testing.T, page string, id int64) string {
	t.Helper()
	marker := `id="note-` + int64Str(id) + `"`
	i := strings.Index(page, marker)
	if i < 0 {
		t.Fatalf("card id=note-%d not found in page", id)
	}
	rest := page[i:]
	j := strings.Index(rest, "</article>")
	if j < 0 {
		t.Fatalf("card id=note-%d has no closing </article>", id)
	}
	return rest[:j]
}

func tokenIDByName(t *testing.T, app *App, name string) int64 {
	t.Helper()
	var id int64
	if err := app.DB().QueryRow(`SELECT id FROM api_tokens WHERE name = ?`, name).Scan(&id); err != nil {
		t.Fatalf("lookup token %q: %v", name, err)
	}
	return id
}

func ownerUserID(t *testing.T, app *App) int64 {
	t.Helper()
	u, err := store.GetUserByUsername(context.Background(), app.DB(), "owner")
	if err != nil {
		t.Fatalf("owner lookup: %v", err)
	}
	return u.ID
}

// The admin shell carries the 回到首页 button on the right of the 管理后台
// header (same button markup / placement as the settings page head); the
// overview no longer has the old 回到前台 button in its page-head actions.
func TestAdminHeaderHomeButton(t *testing.T) {
	_, base := m2InstalledApp(t)
	owner, _ := m4OwnerClient(t, base)

	pages := []string{
		"/admin", "/admin/site", "/admin/appearance", "/admin/storage",
		"/admin/members", "/admin/titles", "/admin/badges", "/admin/notes", "/admin/recycle",
		"/admin/export", "/admin/logs", "/admin/system",
	}
	for _, path := range pages {
		resp, body := getPage(t, owner, base+path)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d", path, resp.StatusCode)
		}
		head := strings.Index(body, "管理后台")
		home := strings.Index(body, "回到首页")
		if head < 0 || home < 0 {
			t.Errorf("%s: missing 管理后台/回到首页 (head=%d home=%d)", path, head, home)
			continue
		}
		if home < head {
			t.Errorf("%s: 回到首页 must appear after 管理后台", path)
		}
		if strings.Contains(body, "回到前台") {
			t.Errorf("%s: still contains 回到前台", path)
		}
		if !strings.Contains(body, `class="admin-head__top"`) || !strings.Contains(body, `class="page-head__actions"`) {
			t.Errorf("%s: missing right-aligned admin head actions", path)
		}
		if !strings.Contains(body, `class="btn btn--tonal btn--sm" href="/"`) {
			t.Errorf("%s: home button should share the settings page-head button markup", path)
		}
	}
	_, dash := getPage(t, owner, base+"/admin")
	if n := strings.Count(dash, "回到首页"); n != 1 {
		t.Errorf("overview should render exactly one 回到首页 button, got %d", n)
	}
}

// Settings renders flash messages (so empty/invalid token names and revoke
// results are visible), the token form has an inline empty-name hint, and
// revoked tokens disappear from the list instead of piling up.
func TestSettingsFlashAndTokenUX(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, _ := m4OwnerClient(t, base)
	csrf := m4CSRF(t, owner, base)

	// Empty / whitespace name is rejected by the server, and the redirected
	// settings page actually shows the reason.
	if code := m5PostCode(t, owner, base+"/settings/tokens", url.Values{"_csrf": {csrf}, "name": {"   "}}, "/settings"); code != "token_name_invalid" {
		t.Fatalf("empty token name = %q, want token_name_invalid", code)
	}
	resp, page := getPage(t, owner, base+"/settings?ok=token_name_invalid")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("settings invalid flash page = %d", resp.StatusCode)
	}
	m5Want(t, "settings token_name_invalid flash", page,
		"令牌名称需为 1–40 个可见字符", "form-alert--error", `role="alert"`,
		"data-token-form", "data-token-name-error", "请填写令牌名称（1–40 个字符）")

	// Create two tokens; both active rows render with the success flash.
	for _, name := range []string{"生产令牌A", "生产令牌B"} {
		if code := m5PostCode(t, owner, base+"/settings/tokens", url.Values{"_csrf": {csrf}, "name": {name}}, "/settings"); code != "token_created" {
			t.Fatalf("create %s = %q, want token_created", name, code)
		}
	}
	_, page = getPage(t, owner, base+"/settings?ok=token_created")
	m5Want(t, "settings token_created flash", page,
		"API 令牌已创建，请立即复制保存", "form-alert--success", "生产令牌A", "生产令牌B")
	if strings.Contains(page, "已吊销") {
		t.Error("active-only token list must not contain 已吊销 rows")
	}

	idA, idB := tokenIDByName(t, app, "生产令牌A"), tokenIDByName(t, app, "生产令牌B")
	if code := m5PostCode(t, owner, base+"/settings/tokens/"+int64Str(idA)+"/revoke", url.Values{"_csrf": {csrf}}, "/settings"); code != "token_revoked" {
		t.Fatalf("revoke A = %q, want token_revoked", code)
	}
	_, page = getPage(t, owner, base+"/settings?ok=token_revoked")
	m5Want(t, "settings token_revoked flash", page, "API 令牌已吊销", "生产令牌B", `data-token-id="`+int64Str(idB)+`"`)
	m5NotWant(t, "settings after revoke", page, "生产令牌A", `data-token-id="`+int64Str(idA)+`"`, "is-revoked")
	// Only the active token is returned by the store helper.
	if list, err := store.ListAPITokens(context.Background(), app.DB(), ownerUserID(t, app)); err != nil || len(list) != 1 || list[0].ID != idB {
		t.Fatalf("ListAPITokens after revoke A = %+v err=%v, want only token B", list, err)
	}

	// Revoking the last active token leaves the empty state and a clean list.
	if code := m5PostCode(t, owner, base+"/settings/tokens/"+int64Str(idB)+"/revoke", url.Values{"_csrf": {csrf}}, "/settings"); code != "token_revoked" {
		t.Fatalf("revoke B = %q, want token_revoked", code)
	}
	_, page = getPage(t, owner, base+"/settings?ok=token_revoked")
	m5NotWant(t, "settings after revoke all", page, "生产令牌B", "data-token-id=", "data-token-list", "is-revoked")
	m5Want(t, "settings after revoke all", page, "还没有创建过 API 令牌")
}

// Fresh cards receive the live avatar/title from boot, the pin marker is
// always in the DOM (hidden until pinned) for instant toggling, and pin/unpin
// toggles it live.
func TestCardRealtimeAndMobileHead(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)

	// Title + custom avatar on the owner. boot.viewer must carry both so the
	// optimistic card built after publishing uses them.
	tid := m4CreateTitle(t, app, "实时头衔", "rose")
	ownerID := ownerUserID(t, app)
	if _, err := app.DB().Exec(`UPDATE users SET title_id = ?, avatar_key = ? WHERE id = ?`, tid, "v020avatar", ownerID); err != nil {
		t.Fatalf("seed owner title/avatar: %v", err)
	}
	_, home := getPage(t, owner, base+"/")
	viewer := bootViewer(t, home)
	if viewer["titleName"] != "实时头衔" || viewer["titleColor"] != "rose" {
		t.Errorf("boot.viewer title = %v/%v, want 实时头衔/rose", viewer["titleName"], viewer["titleColor"])
	}
	if av, _ := viewer["avatarUrl"].(string); !strings.Contains(av, "/avatar/v020avatar/") {
		t.Errorf("boot.viewer avatarUrl = %q, want /avatar/v020avatar/...", av)
	}

	// Unpinned card renders the marker element hidden; pinning flips it live.
	id := m5Memo(t, app, ownerID, "置顶实时标识测试 #实时标签", "public")
	guest := newClient(t, false)
	_, page := getPage(t, guest, base+"/")
	card := cardByID(t, page, id)
	if !strings.Contains(card, "pin-tag--marker") || !strings.Contains(card, " hidden>") {
		t.Error("unpinned card must always contain a hidden pin-tag--marker")
	}
	resp, res := m2JSONPost(t, owner, base+"/memo/"+int64Str(id)+"/pin", map[string]any{}, csrf)
	if resp.StatusCode != http.StatusOK || res["ok"] != true || res["active"] != true {
		t.Fatalf("pin = %d %v", resp.StatusCode, res)
	}
	_, page = getPage(t, guest, base+"/")
	card = cardByID(t, page, id)
	if !strings.Contains(card, "pin-tag--marker") {
		t.Fatal("pinned card missing pin-tag--marker")
	}
	if i := strings.Index(card, "pin-tag--marker"); i >= 0 {
		tag := card[i:]
		if end := strings.Index(tag, ">"); end > 0 && strings.Contains(tag[:end], " hidden") {
			t.Error("pinned card marker must not be hidden")
		}
	}
	// Unpin again: marker is back to hidden (live toggle semantics).
	resp, res = m2JSONPost(t, owner, base+"/memo/"+int64Str(id)+"/pin", map[string]any{}, csrf)
	if resp.StatusCode != http.StatusOK || res["active"] != false {
		t.Fatalf("unpin = %d %v", resp.StatusCode, res)
	}
	_, page = getPage(t, guest, base+"/")
	card = cardByID(t, page, id)
	if !strings.Contains(card, " hidden>") {
		t.Error("unpinned card marker must be hidden again")
	}
}

// Error codes render as error alerts; success codes stay success alerts.
func TestFlashKindStyling(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{"title_taken", "error"},
		{"title_limit", "error"},
		{"badge_system", "error"},
		{"token_limit", "error"},
		{"token_name_invalid", "error"},
		{"member_quota_invalid", "error"},
		{"note_missing", "error"},
		{"import_invalid", "error"},
		{"export_failed", "error"},
		{"titles_saved", "success"},
		{"badge_granted", "success"},
		{"display_name", "success"},
		{"site_saved", "success"},
		{"imported", "success"},
		{"", "success"},
	} {
		if got := flashKindFor(c.code); got != c.want {
			t.Errorf("flashKindFor(%q) = %q, want %q", c.code, got, c.want)
		}
	}

	_, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)

	// Error codes render as error alerts; success codes stay success alerts.
	resp, page := getPage(t, owner, base+"/admin/titles?ok=title_taken")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/titles?ok=title_taken = %d", resp.StatusCode)
	}
	for _, want := range []string{"form-alert--error", `role="alert"`, "该头衔名称已存在"} {
		if !strings.Contains(page, want) {
			t.Errorf("admin error flash missing %q", want)
		}
	}
	if strings.Contains(page, `define "flash_success"`) {
		t.Error("admin page leaked the partial source")
	}
	if strings.Contains(page, "form-alert--success") {
		t.Error("admin error flash must not use the success style")
	}

	_, page = getPage(t, owner, base+"/admin/titles?ok=titles_saved")
	for _, want := range []string{"form-alert--success", `role="status"`, "头衔已保存"} {
		if !strings.Contains(page, want) {
			t.Errorf("admin success flash missing %q", want)
		}
	}

	// Settings keeps its own kind mapping via the shared helper.
	_, page = getPage(t, owner, base+"/settings?ok=token_limit")
	for _, want := range []string{"form-alert--error", "每个账号最多保留 10 个有效令牌"} {
		if !strings.Contains(page, want) {
			t.Errorf("settings token_limit flash missing %q", want)
		}
	}
	_, page = getPage(t, owner, base+"/settings?ok=display_name")
	for _, want := range []string{"form-alert--success", "显示名已更新"} {
		if !strings.Contains(page, want) {
			t.Errorf("settings display_name flash missing %q", want)
		}
	}

	// Live duplicate-title POST lands on the error-styled flash page.
	v := url.Values{"_csrf": {csrf}, "action": {"create"}, "id": {""}, "name": {"无刷新头衔"}, "color": {"auto"}}
	resp, _ = postForm(t, owner, base+"/admin/titles/action", v)
	if resp.StatusCode != http.StatusSeeOther || !strings.HasSuffix(resp.Header.Get("Location"), "ok=titles_saved") {
		t.Fatalf("create title = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, _ = postForm(t, owner, base+"/admin/titles/action", v)
	loc := resp.Header.Get("Location")
	if !strings.HasSuffix(loc, "ok=title_taken") {
		t.Fatalf("duplicate title location = %q", loc)
	}
	_, page = getPage(t, owner, base+loc)
	if !strings.Contains(page, "form-alert--error") || !strings.Contains(page, "该头衔名称已存在") {
		t.Error("duplicate title page should show the error flash")
	}
}
