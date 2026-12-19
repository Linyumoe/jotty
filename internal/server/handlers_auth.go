package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/store"
)

// LoginPage is the login view model.
type LoginPage struct {
	PageBase
	Next     string
	Error    string
	Username string
	Recover  bool
}

// RegisterPage is the registration view model.
type RegisterPage struct {
	PageBase
	Closed   bool
	Error    string
	Errors   map[string]string
	Username string
	Display  string
	Next     string
	Notice   string
}

// RecoverPage is the owner recovery view model.
type RecoverPage struct {
	PageBase
	Error string
	Done  bool
}

func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return "/"
	}
	if strings.ContainsAny(next, "\r\n") {
		return "/"
	}
	return next
}

// dummyHash keeps timing similar when a username does not exist.
var dummyHash string

func init() {
	h, _ := auth.HashPassword("jotty-dummy-password-for-timing")
	dummyHash = h
}

func (a *App) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	if viewerFromCtx(r) != nil {
		http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusFound)
		return
	}
	page := &LoginPage{
		PageBase: a.newBase(r, "login", "登录", ""),
		Next:     safeNext(r.URL.Query().Get("next")),
	}
	if cfg := a.Config(); cfg != nil && cfg.RecoveryToken != "" {
		page.Recover = true
	}
	a.render(w, r, "login", http.StatusOK, page)
}

func (a *App) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if viewerFromCtx(r) != nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")
	next := safeNext(r.PostFormValue("next"))
	page := &LoginPage{
		PageBase: a.newBase(r, "login", "登录", ""),
		Next:     next,
		Username: username,
	}
	if cfg := a.Config(); cfg != nil && cfg.RecoveryToken != "" {
		page.Recover = true
	}
	ip := a.clientIP(r)
	sqlDB := a.DB()

	failed, err := store.CountFailedLogins(r.Context(), sqlDB, ip, time.Now().Add(-15*time.Minute))
	if err == nil && failed >= 5 {
		w.Header().Set("Retry-After", "900")
		page.Error = "登录失败次数过多，请 15 分钟后再试"
		a.render(w, r, "login", http.StatusTooManyRequests, page)
		return
	}
	if username == "" || password == "" {
		page.Error = "请输入用户名和密码"
		a.render(w, r, "login", http.StatusBadRequest, page)
		return
	}

	u, lookupErr := store.GetUserByUsername(r.Context(), sqlDB, username)
	var hash string
	if lookupErr == nil {
		hash = u.PasswordHash
	} else {
		hash = dummyHash
	}
	ok, needsRehash := auth.VerifyPassword(password, hash)
	if lookupErr != nil || !ok {
		_ = store.RecordLoginAttempt(r.Context(), sqlDB, ip, username, false)
		page.Error = "用户名或密码不正确"
		a.render(w, r, "login", http.StatusUnauthorized, page)
		return
	}
	if u.Status != "active" {
		_ = store.RecordLoginAttempt(r.Context(), sqlDB, ip, username, false)
		page.Error = "该账号已被禁用，请联系站长"
		a.render(w, r, "login", http.StatusForbidden, page)
		return
	}
	if needsRehash {
		if newHash, herr := auth.HashPassword(password); herr == nil {
			_ = store.UpdatePasswordHashDirect(r.Context(), sqlDB, u.ID, newHash)
		}
	}
	_ = store.RecordLoginAttempt(r.Context(), sqlDB, ip, username, true)
	_ = store.ClearFailedLogins(r.Context(), sqlDB, ip)
	if err := a.issueSession(w, r, u.ID); err != nil {
		page.Error = "登录状态保存失败，请重试"
		a.render(w, r, "login", http.StatusInternalServerError, page)
		return
	}
	if u.MustChangePassword {
		http.Redirect(w, r, "/settings?force=1", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (a *App) handleLogoutPost(w http.ResponseWriter, r *http.Request) {
	if hash := sessionHashFromCtx(r); hash != "" {
		if sqlDB := a.DB(); sqlDB != nil {
			_ = store.RevokeSession(r.Context(), sqlDB, hash)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   a.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) handleRegisterGet(w http.ResponseWriter, r *http.Request) {
	if viewerFromCtx(r) != nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	open := store.SettingBool(a.Settings(), "registration_open")
	page := &RegisterPage{
		PageBase: a.newBase(r, "register", "注册", ""),
		Closed:   !open,
		Next:     safeNext(r.URL.Query().Get("next")),
		Notice:   "本站没有邮箱验证，忘记密码时需要联系站长重置。",
	}
	status := http.StatusOK
	if !open {
		status = http.StatusOK
	}
	a.render(w, r, "register", status, page)
}

func (a *App) handleRegisterPost(w http.ResponseWriter, r *http.Request) {
	if viewerFromCtx(r) != nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	open := store.SettingBool(a.Settings(), "registration_open")
	page := &RegisterPage{
		PageBase: a.newBase(r, "register", "注册", ""),
		Closed:   !open,
		Username: strings.TrimSpace(r.PostFormValue("username")),
		Display:  strings.TrimSpace(r.PostFormValue("display_name")),
		Next:     safeNext(r.PostFormValue("next")),
		Errors:   map[string]string{},
		Notice:   "本站没有邮箱验证，忘记密码时需要联系站长重置。",
	}
	if !open {
		page.Error = "当前暂停注册，请稍后再来。"
		a.render(w, r, "register", http.StatusForbidden, page)
		return
	}
	ip := a.clientIP(r)
	sqlDB := a.DB()
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB, "register:"+ip, time.Hour, 3, time.Now())
	if rlErr == nil && !allowed {
		w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		page.Error = "注册过于频繁，请稍后再试"
		a.render(w, r, "register", http.StatusTooManyRequests, page)
		return
	}
	password := r.PostFormValue("password")
	confirm := r.PostFormValue("password_confirm")
	username, err := auth.ValidateUsername(page.Username)
	if err != nil {
		page.Errors["username"] = err.Error()
	} else {
		page.Username = username
	}
	display := ""
	if page.Display != "" {
		dn, err := auth.ValidateDisplayName(page.Display)
		if err != nil {
			page.Errors["display_name"] = err.Error()
		} else {
			display = dn
		}
	}
	if err := auth.ValidatePassword(password); err != nil {
		page.Errors["password"] = err.Error()
	}
	if password != confirm {
		page.Errors["password_confirm"] = "两次输入的密码不一致"
	}
	if len(page.Errors) > 0 {
		a.render(w, r, "register", http.StatusBadRequest, page)
		return
	}
	if display == "" {
		display = username
	}
	if _, err := store.GetUserByUsername(r.Context(), sqlDB, username); err == nil {
		page.Errors["username"] = "该用户名已被使用"
		a.render(w, r, "register", http.StatusBadRequest, page)
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		page.Error = "注册失败，请稍后再试"
		a.render(w, r, "register", http.StatusInternalServerError, page)
		return
	}
	u, err := store.CreateUser(r.Context(), sqlDB, username, display, hash)
	if err != nil {
		if errors.Is(err, store.ErrUsernameTaken) {
			page.Errors["username"] = "该用户名已被使用"
			a.render(w, r, "register", http.StatusBadRequest, page)
			return
		}
		page.Error = "注册失败，请稍后再试"
		a.render(w, r, "register", http.StatusInternalServerError, page)
		return
	}
	if err := a.issueSession(w, r, u.ID); err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, page.Next, http.StatusSeeOther)
}

func formatRetryAfter(d time.Duration) string {
	secs := int(d.Seconds())
	if secs < 1 {
		secs = 1
	}
	return itoa(secs)
}

func itoa(n int) string {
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

func (a *App) handleRecoverGet(w http.ResponseWriter, r *http.Request) {
	cfg := a.Config()
	if cfg == nil || cfg.RecoveryToken == "" {
		a.handleNotFound(w, r)
		return
	}
	page := &RecoverPage{PageBase: a.newBase(r, "recover", "恢复所有者密码", "")}
	a.render(w, r, "recover", http.StatusOK, page)
}

func (a *App) handleRecoverPost(w http.ResponseWriter, r *http.Request) {
	cfg := a.Config()
	if cfg == nil || cfg.RecoveryToken == "" {
		a.handleNotFound(w, r)
		return
	}
	_ = r.ParseForm()
	page := &RecoverPage{PageBase: a.newBase(r, "recover", "恢复所有者密码", "")}
	ip := a.clientIP(r)
	sqlDB := a.DB()
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB, "recover:"+ip, time.Hour, 5, time.Now())
	if rlErr == nil && !allowed {
		w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		page.Error = "尝试次数过多，请稍后再试"
		a.render(w, r, "recover", http.StatusTooManyRequests, page)
		return
	}
	token := strings.TrimSpace(r.PostFormValue("recovery_token"))
	password := r.PostFormValue("password")
	confirm := r.PostFormValue("password_confirm")
	if !auth.ConstantTimeEqual(token, cfg.RecoveryToken) {
		page.Error = "恢复口令不正确"
		a.render(w, r, "recover", http.StatusForbidden, page)
		return
	}
	if err := auth.ValidatePassword(password); err != nil {
		page.Error = err.Error()
		a.render(w, r, "recover", http.StatusBadRequest, page)
		return
	}
	if password != confirm {
		page.Error = "两次输入的密码不一致"
		a.render(w, r, "recover", http.StatusBadRequest, page)
		return
	}
	owner, err := store.GetOwner(r.Context(), sqlDB)
	if err != nil {
		page.Error = "未找到所有者账号"
		a.render(w, r, "recover", http.StatusInternalServerError, page)
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		page.Error = "重置失败，请稍后再试"
		a.render(w, r, "recover", http.StatusInternalServerError, page)
		return
	}
	if err := store.SetPasswordAndRevoke(r.Context(), sqlDB, owner.ID, hash, true, ""); err != nil {
		page.Error = "重置失败，请稍后再试"
		a.render(w, r, "recover", http.StatusInternalServerError, page)
		return
	}
	_ = store.InsertAdminLog(r.Context(), sqlDB, owner.ID, "owner.recover", "使用恢复口令重置了 owner 密码", ip)
	page.Done = true
	a.render(w, r, "recover", http.StatusOK, page)
}

// --- Account settings ---

// SettingsPage is the account settings view model.
type SettingsPage struct {
	PageBase
	GrantedTitles   []TitleView
	CurrentTitleID  int64
	GrantedBadges   []BadgeView
	CurrentBadgeID  int64
	QuotaBytes      int64
	UsedBytes       int64
	UsedText        string
	QuotaText       string
	QuotaPercent    int
	Errors          map[string]string
	Values          map[string]string
	Force           bool
	ShowRecoverHint bool
	// M5: API tokens (active list + one-time reveal) and recycle bin count.
	Tokens       []TokenRow
	NewToken     string
	NewTokenName string
	FlashKind    string // "success" (default) | "error"
	TrashCount   int
}

func (a *App) buildSettings(r *http.Request, okCode string, errs map[string]string, vals map[string]string) *SettingsPage {
	viewer := viewerFromCtx(r)
	b := a.newBase(r, "settings", "账户设置", "")
	b.Flash = flashFor(okCode)
	if errs == nil {
		errs = map[string]string{}
	}
	if vals == nil {
		vals = map[string]string{}
	}
	flashKind := "success"
	switch okCode {
	case "token_name_invalid", "token_limit", "token_missing", "token_error", "token_scope_invalid",
		"badge_invalid", "badge_limit", "badge_missing", "badge_error", "badges_invalid":
		flashKind = "error"
	}
	page := &SettingsPage{
		PageBase:  b,
		Errors:    errs,
		Values:    vals,
		Force:     r.URL.Query().Get("force") == "1",
		FlashKind: flashKind,
	}
	if viewer != nil {
		page.QuotaBytes = viewer.QuotaBytes
		page.UsedBytes = viewer.QuotaUsedBytes
		page.UsedText = humanBytes(viewer.QuotaUsedBytes)
		if viewer.QuotaBytes < 0 {
			page.QuotaText = "不限"
			page.QuotaPercent = 0
		} else {
			page.QuotaText = humanBytes(viewer.QuotaBytes)
			if viewer.QuotaBytes > 0 && viewer.QuotaUsedBytes > 0 {
				// Fill width = min(used / quota, 100%); 0 bytes stays at 0 (SPEC 3.2 v3.6).
				pct := int(viewer.QuotaUsedBytes * 100 / viewer.QuotaBytes)
				if pct > 100 {
					pct = 100
				}
				page.QuotaPercent = pct
			}
		}
		// Titles available to wear: granted titles for regular users; the owner
		// may wear any title in the library without a grant (SPEC §3.9).
		granted := viewer.GrantedTitles
		if viewer.IsOwner {
			if list, err := store.ListTitles(r.Context(), a.DB()); err == nil {
				granted = nil
				for _, t := range list {
					granted = append(granted, TitleView{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon})
				}
			}
		}
		page.GrantedTitles = granted
		if viewer.Title != nil {
			page.CurrentTitleID = viewer.Title.ID
		}
		// Badges follow the same rule: granted-only for members, full library
		// for the owner. Icon is a validated built-in sprite key or "".
		grantedBadges := viewer.GrantedBadges
		if viewer.IsOwner {
			if list, err := store.ListBadges(r.Context(), a.DB()); err == nil {
				grantedBadges = nil
				for _, b := range list {
					grantedBadges = append(grantedBadges, BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon})
				}
			}
		}
		page.GrantedBadges = grantedBadges
		if viewer.Badge != nil {
			page.CurrentBadgeID = viewer.Badge.ID
		}
		// M5: own API tokens + one-time reveal + own recycle bin count.
		if sqlDB := a.DB(); sqlDB != nil {
			loc := a.loc
			now := time.Now()
			if list, terr := store.ListAPITokens(r.Context(), sqlDB, viewer.ID); terr == nil {
				for _, t := range list {
					// ListAPITokens already excludes revoked rows — they are
					// invalidated immediately and never pile up in settings.
					row := TokenRow{
						ID:           t.ID,
						Name:         t.Name,
						Prefix:       t.TokenPrefix,
						Scopes:       t.Scopes,
						CreatedText:  formatAbs(parseStoredTime(t.CreatedAt), loc),
						LastUsedText: "从未使用",
						IsActive:     true,
						Status:       "active",
						StatusLabel:  "有效",
					}
					if t.LastUsedAt.Valid {
						row.LastUsedText = relTime(parseStoredTime(t.LastUsedAt.String), now, loc)
					}
					page.Tokens = append(page.Tokens, row)
				}
			}
			if sec, ok := a.popOneTimeToken(viewer.ID); ok {
				page.NewToken = sec.Token
				page.NewTokenName = sec.Name
			}
			if n, cerr := store.CountTrash(r.Context(), sqlDB, viewer.ID, false); cerr == nil {
				page.TrashCount = n
			}
		}
	}
	return page
}

func (a *App) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	if viewerFromCtx(r) == nil {
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	page := a.buildSettings(r, r.URL.Query().Get("ok"), nil, nil)
	a.render(w, r, "settings", http.StatusOK, page)
}

func (a *App) handleSettingsProfile(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	raw := strings.TrimSpace(r.PostFormValue("display_name"))
	display := ""
	if raw != "" {
		dn, err := auth.ValidateDisplayName(raw)
		if err != nil {
			page := a.buildSettings(r, "", map[string]string{"display_name": err.Error()}, map[string]string{"display_name": raw})
			a.render(w, r, "settings", http.StatusBadRequest, page)
			return
		}
		display = dn
	}
	if err := store.UpdateDisplayName(r.Context(), a.DB(), u.ID, display); err != nil {
		page := a.buildSettings(r, "", map[string]string{"display_name": "保存失败，请重试"}, nil)
		a.render(w, r, "settings", http.StatusInternalServerError, page)
		return
	}
	http.Redirect(w, r, "/settings?ok=display_name", http.StatusSeeOther)
}

func (a *App) handleSettingsUsername(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	newUsername := strings.TrimSpace(r.PostFormValue("new_username"))
	currentPassword := r.PostFormValue("current_password")
	vals := map[string]string{"username": newUsername}
	errs := map[string]string{}

	ok, _ := auth.VerifyPassword(currentPassword, u.PasswordHash)
	if !ok {
		errs["username_current_password"] = "当前密码不正确"
	}
	validated, err := auth.ValidateUsername(newUsername)
	if err != nil {
		errs["new_username"] = err.Error()
	} else {
		newUsername = validated
	}
	if len(errs) == 0 {
		existing, gerr := store.GetUserByUsername(r.Context(), a.DB(), newUsername)
		if gerr == nil && existing.ID != u.ID {
			errs["new_username"] = "该用户名已被使用"
		}
	}
	if len(errs) > 0 {
		a.render(w, r, "settings", http.StatusBadRequest, a.buildSettings(r, "", errs, vals))
		return
	}
	if !strings.EqualFold(newUsername, u.Username) {
		if err := store.UpdateUsername(r.Context(), a.DB(), u.ID, newUsername); err != nil {
			if errors.Is(err, store.ErrUsernameTaken) {
				errs["new_username"] = "该用户名已被使用"
			} else {
				errs["new_username"] = "保存失败，请重试"
			}
			a.render(w, r, "settings", http.StatusBadRequest, a.buildSettings(r, "", errs, vals))
			return
		}
	}
	http.Redirect(w, r, "/settings?ok=username", http.StatusSeeOther)
}

func (a *App) handleSettingsPassword(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	current := r.PostFormValue("current_password")
	newPassword := r.PostFormValue("new_password")
	confirm := r.PostFormValue("password_confirm")
	errs := map[string]string{}
	ok, _ := auth.VerifyPassword(current, u.PasswordHash)
	if !ok {
		errs["password_current_password"] = "当前密码不正确"
	}
	if err := auth.ValidatePassword(newPassword); err != nil {
		errs["new_password"] = err.Error()
	}
	if newPassword != confirm {
		errs["password_confirm"] = "两次输入的新密码不一致"
	}
	if len(errs) > 0 {
		a.render(w, r, "settings", http.StatusBadRequest, a.buildSettings(r, "", errs, nil))
		return
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		a.render(w, r, "settings", http.StatusInternalServerError, a.buildSettings(r, "", map[string]string{"password": "保存失败，请重试"}, nil))
		return
	}
	keep := sessionHashFromCtx(r)
	if err := store.SetPasswordAndRevoke(r.Context(), a.DB(), u.ID, hash, true, keep); err != nil {
		a.render(w, r, "settings", http.StatusInternalServerError, a.buildSettings(r, "", map[string]string{"password": "保存失败，请重试"}, nil))
		return
	}
	http.Redirect(w, r, "/settings?ok=password", http.StatusSeeOther)
}

// handleSettingsTitle saves the title a user wears (POST /settings/title).
// Regular users may only wear granted titles; the owner may wear any title.
// Switching is limited to 20/hour per user and every change is audited.
func (a *App) handleSettingsTitle(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		if wantsJSON(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "请先登录"})
			return
		}
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	sqlDB := a.DB()
	if sqlDB == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "数据库尚未初始化"})
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("title_id"))
	titleID := int64(0)
	if raw != "" && raw != "0" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "头衔参数无效"})
			return
		}
		titleID = n
	}
	// Switching rate limit: 20/hour per user.
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB,
		"titlewear:u:"+strconv.FormatInt(u.ID, 10), time.Hour, 20, time.Now())
	if rlErr != nil || !allowed {
		if !allowed {
			w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		}
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "message": "头衔切换过于频繁，请稍后再试"})
		return
	}
	var title *store.Title
	if titleID > 0 {
		t, terr := store.GetTitleByID(r.Context(), sqlDB, titleID)
		if terr != nil {
			// A stale/deleted title falls back to "not wearing" automatically.
			_ = store.SetUserWornTitle(r.Context(), sqlDB, u.ID, 0)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": true, "titleId": 0, "title": nil, "cleared": true,
				"message": "该头衔已失效，已恢复为不显示",
			})
			return
		}
		title = t
		if !u.IsOwner() {
			granted, gerr := store.ListGrantedTitles(r.Context(), sqlDB, u.ID)
			has := false
			if gerr == nil {
				for _, g := range granted {
					if g.ID == titleID {
						has = true
						break
					}
				}
			}
			if !has {
				writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "message": "您尚未获得该头衔"})
				return
			}
		}
	}
	if err := store.SetUserWornTitle(r.Context(), sqlDB, u.ID, titleID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "保存失败，请稍后重试"})
		return
	}
	detail := "取消佩戴头衔"
	resp := map[string]any{"ok": true, "titleId": titleID, "message": "已取消佩戴头衔"}
	if title != nil {
		detail = "佩戴头衔「" + title.Name + "」（ID #" + strconv.FormatInt(title.ID, 10) + "）"
		resp["message"] = "已佩戴头衔「" + title.Name + "」"
		resp["title"] = map[string]any{"id": title.ID, "name": title.Name, "color": title.Color, "icon": title.Icon}
	} else {
		resp["title"] = nil
	}
	_ = store.InsertAdminLog(r.Context(), sqlDB, u.ID, "title.wear", detail, a.clientIP(r))
	writeJSON(w, http.StatusOK, resp)
}

// handleSettingsBadge saves the single badge a user wears (POST /settings/badge).
// Regular users may only wear granted badges; the owner may wear any badge.
// Switching is limited to 20/hour per user and every change is audited.
func (a *App) handleSettingsBadge(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		if wantsJSON(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "请先登录"})
			return
		}
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	_ = r.ParseForm()
	sqlDB := a.DB()
	if sqlDB == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "数据库尚未初始化"})
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("badge_id"))
	badgeID := int64(0)
	if raw != "" && raw != "0" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "徽标参数无效"})
			return
		}
		badgeID = n
	}
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB,
		"badgewear:u:"+strconv.FormatInt(u.ID, 10), time.Hour, 20, time.Now())
	if rlErr != nil || !allowed {
		if !allowed {
			w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		}
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "message": "徽标切换过于频繁，请稍后再试"})
		return
	}
	var badge *store.Badge
	if badgeID > 0 {
		b, berr := store.GetBadgeByID(r.Context(), sqlDB, badgeID)
		if berr != nil {
			// A stale/deleted badge falls back to "not wearing" automatically.
			_ = store.SetUserWornBadge(r.Context(), sqlDB, u.ID, 0)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": true, "badgeId": 0, "badge": nil, "cleared": true,
				"message": "该徽标已失效，已恢复为不显示",
			})
			return
		}
		badge = b
		if !u.IsOwner() {
			granted, gerr := store.ListGrantedBadges(r.Context(), sqlDB, u.ID)
			has := false
			if gerr == nil {
				for _, g := range granted {
					if g.ID == badgeID {
						has = true
						break
					}
				}
			}
			if !has {
				writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "message": "您尚未获得该徽标"})
				return
			}
		}
	}
	if err := store.SetUserWornBadge(r.Context(), sqlDB, u.ID, badgeID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "保存失败，请稍后重试"})
		return
	}
	detail := "取消佩戴徽标"
	resp := map[string]any{"ok": true, "badgeId": badgeID, "message": "已取消佩戴徽标"}
	if badge != nil {
		detail = "佩戴徽标「" + badge.Name + "」（ID #" + strconv.FormatInt(badge.ID, 10) + "）"
		resp["message"] = "已佩戴徽标「" + badge.Name + "」"
		resp["badge"] = map[string]any{"id": badge.ID, "name": badge.Name, "color": badge.Color, "icon": badge.Icon}
	} else {
		resp["badge"] = nil
	}
	_ = store.InsertAdminLog(r.Context(), sqlDB, u.ID, "badge.wear", detail, a.clientIP(r))
	writeJSON(w, http.StatusOK, resp)
}

// handleSettingsOwnerBadge lets the owner take off or re-show the built-in
// 「站长」identity chip (POST /settings/owner-badge). The chip is display-only:
// hiding it never changes the owner's role, admin access or any permission.
// The preference is stored in settings (owner_badge_hidden), limited to 20
// changes per hour and audited as owner_badge.toggle.
func (a *App) handleSettingsOwnerBadge(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		if wantsJSON(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "请先登录"})
			return
		}
		http.Redirect(w, r, "/login?next=/settings", http.StatusFound)
		return
	}
	if !u.IsOwner() {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "message": "仅站长可设置站长身份标识"})
		return
	}
	_ = r.ParseForm()
	sqlDB := a.DB()
	if sqlDB == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "数据库尚未初始化"})
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("hidden"))
	if raw != "0" && raw != "1" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": "参数无效"})
		return
	}
	allowed, _, retryAfter, rlErr := store.HitRateLimit(r.Context(), sqlDB,
		"ownermark:u:"+strconv.FormatInt(u.ID, 10), time.Hour, 20, time.Now())
	if rlErr != nil || !allowed {
		if !allowed {
			w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
		}
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "message": "站长标识切换过于频繁，请稍后再试"})
		return
	}
	hide := raw == "1"
	if err := a.updateSettings(r.Context(), map[string]string{settingOwnerBadgeHidden: raw}); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "保存失败，请稍后重试"})
		return
	}
	detail := "显示站长身份标识"
	message := "已显示站长身份标识"
	if hide {
		detail = "摘下站长身份标识"
		message = "已摘下站长身份标识"
	}
	_ = store.InsertAdminLog(r.Context(), sqlDB, u.ID, "owner_badge.toggle", detail, a.clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "hidden": hide, "visible": !hide, "message": message})
}

// wantsJSON reports whether the caller asked for a JSON response (fetch).
func wantsJSON(r *http.Request) bool {
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		return true
	}
	return r.Header.Get("X-Requested-With") != ""
}

// handlePreview renders Markdown through the shared safe pipeline for the editor preview tab.
func (a *App) handlePreview(w http.ResponseWriter, r *http.Request) {
	if viewerFromCtx(r) == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "请先登录"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式不正确"})
		return
	}
	if len([]rune(body.Content)) > 10000 {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "正文不能超过 10000 个字符"})
		return
	}
	html := a.md.Render(body.Content)
	writeJSON(w, http.StatusOK, map[string]string{"html": html})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
