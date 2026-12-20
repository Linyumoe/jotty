package markdown

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

// langLabels maps fence language tags (lowercase) to the short tag shown in
// the code-block header. Unknown languages fall back to an uppercased,
// sanitized version of the raw tag.
var langLabels = map[string]string{
	"js": "JS", "javascript": "JS", "jsx": "JSX", "mjs": "JS", "cjs": "JS",
	"ts": "TS", "typescript": "TS", "tsx": "TSX",
	"go": "GO", "golang": "GO",
	"py": "PYTHON", "python": "PYTHON", "python3": "PYTHON",
	"sh": "SHELL", "bash": "BASH", "zsh": "ZSH", "shell": "SHELL", "console": "SHELL",
	"json": "JSON", "jsonc": "JSON", "json5": "JSON",
	"html": "HTML", "htm": "HTML", "xml": "XML", "svg": "SVG", "vue": "VUE",
	"css": "CSS", "scss": "SCSS", "sass": "SASS", "less": "LESS",
	"sql": "SQL", "mysql": "SQL", "postgresql": "SQL", "sqlite": "SQL",
	"yaml": "YAML", "yml": "YAML", "toml": "TOML", "ini": "INI",
	"md": "MARKDOWN", "markdown": "MARKDOWN",
	"c": "C", "h": "C", "cpp": "C++", "c++": "C++", "cc": "C++", "hpp": "C++",
	"cs": "C#", "csharp": "C#", "java": "JAVA", "kt": "KOTLIN", "kotlin": "KOTLIN",
	"rs": "RUST", "rust": "RUST", "rb": "RUBY", "ruby": "RUBY", "php": "PHP",
	"swift": "SWIFT", "dart": "DART", "lua": "LUA", "r": "R", "scala": "SCALA",
	"pl": "PERL", "perl": "PERL", "ps1": "POWERSHELL", "powershell": "POWERSHELL",
	"diff": "DIFF", "patch": "DIFF", "dockerfile": "DOCKERFILE", "docker": "DOCKERFILE",
	"makefile": "MAKEFILE", "make": "MAKEFILE", "graphql": "GRAPHQL", "gql": "GRAPHQL",
	"text": "TEXT", "txt": "TEXT", "plaintext": "TEXT", "plain": "TEXT",
}

// codeLangLabel returns the short header label for a fence language tag
// (e.g. "js" -> "JS", "python" -> "PYTHON"). Empty input (and tags that
// contain no usable characters) return "".
func codeLangLabel(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if l == "" {
		return ""
	}
	if label, ok := langLabels[l]; ok {
		return label
	}
	var b strings.Builder
	for _, r := range strings.ToUpper(l) {
		if b.Len() >= 16 {
			break
		}
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '+' || r == '#' || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type codeSpec struct {
	keywords    map[string]bool
	types       map[string]bool
	lineComment []string
	blockOpen   string
	blockClose  string
	quotes      string
	backtickRaw bool
	triple      bool
	caseInsens  bool
	units       bool
	jsonKeys    bool
	hashWord    bool
	cssProps    bool
	decorators  bool
	dollarVars  bool
	hexNumber   bool
}

func wordSet(s string) map[string]bool {
	m := make(map[string]bool)
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	jsKeywords = "async await break case catch class const continue debugger default delete do else export extends finally for from function get if import in instanceof let new of return set static super switch this throw try typeof var void while with yield true false null undefined NaN Infinity"
	jsTypes    = "string number boolean any unknown never object symbol bigint"

	jsSpec = &codeSpec{
		keywords:    wordSet(jsKeywords),
		types:       wordSet(jsTypes),
		lineComment: []string{"//"},
		blockOpen:   "/*", blockClose: "*/",
		quotes: "\"'`",
	}
	tsSpec = &codeSpec{
		keywords:    wordSet(jsKeywords + " interface type enum implements namespace declare abstract readonly public private protected as is keyof infer satisfies override module require"),
		types:       wordSet(jsTypes + " Array Record Partial Required Pick Omit Readonly Promise Map Set"),
		lineComment: []string{"//"},
		blockOpen:   "/*", blockClose: "*/",
		quotes: "\"'`",
	}
	goSpec = &codeSpec{
		keywords:    wordSet("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil iota"),
		types:       wordSet("bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr any comparable"),
		lineComment: []string{"//"},
		blockOpen:   "/*", blockClose: "*/",
		quotes:      "\"'`",
		backtickRaw: true,
	}
	pythonSpec = &codeSpec{
		keywords:    wordSet("and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield True False None match case"),
		types:       wordSet("int str float bool list dict set tuple bytes object type print len range enumerate zip map filter sum min max sorted reversed open input isinstance super Exception ValueError TypeError"),
		lineComment: []string{"#"},
		quotes:      "\"'",
		triple:      true,
		decorators:  true,
	}
	bashSpec = &codeSpec{
		keywords:    wordSet("if then else elif fi for while until do done case esac in function select time return exit break continue local export readonly declare unset shift source alias echo printf read set eval exec trap cd test true false"),
		lineComment: []string{"#"},
		quotes:      "\"'",
		hashWord:    true,
		dollarVars:  true,
	}
	jsonSpec = &codeSpec{
		keywords: wordSet("true false null"),
		quotes:   "\"",
		jsonKeys: true,
	}
	cssSpec = &codeSpec{
		keywords:  wordSet("important"),
		blockOpen: "/*", blockClose: "*/",
		quotes:    "\"'",
		units:     true,
		cssProps:  true,
		hexNumber: true,
	}
	sqlSpec = &codeSpec{
		keywords:    wordSet("select from where insert into values update set delete create table alter drop index view join left right inner outer full cross on as and or not null is in like between group by order having limit offset union all distinct case when then else end primary key foreign references default unique check constraint begin commit rollback transaction returning exists if replace trigger function procedure asc desc count sum avg min max coalesce cast integer varchar text boolean date timestamp"),
		types:       wordSet("int integer bigint smallint varchar char text boolean date timestamp decimal numeric float double real"),
		lineComment: []string{"--"},
		blockOpen:   "/*", blockClose: "*/",
		quotes:     "'\"",
		caseInsens: true,
	}
	clikeSpec = &codeSpec{
		keywords:    wordSet("auto break case char const continue default do double else enum extern float for goto if inline int long register return short signed sizeof static struct switch typedef union unsigned void volatile while bool true false null nullptr class public private protected virtual override final new delete this namespace using template typename try catch throw extends implements interface package import abstract synchronized transient instanceof var let function fn mut pub use mod impl trait match loop self Self crate where ref move dyn async await type"),
		types:       wordSet("int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 uintptr byte rune string String Vec Option Result Box HashMap HashSet i32 i64 u32 u64 usize isize f32 f64"),
		lineComment: []string{"//"},
		blockOpen:   "/*", blockClose: "*/",
		quotes: "\"'",
	}
	rustSpec = &codeSpec{
		keywords:    wordSet("as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while"),
		types:       wordSet("bool char str i8 i16 i32 i64 i128 isize u8 u16 u32 u64 u128 usize f32 f64 String Vec Option Result Box HashMap HashSet"),
		lineComment: []string{"//"},
		blockOpen:   "/*", blockClose: "*/",
		quotes: "\"",
	}
	rubySpec = &codeSpec{
		keywords:    wordSet("def end class module if elsif else unless while until for in do return yield begin rescue ensure raise self nil true false and or not then case when break next redo retry super attr_reader attr_writer attr_accessor require include extend"),
		lineComment: []string{"#"},
		quotes:      "\"'",
	}
	luaSpec = &codeSpec{
		keywords:    wordSet("and break do else elseif end false for function goto if in local nil not or repeat return then true until while"),
		lineComment: []string{"--"},
		quotes:      "\"'",
	}
	iniSpec = &codeSpec{
		keywords:    wordSet("true false"),
		lineComment: []string{"#", ";", "--"},
		quotes:      "\"'",
	}
)

// codeSpecFor resolves a fence language tag to a lexer spec and a special
// lexer kind ("markup", "yaml", "diff", or "" for the generic lexer).
func codeSpecFor(lang string) (*codeSpec, string) {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "html", "htm", "xml", "svg", "vue", "xhtml":
		return nil, "markup"
	case "yaml", "yml":
		return nil, "yaml"
	case "diff", "patch":
		return nil, "diff"
	case "css", "scss", "sass", "less":
		return cssSpec, ""
	case "js", "javascript", "jsx", "mjs", "cjs":
		return jsSpec, ""
	case "ts", "typescript", "tsx":
		return tsSpec, ""
	case "go", "golang":
		return goSpec, ""
	case "py", "python", "python3":
		return pythonSpec, ""
	case "sh", "bash", "shell", "zsh", "console", "dockerfile", "docker", "makefile", "make":
		return bashSpec, ""
	case "json", "jsonc", "json5":
		return jsonSpec, ""
	case "sql", "mysql", "postgresql", "sqlite":
		return sqlSpec, ""
	case "c", "h", "cpp", "c++", "cc", "hpp", "cs", "csharp", "java", "kt", "kotlin", "swift", "dart", "php", "scala":
		return clikeSpec, ""
	case "rs", "rust":
		return rustSpec, ""
	case "rb", "ruby":
		return rubySpec, ""
	case "lua":
		return luaSpec, ""
	case "toml", "ini":
		return iniSpec, ""
	}
	return nil, ""
}

// highlightCode returns HTML-escaped, syntax-highlighted code for the given
// fence language. Unknown languages (and plain fences) are only escaped.
func highlightCode(lang, src string) string {
	spec, kind := codeSpecFor(lang)
	switch kind {
	case "markup":
		return highlightMarkup(src)
	case "yaml":
		return highlightYAML(src)
	case "diff":
		return highlightDiff(src)
	}
	if spec == nil {
		return html.EscapeString(src)
	}
	return highlightGeneric(src, spec)
}

func writeCodeToken(b *strings.Builder, class, text string) {
	if text == "" {
		return
	}
	b.WriteString(`<span class="`)
	b.WriteString(class)
	b.WriteString(`">`)
	b.WriteString(html.EscapeString(text))
	b.WriteString(`</span>`)
}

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
