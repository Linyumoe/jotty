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
	h := &genericHighlighter{src: src, sp: sp, lineStart: true}
	h.b.Grow(len(src) + len(src)/5)
	h.run()
	return h.b.String()
}

// genericHighlighter tokenizes one code block for the generic (non-markup)
// language family. Each consume* method reports whether it handled the token
// at the current offset; run dispatches in priority order.
type genericHighlighter struct {
	src        string
	sp         *codeSpec
	b          strings.Builder
	i          int
	lineStart  bool
	braceDepth int
}

func (h *genericHighlighter) run() {
	n := len(h.src)
	for h.i < n {
		c := h.src[h.i]
		if c == '\n' {
			h.b.WriteByte('\n')
			h.i++
			h.lineStart = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' {
			h.b.WriteByte(c)
			h.i++
			continue
		}
		switch {
		case h.consumeLineComment(),
			h.consumeBlockComment(),
			h.consumeAtWord("tok-fn", h.sp.decorators),
			h.consumeAtWord("tok-kw", h.sp.cssProps),
			h.consumeHexColor(),
			h.consumeDollarVar(),
			h.consumeString(),
			h.consumeNumber(),
			h.consumeIdent():
			continue
		}
		h.consumePunct(c)
	}
}

// consumeLineComment handles the language's single-line comment prefixes.
func (h *genericHighlighter) consumeLineComment() bool {
	if len(h.sp.lineComment) == 0 {
		return false
	}
	matched := ""
	for _, lc := range h.sp.lineComment {
		if strings.HasPrefix(h.src[h.i:], lc) {
			if lc == "#" && !isHashCommentStart(h.src, h.i, h.sp.hashWord, h.lineStart) {
				continue
			}
			matched = lc
			break
		}
	}
	if matched == "" {
		return false
	}
	j := h.i + len(matched)
	for j < len(h.src) && h.src[j] != '\n' {
		j++
	}
	writeCodeToken(&h.b, "tok-com", h.src[h.i:j])
	h.i = j
	return true
}

// consumeBlockComment handles /* ... */ style comments (unterminated runs to
// the end of the block).
func (h *genericHighlighter) consumeBlockComment() bool {
	if h.sp.blockOpen == "" || !strings.HasPrefix(h.src[h.i:], h.sp.blockOpen) {
		return false
	}
	j := len(h.src)
	if k := strings.Index(h.src[h.i+len(h.sp.blockOpen):], h.sp.blockClose); k >= 0 {
		j = h.i + len(h.sp.blockOpen) + k + len(h.sp.blockClose)
	}
	writeCodeToken(&h.b, "tok-com", h.src[h.i:j])
	h.i = j
	h.lineStart = false
	return true
}

// consumeAtWord handles @decorators (Python) and @at-rules (CSS) as one
// identifier token after the @.
func (h *genericHighlighter) consumeAtWord(class string, enabled bool) bool {
	n := len(h.src)
	if !enabled || h.src[h.i] != '@' || h.i+1 >= n || !isCodeIdentStart(h.src[h.i+1]) {
		return false
	}
	j := h.i + 1
	for j < n && isCodeIdentPart(h.src[j]) {
		j++
	}
	writeCodeToken(&h.b, class, h.src[h.i:j])
	h.i = j
	h.lineStart = false
	return true
}

// consumeHexColor handles CSS #rgb / #rrggbb style tokens.
func (h *genericHighlighter) consumeHexColor() bool {
	n := len(h.src)
	if !h.sp.hexNumber || h.src[h.i] != '#' || h.i+1 >= n || !isHexDigit(h.src[h.i+1]) {
		return false
	}
	j := h.i + 1
	for j < n && isHexDigit(h.src[j]) {
		j++
	}
	writeCodeToken(&h.b, "tok-num", h.src[h.i:j])
	h.i = j
	h.lineStart = false
	return true
}

// consumeDollarVar handles shell variables ($VAR, ${VAR}, $1, $? ...).
func (h *genericHighlighter) consumeDollarVar() bool {
	if !h.sp.dollarVars || h.src[h.i] != '$' {
		return false
	}
	n := len(h.src)
	j := h.i + 1
	if j < n && h.src[j] == '{' {
		if k := strings.IndexByte(h.src[j:], '}'); k >= 0 {
			j = j + k + 1
		}
	} else if j < n && (h.src[j] == '?' || h.src[j] == '#' || h.src[j] == '@' || h.src[j] == '*' || h.src[j] == '$' || h.src[j] == '!' || isAsciiDigit(h.src[j])) {
		j++
	} else {
		for j < n && isCodeIdentPart(h.src[j]) {
			j++
		}
	}
	if j <= h.i+1 {
		return false
	}
	writeCodeToken(&h.b, "tok-attr", h.src[h.i:j])
	h.i = j
	h.lineStart = false
	return true
}

// consumeString handles quoted strings, including Python triple quotes and
// JS template literals, and classifies JSON object keys as attributes.
func (h *genericHighlighter) consumeString() bool {
	c := h.src[h.i]
	n := len(h.src)
	if h.sp.quotes == "" || strings.IndexByte(h.sp.quotes, c) < 0 {
		return false
	}
	start := h.i
	if h.sp.triple && h.i+2 < n && h.src[h.i+1] == c && h.src[h.i+2] == c {
		h.i += 3
		for h.i < n {
			if h.src[h.i] == '\\' && h.i+1 < n {
				h.i += 2
				continue
			}
			if h.i+2 < n && h.src[h.i] == c && h.src[h.i+1] == c && h.src[h.i+2] == c {
				h.i += 3
				break
			}
			h.i++
		}
	} else {
		raw := h.sp.backtickRaw && c == '`'
		h.i++
		for h.i < n {
			ch := h.src[h.i]
			if ch == '\\' && !raw && h.i+1 < n {
				h.i += 2
				continue
			}
			if ch == c {
				h.i++
				break
			}
			if ch == '\n' && c != '`' {
				break
			}
			h.i++
		}
	}
	if h.i > n {
		h.i = n
	}
	class := "tok-str"
	if h.sp.jsonKeys {
		k := h.i
		for k < n && (h.src[k] == ' ' || h.src[k] == '\t') {
			k++
		}
		if k < n && h.src[k] == ':' {
			class = "tok-attr"
		}
	}
	writeCodeToken(&h.b, class, h.src[start:h.i])
	h.lineStart = false
	return true
}

// consumeNumber handles decimal / exponent / unit-suffixed numbers.
func (h *genericHighlighter) consumeNumber() bool {
	c := h.src[h.i]
	n := len(h.src)
	if !isAsciiDigit(c) && (c != '.' || h.i+1 >= n || !isAsciiDigit(h.src[h.i+1])) {
		return false
	}
	start := h.i
	h.i++
	for h.i < n {
		ch := h.src[h.i]
		if isAsciiLetter(ch) || isAsciiDigit(ch) || ch == '_' || ch == '.' {
			h.i++
			continue
		}
		if (ch == '+' || ch == '-') && (h.src[h.i-1] == 'e' || h.src[h.i-1] == 'E') {
			h.i++
			continue
		}
		break
	}
	if h.sp.units && h.i < n && h.src[h.i] == '%' {
		h.i++
	}
	writeCodeToken(&h.b, "tok-num", h.src[start:h.i])
	h.lineStart = false
	return true
}

// consumeIdent handles identifiers, keywords, CSS properties, function calls
// and known type names.
func (h *genericHighlighter) consumeIdent() bool {
	n := len(h.src)
	r, size := utf8.DecodeRuneInString(h.src[h.i:])
	if !unicode.IsLetter(r) && r != '_' && (!h.sp.dollarVars || r != '$') {
		return false
	}
	start := h.i
	h.i += size
	for h.i < n {
		r2, s2 := utf8.DecodeRuneInString(h.src[h.i:])
		if unicode.IsLetter(r2) || unicode.IsDigit(r2) || r2 == '_' || r2 == '$' || (h.sp.cssProps && r2 == '-') {
			h.i += s2
			continue
		}
		break
	}
	word := h.src[start:h.i]
	lower := word
	if h.sp.caseInsens {
		lower = strings.ToLower(word)
	}
	next := h.i
	for next < n && (h.src[next] == ' ' || h.src[next] == '\t') {
		next++
	}
	isCall := next < n && h.src[next] == '('
	class := ""
	switch {
	case h.sp.keywords[lower]:
		class = "tok-kw"
	case h.sp.cssProps && h.braceDepth > 0 && next < n && h.src[next] == ':' &&
		(next+1 >= n || h.src[next+1] != ':') && !isCall:
		class = "tok-attr"
	case isCall && (unicode.IsLetter(r) || r == '_'):
		class = "tok-fn"
	case h.sp.types[lower]:
		class = "tok-attr"
	}
	if class != "" {
		writeCodeToken(&h.b, class, word)
	} else {
		h.b.WriteString(html.EscapeString(word))
	}
	h.lineStart = false
	return true
}

// consumePunct writes one escaped punctuation rune and tracks CSS brace depth.
func (h *genericHighlighter) consumePunct(c byte) {
	if c == '{' && h.sp.cssProps {
		h.braceDepth++
	} else if c == '}' && h.sp.cssProps && h.braceDepth > 0 {
		h.braceDepth--
	}
	_, size := utf8.DecodeRuneInString(h.src[h.i:])
	if size == 0 {
		size = 1
	}
	h.b.WriteString(html.EscapeString(h.src[h.i : h.i+size]))
	h.i += size
	h.lineStart = false
}
