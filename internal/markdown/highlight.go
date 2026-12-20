package markdown

import (
	"html"
	"strings"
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
