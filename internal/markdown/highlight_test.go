package markdown

import (
	"strings"
	"testing"
)

func renderCodeBlock(lang, code string) string {
	return Default().Render("```" + lang + "\n" + code + "\n```")
}

func TestCodeLangLabel(t *testing.T) {
	cases := map[string]string{
		"js":         "JS",
		"JavaScript": "JS",
		" golang ":   "GO",
		"python":     "PYTHON",
		"ts":         "TS",
		"yml":        "YAML",
		"BASH":       "BASH",
		"brainfuck":  "BRAINFUCK",
		"weird lang": "WEIRDLANG",
		"my<lang>":   "MYLANG",
		"":           "",
		"   ":        "",
	}
	for in, want := range cases {
		if got := codeLangLabel(in); got != want {
			t.Errorf("codeLangLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHighlightJavaScript(t *testing.T) {
	out := renderCodeBlock("js", "// note\nconst n = 42;\nfunction greet(name) {\n  return \"hi \" + name;\n}")
	for _, want := range []string{
		`<span class="tok-com">// note</span>`,
		`<span class="tok-kw">const</span>`,
		`<span class="tok-kw">function</span>`,
		`<span class="tok-fn">greet</span>`,
		`<span class="tok-num">42</span>`,
		`<span class="tok-str">&#34;hi &#34;</span>`,
		`<span class="tok-kw">return</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("JS highlight missing %q:\n%s", want, out)
		}
	}
}

func TestHighlightGo(t *testing.T) {
	out := renderCodeBlock("go", "package main\n\nfunc main() {\n\tfmt.Println(\"hi\")\n\t// done\n\ts := `raw <b>`\n}")
	for _, want := range []string{
		`<span class="tok-kw">package</span>`,
		`<span class="tok-fn">main</span>()`,
		`<span class="tok-fn">Println</span>`,
		`<span class="tok-str">&#34;hi&#34;</span>`,
		`<span class="tok-com">// done</span>`,
		`<span class="tok-str">` + "`raw &lt;b&gt;`" + `</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Go highlight missing %q:\n%s", want, out)
		}
	}
}

func TestHighlightPython(t *testing.T) {
	out := renderCodeBlock("python", "@decorator\ndef greet(name: str) -> str:\n    # 你好\n    print(f\"hi {name}\")\n    return \"\"\"multi\nline\"\"\"")
	for _, want := range []string{
		`<span class="tok-fn">@decorator</span>`,
		`<span class="tok-kw">def</span>`,
		`<span class="tok-fn">greet</span>`,
		`<span class="tok-attr">str</span>`,
		`<span class="tok-com"># 你好</span>`,
		`<span class="tok-fn">print</span>`,
		`<span class="tok-kw">return</span>`,
		`<span class="tok-str">&#34;&#34;&#34;multi` + "\n" + `line&#34;&#34;&#34;</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Python highlight missing %q:\n%s", want, out)
		}
	}
}

func TestHighlightJSON(t *testing.T) {
	out := renderCodeBlock("json", `{"name": "jotty", "count": 3, "ok": true}`)
	for _, want := range []string{
		`<span class="tok-attr">&#34;name&#34;</span>`,
		`<span class="tok-str">&#34;jotty&#34;</span>`,
		`<span class="tok-num">3</span>`,
		`<span class="tok-kw">true</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("JSON highlight missing %q:\n%s", want, out)
		}
	}
}

func TestHighlightBash(t *testing.T) {
	out := renderCodeBlock("bash", "#!/bin/bash\necho \"hello\" # hi\nif [ -f \"$name\" ]; then exit $HOME; fi")
	for _, want := range []string{
		`<span class="tok-com">#!/bin/bash</span>`,
		`<span class="tok-kw">echo</span>`,
		`<span class="tok-str">&#34;hello&#34;</span>`,
		`<span class="tok-com"># hi</span>`,
		`<span class="tok-kw">if</span>`,
		`<span class="tok-kw">then</span>`,
		`<span class="tok-attr">$HOME</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Bash highlight missing %q:\n%s", want, out)
		}
	}
}

func TestHighlightMarkupAndCSSAndSQLAndYAMLAndDiff(t *testing.T) {
	htmlOut := renderCodeBlock("html", `<div class="box">hi <!-- c --></div>`)
	for _, want := range []string{
		`<span class="tok-tag">div</span>`,
		`<span class="tok-attr">class</span>`,
		`<span class="tok-str">&#34;box&#34;</span>`,
		`<span class="tok-com">&lt;!-- c --&gt;</span>`,
	} {
		if !strings.Contains(htmlOut, want) {
			t.Errorf("HTML highlight missing %q:\n%s", want, htmlOut)
		}
	}

	cssOut := renderCodeBlock("css", "@media (max-width: 600px) { .a:hover { color: #fff; margin: 10px; } }")
	for _, want := range []string{
		`<span class="tok-kw">@media</span>`,
		`<span class="tok-attr">color</span>`,
		`<span class="tok-num">#fff</span>`,
		`<span class="tok-num">10px</span>`,
	} {
		if !strings.Contains(cssOut, want) {
			t.Errorf("CSS highlight missing %q:\n%s", want, cssOut)
		}
	}

	sqlOut := renderCodeBlock("sql", "SELECT id FROM notes WHERE ok = 1 AND name LIKE 'a%' -- c")
	for _, want := range []string{
		`<span class="tok-kw">SELECT</span>`,
		`<span class="tok-kw">FROM</span>`,
		`<span class="tok-kw">WHERE</span>`,
		`<span class="tok-kw">LIKE</span>`,
		`<span class="tok-num">1</span>`,
		`<span class="tok-str">&#39;a%&#39;</span>`,
		`<span class="tok-com">-- c</span>`,
	} {
		if !strings.Contains(sqlOut, want) {
			t.Errorf("SQL highlight missing %q:\n%s", want, sqlOut)
		}
	}

	yamlOut := renderCodeBlock("yaml", "name: jotty\ncount: 3\nenabled: true # on\n- item")
	for _, want := range []string{
		`<span class="tok-attr">name</span>`,
		`<span class="tok-num">3</span>`,
		`<span class="tok-kw">true</span>`,
		`<span class="tok-com"># on</span>`,
	} {
		if !strings.Contains(yamlOut, want) {
			t.Errorf("YAML highlight missing %q:\n%s", want, yamlOut)
		}
	}

	diffOut := renderCodeBlock("diff", "@@ -1 +1 @@\n-old\n+new\n keep")
	for _, want := range []string{
		`<span class="tok-fn">@@ -1 +1 @@`,
		`<span class="tok-del">-old`,
		`<span class="tok-ins">+new`,
	} {
		if !strings.Contains(diffOut, want) {
			t.Errorf("diff highlight missing %q:\n%s", want, diffOut)
		}
	}
}

func TestHighlightUnknownLanguageIsOnlyEscaped(t *testing.T) {
	out := renderCodeBlock("brainfuck", "const x = 1 < 2")
	if !strings.Contains(out, `code-block has-lang`) || !strings.Contains(out, `<span>BRAINFUCK</span>`) {
		t.Fatalf("unknown language should still get an uppercase header label:\n%s", out)
	}
	if strings.Contains(out, `class="tok-`) {
		t.Errorf("unknown language must not be tokenized:\n%s", out)
	}
	if !strings.Contains(out, "const x = 1 &lt; 2") {
		t.Errorf("unknown language content must stay escaped:\n%s", out)
	}
}

// Highlighted code must never let raw HTML through, regardless of language.
func TestHighlightEscapesMarkup(t *testing.T) {
	payload := "<img src=x onerror=alert(1)>\n</code><script>alert(2)</script>"
	for _, lang := range []string{"", "js", "go", "python", "html", "json", "sql", "yaml", "bash", "css", "diff"} {
		out := renderCodeBlock(lang, payload)
		// Inspect only the code area — the wrapper legitimately contains our own
		// copy-button <svg> icons.
		inner := ""
		if i := strings.Index(out, "<pre><code"); i >= 0 {
			if j := strings.Index(out[i:], ">"); j >= 0 {
				start := i + j + 1
				if k := strings.Index(out[start:], "</code></pre>"); k >= 0 {
					inner = out[start : start+k]
				}
			}
		}
		if inner == "" {
			t.Fatalf("lang %q: code area not found:\n%s", lang, out)
		}
		low := strings.ToLower(inner)
		for _, bad := range []string{"<img", "<script", "</script>", "<svg", "<iframe"} {
			if strings.Contains(low, bad) {
				t.Errorf("lang %q leaked raw markup %q inside code:\n%s", lang, bad, inner)
			}
		}
		if !strings.Contains(inner, "&lt;") || !strings.Contains(inner, "&gt;") || !strings.Contains(inner, "onerror") {
			t.Errorf("lang %q lost escaped payload:\n%s", lang, inner)
		}
		plain := PlainText(out)
		if !strings.Contains(plain, "onerror") || !strings.Contains(plain, "alert") {
			t.Errorf("lang %q plain text lost code content: %q", lang, plain)
		}
		if strings.Contains(plain, "复制") {
			t.Errorf("lang %q PlainText leaked UI text: %q", lang, plain)
		}
	}
}
