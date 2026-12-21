package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/store"
)

// M5 personal API tokens (SPEC §3.16 / §3.18 / §4.1 / §9 #26):
//   - managed in account settings (create / list / revoke), plaintext shown once;
//   - only the SHA-256 hash + a short prefix are persisted;
//   - each token carries explicit scopes (v0.24.0) capped at the account's
//     allowed set; the owner may also issue a token for any member;
//   - /api/v1/* requires "Authorization: Bearer <token>", limited to 60
//     requests/hour per token (CSRF never applies: authentication is never a cookie).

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

// adminIssuedToken is a member token created by the owner from /admin/members;
// the plaintext is shown once on the next members page render (never stored).
type adminIssuedToken struct {
	UserID   int64
	Username string
	Name     string
	Token    string
	Expires  time.Time
}

func (a *App) putAdminIssuedToken(ownerID int64, t adminIssuedToken) {
	a.adminTokMu.Lock()
	defer a.adminTokMu.Unlock()
	if a.adminIssued == nil {
		a.adminIssued = map[int64]adminIssuedToken{}
	}
	t.Expires = time.Now().Add(10 * time.Minute)
	a.adminIssued[ownerID] = t
}

func (a *App) popAdminIssuedToken(ownerID int64) (adminIssuedToken, bool) {
	a.adminTokMu.Lock()
	defer a.adminTokMu.Unlock()
	if a.adminIssued == nil {
		return adminIssuedToken{}, false
	}
	t, ok := a.adminIssued[ownerID]
	if !ok {
		return adminIssuedToken{}, false
	}
	delete(a.adminIssued, ownerID)
	if time.Now().After(t.Expires) {
		return adminIssuedToken{}, false
	}
	return t, true
}

// TokenRow is one row of the API tokens list in account settings.
type TokenRow struct {
	ID           int64
	Name         string
	Prefix       string
	Scopes       []string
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

// tokenScopesFromForm reads the scope checkboxes of a token form. A form that
// omits the field entirely (older clients / name-only forms) receives the full
// basic set, while an explicitly empty selection is rejected.
func tokenScopesFromForm(r *http.Request, role string) ([]string, error) {
	raw, present := r.PostForm["scope"]
	if !present {
		return store.ValidateTokenScopes(store.AllowedTokenScopes(role), role)
	}
	cleaned := make([]string, 0, len(raw))
	for _, s := range raw {
		if t := strings.TrimSpace(s); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	return store.ValidateTokenScopes(cleaned, role)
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
	// Scopes are validated against what this account may hold; the client can
	// never grant itself an out-of-cap or unknown scope.
	scopes, serr := tokenScopesFromForm(r, u.Role)
	if serr != nil {
		http.Redirect(w, r, "/settings?ok=token_scope_invalid#set-tokens", http.StatusSeeOther)
		return
	}
	raw, err := auth.RandomToken(32)
	if err != nil {
		http.Redirect(w, r, "/settings?ok=token_error#set-tokens", http.StatusSeeOther)
		return
	}
	token := apiTokenPrefix + raw
	prefix := token[:len(apiTokenPrefix)+8]
	id, err := store.CreateAPIToken(r.Context(), sqlDB, u.ID, name, prefix, auth.HashToken(token), scopes)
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
		"创建 API 令牌「"+name+"」（前缀 "+prefix+"…，ID #"+strconv.FormatInt(id, 10)+"，权限 "+strings.Join(scopes, " ")+"）", a.clientIP(r))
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

// handleAdminMemberTokenCreate handles POST /admin/members/token (owner only,
// behind mwOwner + CSRF): issues an API token for another member (e.g. a bot
// account) with the same scope cap as that member. Plaintext is shown once on
// the next /admin/members render.
func (a *App) handleAdminMemberTokenCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	owner := userFromCtx(r)
	sqlDB := a.DB()
	redirect := func(code string) {
		http.Redirect(w, r, "/admin/members?ok="+code, http.StatusSeeOther)
	}
	if owner == nil || !owner.IsOwner() || sqlDB == nil {
		redirect("member_error")
		return
	}
	targetID, _ := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("user_id")), 10, 64)
	if targetID <= 0 {
		redirect("member_missing")
		return
	}
	target, terr := store.GetUserByID(r.Context(), sqlDB, targetID)
	if terr != nil {
		redirect("member_missing")
		return
	}
	name, ok := validateTokenName(r.PostFormValue("name"))
	if !ok {
		redirect("token_name_invalid")
		return
	}
	scopes, serr := tokenScopesFromForm(r, target.Role)
	if serr != nil {
		redirect("token_scope_invalid")
		return
	}
	raw, err := auth.RandomToken(32)
	if err != nil {
		redirect("token_error")
		return
	}
	token := apiTokenPrefix + raw
	prefix := token[:len(apiTokenPrefix)+8]
	id, err := store.CreateAPIToken(r.Context(), sqlDB, target.ID, name, prefix, auth.HashToken(token), scopes)
	if err != nil {
		if errors.Is(err, store.ErrTokenLimit) {
			redirect("token_limit")
			return
		}
		redirect("token_error")
		return
	}
	a.putAdminIssuedToken(owner.ID, adminIssuedToken{UserID: target.ID, Username: target.Username, Name: name, Token: token})
	_ = store.InsertAdminLog(r.Context(), sqlDB, owner.ID, "member.token",
		"为成员 @"+target.Username+"（ID #"+strconv.FormatInt(target.ID, 10)+"）签发 API 令牌「"+name+"」（前缀 "+prefix+"…，ID #"+strconv.FormatInt(id, 10)+"，权限 "+strings.Join(scopes, " ")+"）", a.clientIP(r))
	redirect("member_token_created")
}

// apiError writes a JSON error for the /api/v1 surface.
func apiError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": code, "message": message})
}
