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
