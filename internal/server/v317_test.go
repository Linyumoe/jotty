package server

import (
	"strings"
	"testing"
)

// SPEC v3.17 #50 — home search + tag filter live in ONE 44px single-row bar.
// Search pill expands an inline input in the same row; chips never wrap; the
// reset chip is 全部 and the right control is 更多标签 — no two 「全部标签」.
func TestSingleRowFilterBarStructure(t *testing.T) {
	home := readTemplate(t, "home.html")

	// One filter bar owns the search pill, the divider, the chips and 更多标签.
	for _, needle := range []string{
		`class="filter-bar" data-filter-bar`,
		`class="filter-bar__search`, "data-search-wrap", "data-search-open", "search-pill",
		"filter-bar__divider", `class="tag-bar"`, "data-tag-bar", "data-tag-row",
		"data-tag-expand", "更多标签", `>全部</a>`,
	} {
		if !strings.Contains(home, needle) {
			t.Errorf("home.html is missing %q (v3.17 #50)", needle)
		}
	}

	// The removed full-width search box must not linger.
	for _, banned := range []string{"search--home", "search__submit"} {
		if strings.Contains(home, banned) {
			t.Errorf("home.html still contains %q (v3.17 #50)", banned)
		}
	}

	// Exactly one search form, and never the duplicated 全部标签 label.
	if n := strings.Count(home, "data-search-form"); n != 1 {
		t.Errorf("expected one search form, got %d (v3.17 #50)", n)
	}
	if n := strings.Count(home, "全部标签"); n != 0 {
		t.Errorf("home.html contains %d 「全部标签」 labels, must be zero (v3.17 #50)", n)
	}

	// The reset chip comes before the tag chips inside the scroll row.
	reset := strings.Index(home, `>全部</a>`)
	firstTagChip := strings.Index(home, `href="{{.Href}}"`)
	if reset < 0 || firstTagChip < 0 || reset > firstTagChip {
		t.Error("the 全部 reset chip must be the first chip in the scroll row (v3.17 #50)")
	}
}

// SPEC v3.17 #50 — CSS keeps the filter row at 44px, nowrap, with the inline
// input 200–260px (140–180px on phones), chips horizontally scrollable and the
// 更多标签 button pinned right. No layout property animates on expand.
func TestSingleRowFilterBarCSS(t *testing.T) {
	css := stripCSSComments(readStatic(t, "css/app.css"))

	bar := ruleBodyAll(css, ".home .filter-bar")
	if len(bar) == 0 {
		t.Fatal(".home .filter-bar rule not found (v3.17 #50)")
	}
	barOK := false
	for _, r := range bar {
		b := compact(r)
		if strings.Contains(b, "flex-wrap:nowrap") && strings.Contains(b, "min-height:44px") {
			barOK = true
		}
	}
	if !barOK {
		t.Errorf(".home .filter-bar must be a nowrap 44px row, got %q (v3.17 #50)", bar)
	}

	inline := ruleBodyAll(css, ".search--inline")
	if len(inline) == 0 {
		t.Fatal(".search--inline rule not found (v3.17 #50)")
	}
	inlineOK := false
	for _, r := range inline {
		if w, ok := cssPx(compact(r), "width:"); ok && w >= 200 && w <= 260 {
			inlineOK = true
		}
		if strings.Contains(compact(r), "transition:width") {
			t.Error("the filter row must not animate width (v3.17 #50 / jotty-motion)")
		}
	}
	if !inlineOK {
		t.Errorf(".search--inline width must be 200–260px, got %q (v3.17 #50)", inline)
	}

	mobile := rulesInMedia(css, "max-width: 599px")
	inlineMobileOK := false
	for _, r := range mobile {
		if strings.Contains(r.sel, ".search--inline") {
			if w2, ok2 := cssPx(compact(r.body), "width:"); ok2 && w2 >= 140 && w2 <= 180 {
				inlineMobileOK = true
			}
		}
	}
	if !inlineMobileOK {
		t.Error("mobile .search--inline width must be 140–180px (v3.17 #50)")
	}

	divider := ruleBodyAll(css, ".filter-bar__divider")
	dividerOK := false
	for _, r := range divider {
		if strings.Contains(compact(r), "width:1px") {
			dividerOK = true
		}
	}
	if !dividerOK {
		t.Error(".filter-bar__divider must be a thin 1px rule (v3.17 #50)")
	}
}

// SPEC v3.17 #50 — JS expands the pill in place and collapses on Esc /
// blur-empty; the / shortcut opens a collapsed pill first.
func TestFilterSearchInteractions(t *testing.T) {
	js := readStatic(t, "js/app.js")
	for _, needle := range []string{
		"function openFilterSearch()", "function collapseFilterSearch()",
		"wrap.classList.add('is-open')", "wrap.classList.remove('is-open')",
		"e.key === 'Escape'", "focusout", "openFilterSearch();",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js is missing %q (v3.17 #50)", needle)
		}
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

// cssPx extracts the first `prop:<n>px` numeric value.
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
