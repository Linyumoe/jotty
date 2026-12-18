package server

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
	"github.com/go-chi/chi/v5"
)

// HomePage is the timeline page model. SPEC v3.12: search (?q=) and tag
// filtering (?tag=) render inside the home timeline — there is no separate
// search page any more, /search only redirects here.
type HomePage struct {
	PageBase
	Groups       []NoteGroup
	TotalVisible int
	InitialBatch int
	Query        string
	Tag          string
	Date         string // v3.18: ?date=YYYY-MM-DD
	Tags         []TagCount
	HasFilter    bool
	Total        int
	AllTagsURL   string
	ClearURL     string
	FilterText   string
}

// homeFilterURL builds the shareable home URL for a keyword / tag combination.
func homeFilterURL(q, tag string) string {
	return homeFilterURL3(q, tag, "")
}

// homeFilterURL3 builds a shareable home URL from keyword / tag / date.
// v3.18: date filtering (?date=YYYY-MM-DD) composes with q and tag.
func homeFilterURL3(q, tag, date string) string {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if tag != "" {
		v.Set("tag", tag)
	}
	if date != "" {
		v.Set("date", date)
	}
	if len(v) == 0 {
		return "/"
	}
	return "/?" + v.Encode()
}

// homeFilterURL4 adds a month (?month=YYYY-MM) that only changes which month
// the sidebar calendar displays — unlike ?date= it does not filter the timeline.
func homeFilterURL4(q, tag, date, month string) string {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if tag != "" {
		v.Set("tag", tag)
	}
	if date != "" {
		v.Set("date", date)
	}
	if month != "" {
		v.Set("month", month)
	}
	if len(v) == 0 {
		return "/"
	}
	return "/?" + v.Encode()
}

// calendarDaysFromNotes returns the distinct local dates that have visible
// notes, for the sidebar mini-calendar dots.
func calendarDaysFromNotes(notes []NoteView, loc *time.Location) []CalendarDay {
	counts := map[string]int{}
	for _, n := range notes {
		counts[n.CreatedAt.In(loc).Format("2006-01-02")]++
	}
	out := make([]CalendarDay, 0, len(counts))
	for k, c := range counts {
		out = append(out, CalendarDay{Key: k, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// filterNotes applies the keyword + tag filter over already visibility-filtered notes.
func filterNotes(all []NoteView, q, tag string) []NoteView {
	ql := strings.ToLower(q)
	var out []NoteView
	for _, n := range all {
		if ql != "" {
			hay := strings.ToLower(n.Plain + "\n" + n.ContentRaw + "\n" + n.Author.Username + "\n" + n.Author.DisplayName + "\n" + strings.Join(n.Tags, " "))
			if !strings.Contains(hay, ql) {
				continue
			}
		}
		if tag != "" {
			found := false
			for _, t := range n.Tags {
				if strings.EqualFold(t, tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	all := a.visibleNotes(r.Context(), viewer, now)

	q := truncateRunes(strings.TrimSpace(r.URL.Query().Get("q")), 100)
	q = strings.TrimSuffix(q, "…")
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if len([]rune(tag)) > 30 {
		tag = string([]rune(tag)[:30])
	}
	date, _ := a.parseDateParam(r.URL.Query().Get("date"), now)

	tags := allVisibleTags(all)
	for i := range tags {
		tags[i].Active = tag != "" && strings.EqualFold(tags[i].Name, tag)
		tags[i].Href = homeFilterURL3(q, tags[i].Name, date)
	}

	notes := filterNotes(all, q, tag)
	if date != "" {
		filtered := notes[:0]
		for _, n := range notes {
			if n.CreatedAt.In(a.loc).Format("2006-01-02") == date {
				filtered = append(filtered, n)
			}
		}
		notes = filtered
	}

	title := a.Settings()["site_title"]
	switch {
	case q != "":
		title = "搜索：" + q
	case tag != "":
		title = "标签：" + tag
	case date != "":
		title = "日期：" + date
	}
	b := a.newBase(r, "home", title, "home")
	b.SearchQuery = q

	page := &HomePage{
		PageBase:     b,
		Groups:       groupByDate(notes, now, a.loc),
		TotalVisible: len(all),
		InitialBatch: 20,
		Query:        q,
		Tag:          tag,
		Date:         date,
		Tags:         tags,
		HasFilter:    q != "" || tag != "" || date != "",
		Total:        len(notes),
		AllTagsURL:   homeFilterURL3(q, "", date),
		ClearURL:     "/",
	}
	if page.HasFilter {
		parts := []string{fmt.Sprintf("共找到 %d 条结果", len(notes))}
		if tag != "" {
			parts = append(parts, "标签："+tag)
		}
		if q != "" {
			parts = append(parts, "关键词："+q)
		}
		if date != "" {
			parts = append(parts, "日期："+date)
		}
		page.FilterText = strings.Join(parts, " · ")
	}
	a.render(w, r, "home", http.StatusOK, page)
}

// DetailPage is the note detail page model.
type DetailPage struct {
	PageBase
	Note    NoteView
	Related []NoteView
}

func (a *App) handleDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		a.handleNotFound(w, r)
		return
	}
	now := time.Now()
	viewer := viewerFromCtx(r)
	note := a.findNoteByID(r.Context(), viewer, id, now)
	if note == nil {
		a.handleNotFound(w, r)
		return
	}
	all := a.visibleNotes(r.Context(), viewer, now)
	var related []NoteView
	for _, n := range all {
		if n.ID == note.ID {
			continue
		}
		if n.Author.Username == note.Author.Username && len(related) < 3 {
			related = append(related, n)
		}
	}
	title := truncateRunes(note.Plain, 26)
	if title == "" {
		title = fmt.Sprintf("笔记 #%d", note.ID)
	}
	page := &DetailPage{
		PageBase: a.newBase(r, "detail", title, "home"),
		Note:     *note,
		Related:  related,
	}
	a.render(w, r, "detail", http.StatusOK, page)
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// ProfileView is the profile header model.
type ProfileView struct {
	Author     AuthorView
	JoinedText string
	NoteCount  int
	Kind       string
	IsSelf     bool
}

// ProfilePage is the user profile page model.
type ProfilePage struct {
	PageBase
	Profile     ProfileView
	Heatmap     HeatmapView
	Notes       []NoteView
	FilterDate  string
	FilterLabel string
	AllCount    int
	Username    string
}

func (a *App) handleProfile(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(chi.URLParam(r, "username"))
	if username == "" || len(username) > 64 {
		a.handleNotFound(w, r)
		return
	}
	now := time.Now()
	viewer := viewerFromCtx(r)
	loc := a.loc

	var (
		author   AuthorView
		authorID int64
		isDemo   bool
		realUser *store.User
		joined   string
		kind     = "demo"
	)
	if a.DB() != nil {
		if u, err := store.GetUserByUsername(r.Context(), a.DB(), username); err == nil {
			realUser = u
		}
	}
	if realUser != nil {
		kind = "real"
		authorID = realUser.ID
		av := AuthorView{
			ID:          realUser.ID,
			Username:    realUser.Username,
			DisplayName: realUser.EffectiveDisplayName(),
			Role:        realUser.Role,
			IsOwner:     realUser.IsOwner(),
			IsViewer:    viewer != nil && viewer.ID == realUser.ID,
			Avatar:      AvatarView{Initial: initialOf(realUser.EffectiveDisplayName()), Color: demo.AvatarColor(realUser.Username), Name: realUser.EffectiveDisplayName(), URL: avatarURL(realUser.AvatarKey)},
			ProfileURL:  "/u/" + realUser.Username,
		}
		if realUser.TitleID.Valid && a.DB() != nil {
			if t, err := store.GetTitleByID(r.Context(), a.DB(), realUser.TitleID.Int64); err == nil {
				av.Title = &TitleView{ID: t.ID, Name: t.Name, Color: t.Color}
			}
		}
		author = av
		joined = formatAbs(parseStoredTime(realUser.CreatedAt), loc)
	} else {
		da := a.demo.AuthorByUsername(username)
		if da == nil {
			a.handleNotFound(w, r)
			return
		}
		isDemo = true
		author = authorViewFromDemo(da, viewer)
		authorID = da.ID
		joined = "2024 年 3 月"
	}

	allVisible := a.visibleNotes(r.Context(), viewer, now)
	var mine []NoteView
	for _, n := range allVisible {
		if n.Author.ID == authorID && strings.EqualFold(n.Author.Username, author.Username) {
			mine = append(mine, n)
		}
	}

	hm := a.buildHeatmap(author.Username, mine, now, isDemo)
	// M2: for real users, compute heatmap counts from the same visibleTo SQL
	// scope (Asia/Shanghai natural days) so guest/login/author totals never leak.
	if !isDemo && a.DB() != nil {
		viewerID := int64(0)
		if viewer != nil {
			viewerID = viewer.ID
		}
		if counts, cerr := store.HeatmapCounts(r.Context(), a.DB(), authorID, viewerID); cerr == nil {
			byDate := map[string]int{}
			for _, c := range counts {
				byDate[c.Day] = c.Count
			}
			fill := make([]NoteView, 0)
			for _, cell := range hm.Cells {
				if cell.Future {
					continue
				}
				for i := 0; i < byDate[cell.Date]; i++ {
					fill = append(fill, NoteView{CreatedAt: parseStoredTime(cell.Date + "T00:00:00Z")})
				}
			}
			hm = a.buildHeatmap(author.Username, fill, now, false)
		}
	}

	// ?date= filter (ignored silently if malformed or outside the 12-month window).
	dateFilter, ok := a.parseDateParam(r.URL.Query().Get("date"), now)
	filtered := mine
	if ok && dateFilter != "" {
		filtered = nil
		for _, n := range mine {
			if n.CreatedAt.In(loc).Format("2006-01-02") == dateFilter {
				filtered = append(filtered, n)
			}
		}
	}

	page := &ProfilePage{
		PageBase: a.newBase(r, "profile", author.DisplayName+" 的主页", ""),
		Profile: ProfileView{
			Author:     author,
			JoinedText: joined,
			NoteCount:  len(mine),
			Kind:       kind,
			IsSelf:     viewer != nil && viewer.ID == authorID,
		},
		Heatmap:    hm,
		Notes:      filtered,
		FilterDate: dateFilter,
		AllCount:   len(mine),
		Username:   author.Username,
	}
	if ok && dateFilter != "" {
		page.FilterLabel = "正在查看 " + dateFilter + " · 查看全部"
	}
	a.render(w, r, "profile", http.StatusOK, page)
}

// handleSearch is the v3.12 compatibility entry: the standalone search page is
// gone, old /search?q=… links 303 to the home timeline filter.
func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dest := homeFilterURL(
		truncateRunes(strings.TrimSpace(q.Get("q")), 100),
		strings.TrimSpace(q.Get("tag")),
	)
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

// --- Atom feed (/feed.xml) ---

type atomFeed struct {
	XMLName  xml.Name    `xml:"feed"`
	Xmlns    string      `xml:"xmlns,attr"`
	Title    string      `xml:"title"`
	Subtitle string      `xml:"subtitle,omitempty"`
	ID       string      `xml:"id"`
	Updated  string      `xml:"updated"`
	Link     []atomLink  `xml:"link"`
	Author   atomAuthor  `xml:"author"`
	Entries  []atomEntry `xml:"entry"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
	Type string `xml:"type,attr,omitempty"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomEntry struct {
	Title     string         `xml:"title"`
	ID        string         `xml:"id"`
	Link      atomLink       `xml:"link"`
	Updated   string         `xml:"updated"`
	Published string         `xml:"published"`
	Author    atomAuthor     `xml:"author"`
	Content   atomContent    `xml:"content"`
	Category  []atomCategory `xml:"category,omitempty"`
}

type atomContent struct {
	Type string `xml:"type,attr"`
	Body string `xml:",chardata"`
}

type atomCategory struct {
	Term string `xml:"term,attr"`
}

func (a *App) handleFeed(w http.ResponseWriter, r *http.Request) {
	if !a.Installed() {
		a.handleNotFound(w, r)
		return
	}
	now := time.Now()
	loc := a.loc
	// Feeds only ever expose public notes (guest visibility).
	all := a.visibleNotes(r.Context(), nil, now)
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	var picked []NoteView
	for _, n := range all {
		if tag != "" {
			found := false
			for _, t := range n.Tags {
				if strings.EqualFold(t, tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		picked = append(picked, n)
	}
	// The feed is strictly newest-first public notes (not pinned-first).
	sortByCreatedDesc(picked)
	if len(picked) > 20 {
		picked = picked[:20]
	}
	st := a.Settings()
	appURL := a.appURL()
	feed := atomFeed{
		Xmlns:    "http://www.w3.org/2005/Atom",
		Title:    st["site_title"],
		Subtitle: st["site_subtitle"],
		ID:       appURL + "/",
		Updated:  now.UTC().Format(time.RFC3339),
		Link: []atomLink{
			{Href: appURL + "/feed.xml", Rel: "self", Type: "application/atom+xml"},
			{Href: appURL + "/", Rel: "alternate", Type: "text/html"},
		},
		Author: atomAuthor{Name: st["site_title"]},
	}
	for _, n := range picked {
		body := markdown.PlainText(string(n.ContentHTML))
		for i := 0; i < n.ImageCount; i++ {
			body += " 〔图片〕"
		}
		title := truncateRunes(body, 40)
		if title == "" {
			title = fmt.Sprintf("笔记 #%d", n.ID)
		}
		e := atomEntry{
			Title:     title,
			ID:        fmt.Sprintf("%s/m/%d", appURL, n.ID),
			Link:      atomLink{Href: fmt.Sprintf("%s/m/%d", appURL, n.ID), Rel: "alternate", Type: "text/html"},
			Updated:   n.CreatedAt.In(loc).Format(time.RFC3339),
			Published: n.CreatedAt.In(loc).Format(time.RFC3339),
			Author:    atomAuthor{Name: n.Author.DisplayName + " (@" + n.Author.Username + ")"},
			Content:   atomContent{Type: "text", Body: body},
		}
		for _, t := range n.Tags {
			e.Category = append(e.Category, atomCategory{Term: t})
		}
		feed.Entries = append(feed.Entries, e)
	}
	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(feed)
}
