package markdown

import (
	"strings"
	"testing"
)

func TestRenderBasicsAndExtensions(t *testing.T) {
	r := Default()
	out := r.Render("**加粗** *斜体* ~~删除~~ ^上标^ ~下标~ `code`")
	for _, want := range []string{"<strong>加粗</strong>", "<em>斜体</em>", "<del>删除</del>", "<sup>上标</sup>", "<sub>下标</sub>", "<code>code</code>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	out = r.Render("## 标题\n\n> 引用\n\n- [ ] 任务\n\n| A | B |\n| - | - |\n| 1 | 2 |")
	for _, want := range []string{"<h2", "标题</h2>", "<blockquote>", "<input", "type=\"checkbox\"", "<table>", "<td>1</td>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderSanitizesXSS(t *testing.T) {
	r := Default()
	cases := []string{
		"<script>alert(1)</script>",
		"<img src=x onerror=alert(1)>",
		"[click](javascript:alert(1))",
		"[click](JaVaScRiPt:alert(1))",
		"<a href=\"javascript:alert(1)\">x</a>",
		"<svg onload=alert(1)>",
		"<iframe src=\"https://evil.example\"></iframe>",
		"<div onclick=\"alert(1)\">hi</div>",
	}
	for _, c := range cases {
		out := strings.ToLower(r.Render(c))
		for _, bad := range []string{"<script", "onerror", "onclick", "onload", "javascript:", "<iframe", "<svg", "<img"} {
			if strings.Contains(out, bad) {
				t.Errorf("XSS payload %q produced dangerous output (%s): %s", c, bad, out)
			}
		}
	}
}

func TestRenderExternalLinksAreHardened(t *testing.T) {
	out := Default().Render("[example](https://example.com/a)")
	if !strings.Contains(out, `target="_blank"`) || !strings.Contains(out, `rel="noopener noreferrer"`) {
		t.Fatalf("external link missing hardening: %s", out)
	}
	// Raw HTML is escaped, not passed through.
	out = Default().Render("<b>raw</b>")
	if strings.Contains(out, "<b>") {
		t.Fatalf("raw HTML was not neutralized: %s", out)
	}
}

// v3.39 — every fenced / indented code block is wrapped with a sizing box, a
// header row (fence language top-left, copy button top-right, v3.39) and
// highlighted code underneath; inline code stays untouched and code text
// remains escaped.
func TestRenderCodeBlocksWrapWithCopyButton(t *testing.T) {
	out := Default().Render("```go\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n```\n\n    indented\n\n`inline`")
	blocks := strings.Count(out, `<div class="code-block">`) + strings.Count(out, `<div class="code-block has-lang">`)
	if blocks != 2 {
		t.Fatalf("expected 2 wrapped code blocks, got %d:\n%s", blocks, out)
	}
	for _, want := range []string{
		`<div class="code-block has-lang">`,
		`<div class="code-block__head">`,
		`<span class="code-block__lang"><span class="code-block__lang-dot"></span><span>GO</span></span>`,
		`data-copy-code`,
		`aria-label="复制代码"`,
		`title="复制代码"`,
		`#i-copy`,
		`#i-check`,
		`<div class="code-block__body"><pre><code class="language-go">`,
		`<span class="tok-kw">func</span>`,
		`<span class="tok-fn">main</span>()`,
		`<span class="tok-fn">Println</span>`,
		`<span class="tok-str">&#34;hi&#34;</span>`,
		`<pre><code>indented` + "\n</code></pre></div></div>",
		`<div class="code-block"><div class="code-block__head"><button type="button" class="code-block__copy"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	// Copy button lives in the header row, between the language label and the code.
	headIdx := strings.Index(out, `<div class="code-block__head">`)
	btnIdx := strings.Index(out, `class="code-block__copy"`)
	bodyIdx := strings.Index(out, `<div class="code-block__body">`)
	if !(headIdx >= 0 && btnIdx > headIdx && btnIdx < bodyIdx) {
		t.Errorf("copy button must sit inside code-block__head before the code body:\n%s", out)
	}
	if strings.Count(out, `class="code-block has-lang"`) != 1 {
		t.Errorf("only the language-tagged fence should carry has-lang:\n%s", out)
	}
	if !strings.Contains(out, "<code>inline</code>") {
		t.Errorf("inline code changed:\n%s", out)
	}
	if strings.Count(out, `<button type="button" class="code-block__copy"`) != 2 {
		t.Errorf("expected exactly one copy button per code block:\n%s", out)
	}

	// Code content stays escaped and a copy button never adds visible text to
	// plain-text extraction (RSS / search / excerpts).
	xss := Default().Render("```\n<script>alert(1)</script>\n```")
	if strings.Contains(xss, "<script") || !strings.Contains(xss, "&lt;script&gt;") {
		t.Errorf("code block escaping broken:\n%s", xss)
	}
	jsXSS := Default().Render("```js\nconst a = \"</script><img src=x onerror=alert(1)>\";\n```")
	if strings.Contains(jsXSS, "<script") || strings.Contains(jsXSS, "<img") || !strings.Contains(jsXSS, `class="tok-kw"`) {
		t.Errorf("highlighted code leaked raw markup:\n%s", jsXSS)
	}
	if strings.Contains(PlainText(xss), "复制") || strings.Contains(PlainText(jsXSS), "复制") {
		t.Errorf("PlainText leaked button label: %q / %q", PlainText(xss), PlainText(jsXSS))
	}
}

func TestPlainTextAndTags(t *testing.T) {
	htmlStr := Default().Render("你好 **世界** #标签")
	plain := PlainText(htmlStr)
	if plain != "你好 世界 #标签" {
		t.Errorf("PlainText = %q", plain)
	}
	tags := ExtractTags("第一条 #Jotty #日常 和 #jotty 以及 #中文标签，#标点")
	if len(tags) != 3 || tags[0] != "Jotty" || tags[1] != "日常" || tags[2] != "中文标签" {
		t.Errorf("ExtractTags = %v", tags)
	}
	if got := CountChars("你好a"); got != 3 {
		t.Errorf("CountChars = %d, want 3", got)
	}
}
