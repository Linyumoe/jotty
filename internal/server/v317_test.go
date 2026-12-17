package server

import (
	"strings"
	"testing"
)

// v3.18–v3.21 replaced the v3.17 single-row filter bar with a shell-level
// left navigation sidebar. These guards track the new information architecture.

// Sidebar partial carries the search box, mini calendar and tag chips; the
// home content area no longer holds any filter/search controls.
func TestSidebarStructure(t *testing.T) {
	side := readTemplate(t, "partials/sidebar.html")
	for _, needle := range []string{
		`{{define "sidebar"}}`, `data-sidebar`, `id="filter-sidebar"`,
		"data-sidebar-search", `name="q"`, "data-sidebar-input", "data-sidebar-clear",
		"sidebar-calendar", "data-sidebar-cal-nav", "data-sidebar-day",
		"sidebar-tags__chips", "data-sidebar-chip", `{{.SidebarMonthLabel}}`,
	} {
		if !strings.Contains(side, needle) {
			t.Errorf("sidebar.html is missing %q (v3.18–v3.21)", needle)
		}
	}
	// Tag chips: 全部 reset + #name + count, chips wrap (not a plain list).
	if !strings.Contains(side, `data-sidebar-chip=""`) {
		t.Error("sidebar is missing the 全部 reset chip (v3.19)")
	}
	if !strings.Contains(side, `class="side-chip__hash"`) || !strings.Contains(side, `side-chip__count`) {
		t.Error("tag chips must render #name + count (v3.19)")
	}

	home := readTemplate(t, "home.html")
	for _, banned := range []string{"data-filter-bar", "data-search-wrap", "search-pill", "data-tag-bar", "data-tag-expand", "更多标签"} {
		if strings.Contains(home, banned) {
			t.Errorf("home.html still contains the obsolete v3.17 filter control %q (v3.18)", banned)
		}
	}
	// Only the shell-level status capsule remains in the content area.
	if !strings.Contains(home, "data-filter-status") || !strings.Contains(home, "清除筛选") {
		t.Error("home.html must keep the filter-status capsule + 清除筛选 (v3.18)")
	}
}

// layout.html mounts the sidebar outside the pjax region (shell-level), keeps
// the topbar free of any search control, and drops the discover nav entry.
func TestShellSidebarMount(t *testing.T) {
	layout := readTemplate(t, "layout.html")
	if !strings.Contains(layout, `{{template "sidebar" .}}`) {
		t.Error("layout.html must render the shell-level sidebar (v3.18)")
	}
	sidebarAt := strings.Index(layout, `{{template "sidebar" .}}`)
	pjaxAt := strings.Index(layout, "data-pjax-region")
	if sidebarAt < 0 || pjaxAt < 0 || sidebarAt > pjaxAt {
		t.Error("the sidebar must be mounted before/outside the pjax region (v3.18)")
	}
	if !strings.Contains(layout, "data-sidebar-open") {
		t.Error("a drawer opener is required (topbar menu / rail filter)")
	}
	for _, banned := range []string{"/discover", "发现", "topbar__search", "data-mobile-search"} {
		if strings.Contains(layout, banned) {
			t.Errorf("layout.html still contains %q (v3.21 remove discover / v3.16 no topbar search)", banned)
		}
	}
}

// CSS: sidebar responsive breakpoints, chips wrap, calendar 7 columns. Motion
// only animates transform/opacity (jotty-motion), reduced-motion degrades.
func TestSidebarCSS(t *testing.T) {
	css := stripCSSComments(readStatic(t, "css/app.css"))
	side := ruleBodyAll(css, ".sidebar")
	if len(side) == 0 {
		t.Fatal(".sidebar rule not found (v3.18)")
	}
	sideOK := false
	for _, r := range side {
		b := compact(r)
		if strings.Contains(b, "transform:translateX") && strings.Contains(b, "transition:transform") {
			sideOK = true
		}
	}
	if !sideOK {
		t.Errorf(".sidebar must slide via transform + transition:transform, got %q", side)
	}
	chips := ruleBodyAll(css, ".sidebar-tags__chips")
	chipsOK := false
	for _, r := range chips {
		if strings.Contains(compact(r), "flex-wrap:wrap") {
			chipsOK = true
		}
	}
	if !chipsOK {
		t.Error(".sidebar-tags__chips must use flex-wrap:wrap (v3.19)")
	}
	grid := ruleBodyAll(css, ".sidebar-cal__grid")
	gridOK := false
	for _, r := range grid {
		if strings.Contains(compact(r), "grid-template-columns:repeat(7,1fr)") {
			gridOK = true
		}
	}
	if !gridOK {
		t.Error(".sidebar-cal__grid must be a 7-column grid (v3.18)")
	}
	// No layout properties animated on the chip or sidebar transitions.
	for _, r := range side {
		b := compact(r)
		for _, banned := range []string{"transition:width", "transition:height", "transition:margin", "will-change"} {
			if strings.Contains(b, banned) {
				t.Errorf(".sidebar must not animate layout properties (%s) — jotty-motion", banned)
			}
		}
	}
}

// JS: split search box (Enter submits, Esc clears), drawer open/close, and the
// / shortcut focuses the sidebar input (no more pill expansion).
func TestSidebarJS(t *testing.T) {
	js := readStatic(t, "js/app.js")
	for _, needle := range []string{
		"function initSidebarSearch()", "function initSidebarDrawer()",
		"data-sidebar-clear", "data-sidebar-open", "data-sidebar-scrim",
		"e.key === 'Escape'", "matchMedia('(max-width: 1023px)')",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js is missing %q (v3.18–v3.21)", needle)
		}
	}
	for _, banned := range []string{"openFilterSearch", "collapseFilterSearch"} {
		if strings.Contains(js, banned) {
			t.Errorf("app.js still contains obsolete v3.17 helper %q", banned)
		}
	}
}

// pjax must mirror the shell-level sidebar from the new document in place.
func TestPjaxSyncsSidebar(t *testing.T) {
	js := readStatic(t, "js/pjax.js")
	if !strings.Contains(js, "function syncSidebar(newDoc)") || !strings.Contains(js, "syncSidebar(newDoc);") {
		t.Error("pjax.js must sync the shell-level sidebar (v3.18)")
	}
}

// ---- tiny CSS helpers (local to this test file) ----

func stripCSSComments(src string) string {
	for {
		i := strings.Index(src, "/*")
		if i < 0 {
			return src
		}
		j := strings.Index(src[i+2:], "*/")
		if j < 0 {
			return src[:i]
		}
		src = src[:i] + src[i+2+j+2:]
	}
}

func ruleBodyAll(css, sel string) []string {
	var out []string
	for _, r := range parseCSS(css) {
		if r.sel == sel {
			out = append(out, r.body)
		}
	}
	return out
}

func cssPx(body, prop string) (int, bool) {
	i := strings.Index(body, prop)
	if i < 0 {
		return 0, false
	}
	rest := body[i+len(prop):]
	end := strings.IndexAny(rest, ";}")
	if end < 0 {
		end = len(rest)
	}
	v := strings.TrimSpace(rest[:end])
	if !strings.HasSuffix(v, "px") {
		return 0, false
	}
	n := 0
	for _, c := range v[:len(v)-2] {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}
