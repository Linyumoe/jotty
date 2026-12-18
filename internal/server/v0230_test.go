package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/store"
)

// v0.23.0 — external link brand logos rendered by the shared Markdown pipeline
// in cards, detail pages and the editor preview, while RSS stays text-only.
func TestV0230ExternalLinkLogosRender(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	ctx := context.Background()

	resp, data := m2JSONPost(t, owner, base+"/memo/new", map[string]any{
		"content":    "看 [GitHub](https://github.com) 和 [示例](https://example.com) 与 [B站](https://www.bilibili.com/video/1)",
		"visibility": "public",
	}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("create link note = %d %v", resp.StatusCode, data)
	}
	id := int64(data["id"].(float64))
	m, err := store.GetMemoByID(ctx, app.DB(), id)
	if err != nil {
		t.Fatalf("GetMemoByID: %v", err)
	}

	// Timeline card: two known logos before the link text, none for example.com.
	_, home := getPage(t, owner, base+"/")
	card := v020CardByID(t, home, id)
	m5Want(t, "card with links", card,
		`link-logo link-logo--github link-logo--tile`,
		`fill="#181717"`,
		`link-logo link-logo--bilibili`,
		`fill="#00A1D6"`,
		`</svg>GitHub</a>`,
	)
	if n := strings.Count(card, `class="link-logo`); n != 2 {
		t.Errorf("card logo count = %d, want 2", n)
	}
	if i := strings.Index(card, `href="https://example.com"`); i >= 0 {
		seg := card[i:]
		if j := strings.Index(seg, "</a>"); j >= 0 {
			seg = seg[:j]
		}
		if strings.Contains(seg, "link-logo") {
			t.Errorf("unknown domain got a logo in card: %s", seg)
		}
	} else {
		t.Errorf("example.com link missing from card")
	}

	// Detail page uses the same renderer.
	_, detail := getPage(t, owner, base+"/m/"+int64Str(id))
	m5Want(t, "detail links", detail, `link-logo--github`, `link-logo--bilibili`)

	// Editor preview endpoint returns the same HTML fragment.
	presp, pdata := m2JSONPost(t, owner, base+"/api/preview", map[string]any{
		"content": "[GitHub](https://github.com) [未知](https://example.com)",
	}, csrf)
	if presp.StatusCode != http.StatusOK {
		t.Fatalf("preview = %d %v", presp.StatusCode, pdata)
	}
	htmlStr, _ := pdata["html"].(string)
	m5Want(t, "preview", htmlStr, `link-logo--github`, `</svg>GitHub</a>`)
	if n := strings.Count(htmlStr, `class="link-logo`); n != 1 {
		t.Errorf("preview logo count = %d, want 1: %s", n, htmlStr)
	}

	// RSS/Atom stays plain text: no SVG/logo markup in the feed.
	fresp, feed := getPage(t, owner, base+"/feed.xml")
	if fresp.StatusCode != http.StatusOK {
		t.Fatalf("feed status = %d", fresp.StatusCode)
	}
	m5NotWant(t, "feed.xml", feed, "link-logo", "<svg")
	if !strings.Contains(feed, "GitHub") || !strings.Contains(feed, "B站") {
		t.Errorf("feed lost link text: %s", feed)
	}
	_ = m
}

// Static guards for scheme A tag popover and the publish-button label fix.
func TestV0230TagPopoverAndPublishFixWiring(t *testing.T) {
	editor := readTemplate(t, "partials/editor.html")
	m5Want(t, "editor.html", editor,
		`class="editor__bar-left"`,
		`data-tag-toggle aria-haspopup="dialog" aria-expanded="false" aria-label="标签" title="标签"`,
		`data-tag-count hidden`,
		`class="tag-pop" data-tag-pop role="dialog" aria-label="编辑标签" hidden`,
		`class="editor__tag-list" data-tag-list`,
		`data-tag-input maxlength="31" placeholder="输入标签，按 Enter 或逗号添加…"`,
		`class="tag-suggest" data-tag-suggest hidden role="listbox"`,
	)
	// The old full-width tags row below the textarea must be gone.
	m5NotWant(t, "editor.html", editor, `class="editor__tags"`, `class="editor__tags-icon"`, "支持 Markdown 与 #标签")
	// Tag popover lives inside the bottom bar, after the image button.
	barIdx := strings.Index(editor, `class="editor__bar-left"`)
	imgIdx := -1
	tagIdx := -1
	if barIdx >= 0 {
		rest := editor[barIdx:]
		if i := strings.Index(rest, `data-editor-image`); i >= 0 {
			imgIdx = barIdx + i
		}
		if i := strings.Index(rest, `data-editor-tags`); i >= 0 {
			tagIdx = barIdx + i
		}
	}
	if barIdx < 0 || imgIdx < barIdx || tagIdx < imgIdx {
		t.Errorf("tag button must sit in editor__bar-left after the image button (bar=%d img=%d tag=%d)", barIdx, imgIdx, tagIdx)
	}

	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css", css,
		".editor__tag-wrap { position: relative;",
		".editor__tag-count {",
		".tag-pop {",
		".tag-pop .tag-suggest",
		".link-logo {",
		".link-logo--tile {",
		"white-space: nowrap; }",
	)
	m5NotWant(t, "app.css", css, ".editor__tags {", ".editor__tags-icon")

	app := readStatic(t, "js/app.js")
	m5Want(t, "app.js", app, "btn.childNodes", "btn.querySelector(':scope > .ripple')")
	ed := readStatic(t, "js/app-editor.js")
	m5Want(t, "js/app-editor.js", ed,
		"function setTagPopOpen",
		"function positionTagPop",
		"function closeTagPop",
		"function closeTagPops",
		"if (open) closeTagPops(editor)",
		"setTagPopOpen(editor, pop.hidden)",
		"if (!target.closest('[data-editor-tags]')) closeTagPop(editor)",
		"closeTagPops(null)",
		"data-tag-toggle",
	)
	m5NotWant(t, "js/app-editor.js", ed, "function updateTagSuggest", "function insertTag", "data-tag-insert", "tagInsert")
}
