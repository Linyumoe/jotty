package server

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
)

const apiMaxBodyBytes = 128 * 1024

// apiAuthenticate resolves the Bearer token, checks the required scope and
// applies the hourly per-token rate limit. It writes the error itself.
func (a *App) apiAuthenticate(w http.ResponseWriter, r *http.Request, scope string) (*store.APIToken, *store.User, *sql.DB, bool) {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if authz == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "缺少 Authorization: Bearer 令牌")
		return nil, nil, nil, false
	}
	if len(authz) < 7 || !strings.EqualFold(authz[:7], "Bearer ") {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "Authorization 头格式应为 Bearer <令牌>")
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
