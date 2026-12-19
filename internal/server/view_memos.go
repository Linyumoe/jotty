package server

import (
	"context"
	"html/template"
	"sort"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
)

// buildNoteFromMemo converts a real memo row into the same NoteView the demo
// renderer produces, so cards/details/profile/feed share one template path.
func (a *App) buildNoteFromMemo(ctx context.Context, m *store.Memo, viewer *ViewerView, now time.Time, author AuthorView) NoteView {
	html := a.md.Render(m.Content)
	plain := markdown.PlainText(html)
	loc := a.loc
	created := parseStoredTime(m.CreatedAt)
	nv := NoteView{
		ID:          m.ID,
		Author:      author,
		ContentHTML: template.HTML(html),
		ContentRaw:  m.Content,
		Plain:       plain,
		CreatedAt:   created,
		TimeISO:     created.UTC().Format("2006-01-02T15:04:05Z"),
		TimeText:    relTime(created, now, loc),
		TimeAbs:     formatAbs(created, loc),
		Visibility:  m.Visibility,
		Tags:        m.Tags,
		TagsAttr:    strings.Join(m.Tags, " "),
		Pinned:      m.Pinned,
		Foldable:    markdown.CountChars(plain) > 600 || estimateLines(m.Content) > 12,
		IsOwn:       viewer != nil && viewer.ID == m.UserID,
		IsDemo:      false,
		DetailURL:   "/m/" + int64Str(m.ID),
		CharCount:   markdown.CountChars(plain),
		PinnedLabel: "置顶",
	}
	if m.Pinned {
		nv.PinnedLabel = "取消置顶"
	}
	nv.VisibilityLabel, nv.VisibilityIcon = visibilityMeta(m.Visibility)

	// Reactions from the database + the viewer's active set.
	actorKey := ""
	if viewer != nil {
		actorKey = "u:" + int64Str(viewer.ID)
	}
	if rows, err := store.ReactionCounts(ctx, a.DB(), m.ID); err == nil {
		active := map[string]bool{}
		if actorKey != "" {
			if am, aerr := store.ActiveReactions(ctx, a.DB(), m.ID, actorKey); aerr == nil {
				active = am
			}
		}
		for _, row := range rows {
			nv.Reactions = append(nv.Reactions, ReactionView{Emoji: row.Emoji, Count: row.Count, Active: active[row.Emoji]})
			nv.ReactionTotal += row.Count
		}
	}
	// M3: real images bound to this memo (thumb in list, medium/full for lightbox).
	if rows, err := store.ListImagesByMemo(ctx, a.DB(), m.ID); err == nil {
		for _, im := range rows {
			isGIF := im.Mime == "image/gif"
			fullVariant := "/full"
			if isGIF {
				fullVariant = "/full.gif"
			}
			mediumURL := "/media/" + im.BaseKey + "/medium"
			if isGIF {
				mediumURL = "/media/" + im.BaseKey + "/thumb" // GIF has no medium WebP
			}
			iv := ImageView{
				URL:       "/media/" + im.BaseKey + "/thumb",
				MediumURL: mediumURL,
				FullURL:   "/media/" + im.BaseKey + fullVariant,
				Width:     im.Width,
				Height:    im.Height,
				Color:     im.DominantColor,
				Alt:       "图片",
				IsGIF:     isGIF,
				IsDemo:    false,
			}
			nv.Images = append(nv.Images, iv)
		}
	}
	nv.ImageCount = len(nv.Images)
	applyPermissions(&nv, viewer)
	return nv
}

func (a *App) authorViewFromMemo(m *store.Memo, viewer *ViewerView) AuthorView {
	display := m.DisplayName
	if display == "" {
		display = m.Username
	}
	av := AuthorView{
		ID:             m.UserID,
		Username:       m.Username,
		DisplayName:    display,
		Role:           m.Role,
		IsOwner:        m.Role == "owner",
		ShowOwnerBadge: m.Role == "owner" && !a.ownerBadgeHidden(),
		IsViewer:       viewer != nil && viewer.ID == m.UserID,
		Avatar: AvatarView{
			Initial: initialOf(display),
			Color:   demo.AvatarColor(m.Username),
			Name:    display,
			Size:    "sm",
		},
		ProfileURL: "/u/" + m.Username,
	}
	av.Avatar.URL = avatarURL(m.AvatarKey)
	if m.TitleID.Valid && m.TitleName.Valid {
		av.Title = &TitleView{ID: m.TitleID.Int64, Name: m.TitleName.String, Color: m.TitleColor.String, Icon: m.TitleIcon.String}
	}
	if m.BadgeID.Valid && m.BadgeName.Valid {
		av.Badge = &BadgeView{ID: m.BadgeID.Int64, Name: m.BadgeName.String, Color: m.BadgeColor.String, Icon: m.BadgeIcon.String}
	}
	return av
}

// visibleMemos returns every real memo the viewer may see, already ordered
// pinned-first then newest by SQLite. Demo data is only a pre-install preview
// aid: once the site is installed the production front renders real rows only.
func (a *App) visibleMemos(ctx context.Context, viewer *ViewerView) []store.Memo {
	sqlDB := a.DB()
	if sqlDB == nil || !a.Installed() {
		return nil
	}
	viewerID := int64(0)
	if viewer != nil {
		viewerID = viewer.ID
	}
	rows, err := store.ListAllMemos(ctx, sqlDB, store.MemoFilter{ViewerID: viewerID})
	if err != nil {
		return nil
	}
	return rows
}

// visibleRealNotes converts visible real memos into card views for pages that
// still read a bounded window (detail related notes, profile, feed, admin
// overview). The home timeline uses homeTimeline() with its own cursor paging.
func (a *App) visibleRealNotes(ctx context.Context, viewer *ViewerView, now time.Time) []NoteView {
	sqlDB := a.DB()
	if sqlDB == nil || !a.Installed() {
		return nil
	}
	viewerID := int64(0)
	if viewer != nil {
		viewerID = viewer.ID
	}
	rows, err := store.ListMemos(ctx, sqlDB, store.MemoFilter{ViewerID: viewerID, Limit: 200})
	if err != nil {
		return nil
	}
	out := make([]NoteView, 0, len(rows))
	for i := range rows {
		m := &rows[i]
		out = append(out, a.buildNoteFromMemo(ctx, m, viewer, now, a.authorViewFromMemo(m, viewer)))
	}
	return out
}

// visibleNotes is the unified read path. Production (installed) sites read
// real memos only; the M1 demo dataset is merged solely for an uninstalled
// preview so it never mixes into a live timeline, search, feed or profile.
func (a *App) visibleNotes(ctx context.Context, viewer *ViewerView, now time.Time) []NoteView {
	out := a.visibleRealNotes(ctx, viewer, now)
	if a.Installed() {
		return out
	}
	out = append(out, a.visibleDemoNotes(viewer, now)...)
	sortNotes(out)
	return out
}

// findNoteByID looks up a real memo first (visibility-scoped). Demo notes are
// only reachable before installation, like visibleNotes.
func (a *App) findNoteByID(ctx context.Context, viewer *ViewerView, id int64, now time.Time) *NoteView {
	sqlDB := a.DB()
	if sqlDB != nil && a.Installed() {
		viewerID := int64(0)
		if viewer != nil {
			viewerID = viewer.ID
		}
		if m, err := store.GetVisibleMemo(ctx, sqlDB, id, viewerID); err == nil {
			nv := a.buildNoteFromMemo(ctx, m, viewer, now, a.authorViewFromMemo(m, viewer))
			return &nv
		}
		return nil
	}
	return a.findVisibleNote(viewer, id, now)
}

func int64Str(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// sort by newest for heatmap note lists (real notes appended after demo).
func sortByCreatedDesc(notes []NoteView) {
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].CreatedAt.After(notes[j].CreatedAt) })
}
