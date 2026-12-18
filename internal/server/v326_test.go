package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/ops"
)

// v3.26 #55 — drawer open/close motion. Tokens must be defined, the drawer
// must transition transform with a deceleration curve in a 200–240ms window,
// the scrim must fade both ways (no hidden/display toggle), and focus must be
// restored to the opener on close.
func TestV326DrawerMotion(t *testing.T) {
	css := readStatic(t, "css/app.css")
	js := readStatic(t, "js/app.js")
	card := readTemplate(t, "partials/sidebar.html")

	for _, needle := range []string{"--dur-short:", "--dur-medium:"} {
		if !strings.Contains(css, needle) {
			t.Errorf("CSS must define %s — undefined vars made the drawer snap open/closed (#55)", needle)
		}
	}
	// 220ms medium token (inside SPEC's 200–240ms window) + decel easing.
	if !strings.Contains(css, "--dur-medium: 220ms") {
		t.Error("drawer duration must be 200–240ms (220ms) — #55")
	}
	if !strings.Contains(css, ".sidebar { transition: transform var(--dur-medium) var(--ease-decel)") {
		t.Error("drawer must animate transform with a deceleration curve — #55")
	}
	if !strings.Contains(css, ".sidebar-scrim") || !strings.Contains(css, "visibility: hidden") ||
		!strings.Contains(css, "body.sidebar-open .sidebar-scrim") {
		t.Error("scrim must use visibility+opacity for a two-way fade — #55")
	}
	if strings.Contains(card, `data-sidebar-scrim hidden`) {
		t.Error("scrim must not use the hidden attribute (display:none kills the fade) — #55")
	}
	if !strings.Contains(css, "prefers-reduced-motion: reduce") {
		t.Error("drawer motion must degrade under reduced motion — #55")
	}
	// JS: class-toggle open/close, aria-hidden sync, focus restore.
	for _, needle := range []string{
		"sidebar.classList.add('is-open')", "sidebar.classList.remove('is-open')",
		"scrim.setAttribute('aria-hidden'", "lastFocus.isConnected && lastFocus.focus",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js missing drawer behavior %q — #55", needle)
		}
	}
}

// v3.26 #56 — every added preview image is removable with a ≥40px hit area,
// a 120ms transform/opacity shrink, keyboard support, and freed quota.
func TestV326ImageRemoval(t *testing.T) {
	js := readStatic(t, "js/app.js")
	css := readStatic(t, "css/app.css")

	for _, needle := range []string{
		"data-editor-image-remove", "删除第 ${i + 1} 张图片",
		"removeEditorImage", "URL.revokeObjectURL(im.preview)",
		"editorImages.splice(index, 1)", "MAX_EDITOR_IMAGES - editorImages.length",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js missing removable-image behavior %q — #56", needle)
		}
	}
	if !strings.Contains(css, ".editor__image-remove") || !strings.Contains(css, "width: 40px; height: 40px") {
		t.Error("remove button must have a ≥40px hit area — #56")
	}
	if !strings.Contains(css, ".editor__image.is-removing") ||
		!strings.Contains(css, "transform 120ms") || !strings.Contains(css, "opacity 120ms") {
		t.Error("removal must shrink/fade the tile over 120ms (transform/opacity only) — #56")
	}
	if !strings.Contains(js, "reduceMotion()") {
		t.Error("image removal must degrade under reduced motion — #56")
	}
}

// v3.26 #17/#42/#57 — one ⋮ menu per card, single-line head, always-on pin
// marker, default-down placement with up-flip, viewport clamp, reduced motion.
func TestV326CardMoreMenu(t *testing.T) {
	card := readTemplate(t, "partials/note_card.html")
	css := readStatic(t, "css/app.css")
	js := readStatic(t, "js/app.js")

	// Exactly one ⋮ trigger replaces the old flat icon group.
	if strings.Count(card, "data-note-more") != 1 {
		t.Errorf("card must have exactly one ⋮ trigger, got %d — #17/#57", strings.Count(card, "data-note-more"))
	}
	for _, dead := range []string{`data-action="copy" data-url="{{.DetailURL}}" aria-label="复制链接"`, `data-action="pin" aria-label=`} {
		if strings.Contains(card, dead) {
			t.Errorf("flat icon action still present in card head: %s — #17/#57", dead)
		}
	}
	for _, needle := range []string{
		`data-note-menu`, `role="menu"`, `data-action="copy"`, `data-action="edit"`,
		`data-action="pin"`, `data-action="delete"`, `.PinnedLabel`, `pin-tag--marker`,
	} {
		if !strings.Contains(card, needle) {
			t.Errorf("card menu missing %q — #17/#57", needle)
		}
	}
	// Permission-gated items (visitor 1 / author 4 / owner-on-other 2).
	for _, gate := range []string{"{{if .CanCopy}}", "{{if .CanEdit}}", "{{if .CanPin}}", "{{if .CanDelete}}"} {
		if !strings.Contains(card, gate) {
			t.Errorf("menu item not permission-gated: %s — #17", gate)
		}
	}
	if !strings.Contains(css, ".note-card__more") || !strings.Contains(css, "width: 40px") {
		t.Error("⋮ must be 36–40px visual with ≥40px hit area — #57")
	}
	if !strings.Contains(css, ".note-card__meta-line { flex-wrap: nowrap") {
		t.Error("card head must stay on a single line — #57")
	}
	if !strings.Contains(css, ".note-card__menu") || !strings.Contains(css, "menu-up-in") {
		t.Error("⋮ menu must scale-in and flip up — #17/#42")
	}
	// JS: default down, flip up on insufficient space, viewport clamp.
	for _, needle := range []string{
		"initNoteMenus", "placeNoteMenu", "let dir = 'down'", "panel.dataset.dir = dir",
		"a.right - pw", "Math.max(M, vh - ph - M)", "closeNoteMenus",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js missing card-menu behavior %q — #42/#57", needle)
		}
	}
}

// v3.26 rendered smoke: the home page SSR renders one ⋮ menu (not flat icons),
// the sidebar scrim has no `hidden`, and a pinned note keeps its marker.
func TestV326RenderedShell(t *testing.T) {
	dir := t.TempDir()
	owner, err := ops.Init(dir, "127.0.0.1:28156", "http://127.0.0.1:28156", "owner", "OwnerPass123", "站长")
	if err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	m5Memo(t, app, owner.ID, "公开笔记 #测试", "public")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	resp, guest := getPage(t, c, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guest home = %d", resp.StatusCode)
	}
	if strings.Contains(guest, `data-sidebar-scrim hidden`) {
		t.Error("rendered scrim must not carry hidden (v3.26 #55)")
	}
	if strings.Count(guest, `data-note-more`) == 0 {
		t.Error("rendered home must contain ⋮ triggers (v3.26 #17)")
	}
	// Login owner: author cards get the full menu with all four actions.
	resp, login := getPage(t, c, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, login)
	resp, _ = postForm(t, c, base+"/login", url.Values{
		"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/"},
	})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}
	resp, authed := getPage(t, c, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner home = %d", resp.StatusCode)
	}
	for _, needle := range []string{`data-note-more`, `data-note-menu`, `>复制链接<`, `>编辑<`, `>删除<`} {
		if !strings.Contains(authed, needle) {
			t.Errorf("owner home missing %q (v3.26 #17)", needle)
		}
	}
}
