package markdown

import (
	"html"
	"strings"
	"unicode/utf8"
)

func isTagNameChar(c byte) bool {
	return isAsciiLetter(c) || isAsciiDigit(c) || c == '-' || c == '_' || c == ':' || c == '.'
}

func highlightMarkup(src string) string {
	var b strings.Builder
	n := len(src)
	i := 0
	for i < n {
		if strings.HasPrefix(src[i:], "<!--") {
			j := n
			if k := strings.Index(src[i+4:], "-->"); k >= 0 {
				j = i + 4 + k + 3
			}
			writeCodeToken(&b, "tok-com", src[i:j])
			i = j
			continue
		}
		if src[i] == '<' {
			j := i + 1
			var q byte
			for j < n {
				ch := src[j]
				if q != 0 {
					if ch == q {
						q = 0
					}
				} else if ch == '"' || ch == '\'' {
					q = ch
				} else if ch == '>' {
					j++
					break
				}
				j++
			}
			writeMarkupTag(&b, src[i:j])
			i = j
			continue
		}
		j := i
		for j < n && src[j] != '<' {
			j++
		}
		b.WriteString(html.EscapeString(src[i:j]))
		i = j
	}
	return b.String()
}

func writeMarkupTag(b *strings.Builder, tag string) {
	if strings.HasPrefix(tag, "<!") {
		writeCodeToken(b, "tok-kw", tag)
		return
	}
	n := len(tag)
	if n == 0 {
		return
	}
	b.WriteString("&lt;")
	i := 1
	if i < n && tag[i] == '/' {
		b.WriteByte('/')
		i++
	}
	start := i
	for i < n && isTagNameChar(tag[i]) {
		i++
	}
	if i > start {
		writeCodeToken(b, "tok-tag", tag[start:i])
	}
	for i < n {
		c := tag[i]
		switch {
		case c == '>':
			b.WriteString("&gt;")
			i++
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			b.WriteByte(c)
			i++
		case c == '/' || c == '=':
			b.WriteByte(c)
			i++
		case c == '"' || c == '\'':
			q := c
			j := i + 1
			for j < n && tag[j] != q {
				j++
			}
			if j < n {
				j++
			}
			writeCodeToken(b, "tok-str", tag[i:j])
			i = j
		case isTagNameChar(c):
			start := i
			for i < n && (isTagNameChar(tag[i]) || tag[i] == '@') {
				i++
			}
			writeCodeToken(b, "tok-attr", tag[start:i])
		default:
			r, size := utf8.DecodeRuneInString(tag[i:])
			_ = r
			if size == 0 {
				size = 1
			}
			b.WriteString(html.EscapeString(tag[i : i+size]))
			i += size
		}
	}
}
