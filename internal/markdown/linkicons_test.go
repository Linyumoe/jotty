package markdown

import (
	"strings"
	"testing"
)

func TestLinkIconID(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"https://github.com/Linyumoe/jotty", "github"},
		{"https://www.github.com/", "github"},
		{"https://gist.github.com/someone/123", "github"},
		{"HTTPS://GitHub.COM:443/x", "github"},
		{"https://youtu.be/abc", "youtube"},
		{"https://www.youtube.com/watch?v=1", "youtube"},
		{"https://b23.tv/xyz", "bilibili"},
		{"https://www.bilibili.com/video/BV1", "bilibili"},
		{"https://mp.weixin.qq.com/s/abc", "wechat"},
		{"https://zhihu.com/question/1", "zhihu"},
		{"https://mail.google.com/mail/u/0", "google"},
		{"https://gmail.com", "gmail"},
		{"https://github.com.evil.example/", ""},
		{"https://evilgithub.com/", ""},
		{"https://example.com/", ""},
		{"https://gitlab.example.com/", ""},
		{"mailto:someone@github.com", ""},
		{"javascript:alert(1)//github.com", ""},
		{"/m/42", ""},
		{"//github.com/x", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := LinkIconID(c.url); got != c.want {
			t.Errorf("LinkIconID(%q) = %q, want %q", c.url, got, c.want)
		}
	}
}

func TestRenderLinkLogos(t *testing.T) {
	out := Default().Render("看 [GitHub](https://github.com) 和 [示例](https://example.com) 以及 [B站](https://www.bilibili.com/video/1)")
	if !strings.Contains(out, `<svg class="link-logo link-logo--github link-logo--tile" viewBox="0 0 24 24"`) {
		t.Errorf("GitHub logo missing/wrong class: %s", out)
	}
	if !strings.Contains(out, `fill="#181717"`) || !strings.Contains(out, `</svg>GitHub</a>`) {
		t.Errorf("GitHub logo colour or position wrong: %s", out)
	}
	if !strings.Contains(out, `<svg class="link-logo link-logo--bilibili"`) || !strings.Contains(out, `fill="#00A1D6"`) {
		t.Errorf("Bilibili logo missing/wrong colour: %s", out)
	}
	// Unknown domain: link stays plain (no logo injected).
	i := strings.Index(out, `href="https://example.com"`)
	if i < 0 {
		t.Fatalf("example link missing: %s", out)
	}
	seg := out[i:]
	if j := strings.Index(seg, "</a>"); j >= 0 {
		seg = seg[:j]
	}
	if strings.Contains(seg, "link-logo") || strings.Contains(seg, "<svg") {
		t.Errorf("unknown domain got a logo: %s", seg)
	}
	if n := strings.Count(out, `class="link-logo`); n != 2 {
		t.Errorf("logo count = %d, want 2: %s", n, out)
	}
	if !strings.Contains(out, `target="_blank" rel="noopener noreferrer"`) || !strings.Contains(out, `rel="noopener noreferrer"`) {
		t.Errorf("external link hardening missing: %s", out)
	}
}

func TestRenderLinkLogosTextAndSecurity(t *testing.T) {
	out := Default().Render("[GitHub](https://github.com)")
	if plain := PlainText(out); plain != "GitHub" {
		t.Errorf("PlainText = %q, want GitHub (logo must not add text)", plain)
	}
	// Inline SVG added after sanitization must not open an XSS hole.
	evil := Default().Render(`[<img src=x onerror=alert(1)>](https://github.com "t\" onmouseover=\"x")`)
	low := strings.ToLower(evil)
	for _, bad := range []string{"onerror", "<img", "<script"} {
		if strings.Contains(low, bad) {
			t.Errorf("XSS token %q survived: %s", bad, evil)
		}
	}
	// The quote in title must stay HTML-escaped so it cannot become an attribute.
	if strings.Contains(evil, `" onmouseover="`) {
		t.Errorf("title quote broke out into an attribute: %s", evil)
	}
	if !strings.Contains(evil, "link-logo--github") {
		t.Errorf("safe link lost its logo after sanitization: %s", evil)
	}
	// Raw HTML links are escaped, never given an icon.
	raw := Default().Render(`<a href="https://github.com">raw</a>`)
	if strings.Contains(raw, "link-logo") || strings.Contains(raw, "<a ") {
		t.Errorf("raw HTML link should stay escaped text: %s", raw)
	}
}
