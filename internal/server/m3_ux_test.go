package server

import (
	"strings"
	"testing"
)

// Real-device feedback regression: settings page has a home link like admin;
// the mobile drawer closes on any nav link + after pjax; identity menu is
// click-only (no hover); opening the drawer does not focus the search input;
// freshly published cards render uploaded images without a refresh.
func TestM3UXRegressions(t *testing.T) {
	settings := readTemplate(t, "settings.html")
	if !strings.Contains(settings, `href="/"`) || !strings.Contains(settings, "回到首页") {
		t.Error("settings.html missing back-to-home button")
	}
	if !strings.Contains(settings, "page-head__actions") {
		t.Error("settings.html back button not in page-head actions")
	}

	js := readStatic(t, "js/app.js")

	// Identity menu: click / keyboard only, never hover-to-open.
	avatarStart := strings.Index(js, "function initAvatarMenu() {")
	if avatarStart < 0 {
		t.Fatal("app.js missing initAvatarMenu")
	}
	avatarEnd := strings.Index(js[avatarStart:], "\n}")
	if avatarEnd < 0 {
		t.Fatal("initAvatarMenu body not bounded")
	}
	avatarBody := js[avatarStart : avatarStart+avatarEnd]
	for _, bad := range []string{"root.addEventListener('mouseenter'", "root.addEventListener(\"mouseenter\""} {
		if strings.Contains(avatarBody, bad) {
			t.Errorf("identity menu must not open on hover, found %q", bad)
		}
	}

	// Drawer: focus into the container, not the search input; close on any nav
	// link and after pjax.
	drawerStart := strings.Index(js, "function initSidebarDrawer() {")
	if drawerStart < 0 {
		t.Fatal("app.js missing initSidebarDrawer")
	}
	drawerEnd := strings.Index(js[drawerStart:], "\n}")
	if drawerEnd < 0 {
		t.Fatal("initSidebarDrawer body not bounded")
	}
	drawer := js[drawerStart : drawerStart+drawerEnd]
	if !strings.Contains(drawer, "sidebar.focus({ preventScroll: true })") {
		t.Error("drawer must focus the container, not the search input")
	}
	if strings.Contains(drawer, "first.focus()") {
		t.Error("drawer opening must not focus the search input (pops mobile IME)")
	}
	if !strings.Contains(drawer, "e.target.closest('a[href]')") {
		t.Error("drawer must close on any navigation link")
	}
	if !strings.Contains(drawer, "closeSidebarDrawer = close") {
		t.Error("drawer must expose its close handler for pjax")
	}
	pjaxAfter := funcBody(js, "document.addEventListener('jotty:pjax-after'", "});")
	if !strings.Contains(pjaxAfter, "closeSidebarDrawer()") {
		t.Error("drawer must close after pjax navigation")
	}

	// Freshly published card renders media without a refresh.
	for _, needle := range []string{"function buildCardMedia(images)", "dataset: { media: '' }", "media-tile__zoom"} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js missing %q", needle)
		}
	}
	if !strings.Contains(js, "buildLocalCard(html, content, st.vis || 'public', editorImages.filter((im) => im.key), tags)") {
		t.Error("published card must receive uploaded images")
	}
	if !strings.Contains(js, "ph.width = im.width; ph.height = im.height; ph.color = im.color;") {
		t.Error("upload response geometry must be kept for immediate card render")
	}
}
