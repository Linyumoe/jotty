package markdown

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

func isAsciiDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAsciiLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isHexDigit(c byte) bool {
	return isAsciiDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func isCodeIdentStart(c byte) bool {
	return isAsciiLetter(c) || c == '_' || c == '$' || c >= 0x80
}

func isCodeIdentPart(c byte) bool {
	return isAsciiLetter(c) || isAsciiDigit(c) || c == '_' || c == '$' || c >= 0x80
}

func isHashCommentStart(src string, i int, hashWord, lineStart bool) bool {
	if !hashWord || lineStart || i == 0 {
		return true
	}
	switch src[i-1] {
	case ' ', '\t', ';', '(', '|', '&', '{':
		return true
	}
	return false
}

func highlightGeneric(src string, sp *codeSpec) string {
	var b strings.Builder
	b.Grow(len(src) + len(src)/5)
	n := len(src)
	i := 0
	lineStart := true
	braceDepth := 0
	for i < n {
		c := src[i]
		if c == '\n' {
			b.WriteByte('\n')
			i++
			lineStart = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' {
			b.WriteByte(c)
			i++
			continue
		}
		// Line comments.
		if len(sp.lineComment) > 0 {
			matched := ""
			for _, lc := range sp.lineComment {
				if strings.HasPrefix(src[i:], lc) {
					if lc == "#" && !isHashCommentStart(src, i, sp.hashWord, lineStart) {
						continue
					}
					matched = lc
					break
				}
			}
			if matched != "" {
				j := i + len(matched)
				for j < n && src[j] != '\n' {
					j++
				}
				writeCodeToken(&b, "tok-com", src[i:j])
				i = j
				continue
			}
		}
		// Block comments.
		if sp.blockOpen != "" && strings.HasPrefix(src[i:], sp.blockOpen) {
			j := n
			if k := strings.Index(src[i+len(sp.blockOpen):], sp.blockClose); k >= 0 {
				j = i + len(sp.blockOpen) + k + len(sp.blockClose)
			}
			writeCodeToken(&b, "tok-com", src[i:j])
			i = j
			lineStart = false
			continue
		}
		// Python decorators.
		if sp.decorators && c == '@' && i+1 < n && isCodeIdentStart(src[i+1]) {
			j := i + 1
			for j < n && isCodeIdentPart(src[j]) {
				j++
			}
			writeCodeToken(&b, "tok-fn", src[i:j])
			i = j
			lineStart = false
			continue
		}
		// CSS at-rules.
		if sp.cssProps && c == '@' && i+1 < n && isCodeIdentStart(src[i+1]) {
			j := i + 1
			for j < n && isCodeIdentPart(src[j]) {
				j++
			}
			writeCodeToken(&b, "tok-kw", src[i:j])
			i = j
			lineStart = false
			continue
		}
		// CSS hex colors.
		if sp.hexNumber && c == '#' && i+1 < n && isHexDigit(src[i+1]) {
			j := i + 1
			for j < n && isHexDigit(src[j]) {
				j++
			}
			writeCodeToken(&b, "tok-num", src[i:j])
			i = j
			lineStart = false
			continue
		}
		// Shell variables ($VAR, ${VAR}, $1...).
		if sp.dollarVars && c == '$' {
			j := i + 1
			if j < n && src[j] == '{' {
				if k := strings.IndexByte(src[j:], '}'); k >= 0 {
					j = j + k + 1
				}
			} else if j < n && (src[j] == '?' || src[j] == '#' || src[j] == '@' || src[j] == '*' || src[j] == '$' || src[j] == '!' || isAsciiDigit(src[j])) {
				j++
			} else {
				for j < n && isCodeIdentPart(src[j]) {
					j++
				}
			}
			if j > i+1 {
				writeCodeToken(&b, "tok-attr", src[i:j])
				i = j
				lineStart = false
				continue
			}
		}
		// Strings (including Python triple quotes and JS template literals).
		if sp.quotes != "" && strings.IndexByte(sp.quotes, c) >= 0 {
			start := i
			if sp.triple && i+2 < n && src[i+1] == c && src[i+2] == c {
				i += 3
				for i < n {
					if src[i] == '\\' && i+1 < n {
						i += 2
						continue
					}
					if i+2 < n && src[i] == c && src[i+1] == c && src[i+2] == c {
						i += 3
						break
					}
					i++
				}
			} else {
				raw := sp.backtickRaw && c == '`'
				i++
				for i < n {
					ch := src[i]
					if ch == '\\' && !raw && i+1 < n {
						i += 2
						continue
					}
					if ch == c {
						i++
						break
					}
					if ch == '\n' && c != '`' {
						break
					}
					i++
				}
			}
			if i > n {
				i = n
			}
			class := "tok-str"
			if sp.jsonKeys {
				k := i
				for k < n && (src[k] == ' ' || src[k] == '\t') {
					k++
				}
				if k < n && src[k] == ':' {
					class = "tok-attr"
				}
			}
			writeCodeToken(&b, class, src[start:i])
			lineStart = false
			continue
		}
		// Numbers.
		if isAsciiDigit(c) || (c == '.' && i+1 < n && isAsciiDigit(src[i+1])) {
			start := i
			i++
			for i < n {
				ch := src[i]
				if isAsciiLetter(ch) || isAsciiDigit(ch) || ch == '_' || ch == '.' {
					i++
					continue
				}
				if (ch == '+' || ch == '-') && (src[i-1] == 'e' || src[i-1] == 'E') {
					i++
					continue
				}
				break
			}
			if sp.units && i < n && src[i] == '%' {
				i++
			}
			writeCodeToken(&b, "tok-num", src[start:i])
			lineStart = false
			continue
		}
		// Identifiers, keywords, function calls, types.
		r, size := utf8.DecodeRuneInString(src[i:])
		if unicode.IsLetter(r) || r == '_' || (sp.dollarVars && r == '$') {
			start := i
			i += size
			for i < n {
				r2, s2 := utf8.DecodeRuneInString(src[i:])
				if unicode.IsLetter(r2) || unicode.IsDigit(r2) || r2 == '_' || r2 == '$' || (sp.cssProps && r2 == '-') {
					i += s2
					continue
				}
				break
			}
			word := src[start:i]
			lower := word
			if sp.caseInsens {
				lower = strings.ToLower(word)
			}
			next := i
			for next < n && (src[next] == ' ' || src[next] == '\t') {
				next++
			}
			isCall := next < n && src[next] == '('
			class := ""
			switch {
			case sp.keywords[lower]:
				class = "tok-kw"
			case sp.cssProps && braceDepth > 0 && next < n && src[next] == ':' &&
				!(next+1 < n && src[next+1] == ':') && !isCall:
				class = "tok-attr"
			case isCall && (unicode.IsLetter(r) || r == '_'):
				class = "tok-fn"
			case sp.types[lower]:
				class = "tok-attr"
			}
			if class != "" {
				writeCodeToken(&b, class, word)
			} else {
				b.WriteString(html.EscapeString(word))
			}
			lineStart = false
			continue
		}
		// Punctuation and everything else.
		if c == '{' && sp.cssProps {
			braceDepth++
		} else if c == '}' && sp.cssProps && braceDepth > 0 {
			braceDepth--
		}
		if size == 0 {
			size = 1
		}
		b.WriteString(html.EscapeString(src[i : i+size]))
		i += size
		lineStart = false
	}
	return b.String()
}
