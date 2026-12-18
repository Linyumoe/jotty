package markdown

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

// linkAnchorRe matches external anchors after bluemonday + the hardening pass.
var linkAnchorRe = regexp.MustCompile(`<a href="(https?://[^"]*)"[^>]*>`)

// LinkIconID returns the bundled brand icon id for a URL (e.g. "github" for
// github.com and its subdomains). Unknown hosts or non-http(s) URLs return "".
func LinkIconID(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	for host != "" {
		if id, ok := linkDomainIcons[host]; ok {
			if _, exists := linkIconSet[id]; exists {
				return id
			}
		}
		i := strings.IndexByte(host, '.')
		if i < 0 {
			break
		}
		host = host[i+1:]
	}
	return ""
}

// linkLogoSVG builds the inline, hard-coded brand mark inserted before the
// link text. Icon paths/colours come from the generated linkIconSet only.
func linkLogoSVG(id string, ic linkIconData) string {
	cls := "link-logo link-logo--" + id
	if ic.Tile {
		cls += " link-logo--tile"
	}
	var b strings.Builder
	b.Grow(len(ic.Path) + 128)
	b.WriteString(`<svg class="`)
	b.WriteString(cls)
	b.WriteString(`" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path fill="#`)
	b.WriteString(ic.Hex)
	b.WriteString(`" d="`)
	b.WriteString(ic.Path)
	b.WriteString(`"></path></svg>`)
	return b.String()
}

// injectLinkLogos inserts a small brand logo at the start of every known-site
// external link. It runs AFTER sanitization, so only constant, generated SVG
// markup is added; the anchor href is never echoed into an attribute here.
func injectLinkLogos(out []byte) []byte {
	return linkAnchorRe.ReplaceAllFunc(out, func(tag []byte) []byte {
		m := linkAnchorRe.FindSubmatch(tag)
		if len(m) < 2 {
			return tag
		}
		href := html.UnescapeString(string(m[1]))
		id := LinkIconID(href)
		if id == "" {
			return tag
		}
		ic, ok := linkIconSet[id]
		if !ok {
			return tag
		}
		logo := linkLogoSVG(id, ic)
		res := make([]byte, 0, len(tag)+len(logo))
		res = append(res, tag...)
		res = append(res, logo...)
		return res
	})
}
