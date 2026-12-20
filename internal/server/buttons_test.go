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
	// v3.18–v3.21: search / tags / date live in the shell-level sidebar; the
	// home content area keeps only the lightweight status capsule.
	side := readTemplate(t, "partials/sidebar.html")
	for _, needle := range []string{"data-sidebar-search", "data-sidebar-input", "data-sidebar-chip", "data-sidebar-day", "sidebar-cal__grid", "side-chip__count"} {
		if !strings.Contains(side, needle) {
			t.Errorf("sidebar.html is missing %q (v3.18–v3.21)", needle)
		}
	}
	home := readTemplate(t, "home.html")
	for _, needle := range []string{"filter-status", "清除筛选"} {
		if !strings.Contains(home, needle) {
			t.Errorf("home.html is missing %q (v3.18 filter-status)", needle)
		}
	}
	for _, banned := range []string{"data-filter-bar", "data-tag-bar", "search-pill", "data-search-form"} {
		if strings.Contains(home, banned) {
			t.Errorf("home.html still contains the obsolete v3.17 filter control %q", banned)
		}
	}
	if n := strings.Count(home, "全部标签"); n != 0 {
		t.Errorf("home.html must not contain 「全部标签」, found %d", n)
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

// appJSParts lists the ordered deferred classic scripts that make up the
// front-end app (v0.21.0 split). Static tests read js/app.js as the
// concatenation of these files in load order, matching browser execution.
var appJSParts = []string{
	"js/app.js",
	"js/app-theme.js",
	"js/app-shell.js",
	"js/app-editor.js",
	"js/app-editor-format.js",
	"js/app-editor-card.js",
	"js/app-editor-images.js",
	"js/app-editor-events.js",
	"js/app-notes.js",
	"js/app-reactions.js",
	"js/app-dialogs.js",
	"js/app-lightbox.js",
	"js/app-pages.js",
	"js/app-pages-admin.js",
	"js/app-pages-tools.js",
	"js/app-boot.js",
}

func readStatic(t *testing.T, name string) string {
	t.Helper()
	if name == "js/app.js" {
		var b strings.Builder
		for _, p := range appJSParts {
			data, err := fs.ReadFile(web.Static(), p)
			if err != nil {
				t.Fatalf("read static %s: %v", p, err)
			}
			b.Write(data)
			b.WriteString("\n")
		}
		return b.String()
	}
	b, err := fs.ReadFile(web.Static(), name)
	if err != nil {
		t.Fatalf("read static %s: %v", name, err)
	}
	return string(b)
}
