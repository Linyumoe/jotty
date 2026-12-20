package server

import (
	"errors"
	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/store"
	"net/http"
	"strconv"
	"strings"
	"time"
)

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
	b.setFlash(okCode)
	if errs == nil {
		errs = map[string]string{}
	}
	if vals == nil {
		vals = map[string]string{}
	}
	page := &SettingsPage{
		PageBase:  b,
		Errors:    errs,
		Values:    vals,
		Force:     r.URL.Query().Get("force") == "1",
		FlashKind: b.FlashKind,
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
					grantedBadges = append(grantedBadges, BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System})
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
		if errors.Is(err, store.ErrBadgeSystem) {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "message": "系统徽标「站长」仅站长可佩戴"})
			return
		}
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
