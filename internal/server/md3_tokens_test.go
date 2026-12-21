package server

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	md3BlockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	md3RadiusRe       = regexp.MustCompile(`border-radius:\s*([^;]+);`)
	md3FontSizeRe     = regexp.MustCompile(`font-size:\s*([^;]+);`)
	md3FontWeightRe   = regexp.MustCompile(`font-weight:\s*([^;]+);`)
	md3LetterSpaceRe  = regexp.MustCompile(`letter-spacing:\s*([^;]+);`)
	md3DurationRe     = regexp.MustCompile(`(\d+(?:\.\d+)?)(ms|s)\b`)
	md3BezierRe       = regexp.MustCompile(`cubic-bezier\([^)]*\)`)
	md3BoxShadowRe    = regexp.MustCompile(`box-shadow:\s*([^;]+);`)
)

// md3AllowedDuration reports whether a literal duration (in ms) lands on one of
// the M3 motion duration tokens (short1-4 / medium1-4 / long1-4 / extra-long1-4).
func md3AllowedDuration(ms int) bool {
	switch ms {
	case 50, 100, 150, 200, 250, 300, 350, 400, 450, 500, 550, 600, 700, 800, 900, 1000:
		return true
	}
	return false
}

// SPEC v3.52 (§3.24) — app.css was converged onto M3 tokens: shape scale for
// every border-radius, type scale for every font-size / weight / letter-spacing,
// motion tokens for every duration and easing, elevation tokens for every
// shadow, and 8% / 10% state layers. This guard fails if raw values creep back
// in, including the compact forum comment block (allowed deviation ③ only
// covers its compact layout, not off-scale values).
func TestMD3TokensStaticGuard(t *testing.T) {
	raw := readStatic(t, "css/app.css")
	lines := strings.Split(raw, "\n")

	// Token definitions (.e.g `--md-ease-*: cubic-bezier(...)`, `--md-dur-*: 50ms`,
	// elevation shadows) are the only place raw values are allowed.
	tokenStart := -1
	tokenEnd := -1
	for i, l := range lines {
		if l == ":root {" && tokenStart < 0 {
			tokenStart = i
		}
		if strings.HasPrefix(l, "/* ---------- Reset ----------") {
			tokenEnd = i
			break
		}
	}
	if tokenStart < 0 || tokenEnd < 0 || tokenEnd <= tokenStart {
		t.Fatalf("app.css: cannot locate :root token block (start=%d end=%d)", tokenStart, tokenEnd)
	}

	// Strip block comments while keeping line numbering stable.
	clean := md3BlockCommentRe.ReplaceAllStringFunc(raw, func(m string) string {
		return strings.Repeat("\n", strings.Count(m, "\n"))
	})
	scan := strings.Split(clean, "\n")

	for i, l := range scan {
		inTokens := i >= tokenStart && i < tokenEnd
		for _, m := range md3RadiusRe.FindAllStringSubmatch(l, -1) {
			v := strings.TrimSpace(m[1])
			for _, p := range strings.Fields(v) {
				if p == "0" || p == "50%" || p == "inherit" ||
					strings.HasPrefix(p, "var(--md-shape-") || strings.HasPrefix(p, "var(--r-") {
					continue
				}
				t.Errorf("app.css:%d non-M3 border-radius %q", i+1, v)
			}
		}
		for _, m := range md3FontSizeRe.FindAllStringSubmatch(l, -1) {
			v := strings.TrimSpace(m[1])
			if strings.HasPrefix(v, "var(--md-type-") || strings.HasPrefix(v, "clamp(var(--md-type-") ||
				v == "inherit" || v == "0.72em" {
				continue
			}
			t.Errorf("app.css:%d non-M3 font-size %q", i+1, v)
		}
		for _, m := range md3FontWeightRe.FindAllStringSubmatch(l, -1) {
			v := strings.TrimSpace(m[1])
			if v == "400" || v == "500" || v == "700" {
				continue
			}
			t.Errorf("app.css:%d non-M3 font-weight %q", i+1, v)
		}
		for _, m := range md3LetterSpaceRe.FindAllStringSubmatch(l, -1) {
			v := strings.TrimSpace(m[1])
			if strings.HasPrefix(v, "var(--md-type-") || v == "0" || v == "normal" {
				continue
			}
			t.Errorf("app.css:%d non-M3 letter-spacing %q", i+1, v)
		}
		if inTokens || i < tokenEnd {
			continue
		}
		for _, loc := range md3DurationRe.FindAllStringSubmatchIndex(l, -1) {
			// Skip matches glued to an identifier / dot / hyphen (e.g. `--x-2s`).
			if loc[0] > 0 {
				c := l[loc[0]-1]
				if c == '.' || c == '-' || c == '_' || (c >= '0' && c <= '9') ||
					(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
					continue
				}
			}
			lit := l[loc[0]:loc[1]]
			if lit == "0s" || lit == "0ms" || lit == "0.01ms" || lit == "600000s" {
				continue
			}
			num, err := strconv.ParseFloat(l[loc[2]:loc[3]], 64)
			if err != nil {
				t.Errorf("app.css:%d unparsable duration %q", i+1, lit)
				continue
			}
			if l[loc[4]:loc[5]] == "s" {
				num *= 1000
			}
			if !md3AllowedDuration(int(num + 0.5)) {
				t.Errorf("app.css:%d duration %q is not an M3 duration token", i+1, lit)
			}
		}
		for _, m := range md3BezierRe.FindAllString(l, -1) {
			t.Errorf("app.css:%d raw easing curve %q (use --md-ease-*)", i+1, m)
		}
		for _, m := range md3BoxShadowRe.FindAllStringSubmatch(l, -1) {
			v := strings.TrimSpace(m[1])
			if v == "none" || strings.HasPrefix(v, "var(") ||
				strings.HasPrefix(v, "inset") || strings.HasPrefix(v, "0 0 0") {
				continue
			}
			t.Errorf("app.css:%d raw box-shadow %q (use --md-elevation-*)", i+1, v)
		}
	}

	// Tokens, aliases and the two v3.52 component implementations must exist.
	for _, want := range []string{
		"--md-shape-none: 0;", "--md-shape-xs: 4px;", "--md-shape-sm: 8px;",
		"--md-shape-md: 12px;", "--md-shape-lg: 16px;", "--md-shape-xl: 28px;",
		"--md-ease-standard:", "--md-dur-medium2: 300ms;",
		"--md-elevation-0:", "--md-elevation-5:",
		"--md-type-body-large-size:", "--md-type-label-small-size:",
		"--r-md: var(--md-shape-md);", "--dur-standard: var(--md-dur-medium2);",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("app.css missing M3 token declaration %q", want)
		}
	}
	for _, want := range []string{
		".select-field {", ".select-field__input {", ".select-field__icon {",
		"grid-template-rows: subgrid;",
		"@supports not (grid-template-rows: subgrid)",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("app.css missing v3.52 component rule %q", want)
		}
	}
}
