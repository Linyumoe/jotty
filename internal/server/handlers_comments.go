package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/store"
)

const (
	maxCommentRunes    = 500
	commentRatePerHour = 30
)

// CommentView is one comment/reply rendered under a note.
type CommentView struct {
	ID        int64
	Floor     int    // 1-based floor number across the whole thread (v3.49 forum layout)
	ReplyTo   string // parent author's display name for a reply ("回复 @某某" quote)
	ThreadID  int64  // top-level comment id used as parent_id when replying from any floor
	Author    AuthorView
	Content   string
	IsAI      bool
	TimeText  string
	TimeAbs   string
	TimeISO   string
	CanDelete bool
	Replies   []CommentView
}

func (a *App) commentAuthorView(c *store.Comment, viewer *ViewerView) AuthorView {
	display := strings.TrimSpace(c.DisplayName)
	if display == "" {
		display = c.Username
	}
	av := AuthorView{
		ID:          c.UserID,
		Username:    c.Username,
		DisplayName: display,
		Role:        c.Role,
		IsOwner:     c.Role == "owner",
		IsViewer:    viewer != nil && viewer.ID == c.UserID,
		Avatar: AvatarView{
			Initial: initialOf(display),
			Color:   demo.AvatarColor(c.Username),
			Name:    display,
			Size:    "sm",
		},
		ProfileURL: "/u/" + c.Username,
	}
	av.Avatar.URL = avatarURL(c.AvatarKey)
	if c.TitleID.Valid && c.TitleName.Valid {
		av.Title = &TitleView{ID: c.TitleID.Int64, Name: c.TitleName.String, Color: c.TitleColor.String, Icon: c.TitleIcon.String}
	}
	if c.BadgeID.Valid && c.BadgeName.Valid {
		av.Badge = &BadgeView{ID: c.BadgeID.Int64, Name: c.BadgeName.String, Color: c.BadgeColor.String, Icon: c.BadgeIcon.String}
	}
	return av
}

func (a *App) buildCommentViews(rows []*store.Comment, viewer *ViewerView, now time.Time) []CommentView {
	loc := a.loc
	mk := func(c *store.Comment) CommentView {
		t := parseStoredTime(c.CreatedAt)
		cv := CommentView{
			ID:        c.ID,
			Author:    a.commentAuthorView(c, viewer),
			Content:   c.Content,
			IsAI:      c.IsAI,
			TimeText:  relTime(t, now, loc),
			TimeAbs:   formatAbs(t, loc),
			TimeISO:   t.UTC().Format("2006-01-02T15:04:05Z"),
			CanDelete: viewer != nil && (viewer.IsOwner || viewer.ID == c.UserID),
		}
		return cv
	}
	top := []CommentView{}
	index := map[int64]int{}
	for _, c := range rows {
		if !c.ParentID.Valid {
			index[c.ID] = len(top)
			top = append(top, mk(c))
		}
	}
	for _, c := range rows {
		if c.ParentID.Valid {
			if i, ok := index[c.ParentID.Int64]; ok {
				cv := mk(c)
				cv.ReplyTo = top[i].Author.DisplayName
				top[i].Replies = append(top[i].Replies, cv)
			}
		}
	}
	return top
}

// detailComments loads and groups comments for a memo; errors degrade to none.
func (a *App) detailComments(ctx context.Context, memoID int64, viewer *ViewerView, now time.Time) ([]CommentView, int) {
	sqlDB := a.DB()
	if sqlDB == nil || !a.Installed() {
		return nil, 0
	}
	rows, err := store.ListComments(ctx, sqlDB, memoID)
	if err != nil {
		return nil, 0
	}
	top := a.buildCommentViews(rows, viewer, now)
	total := 0
	for i := range top {
		total += 1 + len(top[i].Replies)
	}
	return top, total
}

func (a *App) buildDetailPage(r *http.Request, id int64, commentErr, draft string) (*DetailPage, bool) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	note := a.findNoteByID(r.Context(), viewer, id, now)
	if note == nil {
		return nil, false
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
		title = "笔记 #" + int64Str(note.ID)
	}
	comments, total := a.detailComments(r.Context(), id, viewer, now)
	flat := make([]CommentView, 0, total)
	for _, top := range comments {
		cv := top
		cv.Floor = len(flat) + 1
		cv.ThreadID = top.ID
		cv.Replies = nil
		flat = append(flat, cv)
		for _, reply := range top.Replies {
			rv := reply
			rv.Floor = len(flat) + 1
			rv.ThreadID = top.ID
			flat = append(flat, rv)
		}
	}
	page := &DetailPage{
		PageBase:      a.newBase(r, "detail", title, "home"),
		Note:          *note,
		Related:       related,
		Comments:      comments,
		FlatComments:  flat,
		CommentCount:  total,
		CanComment:    viewer != nil,
		CommentAction: "/memo/" + int64Str(id) + "/comments",
		CommentError:  commentErr,
		CommentDraft:  draft,
	}
	return page, true
}

// handleDetail renders the note detail page (GET /m/{id}).
func (a *App) handleDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		a.handleNotFound(w, r)
		return
	}
	page, ok := a.buildDetailPage(r, id, "", "")
	if !ok {
		a.handleNotFound(w, r)
		return
	}
	a.render(w, r, "detail", http.StatusOK, page)
}

// handleCommentCreate creates a top-level comment or a one-level reply
// (POST /memo/{id}/comments). Visitors (not logged in) cannot comment.
func (a *App) handleCommentCreate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		a.handleNotFound(w, r)
		return
	}
	u := userFromCtx(r)
	if u == nil {
		http.Redirect(w, r, "/login?next="+urlQueryEscape("/m/"+int64Str(id)), http.StatusSeeOther)
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	fail := func(status int, msg, draft string) {
		page, ok := a.buildDetailPage(r, id, msg, draft)
		if !ok {
			a.handleNotFound(w, r)
			return
		}
		a.render(w, r, "detail", status, page)
	}
	if _, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID); err != nil {
		a.handleNotFound(w, r)
		return
	}
	_ = r.ParseForm()
	content := strings.TrimSpace(r.PostFormValue("content"))
	parentID := int64(0)
	if raw := strings.TrimSpace(r.PostFormValue("parent_id")); raw != "" {
		pid, perr := strconv.ParseInt(raw, 10, 64)
		if perr != nil || pid <= 0 {
			fail(http.StatusBadRequest, "回复的评论不存在", content)
			return
		}
		parentID = pid
	}
	if n := utf8.RuneCountInString(content); n < 1 || n > maxCommentRunes {
		fail(http.StatusBadRequest, "评论需为 1–500 个字符", content)
		return
	}
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB,
		"comment:u:"+strconv.FormatInt(u.ID, 10), time.Hour, commentRatePerHour, time.Now())
	if rlErr != nil || !allowed {
		if !allowed {
			w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		}
		fail(http.StatusTooManyRequests, "评论过于频繁，请稍后再试", content)
		return
	}
	isAI, _ := store.IsPersonaUser(r.Context(), sqlDB, u.ID)
	if _, err := store.CreateComment(r.Context(), sqlDB, id, u.ID, parentID, content, isAI); err != nil {
		if errors.Is(err, store.ErrBadParent) {
			fail(http.StatusBadRequest, "回复的评论不存在或层级过深", content)
			return
		}
		fail(http.StatusInternalServerError, "评论发布失败，请稍后再试", content)
		return
	}
	http.Redirect(w, r, "/m/"+int64Str(id)+"#comments", http.StatusSeeOther)
}

// handleCommentDelete removes a comment (owner can delete any comment, a
// member can delete their own). Replies cascade in the database.
func (a *App) handleCommentDelete(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "请先登录"})
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "数据库尚未初始化"})
		return
	}
	memoID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || memoID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "笔记编号无效"})
		return
	}
	cid, err := strconv.ParseInt(chi.URLParam(r, "cid"), 10, 64)
	if err != nil || cid <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "评论编号无效"})
		return
	}
	c, err := store.GetComment(r.Context(), sqlDB, cid)
	if err != nil || c.MemoID != memoID {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "message": "评论不存在"})
		return
	}
	if c.UserID != u.ID && !u.IsOwner() {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "message": "无权删除他人的评论"})
		return
	}
	if err := store.DeleteComment(r.Context(), sqlDB, cid); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "message": "评论不存在"})
		return
	}
	if u.IsOwner() && c.UserID != u.ID {
		a.adminLog(r, "comment.delete", "删除笔记 #"+int64Str(memoID)+" 下 @"+c.Username+" 的评论 #"+int64Str(cid))
	}
	if strings.Contains(r.Header.Get("Accept"), "application/json") || r.Header.Get("X-Requested-With") == "fetch" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "评论已删除"})
		return
	}
	http.Redirect(w, r, "/m/"+int64Str(memoID)+"#comments", http.StatusSeeOther)
}
