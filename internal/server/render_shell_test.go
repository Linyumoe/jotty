package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	"github.com/Linyumoe/jotty/internal/ops"
)

// v3.18: ?date=YYYY-MM-DD filters the home timeline and composes with q/tag;
// ?month=YYYY-MM only changes the displayed sidebar month (no filtering).
func TestHomeDateFilterAndMonthNav(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28136", "http://127.0.0.1:28136", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	// A demo note date is shown in a chip; derive it from the calendar data.
	resp, home := getPage(t, c, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("home = %d", resp.StatusCode)
	}
	dayRe := regexp.MustCompile(`data-sidebar-day="(\d{4}-\d{2}-\d{2})"`)
	days := dayRe.FindAllStringSubmatch(home, -1)
	if len(days) == 0 {
		t.Fatal("sidebar calendar has no day links")
	}
	date := days[0][1]

	resp, dated := getPage(t, c, base+"/?date="+date)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("?date= page = %d", resp.StatusCode)
	}
	if !strings.Contains(dated, "日期："+date) {
		t.Error("date filter page must show 日期：<date> in the status capsule")
	}
	if !strings.Contains(dated, "清除筛选") {
		t.Error("date filter page must offer 清除筛选")
	}
	// The selected day is marked and aria-current is set.
	if !strings.Contains(dated, `data-sidebar-day="`+date+`" aria-current="date"`) &&
		!strings.Contains(dated, `aria-current="date"`) {
		t.Error("selected day must carry aria-current=date")
	}

	// q + tag + date all compose without dropping each other.
	tagRe := regexp.MustCompile(`href="/\?[^"]*?tag=([^"&]+)`)
	tm := tagRe.FindStringSubmatch(home)
	if tm != nil {
		tag, _ := url.QueryUnescape(tm[1])
		u := "/?q=Jotty&tag=" + url.QueryEscape(tag) + "&date=" + date
		resp, both := getPage(t, c, base+u)
		if resp.StatusCode != http.StatusOK || !strings.Contains(both, "关键词：Jotty") || !strings.Contains(both, "标签："+tag) || !strings.Contains(both, "日期："+date) {
			t.Errorf("combined q/tag/date filter failed at %s (status %d)", u, resp.StatusCode)
		}
	}

	// ?month changes the calendar label but must NOT filter the timeline.
	resp, monthPage := getPage(t, c, base+"/?month=2025-06")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("?month= page = %d", resp.StatusCode)
	}
	if !strings.Contains(monthPage, "2025年6月") {
		t.Error("?month=2025-06 must render the 2025年6月 calendar label")
	}
	if strings.Contains(monthPage, "共找到") {
		t.Error("?month= must not enable a date filter (no 共找到 status)")
	}
}

// v3.22 rendered smoke: guest home shows auth links in the sidebar and no
// topbar; owner home shows the identity menu with theme/admin entries.
func TestRenderedShellWithoutTopbar(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28142", "http://127.0.0.1:28142", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()

	guest := newClient(t, false)
	resp, home := getPage(t, guest, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guest home = %d", resp.StatusCode)
	}
	if strings.Contains(home, `class="topbar"`) || strings.Contains(home, `data-topbar`) {
		t.Error("rendered guest home must not contain a topbar (v3.22)")
	}
	if !strings.Contains(home, `class="sidebar-brand"`) {
		t.Error("rendered guest home must contain the sidebar site logo (v3.22)")
	}
	if !strings.Contains(home, `identity-auth__login`) {
		t.Error("rendered guest home must show login in the sidebar identity area (v3.22)")
	}

	// Login owner, then verify identity menu entries on the rendered home.
	resp, loginPage := getPage(t, guest, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, loginPage)
	resp, _ = postForm(t, guest, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}
	resp, authed := getPage(t, guest, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner home = %d", resp.StatusCode)
	}
	for _, needle := range []string{`data-avatar-menu`, `identity-row__name`, `>账户设置<`, `>后台<`, `>主题 / 外观<`, `>退出登录<`} {
		if !strings.Contains(authed, needle) {
			t.Errorf("owner home identity menu missing %q (v3.22)", needle)
		}
	}
	if regexp.MustCompile(`class="topbar"`).MatchString(authed) {
		t.Error("rendered owner home must not contain a topbar (v3.22)")
	}

	// Editor bottom row image button + publish both render (exact left→right
	// order is asserted at template level in TestEditorBottomRowRelayout).
	if !strings.Contains(authed, `data-editor-image`) {
		t.Error("rendered editor missing image button (v3.22)")
	}
	if !strings.Contains(authed, `data-publish`) {
		t.Error("rendered editor missing publish button (v3.22)")
	}
	if !strings.Contains(authed, `class="sidebar-brand"`) {
		t.Error("rendered owner home missing sidebar site logo (v3.22)")
	}
}

// v3.26 rendered smoke: the home page SSR renders one ⋮ menu (not flat icons),
// the sidebar scrim has no `hidden`, and a pinned note keeps its marker.
func TestRenderedCardMenuAndScrim(t *testing.T) {
	dir := t.TempDir()
	owner, err := ops.Init(dir, "127.0.0.1:28156", "http://127.0.0.1:28156", "owner", "OwnerPass123", "站长")
	if err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	m5Memo(t, app, owner.ID, "公开笔记 #测试", "public")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	resp, guest := getPage(t, c, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guest home = %d", resp.StatusCode)
	}
	if strings.Contains(guest, `data-sidebar-scrim hidden`) {
		t.Error("rendered scrim must not carry hidden (v3.26 #55)")
	}
	if strings.Count(guest, `data-note-more`) == 0 {
		t.Error("rendered home must contain ⋮ triggers (v3.26 #17)")
	}
	// Login owner: author cards get the full menu with all four actions.
	resp, login := getPage(t, c, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, login)
	resp, _ = postForm(t, c, base+"/login", url.Values{
		"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/"},
	})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}
	resp, authed := getPage(t, c, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner home = %d", resp.StatusCode)
	}
	for _, needle := range []string{`data-note-more`, `data-note-menu`, `>复制链接<`, `>编辑<`, `>删除<`} {
		if !strings.Contains(authed, needle) {
			t.Errorf("owner home missing %q (v3.26 #17)", needle)
		}
	}
}

func hasClass(n *html.Node, name string) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	for _, a := range n.Attr {
		if a.Key == "class" {
			for _, c := range strings.Fields(a.Val) {
				if c == name {
					return true
				}
			}
		}
	}
	return false
}

func countCardBodies(n *html.Node, inCard bool) (inside, outside int) {
	if n.Type == html.ElementNode {
		if n.Data == "article" && hasClass(n, "note-card") {
			inCard = true
		}
		if n.Data == "div" && hasClass(n, "note-card__body") {
			if inCard {
				inside++
			} else {
				outside++
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		ci, co := countCardBodies(c, inCard)
		inside += ci
		outside += co
	}
	return inside, outside
}

// v3.27 rendered smoke: real home HTML shows both identity lines, ⋮ and the
// pin marker; profile renders the heatmap scroller.
func TestRenderedTwoLineCardHeadAndHeatmap(t *testing.T) {
	dir := t.TempDir()
	owner, err := ops.Init(dir, "127.0.0.1:28143", "http://127.0.0.1:28143", "owner", "OwnerPass123", "站长")
	if err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	m5Memo(t, app, owner.ID, "卡片渲染检查 #测试", "public")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	resp, loginPage := getPage(t, c, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, loginPage)
	resp, _ = postForm(t, c, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner login = %d", resp.StatusCode)
	}
	resp, home := getPage(t, c, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner home = %d", resp.StatusCode)
	}
	if !strings.Contains(home, `note-card__meta-line--name`) || !strings.Contains(home, `note-card__meta-line--sub`) {
		t.Error("rendered home must show both identity lines — #57")
	}
	if strings.Count(home, `data-note-more`) == 0 {
		t.Error("rendered home must show ⋮ triggers — #17")
	}
	sub := strings.Index(home, `note-card__meta-line--sub`)
	more := strings.Index(home, `data-note-more`)
	if sub < 0 || more < 0 || sub > more {
		t.Error("identity lines must precede the right-aligned ⋮ — #57")
	}
	doc, err := html.Parse(strings.NewReader(home))
	if err != nil {
		t.Fatalf("parse rendered home: %v", err)
	}
	inside, outside := countCardBodies(doc, false)
	if inside == 0 {
		t.Error("rendered home has no card body inside a note card — #57")
	}
	if outside > 0 {
		t.Errorf("rendered home has %d card bodies outside <article>; a stray closing tag broke the card — #57", outside)
	}

	resp, profile := getPage(t, c, base+"/u/owner")
	if resp.StatusCode == http.StatusOK {
		if !strings.Contains(profile, `heatmap-scroll`) {
			t.Error("profile must render the heatmap scroller — #54")
		}
	}
}

// v0.29.1 review fix: future dates in the sidebar calendar are muted and not
// clickable; the next-month arrow is locked once the next month is in the future.
func TestSidebarCalendarFutureDatesDisabled(t *testing.T) {
	_, base := m2InstalledApp(t)
	c := newClient(t, false)
	cst := time.FixedZone("CST", 8*3600)
	now := time.Now().In(cst)
	today := now.Format("2006-01-02")
	daysInMonth := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, cst).Day()
	wantFuture := daysInMonth - now.Day()

	_, home := getPage(t, c, base+"/")
	for _, m := range regexp.MustCompile(`data-sidebar-day="([^"]+)"`).FindAllStringSubmatch(home, -1) {
		if m[1] > today {
			t.Errorf("future date %s must not be a link", m[1])
		}
	}
	futureCount := len(regexp.MustCompile(`data-sidebar-future="`).FindAllString(home, -1))
	if futureCount != wantFuture {
		t.Errorf("future cells = %d, want %d", futureCount, wantFuture)
	}
	if wantFuture > 0 && !strings.Contains(home, `class="sidebar-cal__cell is-future`) {
		t.Error("future cells must render muted non-link cells")
	}
	if !strings.Contains(home, `sidebar-cal__nav is-disabled`) {
		t.Error("next-month nav must be locked when next month is in the future")
	}

	// Next month is entirely in the future: no day links, all cells muted.
	nextMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, cst).Format("2006-01")
	_, nextPage := getPage(t, c, base+"/?month="+nextMonth)
	if strings.Contains(nextPage, `data-sidebar-day="`) {
		t.Error("future month calendar must not render any day links")
	}
	if !strings.Contains(nextPage, `is-future`) {
		t.Error("future month calendar must still render muted future cells")
	}

	// Previous month is entirely in the past: every day is a link again.
	prevMonth := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, cst).Format("2006-01")
	prevDays := time.Date(now.Year(), now.Month(), 0, 0, 0, 0, 0, cst).Day()
	_, prevPage := getPage(t, c, base+"/?month="+prevMonth)
	if got := len(regexp.MustCompile(`data-sidebar-day="`).FindAllString(prevPage, -1)); got != prevDays {
		t.Errorf("previous month day links = %d, want %d", got, prevDays)
	}
}
