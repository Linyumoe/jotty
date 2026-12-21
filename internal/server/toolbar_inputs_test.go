package server

import (
	"strings"
	"testing"
)

func cssBody(r cssRule) string { return strings.Join(strings.Fields(r.body), " ") }

// v3.61 — inputs share the rounder 16px shape, and the editor toolbar never
// scrolls sideways: on phones it is a fixed 7-column grid and the "more" /
// heading panels open in-flow beneath it (desktop panels stay fixed popovers).
func TestRoundInputsAndToolbarStaticGuard(t *testing.T) {
	css := readStatic(t, "css/app.css")
	rules := parseCSS(css)

	// --- inputs: --md-shape-lg (16px) ---
	checkInputShape := func(name string, match func(cssRule) bool, want string) {
		t.Helper()
		found, radius := 0, ""
		for _, r := range rules {
			if !match(r) {
				continue
			}
			body := cssBody(r)
			if i := strings.Index(body, "border-radius:"); i >= 0 {
				found++
				radius = strings.TrimSpace(strings.SplitN(body[i+len("border-radius:"):], ";", 2)[0])
			}
			if strings.Contains(body, "--md-shape-xs") {
				t.Errorf("%s must not use --md-shape-xs (v3.61): %q", name, r.sel)
			}
		}
		if found == 0 {
			t.Errorf("%s: no border-radius found in app.css", name)
			return
		}
		if radius != want {
			t.Errorf("%s border-radius = %q, want %q (v3.61)", name, radius, want)
		}
	}
	checkInputShape(".text-input", func(r cssRule) bool {
		return selectorHas(r.sel, ".text-input")
	}, "var(--md-shape-lg)")
	checkInputShape(".comment-form .text-area", func(r cssRule) bool {
		return strings.Contains(r.sel, ".comment-form") && selectorHas(r.sel, ".text-area")
	}, "var(--md-shape-lg)")
	checkInputShape(".editor__tag-input", func(r cssRule) bool {
		return selectorHas(r.sel, ".editor__tag-input")
	}, "var(--md-shape-md)")

	// --- toolbar: no horizontal scroll / snap (other scroll containers such as
	//     .admin-tabs and .heatmap-scroll are out of scope) ---
	desktopWrap, mobileGrid := false, false
	for _, r := range rules {
		isTool := selectorHas(r.sel, ".toolbar") || selectorHas(r.sel, ".tool-btn")
		if !isTool {
			continue
		}
		body := cssBody(r)
		for _, banned := range []string{"overflow-x: auto", "overflow-x: scroll", "scroll-snap", "scrollbar-width: none", "-ms-overflow-style: none"} {
			if strings.Contains(body, banned) {
				t.Errorf("rule %q must not use %q any more (v3.61 toolbar)", r.sel, banned)
			}
		}
		if selectorHas(r.sel, ".toolbar") {
			if strings.Contains(body, "flex-wrap: wrap") {
				desktopWrap = true
			}
			if strings.Contains(body, "grid-template-columns: repeat(7, minmax(0, 1fr))") {
				mobileGrid = true
			}
		}
	}
	if !desktopWrap {
		t.Error("desktop .toolbar must wrap (flex-wrap: wrap) instead of scrolling (v3.61)")
	}
	if !mobileGrid {
		t.Error("mobile .toolbar must be a 7-column grid: repeat(7, minmax(0, 1fr)) (v3.61)")
	}

	// --- "more" panel is in-flow; heading menu stays a desktop fixed popover
	//     and becomes in-flow on phones ---
	moreInFlow, headingFixed, headingStatic := false, false, false
	for _, r := range rules {
		body := cssBody(r)
		if selectorHas(r.sel, ".toolbar-more") {
			if strings.Contains(body, "position: fixed") {
				t.Errorf("rule %q: .toolbar-more must not be fixed-position (v3.61)", r.sel)
			}
			if strings.Contains(body, "position:") {
				t.Errorf("rule %q: .toolbar-more must not set position at all (v3.61)", r.sel)
			}
			if strings.Contains(body, "display: grid") && strings.Contains(body, "grid-template-columns: 1fr 1fr") {
				moreInFlow = true
			}
		}
		if selectorHas(r.sel, ".heading-menu") {
			if strings.Contains(body, "position: fixed") {
				headingFixed = true
				if strings.Contains(body, "transform-origin: bottom left") == false {
					t.Errorf("rule %q: desktop .heading-menu should keep its bottom-left anchor", r.sel)
				}
			}
			if strings.Contains(body, "position: static") {
				headingStatic = true
			}
		}
	}
	if !moreInFlow {
		t.Error(".toolbar-more must be an in-flow 2-column grid under the toolbar (v3.61)")
	}
	if !headingFixed {
		t.Error("desktop .heading-menu must stay position: fixed (v3.61)")
	}
	if !headingStatic {
		t.Error("mobile .heading-menu must fall back to position: static / in-flow (v3.61)")
	}

	// --- JS: only fixed-positioned toolbar menus get anchored coordinates ---
	js := readStatic(t, "js/app-editor.js")
	start := strings.Index(js, "function positionToolbarMenu(")
	if start < 0 {
		t.Fatal("js/app-editor.js: positionToolbarMenu not found")
	}
	end := strings.Index(js[start:], "\n}")
	if end < 0 {
		t.Fatal("js/app-editor.js: cannot delimit positionToolbarMenu")
	}
	fn := js[start : start+end]
	if !strings.Contains(fn, "getComputedStyle(menu).position !== 'fixed'") {
		t.Error("positionToolbarMenu must skip non-fixed (in-flow) panels so mobile panels keep their layout (v3.61)")
	}
}
