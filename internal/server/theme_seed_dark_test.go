package server

import (
	"strings"
	"testing"
)

// v0.16.4-m1 real-device feedback: switching the seed colour worked in light
// mode but did nothing in dark mode. Root cause is CSS specificity — tokens.css
// defines the dark palette under :root[data-theme="dark"] (0,2,0), while the
// runtime <style id="jotty-dynamic-theme"> was injected under a bare :root
// (0,1,0). Same-mode light had no competing [data-theme] block so it applied,
// but dark's more specific rule always won and masked the new seed.
//
// Both injection points (runtime applyTheme + first-paint cache replay in
// layout.html) must therefore use :root[data-theme]{...} (0,2,0), which ties
// the dark block and wins by source order because it is appended later.
func TestDarkModeSeedOverridesTokensDarkBlock(t *testing.T) {
	// Document the competing rule this fix has to beat.
	tokens := readStatic(t, "css/tokens.css")
	if !strings.Contains(tokens, `:root[data-theme="dark"]`) {
		t.Fatal("tokens.css lost :root[data-theme=\"dark\"] dark palette block")
	}
	if !strings.Contains(tokens, `--md-primary:`) {
		t.Fatal("tokens.css lost --md-primary token")
	}

	js := readStatic(t, "js/app.js")
	applyFn := funcBody(js, "function applyTheme(", "function initTheme()")
	if applyFn == "" {
		t.Fatal("cannot extract applyTheme() body")
	}
	if !strings.Contains(applyFn, ":root[data-theme]{") {
		t.Error("applyTheme() must inject dynamic palette under :root[data-theme]{...} (0,2,0) to override the dark token block")
	}
	if strings.Contains(applyFn, "`:root{") {
		t.Error("applyTheme() still injects a bare :root{...} (0,1,0) — seed colour will be masked in dark mode")
	}

	page := readTemplate(t, "layout.html")
	if !strings.Contains(page, ":root[data-theme]{") {
		t.Error("layout.html first-paint cache replay must use :root[data-theme]{...} so the cached seed survives in dark mode")
	}
	if strings.Contains(page, "':root{'") {
		t.Error("layout.html still replays cached palette under bare ':root{' — first paint shows default dark seed")
	}
}
