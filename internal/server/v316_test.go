package server

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// rulesInMedia returns every `selector { body }` pair declared inside an
// @media block whose condition contains cond.
func rulesInMedia(src, cond string) []cssRule {
	var out []cssRule
	idx := 0
	for {
		i := strings.Index(src[idx:], "@media")
		if i < 0 {
			break
		}
		i += idx
		open := strings.Index(src[i:], "{")
		if open < 0 {
			break
		}
		head := src[i : i+open]
		depth := 1
		j := i + open + 1
		for ; j < len(src) && depth > 0; j++ {
			if src[j] == '{' {
				depth++
			} else if src[j] == '}' {
				depth--
			}
		}
		if j-1 > i+open+1 {
			body := src[i+open+1 : j-1]
			if strings.Contains(head, cond) {
				out = append(out, parseCSS(body)...)
			}
		}
		idx = j
	}
	return out
}

func funcBody(src, signature, next string) string {
	start := strings.Index(src, signature)
	if start < 0 {
		return ""
	}
	rest := src[start:]
	if end := strings.Index(rest, next); end > 0 {
		return rest[:end]
	}
	return rest
}

func compact(s string) string { return strings.ReplaceAll(s, " ", "") }

// SPEC v3.16 #45 — floating panels stay inside the viewport (≥12px on every
// side) and can never be clipped or create a document-level horizontal scroll.
// v3.37 narrows the identity menu to a compact 272px panel (252px on phones).
func TestFloatingPanelsStayInsideViewport(t *testing.T) {
	css := readStatic(t, "css/app.css")
	found := false
	for _, r := range parseCSS(css) {
		if !strings.Contains(r.sel, ".avatar-menu__panel") || strings.Contains(r.sel, ".menu__item") {
			continue
		}
		body := compact(r.body)
		if strings.Contains(body, "width:min(100vw-24px,272px)") {
			found = true
		}
	}
	if !found {
		t.Error(".avatar-menu__panel must use width: min(100vw - 24px, 272px) (v3.16 #45, v3.37 compact width)")
	}
	if !strings.Contains(compact(css), "width:min(252px,calc(100vw-24px))") {
		t.Error(".avatar-menu__panel must use the compact 252px width on phones (v3.37)")
	}
	if !strings.Contains(css, "max-height: calc(100dvh - 24px)") {
		t.Error(".avatar-menu__panel must cap its height at calc(100dvh - 24px) (v3.16 #45)")
	}

	js := readStatic(t, "js/app.js")
	place := funcBody(js, "const place = () => {", "const onReflow")
	if place == "" {
		t.Fatal("initAvatarMenu place() not found in app.js")
	}
	if !strings.Contains(place, "const M = 12;") {
		t.Error("place() must clamp with a 12px viewport margin (v3.16 #45)")
	}
	if !strings.Contains(place, "vw - pw - M") || !strings.Contains(place, "vh - ph - M") {
		t.Error("place() must clamp the panel on both axes (v3.16 #45)")
	}
}

// SPEC v3.16 #47 — the palette button must really open the theme dialog. A
// <dialog> that was never appended to the document makes showModal() throw and
// turns the button into a dead control.
func TestThemeDialogIsConnectedBeforeShowModal(t *testing.T) {
	js := readStatic(t, "js/app.js")
	build := funcBody(js, "function buildThemeDialog()", "function openThemeDialog")
	if build == "" {
		t.Fatal("buildThemeDialog() not found in app.js")
	}
	if !strings.Contains(build, "document.body.appendChild(dialog)") {
		t.Error("buildThemeDialog() must append the <dialog> to document.body before showModal() (v3.16 #47)")
	}
	open := funcBody(js, "function openThemeDialog", "/* =====")
	if open == "" {
		open = js[strings.Index(js, "function openThemeDialog"):]
	}
	if !strings.Contains(open, "showModal()") {
		t.Error("openThemeDialog() must open the dialog")
	}
	if !strings.Contains(js, "[data-theme-toggle]") {
		t.Error("the topbar palette button must stay bound to the theme dialog (v3.16 #47)")
	}
}

// v3.16 #48 position / v3.21 #53 sizing — the mobile editor action row fills
// the card width with no dead space, but publish is now content-width
// (88–120px, flex:0 0 auto); the right group pins right via margin-left:auto.
// v3.16's publish flex:1 is explicitly obsolete.
func TestMobileEditorActionRowFillsTheCard(t *testing.T) {
	css := readStatic(t, "css/app.css")
	mobile := rulesInMedia(css, "max-width: 599px")
	if len(mobile) == 0 {
		t.Fatal("no mobile rules found in app.css — the check is not running")
	}

	// Right group pinned right via margin-left:auto (no longer flex:1 stretch).
	rightOK := false
	for _, r := range mobile {
		if strings.Contains(r.sel, ".editor__bar-right") && strings.Contains(compact(r.body), "margin-left:auto") {
			rightOK = true
		}
	}
	if !rightOK {
		t.Error("mobile .editor__bar-right must use margin-left:auto to pin the group right (v3.21 #53)")
	}

	// Publish: at least one mobile rule pins it to content-width — flex:0 0
	// auto (compact → flex:00auto) with min/max width 88–120px and no flex:1.
	publishOK := false
	for _, r := range mobile {
		if !strings.Contains(r.sel, ".editor__publish") {
			continue
		}
		b := compact(r.body)
		if !strings.Contains(b, "flex:00auto") {
			continue
		}
		if strings.Contains(b, "flex:1") {
			continue
		}
		if v, ok := cssPx(b, "min-width:"); ok && v >= 88 && v <= 120 {
			if v2, ok2 := cssPx(b, "max-width:"); ok2 && v2 >= 88 && v2 <= 120 {
				publishOK = true
			}
		}
	}
	if !publishOK {
		t.Error("mobile .editor__publish must be content-width: flex:0 0 auto, min/max 88–120px, no flex:1 (v3.21 #53)")
	}

	// Symmetric 16px side padding on the editor card.
	padOK := false
	for _, r := range mobile {
		if !strings.Contains(r.sel, ".editor") || strings.Contains(r.sel, "__") {
			continue
		}
		if strings.Contains(compact(r.body), "padding:12px16px16px") {
			padOK = true
		}
	}
	if !padOK {
		t.Error("mobile .editor must use symmetric 16px side padding (v3.16 #48)")
	}

	// Textarea height stays in the 88–120px band.
	heightOK := false
	minHeightRe := regexp.MustCompile(`min-height:\s*(\d+)px`)
	for _, r := range mobile {
		if !strings.Contains(r.sel, ".editor__textarea") {
			continue
		}
		for _, m := range minHeightRe.FindAllStringSubmatch(r.body, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n >= 88 && n <= 120 {
				heightOK = true
			}
		}
	}
	if !heightOK {
		t.Error("mobile .editor__textarea must use a min-height between 88 and 120px (v3.16 #48)")
	}
}

// SPEC v3.16 #49 (M1 blocker) — inside a COLUMN flex container a flex-basis is
// a HEIGHT. `.form--inline .field { flex: 1 1 240px }` therefore stretched the
// 显示名 field to 240px tall on phones and pushed 保存显示名 far down. A field
// may never stretch vertically.
func TestFormFieldsNeverStretchVertically(t *testing.T) {
	css := readStatic(t, "css/app.css")

	// Column containers: `.form` is always a column, `.form--inline` is a column
	// below 600px.
	global := false
	for _, r := range parseCSS(css) {
		if !strings.Contains(r.sel, ":not(.form--inline) > .field") {
			continue
		}
		if strings.Contains(compact(r.body), "flex:00auto") {
			global = true
		}
	}
	if !global {
		t.Error("`.form:not(.form--inline) > .field` must be flex: 0 0 auto (v3.16 #49)")
	}

	mobile := rulesInMedia(css, "max-width: 599px")
	checked := 0
	for _, r := range mobile {
		if !strings.Contains(r.sel, ".form--inline") || !strings.Contains(r.sel, ".field") {
			continue
		}
		checked++
		body := compact(r.body)
		if strings.Contains(body, "flex:11") {
			t.Errorf("mobile rule %q must not grow a field inside a column form (v3.16 #49)", r.sel)
		}
		if !strings.Contains(body, "flex:00auto") {
			t.Errorf("mobile rule %q must pin the field to flex: 0 0 auto (v3.16 #49)", r.sel)
		}
	}
	if checked == 0 {
		t.Error("no mobile .form--inline field rule found — the check is not running")
	}

	// The save button is the immediate next sibling of the last field.
	settings := readTemplate(t, "settings.html")
	re := regexp.MustCompile(`</label>\s*<button[^>]*>保存显示名</button>`)
	if !re.MatchString(settings) {
		t.Error("保存显示名 must directly follow the last field of the profile form (v3.16 #49)")
	}
}
