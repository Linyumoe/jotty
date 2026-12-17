package server

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
)

// HomePage is the timeline page model.
type HomePage struct {
	PageBase
	Groups       []NoteGroup
	TotalVisible int
	InitialBatch int
}

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	notes := a.visibleDemoNotes(viewer, now)
	b := a.newBase(r, "home", a.Settings()["site_title"], "home")
	page := &HomePage{
		PageBase:     b,
		Groups:       groupByDate(notes, now, a.loc),
		TotalVisible: len(notes),
		InitialBatch: 20,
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
	note := a.findVisibleNote(viewer, id, now)
	if note == nil {
		a.handleNotFound(w, r)
		return
	}
	all := a.visibleDemoNotes(viewer, now)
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
			Avatar:      AvatarView{Initial: initialOf(realUser.EffectiveDisplayName()), Color: demo.AvatarColor(realUser.Username), Name: realUser.EffectiveDisplayName()},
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

	allVisible := a.visibleDemoNotes(viewer, now)
	var mine []NoteView
	for _, n := range allVisible {
		if n.Author.ID == authorID && strings.EqualFold(n.Author.Username, author.Username) {
			mine = append(mine, n)
		}
	}

	hm := a.buildHeatmap(author.Username, mine, now, isDemo)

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

// SearchPage is the search results page model.
type SearchPage struct {
	PageBase
	Query     string
	Tag       string
	Notes     []NoteView
	Tags      []TagCount
	Total     int
	HasFilter bool
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	q := truncateRunes(strings.TrimSpace(r.URL.Query().Get("q")), 100)
	q = strings.TrimSuffix(q, "…")
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if len([]rune(tag)) > 30 {
		tag = string([]rune(tag)[:30])
	}
	all := a.visibleDemoNotes(viewer, now)
	tags := allVisibleTags(all)
	for i := range tags {
		tags[i].Active = tag != "" && strings.EqualFold(tags[i].Name, tag)
	}
	ql := strings.ToLower(q)
	var results []NoteView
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
		results = append(results, n)
	}
	title := "搜索"
	if q != "" {
		title = "搜索：" + q
	} else if tag != "" {
		title = "标签：" + tag
	}
	page := &SearchPage{
		PageBase:  a.newBase(r, "search", title, "search"),
		Query:     q,
		Tag:       tag,
		Notes:     results,
		Tags:      tags,
		Total:     len(results),
		HasFilter: q != "" || tag != "",
	}
	page.PageBase.SearchQuery = q
	a.render(w, r, "search", http.StatusOK, page)
}

// DiscoverPage is the discovery page model.
type DiscoverPage struct {
	PageBase
	Random     *NoteView
	TodayInYear []NoteView
	Featured   []NoteView
	Tags       []TagCount
	Lucky      int64
}

func (a *App) handleDiscover(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	loc := a.loc
	all := a.visibleDemoNotes(viewer, now)
	tags := allVisibleTags(all)

	// Random wander among visible notes.
	var randNote *NoteView
	lucky, _ := strconv.ParseInt(r.URL.Query().Get("lucky"), 10, 64)
	if lucky <= 0 {
		lucky = now.Unix()/7 + 1
	}
	if len(all) > 0 {
		idx := int(lucky % int64(len(all)))
		if idx < 0 {
			idx = -idx
		}
		n := all[idx]
		randNote = &n
	}

	// "那年今日": notes from earlier years on the same month/day.
	nowL := now.In(loc)
	var onThisDay []NoteView
	for _, n := range all {
		if n.Author.IsViewer {
			continue
		}
		lt := n.CreatedAt.In(loc)
		if lt.Month() == nowL.Month() && lt.Day() == nowL.Day() && lt.Year() < nowL.Year() {
			onThisDay = append(onThisDay, n)
		}
	}

	// Featured: most reacted notes.
	featured := make([]NoteView, len(all))
	copy(featured, all)
	sort.SliceStable(featured, func(i, j int) bool {
		if featured[i].ReactionTotal != featured[j].ReactionTotal {
			return featured[i].ReactionTotal > featured[j].ReactionTotal
		}
		return featured[i].CreatedAt.After(featured[j].CreatedAt)
	})
	if len(featured) > 3 {
		featured = featured[:3]
	}

	page := &DiscoverPage{
		PageBase:    a.newBase(r, "discover", "发现", "discover"),
		Random:      randNote,
		TodayInYear: onThisDay,
		Featured:    featured,
		Tags:        tags,
		Lucky:       lucky,
	}
	a.render(w, r, "discover", http.StatusOK, page)
}

// --- Atom feed (/feed.xml) ---

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Xmlns   string      `xml:"xmlns,attr"`
	Title   string      `xml:"title"`
	Subtitle string     `xml:"subtitle,omitempty"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Link    []atomLink  `xml:"link"`
	Author  atomAuthor  `xml:"author"`
	Entries []atomEntry `xml:"entry"`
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
	Title     string       `xml:"title"`
	ID        string       `xml:"id"`
	Link      atomLink     `xml:"link"`
	Updated   string       `xml:"updated"`
	Published string       `xml:"published"`
	Author    atomAuthor   `xml:"author"`
	Content   atomContent  `xml:"content"`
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
	all := a.visibleDemoNotes(nil, now)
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
