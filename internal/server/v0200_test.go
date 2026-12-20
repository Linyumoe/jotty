package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/store"
)

var v020BootRe = regexp.MustCompile(`(?s)<script type="application/json" id="jotty-boot"[^>]*>(.*?)</script>`)

func v020BootViewer(t *testing.T, page string) map[string]any {
	t.Helper()
	m := v020BootRe.FindStringSubmatch(page)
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

func v020CardByID(t *testing.T, page string, id int64) string {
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

// v0.20.0 #1: the admin shell carries the 回到首页 button on the right of the
// 管理后台 header (same button markup / placement as the settings page head);
// the overview no longer has the old 回到前台 button in its page-head actions.
func TestV0200AdminHeaderHomeButton(t *testing.T) {
	app, base := m2InstalledApp(t)
	_ = app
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

	nav := readTemplate(t, "partials/admin_nav.html")
	m5Want(t, "admin_nav.html", nav,
		`class="admin-head__top"`, `class="page-head__actions"`, `管理后台`,
		`class="btn btn--tonal btn--sm" href="/"`, `回到首页`)
	m5NotWant(t, "admin_nav.html", nav, "回到前台", "admin-head__row", "admin-head__home")
	if i, j := strings.Index(nav, "管理后台"), strings.Index(nav, "回到首页"); i < 0 || j < i {
		t.Error("admin_nav.html must place 回到首页 to the right of 管理后台")
	}
	if i, j := strings.Index(nav, `class="admin-head__title"`), strings.Index(nav, `class="page-head__actions"`); i < 0 || j < i {
		t.Error("admin_nav.html must place the home actions after the title block")
	}
	dashT := readTemplate(t, "admin_dashboard.html")
	m5NotWant(t, "admin_dashboard.html", dashT, "回到前台")
	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css", css, ".admin-head__titles", ".admin-head__top", ".page-head__actions")
	m5NotWant(t, "app.css", css, ".admin-head__home", ".admin-head__row")
}

// v0.20.0 #2: settings renders flash messages (so empty/invalid token names
// and revoke results are visible), the token form has an inline empty-name
// hint, and revoked tokens disappear from the list instead of piling up.
func TestV0200SettingsFlashAndTokenUX(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, _ := m4OwnerClient(t, base)
	csrf := m4CSRF(t, owner, base)

	// Empty / whitespace name is rejected by the server (unchanged code), and
	// the redirected settings page now actually shows the reason.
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

	idA, idB := v020TokenID(t, app, "生产令牌A"), v020TokenID(t, app, "生产令牌B")
	if code := m5PostCode(t, owner, base+"/settings/tokens/"+int64Str(idA)+"/revoke", url.Values{"_csrf": {csrf}}, "/settings"); code != "token_revoked" {
		t.Fatalf("revoke A = %q, want token_revoked", code)
	}
	_, page = getPage(t, owner, base+"/settings?ok=token_revoked")
	m5Want(t, "settings token_revoked flash", page, "API 令牌已吊销", "生产令牌B", `data-token-id="`+int64Str(idB)+`"`)
	m5NotWant(t, "settings after revoke", page, "生产令牌A", `data-token-id="`+int64Str(idA)+`"`, "is-revoked")
	// Only the active token is returned by the store helper.
	if list, err := store.ListAPITokens(context.Background(), app.DB(), v020OwnerID(t, app)); err != nil || len(list) != 1 || list[0].ID != idB {
		t.Fatalf("ListAPITokens after revoke A = %+v err=%v, want only token B", list, err)
	}

	// Revoking the last active token leaves the empty state and a clean list.
	if code := m5PostCode(t, owner, base+"/settings/tokens/"+int64Str(idB)+"/revoke", url.Values{"_csrf": {csrf}}, "/settings"); code != "token_revoked" {
		t.Fatalf("revoke B = %q, want token_revoked", code)
	}
	_, page = getPage(t, owner, base+"/settings?ok=token_revoked")
	m5NotWant(t, "settings after revoke all", page, "生产令牌B", "data-token-id=", "data-token-list", "is-revoked")
	m5Want(t, "settings after revoke all", page, "还没有创建过 API 令牌")

	settings := readTemplate(t, "settings.html")
	m5Want(t, "settings.html", settings,
		"data-token-form", "data-token-name-error", "请填写令牌名称（1–40 个字符）",
		`form-alert--{{if eq .FlashKind "error"}}error{{else}}success{{end}}`, "{{.Flash}}")
	m5NotWant(t, "settings.html", settings, "is-revoked", "回到前台")
	js := readStatic(t, "js/app.js")
	m5Want(t, "app.js token form", js,
		"initSettingsTokens", "data-token-form", "data-token-name-error",
		"setError(true)", "aria-invalid")
}

func v020TokenID(t *testing.T, app *App, name string) int64 {
	t.Helper()
	var id int64
	if err := app.DB().QueryRow(`SELECT id FROM api_tokens WHERE name = ?`, name).Scan(&id); err != nil {
		t.Fatalf("lookup token %q: %v", name, err)
	}
	return id
}

func v020OwnerID(t *testing.T, app *App) int64 {
	t.Helper()
	u, err := store.GetUserByUsername(context.Background(), app.DB(), "owner")
	if err != nil {
		t.Fatalf("owner lookup: %v", err)
	}
	return u.ID
}

// v0.20.0 #3/#4: fresh cards receive the live avatar/title from boot, the pin
// marker is always in the DOM (hidden until pinned) for instant toggling, edit
// updates re-sync visibility + tag chips, and the mobile card head wraps so
// nickname and @handle are no longer clipped.
func TestV0200CardRealtimeAndMobileHead(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)

	// Title + custom avatar on the owner. boot.viewer must carry both so the
	// optimistic card built after publishing uses them without a reload.
	tid := m4CreateTitle(t, app, "实时头衔", "rose")
	ownerID := v020OwnerID(t, app)
	if _, err := app.DB().Exec(`UPDATE users SET title_id = ?, avatar_key = ? WHERE id = ?`, tid, "v020avatar", ownerID); err != nil {
		t.Fatalf("seed owner title/avatar: %v", err)
	}
	_, home := getPage(t, owner, base+"/")
	viewer := v020BootViewer(t, home)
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
	card := v020CardByID(t, page, id)
	if !strings.Contains(card, "pin-tag--marker") || !strings.Contains(card, " hidden>") {
		t.Error("unpinned card must always contain a hidden pin-tag--marker")
	}
	resp, res := m2JSONPost(t, owner, base+"/memo/"+int64Str(id)+"/pin", map[string]any{}, csrf)
	if resp.StatusCode != http.StatusOK || res["ok"] != true || res["active"] != true {
		t.Fatalf("pin = %d %v", resp.StatusCode, res)
	}
	_, page = getPage(t, guest, base+"/")
	card = v020CardByID(t, page, id)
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
	card = v020CardByID(t, page, id)
	if !strings.Contains(card, " hidden>") {
		t.Error("unpinned card marker must be hidden again")
	}

	// Static wiring: optimistic card mirrors SSR avatar/title/pin, edit syncs
	// visibility + tags, and mobile CSS wraps the name line (no 76px clip).
	js := readStatic(t, "js/app.js")
	m5Want(t, "app.js realtime cards", js,
		"avatar avatar--sm' + (v.avatarUrl ? ' avatar--img' : '')",
		"class: 'avatar__img', src: v.avatarUrl",
		"titleChipNode({ name: v.titleName, color: v.titleColor })",
		"class: 'pin-tag pin-tag--marker'",
		"marker.hidden = !next",
		"setCardVisibility(card, st.vis || 'public')",
		"syncCardTags(card, tags)",
		"syncCardTags(card, cardTags)",
		"card.dataset.detailUrl = '/m/' + saved.id",
		"copyBtn.dataset.url = '/m/' + saved.id",
	)
	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css mobile card head", css,
		".note-card__meta-line--name { flex-wrap: wrap; overflow: visible; row-gap: 2px; }",
		".note-card__meta-line--sub { flex-wrap: wrap; overflow: visible; row-gap: 2px; }",
		".note-card__handle { max-width: 100%; flex: 0 1 auto; }",
	)
	m5NotWant(t, "app.css mobile card head", css, ".note-card__handle { max-width: 76px; }")
}
