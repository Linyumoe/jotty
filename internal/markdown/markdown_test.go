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

// v3.37 — every fenced / indented code block is wrapped with a sizing box and
// a top-right copy button; inline code stays untouched and code text remains
// escaped.
func TestRenderCodeBlocksWrapWithCopyButton(t *testing.T) {
	out := Default().Render("```go\nfmt.Println(\"hi\")\n```\n\n    indented\n\n`inline`")
	if got := strings.Count(out, `<div class="code-block">`); got != 2 {
		t.Fatalf("expected 2 wrapped code blocks, got %d:\n%s", got, out)
	}
	for _, want := range []string{
		`data-copy-code`,
		`aria-label="复制代码"`,
		`title="复制代码"`,
		`#i-copy`,
		`#i-check`,
		`<pre><code class="language-go">`,
		`<pre><code>indented` + "\n</code></pre></div>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, `<div class="code-block"><button`) == false {
		t.Errorf("copy button must sit inside the code-block wrapper:\n%s", out)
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
	if strings.Contains(PlainText(xss), "复制") {
		t.Errorf("PlainText leaked button label: %q", PlainText(xss))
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
