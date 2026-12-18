package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// v0.17.0-m1 real-device feedback: saving the admin site page goes through
// pjax, which swaps only [data-pjax]. The sidebar brand, the shared footer and
// <title> live in the shell, so a renamed site or edited footer stayed stale
// until a full reload. Boot must carry the site fields and app.js must sync the
// shell chrome only when they change.
func TestSiteSaveSyncsShellLive(t *testing.T) {
	js := readStatic(t, "js/app.js")

	fn := funcBody(js, "function applySiteChrome(prev) {", "function withThemeTransition")
	if fn == "" {
		t.Fatal("app.js missing applySiteChrome() — site info save won't update the shell live")
	}
	for _, want := range []string{
		".sidebar-brand__name",
		".sidebar-brand, .rail__logo",
		"aria-label",
		"data-site-footer-copy",
		"data-site-footer-sep=",
		"meta[name=\"description\"]",
		"document.title",
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("applySiteChrome() missing %q", want)
		}
	}

	pjaxAfter := funcBody(js, "document.addEventListener('jotty:pjax-after'", "});")
	if pjaxAfter == "" {
		t.Fatal("cannot extract jotty:pjax-after handler")
	}
	for _, want := range []string{
		"siteTitle: boot.siteTitle",
		"siteSubtitle: boot.siteSubtitle",
		"footerNote: boot.footerNote",
		"icp: boot.icp",
		"police: boot.police",
		"prev.siteTitle !== boot.siteTitle",
		"prev.siteSubtitle !== boot.siteSubtitle",
		"prev.footerNote !== boot.footerNote",
		"prev.icp !== boot.icp",
		"prev.police !== boot.police",
		"applySiteChrome(prev)",
	} {
		if !strings.Contains(pjaxAfter, want) {
			t.Errorf("jotty:pjax-after missing %q — site changes won't be detected", want)
		}
	}

	layout := readTemplate(t, "layout.html")
	for _, want := range []string{
		"data-site-footer",
		"data-site-footer-copy",
		"data-site-footer-icp",
		"data-site-footer-police",
		"data-site-footer-note",
		"data-site-footer-sep=\"icp\"",
	} {
		if !strings.Contains(layout, want) {
			t.Errorf("layout.html footer missing %s hook", want)
		}
	}
}

var bootJSONRe = regexp.MustCompile(`(?s)<script type="application/json" id="jotty-boot"[^>]*>(.*?)</script>`)

func extractBootJSON(t *testing.T, page string) map[string]any {
	t.Helper()
	m := bootJSONRe.FindStringSubmatch(page)
	if len(m) < 2 {
		t.Fatal("no #jotty-boot payload in page")
	}
	out := map[string]any{}
	if err := json.Unmarshal([]byte(m[1]), &out); err != nil {
		t.Fatalf("boot JSON: %v", err)
	}
	return out
}

func TestSiteSaveUpdatesBootForPjax(t *testing.T) {
	_, base := m2InstalledApp(t)
	c := newClient(t, false)
	m2Login(t, c, base, "owner", "OwnerPass123")

	_, page := getPage(t, c, base+"/admin/site")
	csrf := mustCSRF(t, page)
	siteForm := func(title, subtitle, footer, icp, police string) url.Values {
		return url.Values{
			"_csrf":                {csrf},
			"site_title":           {title},
			"site_subtitle":        {subtitle},
			"footer_note":          {footer},
			"icp_number":           {icp},
			"police_number":        {police},
			"app_url":              {base},
			"registration_open":    {"1"},
			"allow_anon_reactions": {"1"},
			"allow_indexing":       {"0"},
		}
	}

	resp, _ := postForm(t, c, base+"/admin/site",
		siteForm("新站名", "新的副标题", "页脚小字", "京ICP备00000001号", "京公网安备000000000001号"))
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("site save = %d, want 303", resp.StatusCode)
	}

	_, home := getPage(t, c, base+"/")
	boot := extractBootJSON(t, home)
	if got := boot["siteTitle"]; got != "新站名" {
		t.Errorf("boot siteTitle = %v, want 新站名", got)
	}
	if got := boot["siteSubtitle"]; got != "新的副标题" {
		t.Errorf("boot siteSubtitle = %v, want 新的副标题", got)
	}
	if got := boot["footerNote"]; got != "页脚小字" {
		t.Errorf("boot footerNote = %v, want 页脚小字", got)
	}
	if got := boot["icp"]; got != "京ICP备00000001号" {
		t.Errorf("boot icp = %v, want 京ICP备00000001号", got)
	}
	if got := boot["police"]; got != "京公网安备000000000001号" {
		t.Errorf("boot police = %v, want 京公网安备000000000001号", got)
	}
	for _, want := range []string{
		`<span class="sidebar-brand__name">新站名</span>`,
		`data-site-footer-icp`,
		`京ICP备00000001号`,
		`京公网安备000000000001号`,
		`页脚小字`,
		`<title>新站名</title>`,
	} {
		if !strings.Contains(home, want) {
			t.Errorf("rendered shell missing %q after site save", want)
		}
	}

	// Clearing optional footer fields must still arrive as empty strings in
	// boot (no omitempty) so Object.assign overwrites the stale values.
	resp, _ = postForm(t, c, base+"/admin/site", siteForm("新站名", "新的副标题", "", "", ""))
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("site clear = %d, want 303", resp.StatusCode)
	}
	_, home = getPage(t, c, base+"/")
	boot = extractBootJSON(t, home)
	for _, key := range []string{"footerNote", "icp", "police"} {
		v, ok := boot[key]
		if !ok {
			t.Errorf("boot key %q missing after clearing (omitempty would break pjax sync)", key)
			continue
		}
		if v != "" {
			t.Errorf("boot %s = %v, want empty string", key, v)
		}
	}
}
