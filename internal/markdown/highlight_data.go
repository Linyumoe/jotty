package markdown

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

func yamlKeyColon(s string) int {
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if q != 0 {
			if c == '\\' && q == '"' {
				i++
				continue
			}
			if c == q {
				q = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			q = c
			continue
		}
		if c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return -1
		}
		if c == ':' && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t') {
			return i
		}
		if c == '{' || c == '[' {
			return -1
		}
	}
	return -1
}

func highlightYAMLValue(b *strings.Builder, s string) {
	i, n := 0, len(s)
	for i < n {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\r' {
			b.WriteByte(c)
			i++
			continue
		}
		if c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			writeCodeToken(b, "tok-com", s[i:])
			return
		}
		if c == '"' || c == '\'' {
			start := i
			q := c
			i++
			for i < n {
				if q == '"' && s[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if s[i] == q {
					i++
					break
				}
				i++
			}
			writeCodeToken(b, "tok-str", s[start:i])
			continue
		}
		if isAsciiDigit(c) || (c == '-' && i+1 < n && isAsciiDigit(s[i+1])) {
			start := i
			i++
			for i < n && (isAsciiDigit(s[i]) || s[i] == '.' || s[i] == '_') {
				i++
			}
			writeCodeToken(b, "tok-num", s[start:i])
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsLetter(r) || r == '_' {
			start := i
			i += size
			for i < n {
				r2, s2 := utf8.DecodeRuneInString(s[i:])
				if unicode.IsLetter(r2) || unicode.IsDigit(r2) || r2 == '_' || r2 == '-' || r2 == '.' || r2 == '/' {
					i += s2
					continue
				}
				break
			}
			word := s[start:i]
			low := strings.ToLower(word)
			if low == "true" || low == "false" || low == "null" || low == "yes" || low == "no" || low == "on" || low == "off" {
				writeCodeToken(b, "tok-kw", word)
			} else {
				b.WriteString(html.EscapeString(word))
			}
			continue
		}
		if size == 0 {
			size = 1
		}
		b.WriteString(html.EscapeString(s[i : i+size]))
		i += size
	}
}

func highlightYAML(src string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(src, "\n") {
		if line == "" {
			continue
		}
		body := strings.TrimSuffix(line, "\n")
		nl := ""
		if len(body) != len(line) {
			nl = "\n"
		}
		trim := strings.TrimLeft(body, " \t")
		indent := body[:len(body)-len(trim)]
		b.WriteString(indent)
		if trim == "" {
			b.WriteString(nl)
			continue
		}
		if strings.HasPrefix(trim, "#") {
			writeCodeToken(&b, "tok-com", trim)
			b.WriteString(nl)
			continue
		}
		if trim == "---" || trim == "..." {
			writeCodeToken(&b, "tok-kw", trim)
			b.WriteString(nl)
			continue
		}
		rest := trim
		if strings.HasPrefix(rest, "- ") || rest == "-" {
			b.WriteByte('-')
			rest = rest[1:]
		}
		if colon := yamlKeyColon(rest); colon > 0 {
			key := rest[:colon]
			lead := key[:len(key)-len(strings.TrimLeft(key, " \t"))]
			b.WriteString(lead)
			key = strings.TrimLeft(key, " \t")
			trail := key[len(strings.TrimRight(key, " \t")):]
			key = strings.TrimRight(key, " \t")
			writeCodeToken(&b, "tok-attr", key)
			b.WriteString(trail)
			b.WriteByte(':')
			highlightYAMLValue(&b, rest[colon+1:])
		} else {
			highlightYAMLValue(&b, rest)
		}
		b.WriteString(nl)
	}
	return b.String()
}

func highlightDiff(src string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(src, "\n") {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
			writeCodeToken(&b, "tok-attr", line)
		case strings.HasPrefix(line, "@@"):
			writeCodeToken(&b, "tok-fn", line)
		case strings.HasPrefix(line, "+"):
			writeCodeToken(&b, "tok-ins", line)
		case strings.HasPrefix(line, "-"):
			writeCodeToken(&b, "tok-del", line)
		default:
			b.WriteString(html.EscapeString(line))
		}
	}
	return b.String()
}
