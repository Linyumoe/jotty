package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/ops"
)

// v3.22 #19 — no topbar on any breakpoint: layout must not render a topbar
// element, a topbar theme button, or the old avatar chip; the site logo and
// identity area now live in the sidebar.
func TestNoTopbarAndShellMigration(t *testing.T) {
	layout := readTemplate(t, "layout.html")
	for _, gone := range []string{
		`<header class="topbar"`, `data-topbar`, `topbar__theme`,
		`data-theme-toggle`, `avatar-chip`, `topbar__login`, `topbar__register`,
	} {
		if strings.Contains(layout, gone) {
			t.Errorf("layout.html still renders %q — v3.22 removed the topbar", gone)
		}
	}
	// Single mobile drawer opener lives in the main column, not a header.
	if !strings.Contains(layout, `class="icon-btn main-menu-btn" data-sidebar-open`) {
		t.Error("layout.html must have the single main-menu-btn drawer opener (v3.22)")
	}
	if !strings.Contains(layout, `{{template "sidebar" .}}`) {
		t.Error("layout.html must include the sidebar partial (v3.22)")
	}
	// pjax progress bar is present and no longer inside a header.
	if !strings.Contains(layout, `data-pjax-progress`) {
		t.Error("layout.html must render the pjax progress bar (v3.22)")
	}
}

// v3.22 #50/#52 — sidebar carries the site logo at top and the identity/auth
// area at the bottom; the old 首页/写笔记 nav items must be gone.
func TestSidebarLogoAndIdentityArea(t *testing.T) {
	sb := readTemplate(t, "partials/sidebar.html")
	for _, needle := range []string{
		`class="sidebar-brand"`, `sidebar-brand__name`, `{{.Site.Title}}`,
		`class="identity-menu" data-avatar-menu`, `data-avatar-toggle`,
		`data-avatar-panel`, `identity-row__name`, `avatar-menu__handle`,
	} {
		if !strings.Contains(sb, needle) {
			t.Errorf("sidebar.html is missing %q (v3.22)", needle)
		}
	}
	for _, gone := range []string{`sidebar-nav`, `>首页<`, `>写笔记<`} {
		if strings.Contains(sb, gone) {
			t.Errorf("sidebar.html still has %q — v3.22 removed the top nav items", gone)
		}
	}
	// Identity menu exposes account/admin/theme/logout, version at the bottom.
	for _, needle := range []string{`/settings`, `/admin`, `/admin/appearance`, `/logout`, `identity-menu__version`} {
		if !strings.Contains(sb, needle) {
			t.Errorf("sidebar identity menu is missing %q (v3.22)", needle)
		}
	}
	// Not-logged-in: login always, register gated by RegistrationOpen.
	if !strings.Contains(sb, `identity-auth__login`) || !strings.Contains(sb, `identity-auth__register`) {
		t.Error("sidebar identity area must render login / register links (v3.22)")
	}
	if !strings.Contains(sb, `.Site.RegistrationOpen`) {
		t.Error("register link must be gated by RegistrationOpen (v3.22)")
	}
}

// v3.22 #48/#52/#53 — editor bottom row: image button on the left (removed
// from toolbar), then 可见性 → 发布 pinned right; no char count, no ⋮ menu, no
// discard-draft. Draft status + cancel live on the title row.
func TestEditorBottomRowRelayout(t *testing.T) {
	ed := readTemplate(t, "partials/editor.html")

	// Image button is in the bottom row (bar-left), not the toolbar.
	toolbar := funcBody(ed, `<div class="toolbar"`, `<div class="editor__bar">`)
	if strings.Contains(toolbar, "data-editor-image") {
		t.Error("toolbar must NOT contain the image button after v3.22")
	}
	bar := ed[strings.Index(ed, `<div class="editor__bar">`):]
	if !strings.Contains(bar, "editor__bar-left") || !strings.Contains(bar, `data-editor-image`) {
		t.Error("image button must be in editor__bar-left (v3.22 #48)")
	}
	// Fixed order: vis-picker before publish, in the right group.
	vi := strings.Index(bar, `data-vis-picker`)
	pi := strings.Index(bar, `data-publish`)
	if vi < 0 || pi < 0 || vi > pi {
		t.Error("可见性 must come before 发布 in the right group (v3.22)")
	}
	for _, gone := range []string{`editor__count`, `data-char-count`, `data-editor-more`, `data-more-menu`, `data-editor-discard`, `more-wrap`} {
		if strings.Contains(ed, gone) {
			t.Errorf("editor.html still has %q — v3.22 removed count/⋮/discard", gone)
		}
	}
	// Draft status on the title row; cancel edit retained there.
	top := ed[:strings.Index(ed, `<div class="editor__stage">`)]
	if !strings.Contains(top, "data-draft-state") || !strings.Contains(top, "data-editor-cancel") {
		t.Error("draft state + cancel-edit must be on the editor title row (v3.22)")
	}
}

// v3.22 #42 — identity menu opens upward by default and flips down only when
// space above is insufficient; JS must not hard-code a per-device direction.
func TestIdentityMenuOpensUpward(t *testing.T) {
	js := readStatic(t, "js/app.js")
	place := funcBody(js, "const place = () => {", "const onReflow")
	if place == "" {
		t.Fatal("initAvatarMenu place() not found")
	}
	if !strings.Contains(place, "let dir = 'up'") {
		t.Error("place() must default to dir='up' — identity menu anchored at sidebar bottom (v3.22 #42)")
	}
	if !strings.Contains(place, "dir = 'down'") {
		t.Error("place() must still flip down when space above is insufficient (v3.22 #42)")
	}
	if !strings.Contains(place, "a.left") {
		t.Error("place() must align the panel to the anchor's left edge (v3.22 sidebar identity area)")
	}
	// Viewport clamps (v3.16 #45) still present.
	for _, needle := range []string{"const M = 12;", "vw - pw - M", "vh - ph - M"} {
		if !strings.Contains(place, needle) {
			t.Errorf("place() lost viewport clamp %q (v3.16 #45)", needle)
		}
	}
}

// v3.22 #54 — sidebar scrollbar is thin and subtle; desktop sidebar 288–320px.
func TestSidebarWidthAndThinScrollbar(t *testing.T) {
	css := readStatic(t, "css/app.css")
	if !strings.Contains(css, "scrollbar-width: thin") {
		t.Error("sidebar scroll area must use scrollbar-width: thin (v3.22 #54)")
	}
	if !strings.Contains(css, ".sidebar__inner::-webkit-scrollbar") {
		t.Error("sidebar needs a styled ::-webkit-scrollbar (v3.22 #54)")
	}
	wide := rulesInMedia(css, "min-width: 1024px")
	widthOK := false
	for _, r := range wide {
		if strings.Contains(r.sel, ".sidebar") {
			b := compact(r.body)
			if w, ok := cssPx(b, "width:"); ok && w >= 288 && w <= 320 {
				widthOK = true
			}
		}
	}
	if !widthOK {
		t.Error("desktop .sidebar width must be 288–320px (v3.22 #50)")
	}
}

// v3.22 rendered smoke: guest home shows auth links in the sidebar and no
// topbar; owner home shows the identity menu with theme/admin entries.
func TestV322RenderedShell(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28142", "http://127.0.0.1:28142", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()

	guest := newClient(t, false)
	resp, home := getPage(t, guest, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guest home = %d", resp.StatusCode)
	}
	if strings.Contains(home, `class="topbar"`) || strings.Contains(home, `data-topbar`) {
		t.Error("rendered guest home must not contain a topbar (v3.22)")
	}
	if !strings.Contains(home, `class="sidebar-brand"`) {
		t.Error("rendered guest home must contain the sidebar site logo (v3.22)")
	}
	if !strings.Contains(home, `identity-auth__login`) {
		t.Error("rendered guest home must show login in the sidebar identity area (v3.22)")
	}

	// Login owner, then verify identity menu entries on the rendered home.
	resp, loginPage := getPage(t, guest, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, loginPage)
	resp, _ = postForm(t, guest, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}
	resp, authed := getPage(t, guest, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner home = %d", resp.StatusCode)
	}
	for _, needle := range []string{`data-avatar-menu`, `identity-row__name`, `>账户设置<`, `>后台<`, `>主题 / 外观<`, `>退出登录<`} {
		if !strings.Contains(authed, needle) {
			t.Errorf("owner home identity menu missing %q (v3.22)", needle)
		}
	}
	if regexp.MustCompile(`class="topbar"`).MatchString(authed) {
		t.Error("rendered owner home must not contain a topbar (v3.22)")
	}

	// Editor bottom row image button + publish both render (exact left→right
	// order is asserted at template level in TestEditorBottomRowRelayout).
	if !strings.Contains(authed, `data-editor-image`) {
		t.Error("rendered editor missing image button (v3.22)")
	}
	if !strings.Contains(authed, `data-publish`) {
		t.Error("rendered editor missing publish button (v3.22)")
	}
	if !strings.Contains(authed, `class="sidebar-brand"`) {
		t.Error("rendered owner home missing sidebar site logo (v3.22)")
	}
}
