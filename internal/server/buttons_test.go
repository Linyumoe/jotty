package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/web"
)

var (
	btnRe      = regexp.MustCompile(`(?s)<(button|a)\b[^>]*\bclass="([^"]*)"[^>]*>(.*?)</(button|a)>`)
	tplAction  = regexp.MustCompile(`\{\{[^}]*\}\}`)
	zeroWidth  = regexp.MustCompile("[\u200B-\u200D\u2060\uFEFF]")
	classToken = func(cls, token string) bool {
		for _, c := range strings.Fields(cls) {
			if c == token {
				return true
			}
		}
		return false
	}
)

// SPEC v3.11 #37 — a .btn may only hold an optional icon plus a single text
// node: no <span> wrapper, no leading / trailing whitespace, no zero-width
// characters, no nested elements.
func TestButtonContentIsIconPlusSingleTextNode(t *testing.T) {
	tfs := web.Templates()
	checked := 0
	_ = fs.WalkDir(tfs, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return nil
		}
		b, err := fs.ReadFile(tfs, p)
		if err != nil {
			return nil
		}
		src := string(b)
		for _, m := range btnRe.FindAllStringSubmatch(src, -1) {
			if m[1] != m[4] || !classToken(m[2], "btn") {
				continue
			}
			inner := m[3]
			checked++
			if inner != strings.TrimSpace(inner) {
				t.Errorf("%s: button has leading/trailing whitespace inside: %q", p, inner)
			}
			if strings.Contains(inner, "<span") {
				t.Errorf("%s: button wraps its label in a <span>: %q", p, inner)
			}
			if zeroWidth.MatchString(inner) || strings.Contains(inner, "&nbsp;") {
				t.Errorf("%s: button contains a zero-width / non-breaking placeholder: %q", p, inner)
			}
			// After removing template actions only plain text may remain.
			if rest := tplAction.ReplaceAllString(inner, ""); strings.Contains(rest, "<") {
				t.Errorf("%s: button contains an element other than the icon: %q", p, inner)
			}
		}
		return nil
	})
	if checked == 0 {
		t.Fatal("no .btn elements found in templates — the check is not running")
	}
}

// SPEC v3.11 #37 — the centring constraints must stay in the stylesheet.
func TestButtonCentringRules(t *testing.T) {
	css := readStatic(t, "css/app.css")
	for _, needle := range []string{
		"padding-inline-start: var(--btn-pad-inline",
		"padding-inline-end: var(--btn-pad-inline",
		".btn > *, .link-btn > * { margin-inline: 0; flex: 0 0 auto; text-indent: 0; }",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("app.css is missing the button centring rule %q", needle)
		}
	}
}

// SPEC v3.12 #39 — a dangling sprite reference must be removed from layout.
func TestMissingIconIsHidden(t *testing.T) {
	css := readStatic(t, "css/app.css")
	if !strings.Contains(css, ".icon.is-missing") {
		t.Error("app.css must hide svg.is-missing / .icon.is-missing")
	}
}

// SPEC v3.12 #40 + v3.13 #43 + v3.16 #46 — shell guarantees.
func TestShellHasNoSearchPageAndNoRailAccountEntry(t *testing.T) {
	tfs := web.Templates()
	if _, err := fs.Stat(tfs, "search.html"); err == nil {
		t.Error("the standalone search page template must be gone (v3.12)")
	}
	layout := readTemplate(t, "layout.html")
	for _, banned := range []string{
		"rail__bottom", "rail__avatar", "data-open-avatar-menu", `href="/search"`,
		// v3.16 #46: no search box and no search button in the topbar at all.
		"data-search-form", "data-search-input", "data-mobile-search", "topbar__search", "topbar__search-toggle",
	} {
		if strings.Contains(layout, banned) {
			t.Errorf("layout.html still contains %q", banned)
		}
	}
	home := readTemplate(t, "home.html")
	for _, needle := range []string{"data-tag-bar", "data-tag-row", "filter-status", "清除筛选"} {
		if !strings.Contains(home, needle) {
			t.Errorf("home.html is missing %q (v3.12 home filter)", needle)
		}
	}
	// v3.16 #46 / v3.17 #46: the single search entry lives in the home filter bar.
	for _, needle := range []string{"data-filter-bar", `action="/" method="get" role="search"`, "data-search-form", "data-search-input"} {
		if !strings.Contains(home, needle) {
			t.Errorf("home.html is missing the filter-bar search entry %q", needle)
		}
	}
	// v3.17 #50 — one 44px row: search pill | divider | chips | 更多标签.
	for _, needle := range []string{"data-search-wrap", "data-search-open", "search-pill", "filter-bar__divider", "data-tag-expand", "更多标签"} {
		if !strings.Contains(home, needle) {
			t.Errorf("home.html is missing the v3.17 filter-row piece %q", needle)
		}
	}
	if strings.Contains(home, "search--home") || strings.Contains(home, "search__submit") {
		t.Error("home.html still renders the removed full-width search box (v3.17 #50)")
	}
	if n := strings.Count(home, "全部标签"); n != 0 {
		t.Errorf("home.html must not contain 「全部标签」, found %d (v3.17 #50)", n)
	}
}

func readTemplate(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(web.Templates(), name)
	if err != nil {
		t.Fatalf("read template %s: %v", name, err)
	}
	return string(b)
}

func readStatic(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(web.Static(), name)
	if err != nil {
		t.Fatalf("read static %s: %v", name, err)
	}
	return string(b)
}
