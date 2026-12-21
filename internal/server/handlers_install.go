package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/store"
)

// InstallPage is the standalone installer view model.
type InstallPage struct {
	CSRFToken   string
	Nonce       string
	SiteURL     string
	Username    string
	DisplayName string
	Errors      map[string]string
	General     string
	Version     string
	Year        int
}

func (a *App) ensureFreshCSRF(w http.ResponseWriter, r *http.Request) string {
	a.ensureAnonCSRF(w, r)
	return a.currentCSRF(r)
}

func (a *App) renderInstall(w http.ResponseWriter, r *http.Request, status int, page *InstallPage) {
	page.Nonce = nonceFromCtx(r)
	page.Version = a.version
	page.Year = time.Now().In(a.loc).Year()
	if page.Errors == nil {
		page.Errors = map[string]string{}
	}
	tmpl := a.templates["install"]
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := tmpl.ExecuteTemplate(w, "layout", page); err != nil {
		// install.html renders via the "layout" template name
		_ = tmpl.ExecuteTemplate(w, "install", page)
	}
}

// suggestedSiteURL derives a prefilled site URL from the current request:
// trusted proxy headers first, then request Host + TLS state.
func (a *App) suggestedSiteURL(r *http.Request) string {
	if c := a.Config(); c != nil && c.AppURL != "" {
		return c.AppURL
	}
	return a.detectRequestURL(r)
}

// handleInstallGet renders the installation wizard while the app is not installed.
func (a *App) handleInstallGet(w http.ResponseWriter, r *http.Request) {
	if a.Installed() {
		a.handleNotFound(w, r)
		return
	}
	csrf := a.ensureFreshCSRF(w, r)
	a.renderInstall(w, r, http.StatusOK, &InstallPage{
		CSRFToken: csrf,
		SiteURL:   a.suggestedSiteURL(r),
	})
}

// handleInstallPost processes the wizard form: validate → save config (0600) →
// open/migrate DB → create owner in one IMMEDIATE transaction → auto-login.
func (a *App) handleInstallPost(w http.ResponseWriter, r *http.Request) {
	if a.Installed() {
		a.handleNotFound(w, r)
		return
	}
	_ = r.ParseForm()
	page := &InstallPage{
		CSRFToken:   csrfFromCtx(r),
		SiteURL:     strings.TrimSpace(r.PostFormValue("site_url")),
		Username:    strings.TrimSpace(r.PostFormValue("username")),
		DisplayName: strings.TrimSpace(r.PostFormValue("display_name")),
		Errors:      map[string]string{},
	}
	password := r.PostFormValue("password")
	confirm := r.PostFormValue("password_confirm")

	siteURL, err := config.ValidateAppURL(page.SiteURL)
	if err != nil {
		page.Errors["site_url"] = err.Error()
	} else {
		page.SiteURL = siteURL
	}
	username, err := auth.ValidateUsername(page.Username)
	if err != nil {
		page.Errors["username"] = err.Error()
	} else {
		page.Username = username
	}
	displayName := ""
	if page.DisplayName != "" {
		dn, err := auth.ValidateDisplayName(page.DisplayName)
		if err != nil {
			page.Errors["display_name"] = err.Error()
		} else {
			displayName = dn
		}
	}
	if err := auth.ValidatePassword(password); err != nil {
		page.Errors["password"] = err.Error()
	}
	if password != confirm {
		page.Errors["password_confirm"] = "两次输入的密码不一致"
	}
	if len(page.Errors) > 0 {
		a.renderInstall(w, r, http.StatusBadRequest, page)
		return
	}
	if displayName == "" {
		displayName = username
	}
	user, err := a.performInstall(r.Context(), siteURL, username, displayName, password)
	if err != nil {
		if errors.Is(err, store.ErrAlreadyInstalled) {
			// Lost the race: another request installed the site first.
			a.handleNotFound(w, r)
			return
		}
		page.General = "安装失败，请检查数据目录权限后重试。"
		a.renderInstall(w, r, http.StatusInternalServerError, page)
		return
	}
	// Auto-login as the new owner.
	if err := a.issueSession(w, r, user.ID); err != nil {
		a.renderInstall(w, r, http.StatusInternalServerError, &InstallPage{CSRFToken: csrfFromCtx(r), General: "账号已创建，但自动登录失败，请前往登录页登录。"})
		return
	}
	_ = store.InsertAdminLog(r.Context(), a.DB(), user.ID, "install", "完成站点安装并创建 owner 账号", a.clientIP(r))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// performInstall serializes installation with a mutex and a DB transaction re-check.
func (a *App) performInstall(ctx context.Context, siteURL, username, displayName, password string) (*store.User, error) {
	a.installMu.Lock()
	defer a.installMu.Unlock()
	if a.Installed() {
		return nil, store.ErrAlreadyInstalled
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	// 1. Ensure config.json (0600) exists.
	if a.Config() == nil {
		cfg, err := config.New(a.listenDefault, siteURL)
		if err != nil {
			return nil, err
		}
		if err := config.Save(a.dataDir, cfg); err != nil {
			return nil, err
		}
		a.stateMu.Lock()
		a.cfg = cfg
		a.stateMu.Unlock()
	} else {
		cfg := a.Config()
		cfg.AppURL = siteURL
		if err := config.Save(a.dataDir, cfg); err != nil {
			return nil, err
		}
		a.stateMu.Lock()
		a.cfg = cfg
		a.stateMu.Unlock()
	}
	// 2. Open + migrate database if needed.
	if a.DB() == nil {
		sqlDB, err := db.Open(a.dataDir)
		if err != nil {
			return nil, err
		}
		a.stateMu.Lock()
		a.db = sqlDB
		a.stateMu.Unlock()
	}
	sqlDB := a.DB()
	// 3. Single IMMEDIATE transaction: re-check no owner, create owner.
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	user, err := store.CreateOwnerTx(ctx, tx, username, displayName, hash)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	a.stateMu.Lock()
	a.installed = true
	a.stateMu.Unlock()
	_ = a.reloadSettings(ctx)
	return user, nil
}

// issueSession creates a session row and sets the HttpOnly session cookie.
func (a *App) issueSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return err
	}
	expires := time.Now().Add(sessionTTL)
	if err := store.CreateSession(r.Context(), a.DB(), userID, hash, expires); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	_ = store.TouchLogin(r.Context(), a.DB(), userID)
	return nil
}
