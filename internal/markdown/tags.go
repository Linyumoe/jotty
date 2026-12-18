package markdown

import (
	"regexp"
	"strings"
)

// MaxTagsPerMemo caps the explicit tags a user may attach to one note.
const MaxTagsPerMemo = 10

var (
	// tagRe matches a hashtag token in free text. A tag may be preceded by the
	// start of text, whitespace or an opening bracket and is 1–30 letters,
	// digits, CJK characters, underscore, hyphen or slash.
	tagRe = regexp.MustCompile(`(?:^|[\s(（【])#([\p{L}\p{N}_/-]{1,30})`)
	// validTagRe validates an explicit tag (editor tag field / API tags[]).
	validTagRe = regexp.MustCompile(`^[\p{L}\p{N}_/-]{1,30}$`)
	// inlineCodeRe matches inline code spans so # inside `code` is left alone.
	inlineCodeRe = regexp.MustCompile("`[^`]*`")
	// multiSpaceRe collapses spaces created by removing an inline tag.
	multiSpaceRe = regexp.MustCompile(`[ \t]{2,}`)
	// blankLinesRe collapses blank lines left behind by removed tag-only lines.
	blankLinesRe = regexp.MustCompile(`\n{3,}`)
)

// ScanTagsAndClean returns the content with hashtag tokens removed from
// free text (fenced code blocks and inline code are preserved verbatim) plus
// the unique tags found, in source order, case-insensitive dedupe.
func ScanTagsAndClean(content string) (string, []string) {
	lines := strings.SplitAfter(content, "\n")
	inFence := false
	changed := false
	seen := map[string]bool{}
	var tags []string
	var b strings.Builder
	b.Grow(len(content))

	collect := func(text string) string {
		matches := tagRe.FindAllStringSubmatchIndex(text, -1)
		if len(matches) == 0 {
			return text
		}
		var out strings.Builder
		last := 0
		for _, m := range matches {
			// Group 1 covers the tag name; the '#' sits right before it.
			g1s, g1e := m[2], m[3]
			hash := g1s - 1
			if hash < last {
				continue
			}
			t := text[g1s:g1e]
			key := strings.ToLower(t)
			if !seen[key] {
				seen[key] = true
				tags = append(tags, t)
			}
			out.WriteString(text[last:hash])
			last = m[1]
			changed = true
		}
		out.WriteString(text[last:])
		return out.String()
	}

	for _, line := range lines {
		probe := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(probe, "```") || strings.HasPrefix(probe, "~~~") {
			inFence = !inFence
			b.WriteString(line)
			continue
		}
		if inFence {
			b.WriteString(line)
			continue
		}
		// Process free text between inline code spans only.
		var lineOut strings.Builder
		pos := 0
		for _, span := range inlineCodeRe.FindAllStringIndex(line, -1) {
			lineOut.WriteString(collect(line[pos:span[0]]))
			lineOut.WriteString(line[span[0]:span[1]])
			pos = span[1]
		}
		lineOut.WriteString(collect(line[pos:]))
		s := lineOut.String()
		if s != line {
			s = multiSpaceRe.ReplaceAllString(s, " ")
			// Trim spaces/tabs right before the line ending (keep the break).
			eol := ""
			body := s
			if strings.HasSuffix(body, "\r\n") {
				eol, body = "\r\n", body[:len(body)-2]
			} else if strings.HasSuffix(body, "\n") {
				eol, body = "\n", body[:len(body)-1]
			}
			s = strings.TrimRight(body, " \t") + eol
		}
		b.WriteString(s)
	}
	clean := b.String()
	if changed {
		clean = blankLinesRe.ReplaceAllString(clean, "\n\n")
		clean = strings.TrimSpace(clean)
	}
	if tags == nil {
		tags = []string{}
	}
	return clean, tags
}

// ExtractTags finds unique #tags in source order (legacy helper; code blocks
// and inline code are ignored).
func ExtractTags(content string) []string {
	_, tags := ScanTagsAndClean(content)
	return tags
}

// NormalizeTag validates and canonicalises one explicit tag ("# 输入" -> "输入").
func NormalizeTag(raw string) (string, bool) {
	t := strings.TrimSpace(raw)
	for strings.HasPrefix(t, "#") {
		t = strings.TrimSpace(strings.TrimPrefix(t, "#"))
	}
	if t == "" || !validTagRe.MatchString(t) {
		return "", false
	}
	return t, true
}

// NormalizeTags validates, strips leading '#', dedupes case-insensitively and
// returns the accepted tags plus any rejected raw inputs.
func NormalizeTags(list []string) (tags []string, invalid []string) {
	seen := map[string]bool{}
	for _, raw := range list {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		t, ok := NormalizeTag(raw)
		if !ok {
			invalid = append(invalid, raw)
			continue
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		tags = append(tags, t)
	}
	if tags == nil {
		tags = []string{}
	}
	return tags, invalid
}

// CleanContentAndMergeTags removes legacy #tag tokens from content (returning
// the cleaned body) and merges explicit tags with any extracted ones. Explicit
// tags keep their order and casing; extracted legacy tags follow if missing.
func CleanContentAndMergeTags(content string, explicit []string) (string, []string) {
	clean, extracted := ScanTagsAndClean(content)
	norm, _ := NormalizeTags(explicit)
	seen := map[string]bool{}
	out := make([]string, 0, len(norm)+len(extracted))
	add := func(t string) {
		key := strings.ToLower(t)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, t)
	}
	for _, t := range norm {
		add(t)
	}
	for _, t := range extracted {
		add(t)
	}
	if len(out) > MaxTagsPerMemo {
		out = out[:MaxTagsPerMemo]
	}
	return clean, out
}
