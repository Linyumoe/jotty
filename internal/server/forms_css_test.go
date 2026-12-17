package server

import (
	"strings"
	"testing"
)

type cssRule struct {
	sel  string
	body string
}

// parseCSS collects every `selector { body }` pair, including rules nested in
// @media blocks. It is deliberately simple — enough for guard tests.
func parseCSS(src string) []cssRule {
	var rules []cssRule
	selStart := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '{':
			sel := strings.TrimSpace(src[selStart:i])
			depth := 1
			j := i + 1
			for ; j < len(src) && depth > 0; j++ {
				if src[j] == '{' {
					depth++
				} else if src[j] == '}' {
					depth--
				}
			}
			body := ""
			if j-1 > i {
				body = src[i+1 : j-1]
			}
			if !strings.HasPrefix(sel, "@") && sel != "" {
				rules = append(rules, cssRule{sel: sel, body: body})
			}
			selStart = i + 1
		case '}':
			selStart = i + 1
		}
	}
	return rules
}

func selectorHas(sel, token string) bool {
	for _, part := range strings.Split(sel, ",") {
		for _, s := range strings.Fields(strings.TrimSpace(part)) {
			if s == token || strings.HasPrefix(s, token+":") || strings.HasPrefix(s, token+".") {
				return true
			}
		}
	}
	return false
}

// targetsActionRowItself reports whether every selector part ends on the action
// row container (`.form-actions`), as opposed to styling the buttons inside it.
func targetsActionRowItself(sel string) bool {
	for _, part := range strings.Split(sel, ",") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			return false
		}
		last := fields[len(fields)-1]
		if last != ".form-actions" && last != ".form-actions--sticky" {
			return false
		}
	}
	return true
}

// SPEC v3.13 #41 — a form may never push its action row to the bottom of the
// viewport (no auto margins, no space-between, no viewport min-height, no
// flex:1 gap on the action row).
func TestFormActionRowIsNotPushedToTheBottom(t *testing.T) {
	css := readStatic(t, "css/app.css")
	rules := parseCSS(css)
	checked := 0
	for _, r := range rules {
		isActionRow := strings.Contains(r.sel, "form-actions")
		isFormBox := selectorHas(r.sel, ".form") || selectorHas(r.sel, ".admin-form") ||
			selectorHas(r.sel, ".settings-card") || selectorHas(r.sel, ".admin-card")
		if !isActionRow && !isFormBox {
			continue
		}
		checked++
		body := strings.ReplaceAll(r.body, " ", "")
		for _, banned := range []string{"margin-top:auto", "justify-content:space-between", "min-height:100dvh", "min-height:100vh"} {
			if strings.Contains(body, banned) {
				t.Errorf("rule %q must not use %s (v3.13 #41)", r.sel, banned)
			}
		}
		if isActionRow && targetsActionRowItself(r.sel) && strings.Contains(body, "flex:1") {
			t.Errorf("rule %q must not stretch the action row itself with flex:1 (v3.13 #41)", r.sel)
		}
	}
	if checked == 0 {
		t.Fatal("no form rules found in app.css — the check is not running")
	}

	// The action row must sit 16–24px below the last field.
	gapOK := false
	for _, r := range rules {
		if selectorHas(r.sel, ".form") && strings.Contains(strings.ReplaceAll(r.body, " ", ""), "gap:16px") {
			gapOK = true
		}
	}
	if !gapOK {
		t.Error(".form must declare gap: 16px so the action row follows the last field by 16–24px")
	}
}

// SPEC v3.11 #38 — the default transition is the restrained fade; no
// will-change / filter / shadow / mix-blend-mode on the content region.
func TestPjaxTransitionStaysRestrained(t *testing.T) {
	css := readStatic(t, "css/app.css")
	for _, r := range parseCSS(css) {
		if !strings.Contains(r.sel, "data-pjax") && !strings.Contains(r.sel, "pjax-") {
			continue
		}
		body := strings.ReplaceAll(r.body, " ", "")
		for _, banned := range []string{"will-change", "mix-blend-mode", "filter:", "box-shadow"} {
			if strings.Contains(body, banned) {
				t.Errorf("rule %q must not use %s during a transition (v3.11)", r.sel, banned)
			}
		}
	}
	if !strings.Contains(css, "pjax-block-in") || !strings.Contains(css, "pjax-block-out") {
		t.Error("app.css must define the per-block enter / exit animations (v3.10)")
	}
}
