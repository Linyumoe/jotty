package server

import (
	"context"
	"encoding/base64"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
)

// homeBatchSize is the SPEC §3.1 page size: about 20 notes per batch, with
// scroll-to-bottom loading more on the home timeline.
const homeBatchSize = 20

// timelineCursor is an opaque keyset position in the timeline order
// (pinned DESC, created_at DESC, id DESC). It stays correct when new notes
// are published between batches: already-seen rows are never repeated and
// unseen rows are not skipped.
type timelineCursor struct {
	Pinned  bool
	Created string // canonical stored UTC layout: 2006-01-02T15:04:05Z
	ID      int64
}

func encodeTimelineCursor(m *store.Memo) string {
	p := "0"
	if m.Pinned {
		p = "1"
	}
	raw := p + "|" + m.CreatedAt + "|" + int64Str(m.ID)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// parseTimelineCursor accepts only the exact keyset encoding above. Anything
// else (garbage, truncated, negative id, bad time) is treated as "no cursor"
// so a malformed shared link degrades to the first page instead of an error.
func parseTimelineCursor(raw string) (timelineCursor, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 128 {
		return timelineCursor{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return timelineCursor{}, false
	}
	parts := strings.Split(string(b), "|")
	if len(parts) != 3 || (parts[0] != "0" && parts[0] != "1") {
		return timelineCursor{}, false
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z", parts[1]); err != nil {
		return timelineCursor{}, false
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || id <= 0 {
		return timelineCursor{}, false
	}
	return timelineCursor{Pinned: parts[0] == "1", Created: parts[1], ID: id}, true
}

// afterCursor reports whether m sorts strictly after c in timeline order.
func afterCursor(m *store.Memo, c timelineCursor) bool {
	if m.Pinned != c.Pinned {
		return !m.Pinned // all pinned rows precede all unpinned rows
	}
	mt, ct := parseStoredTime(m.CreatedAt), parseStoredTime(c.Created)
	if !mt.Equal(ct) {
		return mt.Before(ct)
	}
	return m.ID < c.ID
}

// homeURL builds a shareable home URL preserving filters, optional sidebar
// month (display only) and an optional keyset cursor.
func homeURL(q, tag, date, month, before string) string {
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
	if before != "" {
		v.Set("before", before)
	}
	if len(v) == 0 {
		return "/"
	}
	return "/?" + v.Encode()
}

// normalizeSidebarMonth resolves the month shown by the sidebar calendar.
// It is display-only: ?month= never filters the timeline.
func normalizeSidebarMonth(raw, curDate string, now time.Time, loc *time.Location) string {
	monthKey := strings.TrimSpace(raw)
	if len(monthKey) != 7 || monthKey[4] != '-' {
		monthKey = ""
	}
	if monthKey == "" {
		monthKey = now.In(loc).Format("2006-01")
		if curDate != "" {
			monthKey = curDate[:7]
		}
	}
	return monthKey
}

// homeMemo is the lightweight filter record for one visible real memo. Only
// the requested page is later expanded into full NoteViews.
type homeMemo struct {
	m       store.Memo
	tags    []string
	created time.Time
}

type homeTimelineResult struct {
	Notes        []NoteView
	AllTags      []TagCount
	Total        int // filtered count
	TotalVisible int
	Loaded       int // rows covered up to the end of this batch
	HasMore      bool
	NextCursor   string
}

// tagsFromMemos mirrors allVisibleTags over raw memo rows (tags parsed from
// content, case-insensitive key with original casing, count desc then name).
func tagsFromMemos(memos []store.Memo) []TagCount {
	order := []string{}
	counts := map[string]int{}
	names := map[string]string{}
	for i := range memos {
		for _, t := range markdown.ExtractTags(memos[i].Content) {
			k := strings.ToLower(t)
			if _, ok := counts[k]; !ok {
				order = append(order, k)
				names[k] = t
			}
			counts[k]++
		}
	}
	out := make([]TagCount, 0, len(order))
	for _, k := range order {
		out = append(out, TagCount{Name: names[k], Count: counts[k]})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// calendarDaysFromMemos returns the distinct local dates that have visible
// memos, for the sidebar mini-calendar dots.
func calendarDaysFromMemos(memos []store.Memo, loc *time.Location) []CalendarDay {
	counts := map[string]int{}
	for i := range memos {
		counts[parseStoredTime(memos[i].CreatedAt).In(loc).Format("2006-01-02")]++
	}
	out := make([]CalendarDay, 0, len(counts))
	for k, c := range counts {
		out = append(out, CalendarDay{Key: k, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// homeTimeline computes the filtered timeline slice for one request.
//
// Filtering keeps the exact semantics of keyword (?q=), tag (?tag=) and local
// day (?date=) over the viewer's visible real memos; the filtered list is then
// cut by keyset cursor and only the resulting batch is expanded to NoteViews
// (reaction/image queries run for that batch alone).
func (a *App) homeTimeline(ctx context.Context, viewer *ViewerView, now time.Time, q, tag, date, before string) homeTimelineResult {
	all := a.visibleMemos(ctx, viewer)
	items := make([]homeMemo, len(all))
	for i := range all {
		items[i] = homeMemo{
			m:       all[i],
			tags:    markdown.ExtractTags(all[i].Content),
			created: parseStoredTime(all[i].CreatedAt),
		}
	}

	ql := strings.ToLower(q)
	filtered := make([]homeMemo, 0, len(items))
	for i := range items {
		it := &items[i]
		if tag != "" {
			found := false
			for _, t := range it.tags {
				if strings.EqualFold(t, tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if date != "" && it.created.In(a.loc).Format("2006-01-02") != date {
			continue
		}
		if ql != "" {
			plain := markdown.PlainText(a.md.Render(it.m.Content))
			hay := strings.ToLower(plain + "\n" + it.m.Content + "\n" + it.m.Username + "\n" + it.m.DisplayName + "\n" + strings.Join(it.tags, " "))
			if !strings.Contains(hay, ql) {
				continue
			}
		}
		filtered = append(filtered, *it)
	}

	start := 0
	if cur, ok := parseTimelineCursor(before); ok {
		start = len(filtered)
		for i := range filtered {
			if afterCursor(&filtered[i].m, cur) {
				start = i
				break
			}
		}
	}
	end := start + homeBatchSize
	if end > len(filtered) {
		end = len(filtered)
	}
	pageItems := filtered[start:end]

	notes := make([]NoteView, 0, len(pageItems))
	for i := range pageItems {
		m := pageItems[i].m
		notes = append(notes, a.buildNoteFromMemo(ctx, &m, viewer, now, authorViewFromMemo(&m, viewer)))
	}

	res := homeTimelineResult{
		Notes:        notes,
		AllTags:      tagsFromMemos(all),
		Total:        len(filtered),
		TotalVisible: len(items),
		Loaded:       end,
		HasMore:      end < len(filtered),
	}
	if res.HasMore && len(pageItems) > 0 {
		last := pageItems[len(pageItems)-1].m
		res.NextCursor = encodeTimelineCursor(&last)
	}
	return res
}

// handleTimelineBatch serves the next timeline batch as an HTML fragment for
// scroll-to-bottom loading. It shares filtering, visibility and cursor logic
// with handleHome; the fragment carries only new groups plus the next cursor.
func (a *App) handleTimelineBatch(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	q := truncateRunes(strings.TrimSpace(r.URL.Query().Get("q")), 100)
	q = strings.TrimSuffix(q, "…")
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if len([]rune(tag)) > 30 {
		tag = string([]rune(tag)[:30])
	}
	date, _ := a.parseDateParam(r.URL.Query().Get("date"), now)
	before := strings.TrimSpace(r.URL.Query().Get("before"))

	tl := a.homeTimeline(r.Context(), viewer, now, q, tag, date, before)
	data := &HomePage{
		Groups:     groupByDate(tl.Notes, now, a.loc),
		Total:      tl.Total,
		Loaded:     tl.Loaded,
		HasMore:    tl.HasMore,
		NextCursor: tl.NextCursor,
		PageBase: PageBase{
			Page:  "timeline_batch",
			Title: a.Settings()["site_title"],
		},
	}
	tmpl, ok := a.templates["timeline_batch"]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if err := tmpl.ExecuteTemplate(w, "timeline_batch", data); err != nil {
		log.Printf("jotty: render timeline_batch: %v", err)
	}
}
