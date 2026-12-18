package server

import (
	"encoding/json"
	"errors"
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

// M5 personal API tokens (SPEC §3.16 / §4.1 / §9 #26):
//   - managed in account settings (create / list / revoke), plaintext shown once;
//   - only the SHA-256 hash + a short prefix are persisted;
//   - POST /api/v1/memos with "Authorization: Bearer <token>" creates a memo as
//     the token owner, limited to 60 requests/hour per token.

const (
	apiTokenPrefix  = "jotty_pat_"
	apiTokenMaxHour = 60
)

type oneTimeToken struct {
	Name    string
	Token   string
	Expires time.Time
}

func (a *App) putOneTimeToken(userID int64, name, token string) {
	a.oneTimeTokMu.Lock()
	defer a.oneTimeTokMu.Unlock()
	if a.oneTimeTokens == nil {
		a.oneTimeTokens = map[int64]oneTimeToken{}
	}
	a.oneTimeTokens[userID] = oneTimeToken{Name: name, Token: token, Expires: time.Now().Add(10 * time.Minute)}
}

func (a *App) popOneTimeToken(userID int64) (oneTimeToken, bool) {
	a.oneTimeTokMu.Lock()
	defer a.oneTimeTokMu.Unlock()
	if a.oneTimeTokens == nil {
		return oneTimeToken{}, false
	}
	t, ok := a.oneTimeTokens[userID]
	if !ok {
		return oneTimeToken{}, false
	}
	delete(a.oneTimeTokens, userID)
	if time.Now().After(t.Expires) {
		return oneTimeToken{}, false
	}
	return t, true
}

// TokenRow is one row of the API tokens list in account settings.
type TokenRow struct {
	ID           int64
	Name         string
	Prefix       string
	CreatedText  string
	LastUsedText string
	Status       string // "active" | "revoked"
	StatusLabel  string
	IsActive     bool
}

func validateTokenName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", false
	}
	n := 0
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' {
			return "", false
		}
		n++
	}
	if n > 40 {
		return "", false
	}
	return name, true
}

// handleSettingsTokenCreate handles POST /settings/tokens.
func (a *App) handleSettingsTokenCreate(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Redirect(w, r, "/settings?ok=token_error#set-tokens", http.StatusSeeOther)
		return
	}
	name, ok := validateTokenName(r.PostFormValue("name"))
	if !ok {
		http.Redirect(w, r, "/settings?ok=token_name_invalid#set-tokens", http.StatusSeeOther)
		return
	}
	raw, err := auth.RandomToken(32)
	if err != nil {
		http.Redirect(w, r, "/settings?ok=token_error#set-tokens", http.StatusSeeOther)
		return
	}
	token := apiTokenPrefix + raw
	prefix := token[:len(apiTokenPrefix)+8]
	id, err := store.CreateAPIToken(r.Context(), sqlDB, u.ID, name, prefix, auth.HashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrTokenLimit) {
			http.Redirect(w, r, "/settings?ok=token_limit#set-tokens", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/settings?ok=token_error#set-tokens", http.StatusSeeOther)
		return
	}
	a.putOneTimeToken(u.ID, name, token)
	_ = store.InsertAdminLog(r.Context(), sqlDB, u.ID, "token.create",
		"创建 API 令牌「"+name+"」（前缀 "+prefix+"…，ID #"+strconv.FormatInt(id, 10)+"）", a.clientIP(r))
	http.Redirect(w, r, "/settings?ok=token_created#set-tokens", http.StatusSeeOther)
}

// handleSettingsTokenRevoke handles POST /settings/tokens/{id}/revoke.
func (a *App) handleSettingsTokenRevoke(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	sqlDB := a.DB()
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if sqlDB == nil || err != nil || id <= 0 {
		http.Redirect(w, r, "/settings?ok=token_missing#set-tokens", http.StatusSeeOther)
		return
	}
	if err := store.RevokeAPIToken(r.Context(), sqlDB, id, u.ID); err != nil {
		http.Redirect(w, r, "/settings?ok=token_missing#set-tokens", http.StatusSeeOther)
		return
	}
	_ = store.InsertAdminLog(r.Context(), sqlDB, u.ID, "token.revoke",
		"吊销 API 令牌 ID #"+strconv.FormatInt(id, 10), a.clientIP(r))
	http.Redirect(w, r, "/settings?ok=token_revoked#set-tokens", http.StatusSeeOther)
}

// apiError writes a JSON error for the /api/v1 surface.
func apiError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": code, "message": message})
}

// handleAPICreateMemo implements POST /api/v1/memos with a personal Bearer
// token (CSRF does not apply: authentication is the token, never a cookie).
func (a *App) handleAPICreateMemo(w http.ResponseWriter, r *http.Request) {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authz) < 7 || !strings.EqualFold(authz[:7], "Bearer ") {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "缺少 Authorization: Bearer 令牌")
		return
	}
	token := strings.TrimSpace(authz[7:])
	sqlDB := a.DB()
	if token == "" || sqlDB == nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "令牌无效或已吊销")
		return
	}
	tok, u, err := store.ResolveAPIToken(r.Context(), sqlDB, auth.HashToken(token))
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="jotty"`)
		apiError(w, http.StatusUnauthorized, "unauthorized", "令牌无效或已吊销")
		return
	}
	// 60 requests/hour per token.
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB,
		"apitoken:"+strconv.FormatInt(tok.ID, 10), time.Hour, apiTokenMaxHour, time.Now())
	if rlErr != nil {
		apiError(w, http.StatusInternalServerError, "server_error", "服务暂时不可用，请稍后再试")
		return
	}
	if !allowed {
		w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		apiError(w, http.StatusTooManyRequests, "rate_limited", "API 令牌调用超过 60 次/小时，请稍后再试")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128*1024)
	var body struct {
		Content    string   `json:"content"`
		Visibility string   `json:"visibility"`
		ImageKeys  []string `json:"imageKeys"`
		Tags       []string `json:"tags"`
	}
	if derr := json.NewDecoder(r.Body).Decode(&body); derr != nil {
		apiError(w, http.StatusBadRequest, "bad_request", "请求体必须是 JSON：{content, visibility?, tags?, imageKeys?}")
		return
	}
	apiTags, invalidTags := markdown.NormalizeTags(body.Tags)
	if len(invalidTags) > 0 {
		apiError(w, http.StatusBadRequest, "invalid_tags", "tags 每个标签须为 1–30 个字符，仅支持文字、数字与 _ - /")
		return
	}
	if len(apiTags) > markdown.MaxTagsPerMemo {
		apiError(w, http.StatusBadRequest, "invalid_tags", "每条笔记最多 10 个标签")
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
	_ = store.TouchAPIToken(r.Context(), sqlDB, tok.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":         true,
		"id":         id,
		"visibility": visibility,
		"tags":       mergedTags,
		"author":     map[string]any{"id": u.ID, "username": u.Username},
		"message":    "笔记已发布",
	})
}
