package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/ops"
)

var tagHrefRe = regexp.MustCompile(`href="/\?tag=([^"&]+)`)

// SPEC v3.12 #40 + v3.13 #43 — search and tag filtering live on the home
// timeline, /search is only a compatibility redirect, and the rail carries no
// account entry.
func TestHomeSearchTagFilterAndShell(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28124", "http://127.0.0.1:28124", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	resp, body := getPage(t, c, base+"/")
	if resp.StatusCode != 200 {
		t.Fatalf("home = %d", resp.StatusCode)
	}
	for _, needle := range []string{"data-tag-bar", "data-tag-row", "tag-filter", "更多标签"} {
		if !strings.Contains(body, needle) {
			t.Errorf("home is missing %q (v3.17 filter row)", needle)
		}
	}
	// v3.17 #50 — the reset chip is 全部; never two 「全部标签」 buttons.
	if !strings.Contains(body, `>全部</a>`) {
		t.Error("reset chip must read 全部 (v3.17 #50)")
	}
	if n := strings.Count(body, "全部标签"); n != 0 {
		t.Errorf("home must not render two 「全部标签」 controls, found %d (v3.17 #50)", n)
	}
	if strings.Contains(body, "search-page") || strings.Contains(body, "field-search") {
		t.Error("home must not contain a second in-page search box (v3.12)")
	}
	if strings.Contains(body, "rail__avatar") || strings.Contains(body, "data-open-avatar-menu") {
		t.Error("rail must not carry an account entry (v3.13 #43)")
	}
	if strings.Contains(body, `href="/search"`) {
		t.Error("navigation must not link to the standalone search page (v3.12)")
	}

	// v3.16 #46 — no search box / button in the topbar; the home filter bar is
	// the one and only search entry of the site.
	for _, banned := range []string{"topbar__search", "topbar__search-toggle", "data-mobile-search"} {
		if strings.Contains(body, banned) {
			t.Errorf("home must not render %q in the topbar (v3.16 #46)", banned)
		}
	}
	if !strings.Contains(body, "data-filter-bar") {
		t.Error("home must render the filter bar that owns the search input (v3.16 #46)")
	}
	if n := strings.Count(body, "data-search-form"); n != 1 {
		t.Errorf("home must render exactly one search form, got %d (v3.16 #46)", n)
	}

	// Tag chips link to the home filter and actually filter the timeline.
	m := tagHrefRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("home has no ?tag= filter link")
	}
	tag, err := url.QueryUnescape(m[1])
	if err != nil {
		t.Fatalf("bad tag link %q: %v", m[1], err)
	}
	resp, tagged := getPage(t, c, base+"/?tag="+url.QueryEscape(tag))
	if resp.StatusCode != 200 || !strings.Contains(tagged, "共找到") || !strings.Contains(tagged, "标签："+tag) {
		t.Fatalf("tag filter page = %d, missing filter status", resp.StatusCode)
	}
	if !strings.Contains(tagged, "清除筛选") {
		t.Error("filtered home must offer 清除筛选")
	}

	// Keyword + tag combination.
	resp, both := getPage(t, c, base+"/?q=Jotty&tag="+url.QueryEscape(tag))
	if resp.StatusCode != 200 || !strings.Contains(both, "关键词：Jotty") {
		t.Fatalf("combined filter = %d", resp.StatusCode)
	}

	// /search stays a compatibility entry (303 → home filter).
	for _, tc := range []struct{ in, want string }{
		{"/search", "/"},
		{"/search?q=Jotty", "/?q=Jotty"},
		{"/search?tag=" + url.QueryEscape(tag), "/?tag=" + url.QueryEscape(tag)},
		{"/search?q=Jotty&tag=" + url.QueryEscape(tag), "/?q=Jotty&tag=" + url.QueryEscape(tag)},
	} {
		resp, _ := getPage(t, c, base+tc.in)
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != tc.want {
			t.Errorf("%s = %d location=%q, want 303 → %s", tc.in, resp.StatusCode, resp.Header.Get("Location"), tc.want)
		}
	}

	// Owner: the 新建头衔 button really renders its icon (v3.12 #39 root cause).
	resp, loginPage := getPage(t, c, base+"/login")
	if resp.StatusCode != 200 {
		t.Fatalf("GET /login = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, loginPage)
	resp, _ = postForm(t, c, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/admin/titles"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}
	resp, titles := getPage(t, c, base+"/admin/titles")
	if resp.StatusCode != 200 {
		t.Fatalf("/admin/titles = %d", resp.StatusCode)
	}
	if !strings.Contains(titles, "#i-add") {
		t.Error("the 新建头衔 button must render a real #i-add icon")
	}
	if !strings.Contains(titles, "page-head__actions") {
		t.Error("the page-level primary action must live in the title row (v3.10 #36)")
	}
	if strings.Contains(titles, "<span>新建头衔</span>") {
		t.Error("button labels must be plain text nodes (v3.11 #37)")
	}
}
