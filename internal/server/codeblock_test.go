package server

import (
	"net/http"
	"strings"
	"testing"
)

// Code blocks show their fence language at the top-left, keep the copy button
// at the top-right of a dedicated header row, and render highlighted code
// underneath (preview endpoint integration).
func TestCodeBlockPreviewHeaderAndHighlighting(t *testing.T) {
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
