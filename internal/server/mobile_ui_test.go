package server

import (
	"strings"
	"testing"
)

// TestMobileReactionRippleAndVisMenu guards the two mobile UI fixes:
//  1. reaction pills animate themselves and no longer spawn the expanding
//     ripple blob that spilled outside the capsule on phones;
//  2. the editor visibility menu is clamped inside the viewport on narrow
//     screens (and re-clamped on resize).
func TestMobileReactionRippleAndVisMenu(t *testing.T) {
	app := readStatic(t, "js/app.js")
	rippleLine := ""
	for _, line := range strings.Split(app, "\n") {
		if strings.Contains(line, "const RIPPLE_SELECTOR =") {
			rippleLine = line
			break
		}
	}
	if rippleLine == "" {
		t.Fatal("app.js: RIPPLE_SELECTOR not found")
	}
	if strings.Contains(rippleLine, ".reaction-pill") {
		t.Errorf("RIPPLE_SELECTOR must not include .reaction-pill: %s", rippleLine)
	}
	m5Want(t, "app.js RIPPLE_SELECTOR", rippleLine, ".btn", ".fab", ".menu__item")

	css := readStatic(t, "css/app.css")
	idx := strings.Index(css, ".reaction-pill {")
	if idx < 0 {
		t.Fatal("app.css: .reaction-pill rule not found")
	}
	block := css[idx:]
	if end := strings.Index(block, "}"); end >= 0 {
		block = block[:end]
	}
	m5Want(t, "app.css .reaction-pill", block,
		"overflow: hidden",
		"-webkit-tap-highlight-color: transparent",
	)

	ed := readStatic(t, "js/app-editor.js")
	m5Want(t, "js/app-editor.js", ed,
		"function positionVisMenu(editor)",
		"const width = menu.offsetWidth",
		"if (willOpen) positionVisMenu(editor);",
		"$$('[data-vis-menu]').forEach((menu) => {",
		"if (editor) positionVisMenu(editor);",
	)
}
