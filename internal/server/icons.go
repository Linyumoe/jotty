package server

import (
	"html/template"
	"io/fs"
	"regexp"
	"strings"
	"sync"

	"github.com/Linyumoe/jotty/web"
)

// SPEC v3.12 #39 — every `<use href="#i-…">` a template emits must resolve to a
// symbol that actually exists in the sprite. A missing symbol still lays out
// as an .icon box and pushes the label off-centre (the real cause of the
// 「新建头衔」 button being off-centre), so the icon helper refuses to emit an
// <svg> for an unknown symbol and IconSymbols() backs a CI test.

var (
	iconSymbolsOnce sync.Once
	iconSymbols     map[string]bool
)

var iconSymbolRe = regexp.MustCompile(`id="i-([A-Za-z0-9_]+)"`)

// IconSymbols returns every sprite symbol name defined in partials/icons.html.
func IconSymbols() map[string]bool {
	iconSymbolsOnce.Do(func() {
		iconSymbols = map[string]bool{}
		b, err := fs.ReadFile(web.Templates(), "partials/icons.html")
		if err != nil {
			return
		}
		for _, m := range iconSymbolRe.FindAllStringSubmatch(string(b), -1) {
			iconSymbols[m[1]] = true
		}
	})
	return iconSymbols
}

// HasIcon reports whether the sprite defines #i-<name>.
func HasIcon(name string) bool { return IconSymbols()[name] }

// iconHTML renders one sprite reference. Unknown symbols render as nothing at
// all (never a transparent / zero-width placeholder).
func iconHTML(name string, classes ...string) template.HTML {
	if !HasIcon(name) {
		return template.HTML("")
	}
	cls := "icon"
	if len(classes) > 0 {
		var parts []string
		for _, c := range classes {
			if c = strings.TrimSpace(c); c != "" {
				parts = append(parts, c)
			}
		}
		if len(parts) > 0 {
			cls += " " + strings.Join(parts, " ")
		}
	}
	return template.HTML(`<svg class="` + cls + `" aria-hidden="true" focusable="false"><use href="#i-` + name + `"></use></svg>`)
}
