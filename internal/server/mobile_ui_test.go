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

// TestMobileTapHighlightCompactMenusAndCodeCopy guards the v3.37 pass:
//   - system tap highlight is disabled globally (it painted a square around
//     the add-reaction button); round reaction controls get a round focus ring;
//   - the identity menu and visibility menu are narrower on phones;
//   - code blocks shrink to their content and carry a top-right copy button.
func TestMobileTapHighlightCompactMenusAndCodeCopy(t *testing.T) {
	css := readStatic(t, "css/app.css")

	// Global tap highlight off.
	htmlIdx := strings.Index(css, "html {")
	if htmlIdx < 0 {
		t.Fatal("app.css: html rule not found")
	}
	htmlBlock := css[htmlIdx:]
	if end := strings.Index(htmlBlock, "}"); end >= 0 {
		htmlBlock = htmlBlock[:end]
	}
	m5Want(t, "app.css html", htmlBlock, "-webkit-tap-highlight-color: transparent")

	// Add-reaction button: no highlight + round focus ring + active press.
	addIdx := strings.Index(css, ".reaction-add {")
	if addIdx < 0 {
		t.Fatal("app.css: .reaction-add rule not found")
	}
	addBlock := css[addIdx:]
	if end := strings.Index(addBlock, "}"); end >= 0 {
		addBlock = addBlock[:end]
	}
	m5Want(t, "app.css .reaction-add", addBlock,
		"-webkit-tap-highlight-color: transparent",
		"border-radius: var(--r-full)",
	)
	m5Want(t, "app.css", css,
		".reaction-add:active { transform: scale(0.92); }",
		".reaction-pill:focus-visible, .reaction-add:focus-visible, .reaction-picker__item:focus-visible {",
		"-webkit-tap-highlight-color: transparent;",
	)

	// Compact overlay widths.
	m5Want(t, "app.css", css,
		".avatar-menu__panel {\n  width: min(100vw - 24px, 272px);",
		".avatar-menu__panel { width: min(252px, calc(100vw - 24px)); }",
		"width: min(212px, calc(100vw - 32px));",
	)

	// Code blocks: shrink-to-fit wrapper, header row (language top-left, copy
	// top-right) and highlighted code underneath (v3.39).
	m5Want(t, "app.css", css,
		".markdown-body .code-block { position: relative; width: fit-content; max-width: 100%; min-width: 44px;",
		".markdown-body .code-block__head {",
		".markdown-body .code-block__lang { display: inline-flex; align-items: center; gap: 6px; min-height: 28px; }",
		".markdown-body .code-block pre { margin: 0; padding: 0 13px;",
		".markdown-body .code-block__copy {",
		"flex: none; margin-left: auto; width: 28px; height: 28px;",
		".markdown-body .code-block__copy.is-copied .code-block__icon-copy { display: none; }",
		".markdown-body .tok-kw { color: var(--code-kw); }",
		"--code-kw: #d9c8ff;",
	)

	js := readStatic(t, "js/app-notes.js")
	m5Want(t, "js/app-notes.js", js,
		"target.closest('[data-copy-code]')",
		"block.querySelector('pre code')",
		"codeCopyEl.classList.add('is-copied')",
		"toast('代码已复制', 'success', 2000)",
		"toast('复制失败，请手动选择代码复制', 'error')",
	)
}
