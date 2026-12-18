package server

import (
	"strings"
	"testing"
)

// v0.16.3-m1 real-device feedback: saving the admin appearance page (a pjax
// form) must re-apply the new site-default dark/light mode and seed colour
// immediately — no full reload. A stale manual seed in localStorage must not
// keep masking the freshly saved default.
func TestAppearanceSaveAppliesLive(t *testing.T) {
	js := readStatic(t, "js/app.js")

	if !strings.Contains(js, "function applySiteDefaultTheme() {") {
		t.Fatal("app.js missing applySiteDefaultTheme() — appearance save won't repaint live")
	}
	fn := funcBody(js, "function applySiteDefaultTheme()", "function withThemeTransition")
	if fn == "" {
		t.Fatal("cannot extract applySiteDefaultTheme() body")
	}
	for _, want := range []string{
		"themeState.pref = pref",
		"themeState.seed = seed",
		"writeStored(THEME_KEY, '')",
		"writeStored(SEED_KEY, '')",
		"applyTheme(pref, seed, { persist: false })",
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("applySiteDefaultTheme() missing %q", want)
		}
	}

	pjaxAfter := funcBody(js, "document.addEventListener('jotty:pjax-after'", "});")
	if pjaxAfter == "" {
		t.Fatal("cannot extract jotty:pjax-after handler")
	}
	for _, want := range []string{
		"Object.assign(boot,",
		"prev.theme !== boot.defaultTheme",
		"prev.seed !== normalizeSeed",
		"prev.allow !== boot.allowThemeSwitch",
		"applySiteDefaultTheme()",
	} {
		if !strings.Contains(pjaxAfter, want) {
			t.Errorf("jotty:pjax-after missing %q — appearance changes won't be detected", want)
		}
	}

	// The appearance form must actually travel through pjax; otherwise a full
	// reload already applies the theme and this fix would be dead code.
	page := readTemplate(t, "admin_appearance.html")
	if !strings.Contains(page, "data-pjax-form") {
		t.Error("admin_appearance.html form lost data-pjax-form")
	}
}
