package server

import (
	"net/http"
	"strings"
	"testing"
)

// v3.39 — code blocks show their fence language at the top-left, keep the copy
// button at the top-right of a dedicated header row, and render highlighted
// code underneath. These guards keep the markup, styles and preview endpoint
// aligned.
func TestV039CodeBlockHeaderAndHighlighting(t *testing.T) {
	css := readStatic(t, "css/app.css")
	for _, needle := range []string{
		".markdown-body .code-block { position: relative; width: fit-content; max-width: 100%; min-width: 44px;",
		".markdown-body .code-block__head {",
		"display: flex; align-items: center; gap: 8px; padding: 5px 6px 1px 13px;",
		".markdown-body .code-block__lang { display: inline-flex; align-items: center; gap: 6px; min-height: 28px; }",
		".markdown-body .code-block__lang-dot {",
		".markdown-body .code-block__body { padding: 0 0 11px; }",
		".markdown-body .code-block pre { margin: 0; padding: 0 13px;",
		".markdown-body .code-block__copy {\n  flex: none; margin-left: auto; width: 28px; height: 28px;",
		".markdown-body .tok-kw { color: var(--code-kw); }",
		".markdown-body .tok-str, .markdown-body .tok-ins { color: var(--code-str); }",
		".markdown-body .tok-num { color: var(--code-num); }",
		".markdown-body .tok-com { color: var(--code-com); font-style: italic; }",
		".markdown-body .tok-fn { color: var(--code-fn); }",
		".markdown-body .tok-attr, .markdown-body .tok-tag { color: var(--code-attr); }",
		".markdown-body .tok-del { color: var(--md-error); }",
		"  --code-kw: #6a3fc0;",
		"  --code-kw: #d9c8ff;",
		".markdown-body .code-block__copy { width: 32px; height: 32px; }",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("app.css missing %q", needle)
		}
	}
	if strings.Contains(css, "padding: 36px 14px 10px 13px") {
		t.Error("app.css still reserves the old top strip for the copy button")
	}

	// Copy still reads the code text (textContent ignores highlight spans).
	notesJS := readStatic(t, "js/app-notes.js")
	for _, needle := range []string{"block.querySelector('pre code')", "copyText(codeEl.textContent || '')"} {
		if !strings.Contains(notesJS, needle) {
			t.Errorf("app-notes.js missing %q", needle)
		}
	}

	_, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	content := "```js\nconst n = 42; // note\n```\n\n```\nplain <b>x</b>\n```"
	resp, data := m2JSONPost(t, owner, base+"/api/preview", map[string]any{"content": content}, csrf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview status = %d", resp.StatusCode)
	}
	html, _ := data["html"].(string)
	for _, want := range []string{
		`<div class="code-block has-lang">`,
		`<div class="code-block__head">`,
		`<span class="code-block__lang"><span class="code-block__lang-dot"></span><span>JS</span></span>`,
		`<div class="code-block__body"><pre><code class="language-js">`,
		`<span class="tok-kw">const</span>`,
		`<span class="tok-num">42</span>`,
		`<span class="tok-com">// note</span>`,
		`<div class="code-block"><div class="code-block__head"><button type="button" class="code-block__copy"`,
		`<pre><code>plain &lt;b&gt;x&lt;/b&gt;`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview HTML missing %q:\n%s", want, html)
		}
	}
	// Header order: language label, copy button, then the code body.
	headIdx := strings.Index(html, `<div class="code-block__head">`)
	labelIdx := strings.Index(html, `code-block__lang`)
	btnIdx := strings.Index(html, `class="code-block__copy"`)
	bodyIdx := strings.Index(html, `<div class="code-block__body">`)
	if !(headIdx >= 0 && labelIdx > headIdx && btnIdx > labelIdx && btnIdx < bodyIdx) {
		t.Errorf("code-block header order wrong:\n%s", html)
	}
	if strings.Contains(html, "<b>x") {
		t.Error("plain fence leaked raw markup")
	}
}
