package server

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/markdown"
)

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
		if n.ImageCount > 0 {
			body += strings.Repeat(" 〔图片〕", n.ImageCount)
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
