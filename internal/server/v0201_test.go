package server

import (
	"strings"
	"testing"
)

// v0.20.1 — opening the lightbox after scrolling to the bottom must not move
// the desktop sticky sidebar. Root cause: the lightbox used to set
// document.body.style.overflow = 'hidden'; because html carries
// overflow-x: clip, that turns <body> into its own scroll container, so the
// position: sticky sidebar (top: 0; height: 100dvh) stopped sticking to the
// viewport and jumped to the top of the document (logo/search/calendar pushed
// off-screen, identity row landing mid-screen). The lock now lives on <html>.
func TestV0201LightboxScrollLockUsesRootScroller(t *testing.T) {
	js := readStatic(t, "js/app.js")
	if !strings.Contains(js, "function setLightboxScrollLock(lock)") {
		t.Fatal("app.js: missing setLightboxScrollLock helper")
	}
	for _, want := range []string{
		"const root = document.documentElement;",
		"root.classList.add('is-scroll-locked')",
		"root.classList.remove('is-scroll-locked')",
		"lightbox.scrollY = window.scrollY || 0",
		"setLightboxScrollLock(true)",
		"setLightboxScrollLock(false)",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	for _, bad := range []string{
		"document.body.style.overflow",
		"body.style.overflow = 'hidden'",
	} {
		if strings.Contains(js, bad) {
			t.Errorf("app.js must not lock scrolling via <body> (%q): it breaks the sticky desktop sidebar", bad)
		}
	}

	css := readStatic(t, "css/app.css")
	if !strings.Contains(css, "html.is-scroll-locked { overflow: hidden; }") {
		t.Error("app.css: missing html.is-scroll-locked { overflow: hidden; } rule")
	}
	// The desktop sidebar must stay sticky against the root scroller.
	if !strings.Contains(css, "position: sticky; top: 0; left: auto; bottom: auto; transform: none;") ||
		!strings.Contains(css, "height: 100dvh;") {
		t.Error("app.css: desktop sticky sidebar rule missing/changed unexpectedly")
	}

	// The lock helper must sit next to the open/close path, and the saved
	// scroll offset must be restored with scroll-behavior forced to auto so
	// html{scroll-behavior:smooth} cannot animate the restore.
	lockIdx := strings.Index(js, "function setLightboxScrollLock(lock)")
	openIdx := strings.Index(js, "function openLightbox(tile)")
	closeIdx := strings.Index(js, "function closeLightbox()")
	if lockIdx < 0 || openIdx < 0 || closeIdx < 0 || lockIdx > openIdx || openIdx > closeIdx {
		t.Error("app.js: setLightboxScrollLock must be declared before openLightbox/closeLightbox")
	}
	if !strings.Contains(js, "root.style.scrollBehavior = 'auto'") {
		t.Error("app.js: restoring the scroll offset must temporarily disable smooth scrolling")
	}
}
