package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// M2 write endpoints. All POST routes pass through the global CSRF middleware;
// every mutation re-checks ownership against the database (never a client id).

const visitorCookieName = "jotty_visitor"

// visitorKey returns the signed actor key for reaction writes. Logged-in users
// are keyed by u:{id}; guests get a signed, year-long jotty_visitor cookie.
func (a *App) visitorKey(w http.ResponseWriter, r *http.Request) (string, error) {
	if u := userFromCtx(r); u != nil {
		return "u:" + strconv.FormatInt(u.ID, 10), nil
	}
	secret := ""
	if c := a.Config(); c != nil {
		secret = c.SessionSecret
	}
	if c, err := r.Cookie(visitorCookieName); err == nil && c.Value != "" {
		if raw, verr := auth.VerifySignedValue(secret, c.Value); verr == nil && raw != "" {
			return "v:" + raw, nil
		}
	}
	raw, err := auth.RandomToken(18)
	if err != nil {
		return "", err
	}
	signed := auth.SignValue(secret, raw)
	http.SetCookie(w, &http.Cookie{
		Name:     visitorCookieName,
		Value:    signed,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().AddDate(1, 0, 0),
		MaxAge:   365 * 24 * 3600,
	})
	return "v:" + raw, nil
}

// memoMutateResult is returned to JS callers on success.
type memoMutateResult struct {
	OK      bool   `json:"ok"`
	ID      int64  `json:"id,omitempty"`
	Active  bool   `json:"active"`
	Count   int    `json:"count"`
	Message string `json:"message,omitempty"`
}

func writeMemoResult(w http.ResponseWriter, status int, v memoMutateResult) {
	writeJSON(w, status, v)
}

// handleMemoCreate persists a new note for the logged-in viewer (POST /memo/new).
func (a *App) handleMemoCreate(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMemoResult(w, http.StatusUnauthorized, memoMutateResult{Message: "请先登录"})
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "数据库尚未初始化"})
		return
	}
	content, visibility, tags, imageKeys, ok := a.parseMemoBody(w, r)
	if !ok {
		return
	}
	// Posting rate limit: 20/hour per user.
	allowed, _, retryAfter, err := store.HitRateLimit(r.Context(), sqlDB,
		"post:u:"+strconv.FormatInt(u.ID, 10), time.Hour, 20, time.Now())
	if err != nil || !allowed {
		if !allowed {
			w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		}
		writeMemoResult(w, http.StatusTooManyRequests, memoMutateResult{Message: "发布过于频繁，请稍后再试"})
		return
	}
	id, err := store.CreateMemo(r.Context(), sqlDB, u.ID, content, visibility, tags)
	if err != nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "发布失败，请稍后再试"})
		return
	}
	if len(imageKeys) > 0 {
		scope := "public"
		if visibility != "public" {
			scope = "private"
		}
		if berr := a.bindImagesWithScope(r.Context(), sqlDB, id, u.ID, imageKeys, scope); berr != nil {
			// Roll back the memo so pending images are not orphaned by a bad bind.
			_, _ = sqlDB.ExecContext(r.Context(), `DELETE FROM memos WHERE id = ? AND user_id = ?`, id, u.ID)
			writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "图片绑定失败，请重试"})
			return
		}
	}
	writeMemoResult(w, http.StatusOK, memoMutateResult{OK: true, ID: id, Message: "笔记已发布"})
}

// splitTagField accepts comma/Chinese-comma/newline/whitespace separated tag
// lists from a form field and returns the individual raw entries.
func splitTagField(values []string) []string {
	var out []string
	for _, v := range values {
		parts := strings.FieldsFunc(v, func(r rune) bool {
			return r == ',' || r == '，' || r == '\n' || r == '\r' || r == '\t' || r == ' '
		})
		out = append(out, parts...)
	}
	return out
}

// parseExplicitTags validates an explicit tag list (JSON tags[] or form tags).
func parseExplicitTags(raw []string) (tags []string, msg string) {
	norm, invalid := markdown.NormalizeTags(raw)
	if len(invalid) > 0 {
		return nil, "标签格式无效：每个标签 1–30 个字符，仅支持文字、数字与 _ - /"
	}
	if len(norm) > markdown.MaxTagsPerMemo {
		return nil, "每条笔记最多添加 10 个标签"
	}
	return norm, ""
}

// parseMemoBody reads content + visibility + optional tags + optional
// imageKeys from either JSON or a form body and validates them. It writes the
// error response itself and returns ok=false.
func (a *App) parseMemoBody(w http.ResponseWriter, r *http.Request) (content, visibility string, tags, imageKeys []string, ok bool) {
	ct := r.Header.Get("Content-Type")
	var rawTags []string
	if strings.Contains(ct, "application/json") {
		r.Body = http.MaxBytesReader(w, r.Body, 128*1024)
		var body struct {
			Content    string   `json:"content"`
			Visibility string   `json:"visibility"`
			ImageKeys  []string `json:"imageKeys"`
			Tags       []string `json:"tags"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "请求格式不正确"})
			return "", "", nil, nil, false
		}
		content, visibility, imageKeys = body.Content, body.Visibility, body.ImageKeys
		rawTags = body.Tags
	} else {
		_ = r.ParseForm()
		content = r.PostFormValue("content")
		visibility = r.PostFormValue("visibility")
		var vals []string
		vals = append(vals, r.PostForm["tags"]...)
		vals = append(vals, r.PostForm["tag"]...)
		rawTags = splitTagField(vals)
	}
	normalizedTags, tagMsg := parseExplicitTags(rawTags)
	if tagMsg != "" {
		writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: tagMsg})
		return "", "", nil, nil, false
	}
	tags = normalizedTags
	for _, k := range imageKeys {
		if !media.ValidateKey(k) {
			writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "图片标识无效"})
			return "", "", nil, nil, false
		}
	}
	if len(imageKeys) > 4 {
		writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "每条笔记最多 4 张图片"})
		return "", "", nil, nil, false
	}
	content = strings.TrimSpace(content)
	if content == "" {
		writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "写点什么再发布吧"})
		return "", "", nil, nil, false
	}
	if len([]rune(content)) > 10000 {
		writeMemoResult(w, http.StatusRequestEntityTooLarge, memoMutateResult{Message: "正文不能超过 10000 个字符"})
		return "", "", nil, nil, false
	}
	if visibility == "" {
		visibility = "public"
	}
	if visibility != "public" && visibility != "login" && visibility != "private" {
		writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "可见范围无效"})
		return "", "", nil, nil, false
	}
	return content, visibility, tags, imageKeys, true
}

// memoIDParam parses and validates the {id} route parameter.
func memoIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "笔记编号无效"})
		return 0, false
	}
	return id, true
}

// handleMemoEdit updates the author's own memo (POST /memo/{id}/edit).
func (a *App) handleMemoEdit(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMemoResult(w, http.StatusUnauthorized, memoMutateResult{Message: "请先登录"})
		return
	}
	id, ok := memoIDParam(w, r)
	if !ok {
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "数据库尚未初始化"})
		return
	}
	// Ownership/visibility guard: only a memo the viewer can see may be edited,
	// then UpdateMemo enforces user_id = viewer.
	existing, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if err != nil || existing.UserID != u.ID {
		writeMemoResult(w, http.StatusNotFound, memoMutateResult{Message: "笔记不存在或无权编辑"})
		return
	}
	content, visibility, tags, imageKeys, ok := a.parseMemoBody(w, r)
	if !ok {
		return
	}
	// M3: migrate image variants when visibility scope changes, and bind any
	// new pending images. Files are moved first, DB is authoritative; on a DB
	// failure we move them back so files and rows stay consistent.
	keys, err := store.ListImagesByMemo(r.Context(), sqlDB, id)
	if err != nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "读取图片失败"})
		return
	}
	newScope := "uploads"
	if visibility != "public" {
		newScope = "private_uploads"
	}
	moved := []string{}
	rollback := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			key := moved[i]
			oldScope := "uploads"
			if newScope == "uploads" {
				oldScope = "private_uploads"
			}
			_ = media.MoveDir(a.DataDir(), newScope, oldScope, key)
		}
	}
	for _, im := range keys {
		oldScope := "uploads"
		if im.StorageScope == "private" {
			oldScope = "private_uploads"
		}
		if oldScope != newScope {
			if err := media.MoveDir(a.DataDir(), oldScope, newScope, im.BaseKey); err != nil {
				rollback()
				writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "迁移图片失败"})
				return
			}
			moved = append(moved, im.BaseKey)
		}
	}
	// Content + visibility + image storage_scope commit in one transaction.
	if err := store.UpdateMemoWithScope(r.Context(), sqlDB, id, u.ID, content, visibility, tags,
		newScope == "private_uploads"); err != nil {
		rollback()
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "保存失败，请稍后再试"})
		return
	}
	if len(imageKeys) > 0 {
		if err := a.bindImagesWithScope(r.Context(), sqlDB, id, u.ID, imageKeys, scopeOfVisibility(newScope)); err != nil {
			writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "图片绑定失败"})
			return
		}
	}
	writeMemoResult(w, http.StatusOK, memoMutateResult{OK: true, ID: id, Message: "已保存"})
}

// handleMemoDelete moves a memo the viewer may delete (the author, or owner
// for any note that is not another user's private note) to the recycle bin
// (POST /memo/{id}/delete). M5: soft delete — restorable/purgeable for 7 days;
// files stay on disk until the note is permanently removed.
func (a *App) handleMemoDelete(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMemoResult(w, http.StatusUnauthorized, memoMutateResult{Message: "请先登录"})
		return
	}
	id, ok := memoIDParam(w, r)
	if !ok {
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "数据库尚未初始化"})
		return
	}
	existing, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if err != nil {
		writeMemoResult(w, http.StatusNotFound, memoMutateResult{Message: "笔记不存在或无权删除"})
		return
	}
	if existing.UserID != u.ID && !u.IsOwner() {
		writeMemoResult(w, http.StatusForbidden, memoMutateResult{Message: "无权删除他人的笔记"})
		return
	}
	if err := store.SoftDeleteMemo(r.Context(), sqlDB, id, u.ID, u.IsOwner()); err != nil {
		writeMemoResult(w, http.StatusNotFound, memoMutateResult{Message: "笔记不存在或无权删除"})
		return
	}
	if u.IsOwner() && existing.UserID != u.ID {
		a.adminLog(r, "note.delete", "将笔记 #"+int64Str(id)+"（作者 @"+existing.Username+"）移入回收站")
	}
	writeMemoResult(w, http.StatusOK, memoMutateResult{OK: true, ID: id, Message: "笔记已移入回收站，7 天内可恢复"})
}

// handleMemoPin toggles pinned state on the author's own memo (POST /memo/{id}/pin).
func (a *App) handleMemoPin(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMemoResult(w, http.StatusUnauthorized, memoMutateResult{Message: "请先登录"})
		return
	}
	id, ok := memoIDParam(w, r)
	if !ok {
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "数据库尚未初始化"})
		return
	}
	existing, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if err != nil || existing.UserID != u.ID {
		writeMemoResult(w, http.StatusNotFound, memoMutateResult{Message: "笔记不存在或无权置顶"})
		return
	}
	if err := store.SetPinned(r.Context(), sqlDB, id, u.ID, !existing.Pinned); err != nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "操作失败，请稍后再试"})
		return
	}
	writeMemoResult(w, http.StatusOK, memoMutateResult{
		OK: true, ID: id, Active: !existing.Pinned,
		Message: map[bool]string{true: "已置顶", false: "已取消置顶"}[!existing.Pinned],
	})
}

// handleMemoReact toggles an emoji reaction (POST /memo/{id}/react). Anonymous
// reactions are only allowed on public notes when the site setting is on.
func (a *App) handleMemoReact(w http.ResponseWriter, r *http.Request) {
	sqlDB := a.DB()
	if sqlDB == nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "数据库尚未初始化"})
		return
	}
	id, ok := memoIDParam(w, r)
	if !ok {
		return
	}
	viewerID := int64(0)
	if u := userFromCtx(r); u != nil {
		viewerID = u.ID
	}
	memo, err := store.GetVisibleMemo(r.Context(), sqlDB, id, viewerID)
	if err != nil {
		// No existence leak: invisible notes return 404.
		writeMemoResult(w, http.StatusNotFound, memoMutateResult{Message: "笔记不存在"})
		return
	}
	if viewerID == 0 && (memo.Visibility != "public" || !store.SettingBool(a.Settings(), "allow_anon_reactions")) {
		writeMemoResult(w, http.StatusForbidden, memoMutateResult{Message: "当前不允许匿名反应"})
		return
	}
	ct := r.Header.Get("Content-Type")
	var emoji string
	if strings.Contains(ct, "application/json") {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var body struct {
			Emoji string `json:"emoji"`
		}
		if derr := json.NewDecoder(r.Body).Decode(&body); derr != nil {
			writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "请求格式不正确"})
			return
		}
		emoji = body.Emoji
	} else {
		_ = r.ParseForm()
		emoji = r.PostFormValue("emoji")
	}
	if !allowedEmoji(emoji) {
		writeMemoResult(w, http.StatusBadRequest, memoMutateResult{Message: "不支持的表情"})
		return
	}
	// Reaction rate limit: 30/min per IP.
	ip := a.clientIP(r)
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB,
		"react:"+ip, time.Minute, 30, time.Now())
	if rlErr != nil || !allowed {
		if !allowed {
			w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		}
		writeMemoResult(w, http.StatusTooManyRequests, memoMutateResult{Message: "操作过于频繁，请稍后再试"})
		return
	}
	actor, err := a.visitorKey(w, r)
	if err != nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "操作失败，请稍后再试"})
		return
	}
	active, err := store.ToggleReaction(r.Context(), sqlDB, id, emoji, actor)
	if err != nil {
		writeMemoResult(w, http.StatusInternalServerError, memoMutateResult{Message: "操作失败，请稍后再试"})
		return
	}
	counts, _ := store.ReactionCounts(r.Context(), sqlDB, id)
	count := 0
	for _, row := range counts {
		if row.Emoji == emoji {
			count = row.Count
			break
		}
	}
	writeMemoResult(w, http.StatusOK, memoMutateResult{OK: true, ID: id, Active: active, Count: count})
}

func allowedEmoji(e string) bool {
	for _, w := range demo.ReactionWhitelist {
		if e == w {
			return true
		}
	}
	return false
}
