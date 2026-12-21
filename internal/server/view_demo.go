package server

import (
	"fmt"
	"html/template"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
)

// authorViewFromDemo converts a demo author into an AuthorView.
func authorViewFromDemo(a *demo.Author, viewer *ViewerView) AuthorView {
	av := AuthorView{
		ID:          a.ID,
		Username:    a.Username,
		DisplayName: a.DisplayName,
		Role:        a.Role,
		IsOwner:     a.Role == "owner",
		ProfileURL:  "/u/" + a.Username,
	}
	av.Avatar = AvatarView{Initial: initialOf(a.DisplayName), Color: demo.AvatarColor(a.Username), Name: a.DisplayName}
	if a.TitleName != "" && a.TitleColor != "" {
		if c, ok := demoColors(a.TitleName, a.TitleColor); ok {
			av.Title = &TitleView{Name: a.TitleName, Color: c}
		} else {
			av.Title = &TitleView{Name: a.TitleName, Color: a.TitleColor}
		}
	}
	// Demo mode has no database: show the built-in「站长」badge on the demo
	// owner so the card looks the same as an installed site (v0.27.0).
	if a.Role == "owner" {
		av.Badge = &BadgeView{Name: store.SystemBadgeName, Color: store.SystemBadgeColor, Icon: store.SystemBadgeIcon, System: true}
	}
	return av
}

func demoColors(name, color string) (string, bool) {
	for _, o := range TitleColorOptions {
		if o.Key == color {
			return color, true
		}
	}
	return "auto", false
}

// authorViewFromViewer converts the logged-in real user into an AuthorView.
func authorViewFromViewer(v *ViewerView) AuthorView {
	av := AuthorView{
		ID:          v.ID,
		Username:    v.Username,
		DisplayName: v.DisplayName,
		Role:        v.Role,
		IsOwner:     v.IsOwner,
		IsViewer:    true,
		Avatar:      AvatarView{Initial: v.Avatar.Initial, Color: v.Avatar.Color, Name: v.DisplayName, URL: v.Avatar.URL},
		ProfileURL:  "/u/" + v.Username,
	}
	if v.Title != nil {
		t := *v.Title
		av.Title = &t
	}
	if v.Badge != nil {
		b := *v.Badge
		av.Badge = &b
	}
	return av
}

// viewerDemoNoteID returns the deterministic ID of a viewer-authored demo note.
func viewerDemoNoteID(viewerID int64, variant int) int64 {
	return 800000 + viewerID*10 + int64(variant)
}

// viewerDemoNotes builds the two notes authored by the logged-in viewer (one public, one private).
func (a *App) viewerDemoNotes(viewer *ViewerView, now time.Time) []NoteView {
	if viewer == nil {
		return nil
	}
	author := authorViewFromViewer(viewer)
	public := demo.Note{
		ID:         viewerDemoNoteID(viewer.ID, 0),
		Content:    "## 欢迎来到 Jotty\n\n这是属于 **" + viewer.DisplayName + "** 的一份演示便签。登录之后，卡片右上角会出现完整的四个操作：*复制链接*、*编辑*、*置顶*、*删除*。\n\n- 试试格式工具栏：**加粗**、*斜体*、~~删除线~~、`行内代码`\n- 支持表格、任务清单与引用\n\n> 写下第一条想法吧，剩下的交给 Jotty。\n\n#Jotty #上手指南",
		Visibility: "public",
		Pinned:     false,
		CreatedAt:  now.Add(-14 * time.Minute),
		Reactions:  map[string]int{"👍": 2, "🎉": 1},
	}
	private := demo.Note{
		ID:         viewerDemoNoteID(viewer.ID, 1),
		Content:    "这是一条**仅自己可见**的演示便签。\n\n除了你，任何人（包括其他管理员）都看不到它；退出登录后访问它的详情页会得到 404。\n\n#私密 #演示",
		Visibility: "private",
		Pinned:     false,
		CreatedAt:  now.Add(-4 * time.Minute),
		Reactions:  map[string]int{"✨": 1},
	}
	out := make([]NoteView, 0, 2)
	for _, n := range []demo.Note{public, private} {
		nn := n
		nn.AuthorID = viewer.ID
		// Demo notes keep #tags in their source text; show the cleaned body
		// and the extracted tags (same split as real notes).
		nn.Content, nn.Tags = markdown.ScanTagsAndClean(nn.Content)
		out = append(out, a.buildNoteFromDemo(&nn, author, viewer, now, true))
	}
	return out
}

func visibilityMeta(vis string) (label, icon string) {
	switch vis {
	case "login":
		return "登录可见", "group"
	case "private":
		return "仅自己可见", "lock"
	default:
		return "", ""
	}
}

// buildNoteFromDemo renders a demo note for a viewer, computing permissions.
func (a *App) buildNoteFromDemo(n *demo.Note, author AuthorView, viewer *ViewerView, now time.Time, isOwn bool) NoteView {
	html := a.md.Render(n.Content)
	plain := markdown.PlainText(html)
	loc := a.loc
	chars := markdown.CountChars(plain)
	lines := estimateLines(n.Content)
	nv := NoteView{
		ID:          n.ID,
		Author:      author,
		ContentHTML: template.HTML(html),
		ContentRaw:  n.Content,
		Plain:       plain,
		CreatedAt:   n.CreatedAt,
		TimeISO:     n.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		TimeText:    relTime(n.CreatedAt, now, loc),
		TimeAbs:     formatAbs(n.CreatedAt, loc),
		Visibility:  n.Visibility,
		Tags:        n.Tags,
		TagsAttr:    strings.Join(n.Tags, " "),
		Pinned:      n.Pinned,
		Foldable:    chars > 600 || lines > 12,
		IsOwn:       isOwn,
		IsDemo:      true,
		DetailURL:   fmt.Sprintf("/m/%d", n.ID),
		CharCount:   chars,
		ImageCount:  len(n.Images),
		PinnedLabel: "取消置顶",
	}
	if !n.Pinned {
		nv.PinnedLabel = "置顶"
	}
	nv.VisibilityLabel, nv.VisibilityIcon = visibilityMeta(n.Visibility)
	for _, im := range n.Images {
		nv.Images = append(nv.Images, ImageView{URL: im.Src(), FullURL: im.Src(), Width: im.Width, Height: im.Height, Color: im.Color, Alt: im.Alt, IsDemo: true})
	}
	// Stable reaction ordering: demo map order is random, so sort by whitelist first then count desc.
	keys := make([]string, 0, len(n.Reactions))
	for k := range n.Reactions {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		wi, wj := emojiRank(keys[i]), emojiRank(keys[j])
		if wi != wj {
			return wi < wj
		}
		return n.Reactions[keys[i]] > n.Reactions[keys[j]]
	})
	for _, k := range keys {
		cnt := n.Reactions[k]
		nv.Reactions = append(nv.Reactions, ReactionView{Emoji: k, Count: cnt})
		nv.ReactionTotal += cnt
	}
	applyPermissions(&nv, viewer)
	return nv
}

func emojiRank(e string) int {
	for i, w := range demo.ReactionWhitelist {
		if w == e {
			return i
		}
	}
	return len(demo.ReactionWhitelist) + 1
}

func applyPermissions(n *NoteView, viewer *ViewerView) {
	n.CanCopy, n.CanEdit, n.CanPin, n.CanDelete = false, false, false, false
	if viewer == nil {
		n.CanCopy = true
		n.ActionCount = 1
		return
	}
	n.CanCopy = true
	if n.Author.ID == viewer.ID {
		n.CanEdit, n.CanPin, n.CanDelete = true, true, true
		n.IsOwn = true
	} else if viewer.IsOwner && n.Visibility != "private" {
		n.CanDelete = true
	}
	n.ActionCount = b2i(n.CanCopy) + b2i(n.CanEdit) + b2i(n.CanPin) + b2i(n.CanDelete)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// estimateLines estimates rendered visual lines for the fold heuristic.
func estimateLines(md string) int {
	lines := 0
	inCode := false
	for _, ln := range strings.Split(md, "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "```") {
			inCode = !inCode
			lines++
			continue
		}
		if t == "" {
			continue
		}
		if inCode {
			lines++
			continue
		}
		if strings.HasPrefix(t, "|") && strings.Contains(t, "---") {
			continue
		}
		r := utf8.RuneCountInString(t)
		per := 40
		if strings.HasPrefix(t, "#") {
			per = 26
		}
		n := (r + per - 1) / per
		if n < 1 {
			n = 1
		}
		lines += n
	}
	return lines
}

// visibleDemoNotes returns every demo note visible to the viewer, sorted pinned-first then newest.
func (a *App) visibleDemoNotes(viewer *ViewerView, now time.Time) []NoteView {
	out := make([]NoteView, 0, len(a.demo.Notes)+2)
	for i := range a.demo.Notes {
		n := &a.demo.Notes[i]
		author := a.demo.Author(n.AuthorID)
		if author == nil {
			continue
		}
		visible := false
		switch n.Visibility {
		case "public":
			visible = true
		case "login":
			visible = viewer != nil
		case "private":
			visible = viewer != nil && n.AuthorID == viewer.ID
		}
		if !visible {
			continue
		}
		av := authorViewFromDemo(author, viewer)
		out = append(out, a.buildNoteFromDemo(n, av, viewer, now, false))
	}
	out = append(out, a.viewerDemoNotes(viewer, now)...)
	sortNotes(out)
	return out
}

func sortNotes(notes []NoteView) {
	sort.SliceStable(notes, func(i, j int) bool {
		if notes[i].Pinned != notes[j].Pinned {
			return notes[i].Pinned
		}
		if !notes[i].CreatedAt.Equal(notes[j].CreatedAt) {
			return notes[i].CreatedAt.After(notes[j].CreatedAt)
		}
		return notes[i].ID > notes[j].ID
	})
}

// findVisibleNote returns one visible note by ID (nil = not found -> 404).
func (a *App) findVisibleNote(viewer *ViewerView, id int64, now time.Time) *NoteView {
	for i := range a.demo.Notes {
		n := &a.demo.Notes[i]
		if n.ID != id {
			continue
		}
		visible := false
		switch n.Visibility {
		case "public":
			visible = true
		case "login":
			visible = viewer != nil
		case "private":
			visible = viewer != nil && n.AuthorID == viewer.ID
		}
		if !visible {
			return nil
		}
		author := a.demo.Author(n.AuthorID)
		if author == nil {
			return nil
		}
		av := authorViewFromDemo(author, viewer)
		nv := a.buildNoteFromDemo(n, av, viewer, now, false)
		return &nv
	}
	vnotes := a.viewerDemoNotes(viewer, now)
	for i := range vnotes {
		if vnotes[i].ID == id {
			nv := vnotes[i]
			return &nv
		}
	}
	return nil
}

// NoteGroup is a date-grouped batch of cards.
type NoteGroup struct {
	Key     string
	Label   string
	Weekday string
	Notes   []NoteView
}

// groupByDate groups ordered notes by local calendar day (site timezone on server;
// the client regroups by browser timezone on boot).
func groupByDate(notes []NoteView, now time.Time, loc *time.Location) []NoteGroup {
	var groups []NoteGroup
	ln := now.In(loc)
	todayKey := ln.Format("2006-01-02")
	ydayKey := ln.AddDate(0, 0, -1).Format("2006-01-02")
	for _, n := range notes {
		lt := n.CreatedAt.In(loc)
		key := lt.Format("2006-01-02")
		if len(groups) == 0 || groups[len(groups)-1].Key != key {
			label := fmt.Sprintf("%d月%d日", int(lt.Month()), lt.Day())
			switch key {
			case todayKey:
				label = "今天"
			case ydayKey:
				label = "昨天"
			default:
				if lt.Year() != ln.Year() {
					label = fmt.Sprintf("%d年%d月%d日", lt.Year(), int(lt.Month()), lt.Day())
				}
			}
			weekday := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[int(lt.Weekday())]
			groups = append(groups, NoteGroup{Key: key, Label: label, Weekday: weekday})
		}
		groups[len(groups)-1].Notes = append(groups[len(groups)-1].Notes, n)
	}
	return groups
}

// TagCount is a tag with a count for the home filter bar.
type TagCount struct {
	Name   string
	Count  int
	Active bool
	Href   string // v3.12: home filter URL for this tag
}
