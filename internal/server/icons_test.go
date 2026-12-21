package server

import (
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/web"
)

var (
	tplIconCallRe = regexp.MustCompile(`\{\{-?\s*icon\s+"([A-Za-z0-9_]+)"`)
	hrefIconRe    = regexp.MustCompile(`#i-([A-Za-z0-9_]+)`)
	jsIconCallRe  = regexp.MustCompile(`svgIcon\(\s*['"]([A-Za-z0-9_]+)['"]`)
)

// SPEC v3.12 #39: a template or script may only reference symbols that the
// sprite really defines — a missing symbol silently occupies layout space and
// pushes button labels off-center.
func TestIconSymbolsAreDefined(t *testing.T) {
	defined := IconSymbols()
	if len(defined) == 0 {
		t.Fatal("no sprite symbols found in partials/icons.html")
	}

	var missing []string
	seen := map[string]bool{}
	check := func(source, name string) {
		key := source + " -> #i-" + name
		if seen[key] {
			return
		}
		seen[key] = true
		if !defined[name] {
			missing = append(missing, key)
		}
	}

	tfs := web.Templates()
	_ = fs.WalkDir(tfs, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return nil
		}
		b, err := fs.ReadFile(tfs, p)
		if err != nil {
			return nil
		}
		src := string(b)
		for _, m := range tplIconCallRe.FindAllStringSubmatch(src, -1) {
			check("templates/"+p, m[1])
		}
		for _, m := range hrefIconRe.FindAllStringSubmatch(src, -1) {
			check("templates/"+p, m[1])
		}
		return nil
	})

	sfs := web.Static()
	_ = fs.WalkDir(sfs, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".js") {
			return nil
		}
		b, err := fs.ReadFile(sfs, p)
		if err != nil {
			return nil
		}
		src := string(b)
		for _, m := range jsIconCallRe.FindAllStringSubmatch(src, -1) {
			check("static/"+p, m[1])
		}
		for _, m := range hrefIconRe.FindAllStringSubmatch(src, -1) {
			check("static/"+p, m[1])
		}
		return nil
	})

	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("icon symbols referenced but not defined in the sprite:\n  %s", strings.Join(missing, "\n  "))
	}
}

// The sprite must not declare the same symbol twice (duplicate ids make the
// second definition win and hide the first one).
func TestIconSymbolsAreUnique(t *testing.T) {
	b, err := fs.ReadFile(web.Templates(), "partials/icons.html")
	if err != nil {
		t.Fatalf("read sprite: %v", err)
	}
	seen := map[string]int{}
	for _, m := range iconSymbolRe.FindAllStringSubmatch(string(b), -1) {
		seen[m[1]]++
	}
	for name, n := range seen {
		if n > 1 {
			t.Errorf("symbol #i-%s defined %d times", name, n)
		}
	}
}

// The icon helper must emit nothing at all for an unknown symbol.
func TestIconHTMLSkipsUnknownSymbols(t *testing.T) {
	if got := string(iconHTML("add", "icon--sm")); !strings.Contains(got, `#i-add`) {
		t.Fatalf("known symbol should render, got %q", got)
	}
	if got := string(iconHTML("definitely_not_a_symbol")); got != "" {
		t.Fatalf("unknown symbol must render nothing, got %q", got)
	}
}
