package server

import (
	"strings"
	"testing"
)

// v0.23.1 — external link logos keep a small gap from the text before them,
// and the mobile bottom-right write-note FAB is removed entirely.
func TestV0231LinkLogoGapAndMobileFabRemoved(t *testing.T) {
	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css", css,
		"margin: 0 0.32em 0 0.3em;",
		".fab--top { bottom: max(18px, env(safe-area-inset-bottom)); right: 16px;",
	)
	m5NotWant(t, "app.css", css,
		".fab--editor",
		"max(74px",
		"env(safe-area-inset-bottom) + 66px",
	)
	if n := strings.Count(css, ".fab--top { bottom: max(18px, env(safe-area-inset-bottom)); right: 16px;"); n < 2 {
		t.Errorf("mobile .fab--top bottom rule count = %d, want >= 2 (both <=599px blocks)", n)
	}

	layout := readTemplate(t, "layout.html")
	m5NotWant(t, "layout.html", layout,
		`data-fab-editor`,
		`fab--editor`,
	)
	m5Want(t, "layout.html", layout, `data-back-to-top`)

	boot := readStatic(t, "js/app-boot.js")
	m5NotWant(t, "js/app-boot.js", boot,
		"data-fab-editor",
		"fabEditor",
	)
}
