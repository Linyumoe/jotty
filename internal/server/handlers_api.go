package server

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
	"github.com/go-chi/chi/v5"
)

// v0.24.0 — personal API v1 (SPEC §3.18 / §4.1 / §9 #26).
//
// Every handler authenticates with a personal Bearer token only (never a
// cookie session), enforces the token's scopes, then applies the same
// visibleTo/ownership rules as the web UI inside the store layer. Rate limit
// stays 60 requests/hour per token, shared across all endpoints.

const apiMaxBodyBytes = 128 * 1024

// apiAuthenticate resolves the Bearer token, checks the required scope and
// applies the hourly per-token rate limit. It writes the error itself.
func (a *App) apiAuthenticate(w http.ResponseWriter, r *http.Request, scope string) (*store.APIToken, *store.User, *sql.DB, bool) {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authz) < 7 || !strings.EqualFold(authz[:7], "Bearer ") {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "缺少 Authorization: Bearer 令牌")
		return nil, nil, nil, false
	}
	token := strings.TrimSpace(authz[7:])
	sqlDB := a.DB()
	if token == "" || sqlDB == nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "令牌无效或已吊销")
		return nil, nil, nil, false
	}
	tok, u, err := store.ResolveAPIToken(r.Context(), sqlDB, auth.HashToken(token))
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "令牌无效或已吊销")
		return nil, nil, nil, false
	}
	if scope != "" && !tok.HasScope(scope) {
		apiError(w, http.StatusForbidden, "insufficient_scope", "令牌缺少作用域 "+scope)
		return nil, nil, nil, false
	}
	// 60 requests/hour per token (same bucket for every endpoint).
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB,
		"apitoken:"+strconv.FormatInt(tok.ID, 10), time.Hour, apiTokenMaxHour, time.Now())
	if rlErr != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "服务暂时不可用，请稍后再试")
		return nil, nil, nil, false
	}
	if !allowed {
		w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		apiError(w, http.StatusTooManyRequests, "rate_limited", "API 令牌调用超过 60 次/小时，请稍后再试")
		return nil, nil, nil, false
	}
	_ = store.TouchAPIToken(r.Context(), sqlDB, tok.ID)
	return tok, u, sqlDB, true
}

// decodeAPIBody reads a bounded JSON body into dst; it writes the error itself.
func decodeAPIBody(w http.ResponseWriter, r *http.Request, dst any, hint string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, apiMaxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			apiError(w, http.StatusRequestEntityTooLarge, "body_too_large", "请求体过大")
			return false
		}
		apiError(w, http.StatusBadRequest, "bad_request", hint)
		return false
	}
	return true
}

func apiMemoIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		apiError(w, http.StatusBadRequest, "invalid_id", "笔记编号无效")
		return 0, false
	}
	return id, true
}

func validateAPITags(raw []string) (tags []string, code, msg string) {
	norm, invalid := markdown.NormalizeTags(raw)
	if len(invalid) > 0 {
		return nil, "invalid_tags", "tags 每个标签须为 1–30 个字符，仅支持文字、数字与 _ - /"
	}
	if len(norm) > markdown.MaxTagsPerMemo {
		return nil, "invalid_tags", "每条笔记最多 10 个标签"
	}
	return norm, "", ""
}

func apiMemoJSON(m *store.Memo) map[string]any {
	tags := m.Tags
	if tags == nil {
		tags = []string{}
	}
	return map[string]any{
		"id":         m.ID,
		"content":    m.Content,
		"visibility": m.Visibility,
		"pinned":     m.Pinned,
		"tags":       tags,
		"createdAt":  m.CreatedAt,
		"updatedAt":  m.UpdatedAt,
		"author": map[string]any{
			"id":          m.UserID,
			"username":    m.Username,
			"displayName": m.DisplayName,
		},
	}
}

func (a *App) apiAudit(r *http.Request, sqlDB *sql.DB, userID int64, tok *store.APIToken, action, detail string) {
	if sqlDB == nil || tok == nil {
		return
	}
	_ = store.InsertAdminLog(r.Context(), sqlDB, userID, action,
		"API 令牌 "+tok.TokenPrefix+"…（ID #"+strconv.FormatInt(tok.ID, 10)+"）："+detail, a.clientIP(r))
}

// encodeAPICursor/decodeAPICursor use an opaque base64url offset cursor so the
// list API can paginate without leaking SQL/ordering details.
func encodeAPICursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeAPICursor(raw string) (int, bool) {
	if raw == "" {
		return 0, true
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(string(b))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func validAPIDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// handleAPIMe implements GET /api/v1/me (any valid token, no extra scope).
func (a *App) handleAPIMe(w http.ResponseWriter, r *http.Request) {
	tok, u, _, ok := a.apiAuthenticate(w, r, "")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"user": map[string]any{
			"id":          u.ID,
			"username":    u.Username,
			"displayName": u.DisplayName,
			"role":        u.Role,
			"isOwner":     u.IsOwner(),
		},
		"token": map[string]any{
			"id":     tok.ID,
			"name":   tok.Name,
			"prefix": tok.TokenPrefix,
			"scopes": tok.Scopes,
		},
		"scopes":    tok.Scopes,
		"rateLimit": map[string]any{"maxPerHour": apiTokenMaxHour},
	})
}

// handleAPITags implements GET /api/v1/tags (scope tags:read).
func (a *App) handleAPITags(w http.ResponseWriter, r *http.Request) {
	_, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeTagsRead)
	if !ok {
		return
	}
	memos, err := store.ListAllMemos(r.Context(), sqlDB, store.MemoFilter{ViewerID: u.ID})
	if err != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "读取标签失败，请稍后再试")
		return
	}
	counts := tagsFromMemos(memos)
	items := make([]map[string]any, 0, len(counts))
	for _, t := range counts {
		items = append(items, map[string]any{"name": t.Name, "count": t.Count})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tags": items})
}

// handleAPICreateMemo implements POST /api/v1/memos (scope memos:write).
func (a *App) handleAPICreateMemo(w http.ResponseWriter, r *http.Request) {
	tok, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosWrite)
	if !ok {
		return
	}
	var body struct {
		Content    string   `json:"content"`
		Visibility string   `json:"visibility"`
		ImageKeys  []string `json:"imageKeys"`
		Tags       []string `json:"tags"`
	}
	if !decodeAPIBody(w, r, &body, "请求体必须是 JSON：{content, visibility?, tags?, imageKeys?}") {
		return
	}
	apiTags, code, msg := validateAPITags(body.Tags)
	if code != "" {
		apiError(w, http.StatusBadRequest, code, msg)
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		apiError(w, http.StatusBadRequest, "invalid_content", "正文不能为空")
		return
	}
	if len([]rune(content)) > 10000 {
		apiError(w, http.StatusRequestEntityTooLarge, "content_too_long", "正文不能超过 10000 个字符")
		return
	}
	visibility := strings.TrimSpace(body.Visibility)
	if visibility == "" {
		visibility = "public"
	}
	if visibility != "public" && visibility != "login" && visibility != "private" {
		apiError(w, http.StatusBadRequest, "invalid_visibility", "visibility 只能是 public / login / private")
		return
	}
	if len(body.ImageKeys) > 4 {
		apiError(w, http.StatusBadRequest, "invalid_images", "每条笔记最多 4 张图片")
		return
	}
	for _, k := range body.ImageKeys {
		if !media.ValidateKey(k) {
			apiError(w, http.StatusBadRequest, "invalid_images", "图片标识无效")
			return
		}
	}
	_, mergedTags := markdown.CleanContentAndMergeTags(content, apiTags)
	id, err := store.CreateMemo(r.Context(), sqlDB, u.ID, content, visibility, apiTags)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "发布失败，请稍后再试")
		return
	}
	if len(body.ImageKeys) > 0 {
		scope := "public"
		if visibility != "public" {
			scope = "private"
		}
		if berr := a.bindImagesWithScope(r.Context(), sqlDB, id, u.ID, body.ImageKeys, scope); berr != nil {
			_, _ = sqlDB.ExecContext(r.Context(), `DELETE FROM memos WHERE id = ? AND user_id = ?`, id, u.ID)
			apiError(w, http.StatusBadRequest, "invalid_images", "图片绑定失败：请确认图片已上传且尚未使用")
			return
		}
	}
	a.apiAudit(r, sqlDB, u.ID, tok, "api.memo.create",
		"发布笔记 #"+strconv.FormatInt(id, 10)+"（"+visibility+"）")
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":         true,
		"id":         id,
		"visibility": visibility,
		"tags":       mergedTags,
		"author":     map[string]any{"id": u.ID, "username": u.Username},
		"message":    "笔记已发布",
	})
}

// handleAPIListMemos implements GET /api/v1/memos (scope memos:read).
func (a *App) handleAPIListMemos(w http.ResponseWriter, r *http.Request) {
	_, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosRead)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit := 20
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			apiError(w, http.StatusBadRequest, "invalid_limit", "limit 需为 1–100 的整数")
			return
		}
		limit = n
	}
	offset, okCur := decodeAPICursor(strings.TrimSpace(q.Get("cursor")))
	if !okCur {
		apiError(w, http.StatusBadRequest, "invalid_cursor", "cursor 无效")
		return
	}
	query := strings.TrimSpace(q.Get("q"))
	if len([]rune(query)) > 100 {
		apiError(w, http.StatusBadRequest, "invalid_query", "q 不能超过 100 个字符")
		return
	}
	tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(q.Get("tag")), "#"))
	if tag != "" && (len([]rune(tag)) > 30) {
		apiError(w, http.StatusBadRequest, "invalid_tag", "tag 需为 1–30 个字符")
		return
	}
	visibility := strings.TrimSpace(q.Get("visibility"))
	if visibility != "" && visibility != "public" && visibility != "login" && visibility != "private" {
		apiError(w, http.StatusBadRequest, "invalid_visibility", "visibility 只能是 public / login / private")
		return
	}
	from := strings.TrimSpace(q.Get("from"))
	to := strings.TrimSpace(q.Get("to"))
	if from != "" && !validAPIDate(from) {
		apiError(w, http.StatusBadRequest, "invalid_date", "from 需为 YYYY-MM-DD")
		return
	}
	if to != "" && !validAPIDate(to) {
		apiError(w, http.StatusBadRequest, "invalid_date", "to 需为 YYYY-MM-DD")
		return
	}
	if from != "" && to != "" && from > to {
		apiError(w, http.StatusBadRequest, "invalid_date", "from 不能晚于 to")
		return
	}
	authorID := int64(0)
	if v := strings.ToLower(strings.TrimSpace(q.Get("mine"))); v == "1" || v == "true" {
		authorID = u.ID
	}
	filter := store.MemoFilter{
		ViewerID:   u.ID,
		Query:      query,
		Tag:        tag,
		Visibility: visibility,
		From:       from,
		To:         to,
		AuthorID:   authorID,
		Limit:      limit + 1,
		Offset:     offset,
	}
	memos, err := store.ListMemos(r.Context(), sqlDB, filter)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "读取笔记失败，请稍后再试")
		return
	}
	hasMore := len(memos) > limit
	if hasMore {
		memos = memos[:limit]
	}
	items := make([]map[string]any, 0, len(memos))
	for i := range memos {
		items = append(items, apiMemoJSON(&memos[i]))
	}
	next := ""
	if hasMore {
		next = encodeAPICursor(offset + limit)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"items":      items,
		"count":      len(items),
		"limit":      limit,
		"hasMore":    hasMore,
		"nextCursor": next,
	})
}

// handleAPIGetMemo implements GET /api/v1/memos/{id} (scope memos:read).
func (a *App) handleAPIGetMemo(w http.ResponseWriter, r *http.Request) {
	_, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosRead)
	if !ok {
		return
	}
	id, okID := apiMemoIDParam(w, r)
	if !okID {
		return
	}
	memo, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if err != nil {
		apiError(w, http.StatusNotFound, "not_found", "笔记不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "memo": apiMemoJSON(memo)})
}

// handleAPIUpdateMemo implements PATCH /api/v1/memos/{id} (scope memos:write).
func (a *App) handleAPIUpdateMemo(w http.ResponseWriter, r *http.Request) {
	tok, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosWrite)
	if !ok {
		return
	}
	id, okID := apiMemoIDParam(w, r)
	if !okID {
		return
	}
	existing, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if err != nil || existing.UserID != u.ID {
		apiError(w, http.StatusNotFound, "not_found", "笔记不存在或无权修改")
		return
	}
	var body struct {
		Content    *string   `json:"content"`
		Visibility *string   `json:"visibility"`
		Tags       *[]string `json:"tags"`
	}
	if !decodeAPIBody(w, r, &body, "请求体必须是 JSON：{content?, visibility?, tags?}") {
		return
	}
	if body.Content == nil && body.Visibility == nil && body.Tags == nil {
		apiError(w, http.StatusBadRequest, "bad_request", "至少提供 content / visibility / tags 之一")
		return
	}
	content := existing.Content
	if body.Content != nil {
		content = strings.TrimSpace(*body.Content)
		if content == "" {
			apiError(w, http.StatusBadRequest, "invalid_content", "正文不能为空")
			return
		}
		if len([]rune(content)) > 10000 {
			apiError(w, http.StatusRequestEntityTooLarge, "content_too_long", "正文不能超过 10000 个字符")
			return
		}
	}
	visibility := existing.Visibility
	if body.Visibility != nil {
		visibility = strings.TrimSpace(*body.Visibility)
		if visibility != "public" && visibility != "login" && visibility != "private" {
			apiError(w, http.StatusBadRequest, "invalid_visibility", "visibility 只能是 public / login / private")
			return
		}
	}
	tags := existing.Tags
	if body.Tags != nil {
		norm, code, msg := validateAPITags(*body.Tags)
		if code != "" {
			apiError(w, http.StatusBadRequest, code, msg)
			return
		}
		tags = norm
	}
	// Keep on-disk image directories in sync with the memo's visibility scope
	// (same rule as the web editor): move files first, DB authoritative, move
	// back on DB failure.
	keys, err := store.ListImagesByMemo(r.Context(), sqlDB, id)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "读取图片失败，请稍后再试")
		return
	}
	newScope, privateScope := "uploads", false
	if visibility != "public" {
		newScope, privateScope = "private_uploads", true
	}
	type movedDir struct{ key, from, to string }
	moved := []movedDir{}
	rollback := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			_ = media.MoveDir(a.DataDir(), moved[i].to, moved[i].from, moved[i].key)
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
				apiError(w, http.StatusInternalServerError, "server_error", "迁移图片失败，请稍后再试")
				return
			}
			moved = append(moved, movedDir{key: im.BaseKey, from: oldScope, to: newScope})
		}
	}
	if err := store.UpdateMemoWithScope(r.Context(), sqlDB, id, u.ID, content, visibility, tags, privateScope); err != nil {
		rollback()
		apiError(w, http.StatusInternalServerError, "server_error", "保存失败，请稍后再试")
		return
	}
	updated, uerr := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if uerr != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "保存成功但读取失败，请重试 GET")
		return
	}
	a.apiAudit(r, sqlDB, u.ID, tok, "api.memo.update",
		"修改笔记 #"+strconv.FormatInt(id, 10)+"（"+visibility+"）")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "memo": apiMemoJSON(updated)})
}

// handleAPIDeleteMemo implements DELETE /api/v1/memos/{id} (scope memos:write):
// moves the token owner's own note to the recycle bin for 7 days.
func (a *App) handleAPIDeleteMemo(w http.ResponseWriter, r *http.Request) {
	tok, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosWrite)
	if !ok {
		return
	}
	id, okID := apiMemoIDParam(w, r)
	if !okID {
		return
	}
	existing, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if err != nil || existing.UserID != u.ID {
		apiError(w, http.StatusNotFound, "not_found", "笔记不存在或无权删除")
		return
	}
	if err := store.SoftDeleteMemo(r.Context(), sqlDB, id, u.ID, false); err != nil {
		apiError(w, http.StatusNotFound, "not_found", "笔记不存在或无权删除")
		return
	}
	a.apiAudit(r, sqlDB, u.ID, tok, "api.memo.delete", "将笔记 #"+strconv.FormatInt(id, 10)+" 移入回收站")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "message": "笔记已移入回收站，7 天内可恢复"})
}

// handleAPIRestoreMemo implements POST /api/v1/memos/{id}/restore (scope memos:write).
func (a *App) handleAPIRestoreMemo(w http.ResponseWriter, r *http.Request) {
	tok, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosWrite)
	if !ok {
		return
	}
	id, okID := apiMemoIDParam(w, r)
	if !okID {
		return
	}
	if err := store.RestoreTrashedMemo(r.Context(), sqlDB, id, u.ID, false); err != nil {
		apiError(w, http.StatusNotFound, "not_found", "回收站中没有这条笔记")
		return
	}
	a.apiAudit(r, sqlDB, u.ID, tok, "api.memo.restore", "从回收站恢复笔记 #"+strconv.FormatInt(id, 10))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "message": "笔记已恢复"})
}

// handleAPIPurgeMemo implements DELETE /api/v1/memos/{id}/purge (scope memos:write):
// permanently removes the token owner's own note from the recycle bin and
// cleans its image files.
func (a *App) handleAPIPurgeMemo(w http.ResponseWriter, r *http.Request) {
	tok, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosWrite)
	if !ok {
		return
	}
	id, okID := apiMemoIDParam(w, r)
	if !okID {
		return
	}
	refs, err := store.PurgeTrashedMemo(r.Context(), sqlDB, id, u.ID, false)
	if err != nil {
		apiError(w, http.StatusNotFound, "not_found", "回收站中没有这条笔记")
		return
	}
	for _, ref := range refs {
		_ = media.RemoveDir(a.DataDir(), ref.Scope, ref.Key)
	}
	a.apiAudit(r, sqlDB, u.ID, tok, "api.memo.purge",
		"彻底删除回收站笔记 #"+strconv.FormatInt(id, 10)+"，清理 "+strconv.Itoa(len(refs))+" 张图片文件")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "purgedFiles": len(refs), "message": "笔记已彻底删除"})
}

// handleAPIPinMemo implements POST /api/v1/memos/{id}/pin (scope memos:write):
// sets pinned=true/false, or toggles when the body omits "pinned".
func (a *App) handleAPIPinMemo(w http.ResponseWriter, r *http.Request) {
	tok, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosWrite)
	if !ok {
		return
	}
	id, okID := apiMemoIDParam(w, r)
	if !okID {
		return
	}
	existing, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID)
	if err != nil || existing.UserID != u.ID {
		apiError(w, http.StatusNotFound, "not_found", "笔记不存在或无权置顶")
		return
	}
	var body struct {
		Pinned *bool `json:"pinned"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, apiMaxBodyBytes)
	if derr := json.NewDecoder(r.Body).Decode(&body); derr != nil && !errors.Is(derr, io.EOF) {
		apiError(w, http.StatusBadRequest, "bad_request", "请求体必须是 JSON：{pinned?}")
		return
	}
	want := !existing.Pinned
	if body.Pinned != nil {
		want = *body.Pinned
	}
	if err := store.SetPinned(r.Context(), sqlDB, id, u.ID, want); err != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "操作失败，请稍后再试")
		return
	}
	msg := "已取消置顶"
	if want {
		msg = "已置顶"
	}
	a.apiAudit(r, sqlDB, u.ID, tok, "api.memo.pin",
		"笔记 #"+strconv.FormatInt(id, 10)+" → "+map[bool]string{true: "置顶", false: "取消置顶"}[want])
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "pinned": want, "message": msg})
}

// handleAPIReactMemo implements PUT /api/v1/memos/{id}/reactions (scope memos:write):
// toggles one whitelisted emoji as the token owner's own user identity.
func (a *App) handleAPIReactMemo(w http.ResponseWriter, r *http.Request) {
	_, u, sqlDB, ok := a.apiAuthenticate(w, r, store.TokenScopeMemosWrite)
	if !ok {
		return
	}
	id, okID := apiMemoIDParam(w, r)
	if !okID {
		return
	}
	var body struct {
		Emoji string `json:"emoji"`
	}
	if !decodeAPIBody(w, r, &body, "请求体必须是 JSON：{emoji}") {
		return
	}
	emoji := strings.TrimSpace(body.Emoji)
	if !allowedEmoji(emoji) {
		apiError(w, http.StatusBadRequest, "invalid_emoji", "不支持的表情")
		return
	}
	if _, err := store.GetVisibleMemo(r.Context(), sqlDB, id, u.ID); err != nil {
		apiError(w, http.StatusNotFound, "not_found", "笔记不存在")
		return
	}
	actor := "u:" + strconv.FormatInt(u.ID, 10)
	active, err := store.ToggleReaction(r.Context(), sqlDB, id, emoji, actor)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "操作失败，请稍后再试")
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
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "emoji": emoji, "active": active, "count": count})
}
