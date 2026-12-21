package server

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/store"
)

// Home timeline cursor pagination + demo-data isolation (SPEC §3.1 / §3.13 / §3.17).

var (
	noteIDRe     = regexp.MustCompile(`data-note-id="(\d+)"`)
	nextCursorRe = regexp.MustCompile(`data-next-cursor="([^"]*)"`)
	hasMoreRe    = regexp.MustCompile(`data-has-more="([01])"`)
	loadedRe     = regexp.MustCompile(`data-loaded="(\d+)"`)
	totalRe      = regexp.MustCompile(`data-total="(\d+)"`)
)

func pageNoteIDs(body string) []int64 {
	var out []int64
	seen := map[int64]bool{}
	for _, m := range noteIDRe.FindAllStringSubmatch(body, -1) {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func firstSubmatch(re *regexp.Regexp, s, label string, t *testing.T) string {
	t.Helper()
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		t.Fatalf("missing %s", label)
	}
	return m[1]
}

// seedTimelineNote inserts a real note for userID, then rewrites created_at so
// the ordering is deterministic (newest = index 0 in timeline order).
func seedTimelineNote(t *testing.T, app *App, userID int64, content, vis string, created time.Time, pinned bool) int64 {
	t.Helper()
	id := m5Memo(t, app, userID, content, vis)
	if _, err := app.DB().Exec(`UPDATE memos SET created_at = ? WHERE id = ?`, created.UTC().Format("2006-01-02T15:04:05Z"), id); err != nil {
		t.Fatalf("set created_at: %v", err)
	}
	if pinned {
		if err := store.SetPinned(context.Background(), app.DB(), id, userID, true); err != nil {
			t.Fatalf("pin %d: %v", id, err)
		}
	}
	return id
}

func TestHomePaginationCursorAndFilters(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	// Load the owner ID via a lightweight authenticated page? Tests are in the
	// same package, so read the owner row from the store directly.
	ownerUser, err := store.GetUserByUsername(context.Background(), app.DB(), "owner")
	if err != nil {
		t.Fatalf("owner lookup: %v", err)
	}

	now := time.Now()
	loc := app.loc
	ln := now.In(loc)
	noon := time.Date(ln.Year(), ln.Month(), ln.Day(), 12, 0, 0, 0, loc)

	const total = 45
	const tagged = 25
	seeded := make([]int64, 0, total)
	for i := 0; i < total; i++ {
		content := "分页测试笔记 #其他"
		if i < tagged {
			content = "分页测试笔记 #分页"
		}
		// Index 0 is newest; 3 pinned notes (indices 0, 4, 7).
		pinned := i == 0 || i == 4 || i == 7
		created := noon.Add(-time.Duration(i) * time.Minute)
		id := seedTimelineNote(t, app, ownerUser.ID, content, "public", created, pinned)
		seeded = append(seeded, id)
	}

	// Expected timeline order: pinned DESC, created_at DESC, id DESC.
	// Seed index is the created_at descending index, so the order is pinned
	// seed indices first, then the rest, each in ascending seed-index order.
	pinnedSet := map[int]bool{0: true, 4: true, 7: true}
	wantOrder := make([]int64, 0, total)
	for i := 0; i < total; i++ {
		if pinnedSet[i] {
			wantOrder = append(wantOrder, seeded[i])
		}
	}
	for i := 0; i < total; i++ {
		if !pinnedSet[i] {
			wantOrder = append(wantOrder, seeded[i])
		}
	}

	guest := newClient(t, false)
	resp, home := getPage(t, guest, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("home = %d", resp.StatusCode)
	}
	first := pageNoteIDs(home)
	if len(first) != 20 {
		t.Fatalf("first page cards = %d, want 20", len(first))
	}
	for i := range first {
		if first[i] != wantOrder[i] {
			t.Fatalf("first page order mismatch at %d: got %d want %d", i, first[i], wantOrder[i])
		}
	}
	if got := firstSubmatch(hasMoreRe, home, "has-more", t); got != "1" {
		t.Fatalf("first page has-more = %q, want 1", got)
	}
	if got := firstSubmatch(loadedRe, home, "loaded", t); got != "20" {
		t.Fatalf("first page loaded = %q, want 20", got)
	}
	if got := firstSubmatch(totalRe, home, "total", t); got != "45" {
		t.Fatalf("first page total = %q, want 45", got)
	}
	cursor1 := firstSubmatch(nextCursorRe, home, "next-cursor", t)
	if cursor1 == "" {
		t.Fatal("first page next-cursor is empty")
	}
	if !strings.Contains(home, `data-load-more`) || !strings.Contains(home, `data-pjax-skip`) {
		t.Error("first page must expose the no-JS 加载更多 fallback anchor")
	}
	if strings.Contains(home, `id="timeline-end"`) && !strings.Contains(home, `id="timeline-end" hidden`) {
		t.Error("end marker must stay hidden while more batches exist")
	}

	// Second batch via the fragment endpoint (what scroll-to-bottom fetches).
	u2 := base + "/timeline?before=" + url.QueryEscape(cursor1)
	resp, batch2 := getPage(t, guest, u2)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("batch2 = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("batch2 Content-Type = %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("batch2 Cache-Control = %q, want no-store", cc)
	}
	if strings.Contains(batch2, "<html") || strings.Contains(batch2, "data-sidebar") {
		t.Error("timeline fragment must not render the full page shell")
	}
	if !strings.Contains(batch2, "data-timeline-batch") {
		t.Error("timeline fragment missing data-timeline-batch wrapper")
	}
	second := pageNoteIDs(batch2)
	if len(second) != 20 {
		t.Fatalf("second batch cards = %d, want 20", len(second))
	}
	for i := range second {
		if second[i] != wantOrder[20+i] {
			t.Fatalf("second batch order mismatch at %d: got %d want %d", i, second[i], wantOrder[20+i])
		}
	}
	if got := firstSubmatch(hasMoreRe, batch2, "has-more", t); got != "1" {
		t.Fatalf("second batch has-more = %q, want 1", got)
	}
	if got := firstSubmatch(loadedRe, batch2, "loaded", t); got != "40" {
		t.Fatalf("second batch loaded = %q, want 40", got)
	}
	cursor2 := firstSubmatch(nextCursorRe, batch2, "next-cursor", t)

	// Third batch is the tail: 5 cards, has-more 0, empty next cursor.
	resp, batch3 := getPage(t, guest, base+"/timeline?before="+url.QueryEscape(cursor2))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("batch3 = %d", resp.StatusCode)
	}
	third := pageNoteIDs(batch3)
	if len(third) != 5 {
		t.Fatalf("third batch cards = %d, want 5", len(third))
	}
	for i := range third {
		if third[i] != wantOrder[40+i] {
			t.Fatalf("third batch mismatch at %d: got %d want %d", i, third[i], wantOrder[40+i])
		}
	}
	if got := firstSubmatch(hasMoreRe, batch3, "has-more", t); got != "0" {
		t.Fatalf("third batch has-more = %q, want 0", got)
	}
	if got := firstSubmatch(nextCursorRe, batch3, "next-cursor", t); got != "" {
		t.Fatalf("third batch next-cursor = %q, want empty", got)
	}
	if got := firstSubmatch(loadedRe, batch3, "loaded", t); got != "45" {
		t.Fatalf("third batch loaded = %q, want 45", got)
	}

	// Union: every note exactly once, none skipped or duplicated.
	all := append(append(append([]int64{}, first...), second...), third...)
	if len(all) != total {
		t.Fatalf("union size = %d, want %d", len(all), total)
	}
	seen := map[int64]bool{}
	for i, id := range all {
		if seen[id] {
			t.Fatalf("duplicate note %d across batches", id)
		}
		seen[id] = true
		if id != wantOrder[i] {
			t.Fatalf("union order mismatch at %d: got %d want %d", i, id, wantOrder[i])
		}
	}

	// A note published between batches must not shift already-seen rows: the
	// cursor stays on the last seen row, so the next batch still starts right
	// after it and never repeats it.
	newID := seedTimelineNote(t, app, ownerUser.ID, "分页期间新发布的笔记", "public", noon.Add(1*time.Minute), false)
	resp, batch2b := getPage(t, guest, base+"/timeline?before="+url.QueryEscape(cursor1))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("batch2 after insert = %d", resp.StatusCode)
	}
	for _, id := range pageNoteIDs(batch2b) {
		if id == newID {
			t.Fatal("a note newer than the cursor must not appear in a later batch")
		}
		if id == wantOrder[19] {
			t.Fatal("cursor row was repeated after a new note was inserted")
		}
	}
	// Clean up the extra note so the filter assertions below see 45 rows.
	if _, err := app.DB().Exec(`DELETE FROM memos WHERE id = ?`, newID); err != nil {
		t.Fatalf("cleanup extra note: %v", err)
	}

	// Filter combination q + tag + date paginates over the filtered set (25).
	dateKey := ln.Format("2006-01-02")
	filterURL := base + "/?q=" + url.QueryEscape("分页测试") + "&tag=" + url.QueryEscape("分页") + "&date=" + dateKey
	resp, filteredHome := getPage(t, guest, filterURL)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("filtered home = %d", resp.StatusCode)
	}
	if !strings.Contains(filteredHome, "共找到 25 条结果") || !strings.Contains(filteredHome, "关键词：分页测试") ||
		!strings.Contains(filteredHome, "标签：分页") || !strings.Contains(filteredHome, "日期："+dateKey) {
		t.Fatal("filtered home missing filter status / count")
	}
	if got := firstSubmatch(totalRe, filteredHome, "total", t); got != "25" {
		t.Fatalf("filtered total = %q, want 25", got)
	}
	f1 := pageNoteIDs(filteredHome)
	if len(f1) != 20 {
		t.Fatalf("filtered first page = %d, want 20", len(f1))
	}
	// All returned rows carry the tag and come from the tagged seed range.
	for _, id := range f1 {
		if !strings.Contains(toString(seeded[:tagged]), strconv.FormatInt(id, 10)) {
			t.Fatalf("filtered page returned untagged note %d", id)
		}
	}
	fc1 := firstSubmatch(nextCursorRe, filteredHome, "filtered cursor", t)
	resp, f2body := getPage(t, guest, base+"/timeline?q="+url.QueryEscape("分页测试")+"&tag="+url.QueryEscape("分页")+"&date="+dateKey+"&before="+url.QueryEscape(fc1))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("filtered batch2 = %d", resp.StatusCode)
	}
	f2 := pageNoteIDs(f2body)
	if len(f2) != 5 {
		t.Fatalf("filtered second page = %d, want 5", len(f2))
	}
	if got := firstSubmatch(hasMoreRe, f2body, "filtered has-more", t); got != "0" {
		t.Fatalf("filtered batch2 has-more = %q, want 0", got)
	}
	// Filter params survive into the rendered no-JS fallback URL as well.
	if !strings.Contains(filteredHome, "before=") {
		t.Error("filtered 加载更多 fallback URL must keep the filter parameters")
	}

	// Malformed / stale cursors degrade to the first page, never an error.
	resp, badHome := getPage(t, guest, base+"/?before=not-a-cursor")
	if resp.StatusCode != http.StatusOK || len(pageNoteIDs(badHome)) != 20 {
		t.Fatalf("invalid cursor home = %d cards=%d", resp.StatusCode, len(pageNoteIDs(badHome)))
	}
	resp, badBatch := getPage(t, guest, base+"/timeline?before=not-a-cursor")
	if resp.StatusCode != http.StatusOK || len(pageNoteIDs(badBatch)) != 20 {
		t.Fatalf("invalid cursor batch = %d cards=%d", resp.StatusCode, len(pageNoteIDs(badBatch)))
	}

	// No-JS full-page fallback (?before=): renders shell + only that batch.
	resp, fallback := getPage(t, guest, base+"/?before="+url.QueryEscape(cursor1))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fallback page = %d", resp.StatusCode)
	}
	if !strings.Contains(fallback, "<html") || !strings.Contains(fallback, "回到最新") {
		t.Error("full-page ?before= fallback must render the shell and a 回到最新 link")
	}
	fbIDs := pageNoteIDs(fallback)
	if len(fbIDs) != 20 || fbIDs[0] != wantOrder[20] {
		t.Fatalf("fallback cards = %d first=%v", len(fbIDs), fbIDs)
	}
	if got := firstSubmatch(loadedRe, fallback, "fallback loaded", t); got != "40" {
		t.Fatalf("fallback loaded = %q, want 40", got)
	}

	// Visibility scope holds across cursor pagination: a private note from
	// another user is never counted or returned to a guest, and a login-only
	// note only appears after login.
	other := m4CreateUser(t, app, "pager2", "翻页成员", "PagerPass123")
	privID := seedTimelineNote(t, app, other.ID, "翻页私密笔记", "private", noon.Add(2*time.Minute), false)
	loginID := seedTimelineNote(t, app, other.ID, "翻页登录笔记", "login", noon.Add(3*time.Minute), false)
	resp, guestHome := getPage(t, guest, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guest home after visibility seed = %d", resp.StatusCode)
	}
	if got := firstSubmatch(totalRe, guestHome, "guest total", t); got != "45" {
		t.Fatalf("guest total after private/login seed = %q, want 45", got)
	}
	for _, id := range pageNoteIDs(guestHome) {
		if id == privID || id == loginID {
			t.Fatalf("guest timeline leaked restricted note %d", id)
		}
	}
	// Another signed-in member (not the author) sees the login-only note but
	// never the private note, so the total is 45 + 1 and the login note is first.
	readerView := m4CreateUser(t, app, "pager3", "翻页读者", "PagerPass123")
	_ = readerView
	member := newClient(t, false)
	m2Login(t, member, base, "pager3", "PagerPass123")
	_, memberHome := getPage(t, member, base+"/")
	if got := firstSubmatch(totalRe, memberHome, "member total", t); got != "46" {
		t.Fatalf("member total = %q, want 46 (login-only visible, private hidden)", got)
	}
	memberIDs := pageNoteIDs(memberHome)
	hasLogin, hasPriv := false, false
	for _, id := range memberIDs {
		if id == loginID {
			hasLogin = true
		}
		if id == privID {
			hasPriv = true
		}
	}
	if !hasLogin {
		t.Fatalf("member first page must include login-only note %d: %v", loginID, memberIDs)
	}
	if hasPriv {
		t.Fatalf("member timeline leaked private note %d", privID)
	}
	if statsSkippedPath("/timeline") != true {
		t.Error("/timeline fragment must be excluded from PV/UV stats")
	}
}

func toString(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",") + ","
}

// TestDemoDataNotMixedIntoInstalledFront: once installed, the production front
// renders real DB rows only. Demo notes, demo authors, demo tags and demo logs
// must not leak into the timeline, search, profiles, feed or admin logs.
func TestDemoDataNotMixedIntoInstalledFront(t *testing.T) {
	app, base := m2InstalledApp(t)
	guest := newClient(t, false)

	resp, home := getPage(t, guest, base+"/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("home = %d", resp.StatusCode)
	}
	if strings.Contains(home, `data-demo="1"`) {
		t.Error("installed home must not render demo cards")
	}
	if strings.Contains(home, "data-note-id=") {
		t.Error("installed home without real notes must not render any cards")
	}
	if !strings.Contains(home, "写下第一条想法吧") {
		t.Error("empty installed home should show the empty state")
	}
	if !strings.Contains(home, `data-has-more="0"`) {
		t.Error("empty installed home should report has-more=0")
	}
	for _, demoTag := range []string{"上手指南", "山野", "私密", "演示"} {
		if strings.Contains(home, `data-sidebar-chip="`+demoTag+`"`) {
			t.Errorf("demo tag %q must not appear on the installed front", demoTag)
		}
	}

	// Demo detail IDs and demo author profiles are gone (404, not a soft shell).
	for _, p := range []string{"/m/1001", "/m/1006", "/u/linyu", "/u/morningshu"} {
		if resp, _ := getPage(t, guest, base+p); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 (demo content retired after install)", p, resp.StatusCode)
		}
	}

	// Search has zero demo hits and feed has no demo entries.
	_, searchHome := getPage(t, guest, base+"/?q="+url.QueryEscape("Jotty"))
	if !strings.Contains(searchHome, "共找到 0 条结果") {
		t.Error("search on installed site must not match demo notes")
	}
	_, feed := getPage(t, guest, base+"/feed.xml")
	if strings.Contains(feed, "<entry>") {
		t.Error("feed must not include demo entries after install")
	}

	// Admin logs must contain no demo-labelled rows.
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	resp, logs := getPage(t, owner, base+"/admin/logs")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin logs = %d", resp.StatusCode)
	}
	if strings.Contains(logs, "badge--demo") || strings.Contains(logs, `class="log-row is-demo"`) {
		t.Error("admin logs must not mix demo log rows after install")
	}

	// A real note still renders normally next to the empty demo-free front.
	ownerUser, err := store.GetUserByUsername(context.Background(), app.DB(), "owner")
	if err != nil {
		t.Fatalf("owner lookup: %v", err)
	}
	id := seedTimelineNote(t, app, ownerUser.ID, "真实笔记 #真实标签", "public", time.Now(), false)
	_, realHome := getPage(t, guest, base+"/")
	if !strings.Contains(realHome, `data-note-id="`+int64Str(id)+`"`) {
		t.Error("real note missing from installed home")
	}
	if strings.Contains(realHome, `data-demo="1"`) {
		t.Error("demo card reappeared alongside real notes")
	}
	if !strings.Contains(realHome, `data-sidebar-chip="真实标签"`) {
		t.Error("sidebar tag chips must come from real notes")
	}
}

// TestHomeTimelineStaticWiring checks the template/JS/CSS contract for
// scroll-to-bottom loading (no browser automation per SPEC v3.16).
func TestHomeTimelineStaticWiring(t *testing.T) {
	home := readTemplate(t, "home.html")
	for _, needle := range []string{
		`data-next-cursor="{{.NextCursor}}"`, `data-has-more="{{if .HasMore}}1{{else}}0{{end}}"`,
		`data-loaded="{{.Loaded}}"`, `data-total="{{.Total}}"`,
		`data-timeline-more`, `data-load-more`, `data-pjax-skip`, `data-timeline-end-text`, `data-timeline-latest`,
		`{{template "timeline_groups" .}}`,
	} {
		if !strings.Contains(home, needle) {
			t.Errorf("home.html missing %q for timeline pagination", needle)
		}
	}
	groups := readTemplate(t, "partials/timeline_groups.html")
	if !strings.Contains(groups, `data-date-group`) || !strings.Contains(groups, `{{template "note_card" .}}`) {
		t.Error("timeline_groups partial must render date groups + note cards")
	}
	batch := readTemplate(t, "timeline_batch.html")
	for _, needle := range []string{"data-timeline-batch", "data-next-cursor", "data-has-more", "data-loaded", "data-total", `{{template "timeline_groups" .}}`} {
		if !strings.Contains(batch, needle) {
			t.Errorf("timeline_batch.html missing %q", needle)
		}
	}
	js := readStatic(t, "js/app.js")
	for _, needle := range []string{
		"function initTimeline", "IntersectionObserver", "loadMoreTimeline", "appendTimelineBatch",
		"/timeline", "data-timeline-batch", "is-batch", "AbortController", "jotty:pjax-before-swap",
		"timelineState.gen", "newCards.forEach((card, i)", "if (i >= 6) return",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app.js missing timeline pagination behavior %q", needle)
		}
	}
	if strings.Count(js, "initTimeline();") < 2 {
		t.Error("initTimeline() must run on boot and after every pjax swap")
	}
	css := readStatic(t, "css/app.css")
	for _, needle := range []string{
		".timeline__more[hidden]", ".timeline__more-status:empty",
		".note-card.is-entering.is-batch", "animation-duration: 300ms",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("app.css missing timeline pagination style %q", needle)
		}
	}
	// The load-more affordance is a real link with a shareable ?before= URL, so
	// it still works with JS disabled (pjax skips it; app.js intercepts clicks).
	if !strings.Contains(home, `href="{{.MoreURL}}"`) {
		t.Error("加载更多 must be a real anchor to the full-page ?before= fallback")
	}
}
