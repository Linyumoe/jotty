package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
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
	for i := 0; i < len(next); i++ {
		// Control characters (browsers strip tabs / newlines before parsing) and
		// backslashes (treated like "/" in special-scheme URLs) could turn a
		// same-origin path into an external redirect (e.g. "/\t/evil.example").
		if c := next[i]; c < 0x20 || c == 0x7f || c == '\\' {
			return "/"
		}
	}
	return next
}

// dummyHash returns a valid argon2id hash computed once, used to keep login
// timing similar when a username does not exist. It is lazy on purpose so
// package init does not pay for a 64 MiB argon2 run.
var dummyHash = sync.OnceValue(func() string {
	h, err := auth.HashPassword("jotty-dummy-password-for-timing")
	if err != nil {
		// A crypto/rand failure means authentication cannot be served safely;
		// fail loudly instead of silently disabling timing equalization.
		panic("server: compute dummy password hash: " + err.Error())
	}
	return h
})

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
		hash = dummyHash()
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
		Notice:   "没有邮箱验证，忘记密码请联系站长重置。",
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
		Notice:   "没有邮箱验证，忘记密码请联系站长重置。",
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
