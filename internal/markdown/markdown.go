// Package markdown provides the single safe Markdown render pipeline shared by
// demo content, the editor preview endpoint and (later) real notes.
package markdown

import (
	"bytes"
	"html"
	"regexp"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Renderer renders Markdown to sanitized HTML.
type Renderer struct {
	md  goldmark.Markdown
	pol *bluemonday.Policy
}

var (
	once     sync.Once
	instance *Renderer
)

// Default returns the shared renderer.
func Default() *Renderer {
	once.Do(func() {
		instance = newRenderer()
	})
	return instance
}

var (
	extLinkRe  = regexp.MustCompile(`<a href="(https?://[^"]*)"`)
	tagStripRe = regexp.MustCompile(`<[^>]+>`)
	// Fenced / indented code blocks emitted by goldmark as <pre><code>…</code></pre>.
	// Matched with (?s) so multi-line blocks are wrapped as a whole.
	codeBlockRe = regexp.MustCompile(`(?s)<pre><code([^>]*)>(.*?)</code></pre>`)
	// Fence language captured from goldmark's class="language-xxx" attribute.
	codeLangRe = regexp.MustCompile(`class="language-([a-zA-Z0-9_+#.-]+)"`)
)

// codeCopyButton is injected inside every rendered code block. It lives outside
// the sanitizer (the block is wrapped after bluemonday), so only our own static
// markup is added; the code text itself is untouched.
const codeCopyButton = `<button type="button" class="code-block__copy" data-copy-code aria-label="复制代码" title="复制代码">` +
	`<svg class="icon icon--sm code-block__icon-copy" aria-hidden="true" focusable="false"><use href="#i-copy"></use></svg>` +
	`<svg class="icon icon--sm code-block__icon-check" aria-hidden="true" focusable="false"><use href="#i-check"></use></svg>` +
	`</button>`

// wrapCodeBlocks gives every code block a sizing wrapper, a header row with the
// fence language at the top-left and the copy button at the top-right (v3.39),
// and syntax-highlighted code underneath. Indented / plain fences keep the same
// header (copy button only) without a language label.
func wrapCodeBlocks(in []byte) []byte {
	return codeBlockRe.ReplaceAllFunc(in, func(match []byte) []byte {
		sub := codeBlockRe.FindSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		lang := ""
		if m := codeLangRe.FindSubmatch(sub[1]); m != nil {
			lang = string(m[1])
		}
		raw := html.UnescapeString(string(sub[2]))
		label := codeLangLabel(lang)
		var b bytes.Buffer
		if label != "" {
			b.WriteString(`<div class="code-block has-lang">`)
		} else {
			b.WriteString(`<div class="code-block">`)
		}
		b.WriteString(`<div class="code-block__head">`)
		if label != "" {
			b.WriteString(`<span class="code-block__lang"><span class="code-block__lang-dot"></span><span>`)
			b.WriteString(html.EscapeString(label))
			b.WriteString(`</span></span>`)
		}
		b.WriteString(codeCopyButton)
		b.WriteString(`</div><div class="code-block__body"><pre><code`)
		if lang != "" {
			b.WriteString(` class="language-`)
			b.WriteString(lang)
			b.WriteString(`"`)
		}
		b.WriteString(`>`)
		b.WriteString(highlightCode(lang, raw))
		b.WriteString(`</code></pre></div></div>`)
		return b.Bytes()
	})
}

func newRenderer() *Renderer {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, supSubExtension{}),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	pol := bluemonday.NewPolicy()
	pol.AllowStandardURLs()
	pol.AllowElements(
		"p", "br", "hr", "blockquote", "pre", "code", "strong", "em", "del", "s",
		"h1", "h2", "h3", "h4", "h5", "h6",
		"ul", "ol", "li", "table", "thead", "tbody", "tr", "th", "td",
		"sup", "sub", "a", "input", "span",
	)
	pol.AllowAttrs("href", "title").OnElements("a")
	pol.AllowAttrs("type", "checked", "disabled").Matching(regexp.MustCompile(`^(checkbox|checked|disabled)?$`)).OnElements("input")
	pol.AllowAttrs("class").Matching(regexp.MustCompile(`^language-[a-zA-Z0-9_+#.-]+$`)).OnElements("code")
	pol.AllowAttrs("align").Matching(regexp.MustCompile(`^(left|right|center)$`)).OnElements("th", "td")
	pol.AllowAttrs("start").Matching(regexp.MustCompile(`^[0-9]{1,6}$`)).OnElements("ol")
	pol.RequireParseableURLs(true)
	pol.AllowRelativeURLs(false)
	return &Renderer{md: md, pol: pol}
}

// Render converts Markdown into sanitized HTML. Raw HTML in the source is never
// interpreted (goldmark's default is unsafe=false) and the output is additionally
// passed through a strict bluemonday allowlist.
func (r *Renderer) Render(src string) string {
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(src), &buf); err != nil {
		return "<p>" + html.EscapeString(src) + "</p>"
	}
	out := r.pol.SanitizeBytes(buf.Bytes())
	out = extLinkRe.ReplaceAll(out, []byte(`<a href="$1" target="_blank" rel="noopener noreferrer"`))
	out = injectLinkLogos(out)
	out = wrapCodeBlocks(out)
	return string(out)
}

// RenderTrusted renders and returns template-safe HTML. It is the same pipeline as Render.
func (r *Renderer) RenderHTML(src string) string { return r.Render(src) }

// PlainText strips tags from rendered HTML (for RSS, search text and excerpts).
func PlainText(renderedHTML string) string {
	s := tagStripRe.ReplaceAllString(renderedHTML, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

// CountChars counts Unicode code points (used for the 600-char fold heuristic).
func CountChars(s string) int { return len([]rune(s)) }

// --- Superscript ^text^ / subscript ~text~ extension ---

type supSubExtension struct{}

func (supSubExtension) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithInlineParsers(
		util.Prioritized(&supsubParser{}, 199),
	))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(&supsubRenderer{}, 199),
	))
}

var (
	kindSup = ast.NewNodeKind("JottySup")
	kindSub = ast.NewNodeKind("JottySub")
)

type supNode struct{ ast.BaseInline }

func (n *supNode) Kind() ast.NodeKind { return kindSup }
func (n *supNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type subNode struct{ ast.BaseInline }

func (n *subNode) Kind() ast.NodeKind { return kindSub }
func (n *subNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type supsubParser struct{}

func (s *supsubParser) Trigger() []byte { return []byte{'^', '~'} }

func (s *supsubParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, seg := block.PeekLine()
	if len(line) < 3 {
		return nil
	}
	marker := line[0]
	// Single "~" only: let GFM strikethrough handle "~~".
	if marker == '~' && line[1] == '~' {
		return nil
	}
	limit := len(line)
	if marker == '^' {
		// Do not treat long runs (e.g. "^^^") as superscript.
		if line[1] == '^' {
			return nil
		}
	}
	end := -1
	for i := 1; i < limit; i++ {
		if line[i] == marker {
			if marker == '~' {
				// Skip doubled tildes, which belong to strikethrough.
				if (i+1 < limit && line[i+1] == '~') || (i > 0 && line[i-1] == '~') {
					continue
				}
			} else if i+1 < limit && line[i+1] == '^' {
				continue
			}
			end = i
			break
		}
		if line[i] == '\n' {
			break
		}
	}
	if end <= 1 {
		return nil
	}
	inner := line[1:end]
	if len(bytes.TrimSpace(inner)) == 0 {
		return nil
	}
	if marker == '^' {
		node := &supNode{}
		node.AppendChild(node, ast.NewTextSegment(text.NewSegment(seg.Start+1, seg.Start+end)))
		block.Advance(end + 1)
		return node
	}
	node := &subNode{}
	node.AppendChild(node, ast.NewTextSegment(text.NewSegment(seg.Start+1, seg.Start+end)))
	block.Advance(end + 1)
	return node
}

type supsubRenderer struct{}

func (s *supsubRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindSup, s.renderSup)
	reg.Register(kindSub, s.renderSub)
}

func (s *supsubRenderer) renderSup(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString("<sup>")
	} else {
		_, _ = w.WriteString("</sup>")
	}
	return ast.WalkContinue, nil
}

func (s *supsubRenderer) renderSub(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString("<sub>")
	} else {
		_, _ = w.WriteString("</sub>")
	}
	return ast.WalkContinue, nil
}
