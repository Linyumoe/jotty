package server

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/web"
)

// v0.21.0 — batch 2 (equivalent structure refactor). Guards that the JS chunks
// stay split in load order, that shared template fragments live in partials,
// and that the duplicated CSS rules collapsed in this batch do not come back.
func TestV0205AppChunksAreSplit(t *testing.T) {
	raw, err := fs.ReadFile(web.Static(), "js/app.js")
	if err != nil {
		t.Fatalf("read js/app.js: %v", err)
	}
	entry := string(raw)
	if n := strings.Count(entry, "'use strict';"); n != 1 {
		t.Errorf("app.js entry must keep a single 'use strict'; got %d", n)
	}
	for _, marker := range []string{
		"function initTheme",
		"function persistReaction",
		"function handlePickReaction",
		"function initLightbox",
		"function initPages",
	} {
		if strings.Contains(entry, marker) {
			t.Errorf("app.js entry should not own %q anymore; it lives in a feature chunk", marker)
		}
	}
	totalLines := 0
	seen := map[string]bool{}
	for _, part := range appJSParts {
		if seen[part] {
			t.Errorf("duplicate chunk in appJSParts: %s", part)
		}
		seen[part] = true
		data, err := fs.ReadFile(web.Static(), part)
		if err != nil {
			t.Fatalf("read chunk %s: %v", part, err)
		}
		body := string(data)
		if strings.Count(body, "'use strict';") != 1 {
			t.Errorf("%s must carry its own 'use strict';", part)
		}
		totalLines += strings.Count(body, "\n")
	}
	if len(appJSParts) != 8 {
		t.Errorf("expected 8 app chunks, got %d", len(appJSParts))
	}
	if totalLines < 3000 {
		t.Errorf("split app chunks look truncated: %d lines total", totalLines)
	}
	// The layout must include every chunk in the same order as appJSParts.
	layout := readTemplate(t, "layout.html")
	prev := -1
	for _, part := range appJSParts {
		tag := `<script defer src="{{asset "` + part + `"}}"></script>`
		idx := strings.Index(layout, tag)
		if idx < 0 {
			t.Fatalf("layout.html missing chunk tag for %s", part)
		}
		if idx <= prev {
			t.Fatalf("layout.html loads %s out of order", part)
		}
		prev = idx
	}
}

func TestV0205TemplatePartialsWired(t *testing.T) {
	csrf := readTemplate(t, "partials/csrf.html")
	if !strings.Contains(csrf, `define "csrf_field"`) || !strings.Contains(csrf, `name="_csrf"`) {
		t.Fatalf("partials/csrf.html must define csrf_field with the hidden input")
	}
	flash := readTemplate(t, "partials/flash.html")
	for _, want := range []string{`define "flash_success"`, `form-alert--`, `FlashKind`, `{{.Flash}}`} {
		if !strings.Contains(flash, want) {
			t.Fatalf("partials/flash.html missing %q", want)
		}
	}
	for _, page := range []string{
		"admin_appearance.html",
		"admin_dashboard.html",
		"admin_export.html",
		"admin_members.html",
		"admin_notes.html",
		"admin_recycle.html",
		"admin_site.html",
		"admin_storage.html",
		"admin_system.html",
		"admin_titles.html",
		"recycle.html",
	} {
		body := readTemplate(t, page)
		if !strings.Contains(body, `{{template "flash_success" .}}`) {
			t.Errorf("%s should render flash via the shared partial", page)
		}
		if strings.Contains(body, `form-alert form-alert--success" role="status"`) {
			t.Errorf("%s still inlines the success flash markup", page)
		}
	}
	pages, err := fs.Glob(web.Static(), "templates/*.html")
	if err != nil {
		t.Fatalf("glob templates: %v", err)
	}
	for _, path := range pages {
		data, err := fs.ReadFile(web.Static(), path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if strings.Contains(string(data), `name="_csrf"`) {
			t.Errorf("%s still inlines the CSRF hidden input; use the csrf_field partial", path)
		}
	}
}

func TestV0205NoExactDuplicateCSSRules(t *testing.T) {
	css := readStatic(t, "css/app.css")
	if n := strings.Count(css, "[data-pjax-leaving] { pointer-events: none; }"); n != 1 {
		t.Errorf("[data-pjax-leaving] base rule should appear once, got %d", n)
	}
	if n := strings.Count(css, ".sidebar.is-open { transform: translateX(0); }"); n != 1 {
		t.Errorf(".sidebar.is-open transform rule should appear once, got %d", n)
	}
	if n := strings.Count(css, ".editor__bar-mid { display: none; }"); n != 1 {
		t.Errorf(".editor__bar-mid display:none rule should appear once, got %d", n)
	}
	// v3.22 removed the topbar avatar chip; its CSS was cleaned up with the
	// dead topbar/discover/search-page rules, so no .avatar-chip rule should linger.
	if strings.Contains(css, ".avatar-chip") {
		t.Error("legacy .avatar-chip rules should be gone after the v3.22 topbar removal")
	}
}
