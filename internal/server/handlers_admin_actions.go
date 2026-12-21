package server

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// M4 admin write endpoints (SPEC §3.9 / §3.10): member management, title
// library CRUD/grant, and content deletion. Every handler runs behind mwOwner
// (plus the global CSRF middleware); ownership/reachability is re-checked
// against the database, never trusted from the form.

func memberErrCode(err error) string {
	switch {
	case errors.Is(err, store.ErrProtectedTarget):
		return "member_protected"
	case errors.Is(err, store.ErrNotFound):
		return "member_missing"
	case errors.Is(err, store.ErrTitleTaken):
		return "title_taken"
	case errors.Is(err, store.ErrTitleLimit):
		return "title_limit"
	case errors.Is(err, store.ErrBadgeTaken):
		return "badge_taken"
	case errors.Is(err, store.ErrBadgeLimit):
		return "badge_limit"
	case errors.Is(err, store.ErrBadgeSystem):
		return "badge_system"
	default:
		return "member_error"
	}
}

func iconText(icon string) string {
	if icon == "" {
		return "无"
	}
	return icon
}

// handleAdminMembersAction handles POST /admin/members/action.
func (a *App) handleAdminMembersAction(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	owner := userFromCtx(r)
	sqlDB := a.DB()
	redirect := func(code string) {
		http.Redirect(w, r, "/admin/members?ok="+code, http.StatusSeeOther)
	}
	if owner == nil || !owner.IsOwner() || sqlDB == nil {
		http.Redirect(w, r, "/admin/members?ok=member_error", http.StatusSeeOther)
		return
	}
	action := strings.TrimSpace(r.PostFormValue("action"))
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

	m := &memberAction{app: a, r: r, owner: owner, sqlDB: sqlDB, target: target}
	var code string
	switch action {
	case "enable", "disable":
		code = m.setStatus(action)
	case "reset_password":
		code = m.resetPassword()
	case "delete":
		code = m.deleteUser()
	case "quota":
		code = m.setQuota()
	case "titles":
		code = m.saveTitles()
	case "badges":
		code = m.saveBadges()
	default:
		code = "member_error"
	}
	redirect(code)
}

// memberAction executes one POST /admin/members/action for a resolved target
// and returns the flash code to redirect with.
type memberAction struct {
	app    *App
	r      *http.Request
	owner  *store.User
	sqlDB  *sql.DB
	target *store.User
}

func (m *memberAction) setStatus(action string) string {
	status := "active"
	if action == "disable" {
		status = "disabled"
	}
	username, err := store.SetUserStatus(m.r.Context(), m.sqlDB, m.target.ID, status)
	if err != nil {
		return memberErrCode(err)
	}
	if action == "disable" {
		m.app.adminLog(m.r, "member.disable", fmt.Sprintf("禁用成员 @%s（ID #%d）并吊销其全部会话", username, m.target.ID))
		return "member_disabled"
	}
	m.app.adminLog(m.r, "member.enable", fmt.Sprintf("启用成员 @%s（ID #%d）", username, m.target.ID))
	return "member_enabled"
}

func (m *memberAction) resetPassword() string {
	if m.target.IsOwner() {
		return "member_protected"
	}
	tmp, err := auth.GeneratePassword(16)
	if err != nil {
		return "member_error"
	}
	hash, err := auth.HashPassword(tmp)
	if err != nil {
		return "member_error"
	}
	username, err := store.AdminResetPassword(m.r.Context(), m.sqlDB, m.target.ID, hash)
	if err != nil {
		return memberErrCode(err)
	}
	m.app.putOneTimeSecret(m.owner.ID, username, tmp)
	m.app.adminLog(m.r, "member.reset_password", fmt.Sprintf("重置成员 @%s（ID #%d）密码为一次性临时密码并吊销全部会话", username, m.target.ID))
	return "member_reset"
}

func (m *memberAction) deleteUser() string {
	username, avatarKey, images, err := store.DeleteUserCascade(m.r.Context(), m.sqlDB, m.target.ID)
	if err != nil {
		return memberErrCode(err)
	}
	for _, im := range images {
		_ = media.RemoveDir(m.app.DataDir(), im.Scope, im.Key)
	}
	if avatarKey != "" {
		_ = media.RemoveDir(m.app.DataDir(), "avatars", avatarKey)
	}
	m.app.adminLog(m.r, "member.delete", fmt.Sprintf("删除成员 @%s（ID #%d）及其笔记、图片文件、头像、授予记录与会话", username, m.target.ID))
	return "member_deleted"
}

func (m *memberAction) setQuota() string {
	if m.target.IsOwner() {
		return "member_protected"
	}
	raw := strings.TrimSpace(m.r.PostFormValue("quota_mb"))
	if raw == "" {
		if err := store.SetUserQuotaOverride(m.r.Context(), m.sqlDB, m.target.ID, sql.NullInt64{}); err != nil {
			return memberErrCode(err)
		}
		m.app.adminLog(m.r, "member.quota", fmt.Sprintf("恢复成员 @%s（ID #%d）为默认配额", m.target.Username, m.target.ID))
		return "member_quota_reset"
	}
	mb, err := strconv.Atoi(raw)
	if err != nil || mb < 1 || mb > 102400 {
		return "member_quota_invalid"
	}
	quota := sql.NullInt64{Int64: int64(mb) * 1024 * 1024, Valid: true}
	if err := store.SetUserQuotaOverride(m.r.Context(), m.sqlDB, m.target.ID, quota); err != nil {
		return memberErrCode(err)
	}
	m.app.adminLog(m.r, "member.quota", fmt.Sprintf("设置成员 @%s（ID #%d）配额为 %d MB", m.target.Username, m.target.ID, mb))
	return "member_quota"
}

func (m *memberAction) saveTitles() string {
	ids, ok := parseIDCSV(m.r.PostFormValue("granted"))
	if !ok {
		return "titles_invalid"
	}
	wear, _ := strconv.ParseInt(strings.TrimSpace(m.r.PostFormValue("title_id")), 10, 64)
	if wear < 0 {
		wear = 0
	}
	if err := store.SaveUserTitles(m.r.Context(), m.sqlDB, m.target.ID, ids, wear, m.owner.ID); err != nil {
		return memberErrCode(err)
	}
	wearText := "不佩戴"
	if wear > 0 {
		if t, err := store.GetTitleByID(m.r.Context(), m.sqlDB, wear); err == nil {
			wearText = t.Name
		}
	}
	m.app.adminLog(m.r, "member.titles", fmt.Sprintf("更新成员 @%s（ID #%d）头衔授予（%d 个），当前佩戴：%s", m.target.Username, m.target.ID, len(ids), wearText))
	return "granted"
}

func (m *memberAction) saveBadges() string {
	ids, ok := parseIDCSV(m.r.PostFormValue("granted"))
	if !ok {
		return "badges_invalid"
	}
	wear, _ := strconv.ParseInt(strings.TrimSpace(m.r.PostFormValue("badge_id")), 10, 64)
	if wear < 0 {
		wear = 0
	}
	if err := store.SaveUserBadges(m.r.Context(), m.sqlDB, m.target.ID, ids, wear, m.owner.ID); err != nil {
		return memberErrCode(err)
	}
	wearText := "不佩戴"
	if wear > 0 {
		if b, err := store.GetBadgeByID(m.r.Context(), m.sqlDB, wear); err == nil {
			wearText = b.Name
		}
	}
	detail := fmt.Sprintf("更新成员 @%s（ID #%d）徽标授予（%d 个），当前佩戴：%s", m.target.Username, m.target.ID, len(ids), wearText)
	m.app.adminLog(m.r, "member.badges", detail)
	return "badges_granted"
}

// handleAdminTitlesAction handles POST /admin/titles/action.
func (a *App) handleAdminTitlesAction(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	owner := userFromCtx(r)
	sqlDB := a.DB()
	redirect := func(code string) {
		http.Redirect(w, r, "/admin/titles?ok="+code, http.StatusSeeOther)
	}
	if owner == nil || !owner.IsOwner() || sqlDB == nil {
		redirect("title_invalid")
		return
	}
	action := strings.TrimSpace(r.PostFormValue("action"))
	id, _ := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("id")), 10, 64)

	switch action {
	case "create", "update":
		name, err := auth.ValidateTitleName(r.PostFormValue("name"))
		if err != nil {
			redirect("title_invalid")
			return
		}
		color := strings.TrimSpace(r.PostFormValue("color"))
		if color == "" {
			color = "auto"
		}
		if !ValidTitleColor(color) {
			redirect("title_invalid")
			return
		}
		icon := strings.TrimSpace(r.PostFormValue("icon"))
		if !ValidBadgeIcon(icon) {
			redirect("title_invalid")
			return
		}
		if action == "create" {
			newID, err := store.CreateTitle(r.Context(), sqlDB, name, color, icon)
			if err != nil {
				switch {
				case errors.Is(err, store.ErrTitleTaken):
					redirect("title_taken")
				case errors.Is(err, store.ErrTitleLimit):
					redirect("title_limit")
				default:
					redirect("title_error")
				}
				return
			}
			a.adminLog(r, "title.create", fmt.Sprintf("新建头衔「%s」（%s，图标：%s，ID #%d）", name, color, iconText(icon), newID))
			redirect("titles_saved")
			return
		}
		if id <= 0 {
			redirect("title_invalid")
			return
		}
		if err := store.UpdateTitle(r.Context(), sqlDB, id, name, color, icon); err != nil {
			switch {
			case errors.Is(err, store.ErrTitleTaken):
				redirect("title_taken")
			case errors.Is(err, store.ErrNotFound):
				redirect("title_missing")
			default:
				redirect("title_error")
			}
			return
		}
		a.adminLog(r, "title.update", fmt.Sprintf("编辑头衔 ID #%d 为「%s」（%s，图标：%s）", id, name, color, iconText(icon)))
		redirect("titles_updated")

	case "delete":
		if id <= 0 {
			redirect("title_invalid")
			return
		}
		name, err := store.DeleteTitle(r.Context(), sqlDB, id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				redirect("title_missing")
			} else {
				redirect("title_error")
			}
			return
		}
		a.adminLog(r, "title.delete", fmt.Sprintf("删除头衔「%s」（ID #%d），并清理全部授予与佩戴状态", name, id))
		redirect("titles_deleted")

	case "grant_all":
		if id <= 0 {
			redirect("title_invalid")
			return
		}
		n, err := store.GrantTitleToAllUsers(r.Context(), sqlDB, id, owner.ID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				redirect("title_missing")
			} else {
				redirect("title_error")
			}
			return
		}
		name := ""
		if t, err := store.GetTitleByID(r.Context(), sqlDB, id); err == nil {
			name = t.Name
		}
		a.adminLog(r, "title.grant_all", fmt.Sprintf("将头衔「%s」（ID #%d）授予全体现有用户：新增 %d 条授予", name, id, n))
		redirect("title_granted")

	default:
		redirect("title_invalid")
	}
}

// handleAdminBadgesAction handles POST /admin/badges/action (owner-only badge
// library CRUD + grant-all). Every branch runs behind mwOwner and CSRF.
func (a *App) handleAdminBadgesAction(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	owner := userFromCtx(r)
	sqlDB := a.DB()
	redirect := func(code string) {
		http.Redirect(w, r, "/admin/badges?ok="+code, http.StatusSeeOther)
	}
	if owner == nil || !owner.IsOwner() || sqlDB == nil {
		redirect("badge_invalid")
		return
	}
	action := strings.TrimSpace(r.PostFormValue("action"))
	id, _ := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("id")), 10, 64)

	switch action {
	case "create", "update":
		name, err := auth.ValidateTitleName(r.PostFormValue("name"))
		if err != nil {
			redirect("badge_invalid")
			return
		}
		color := strings.TrimSpace(r.PostFormValue("color"))
		if color == "" {
			color = "auto"
		}
		if !ValidTitleColor(color) {
			redirect("badge_invalid")
			return
		}
		icon := strings.TrimSpace(r.PostFormValue("icon"))
		if !ValidBadgeIcon(icon) {
			redirect("badge_invalid")
			return
		}
		if action == "create" {
			newID, err := store.CreateBadge(r.Context(), sqlDB, name, color, icon)
			if err != nil {
				switch {
				case errors.Is(err, store.ErrBadgeTaken):
					redirect("badge_taken")
				case errors.Is(err, store.ErrBadgeLimit):
					redirect("badge_limit")
				default:
					redirect("badge_error")
				}
				return
			}
			a.adminLog(r, "badge.create", fmt.Sprintf("新建徽标「%s」（%s，图标：%s，ID #%d）", name, color, iconText(icon), newID))
			redirect("badges_saved")
			return
		}
		if id <= 0 {
			redirect("badge_invalid")
			return
		}
		if err := store.UpdateBadge(r.Context(), sqlDB, id, name, color, icon); err != nil {
			switch {
			case errors.Is(err, store.ErrBadgeSystem):
				redirect("badge_system")
			case errors.Is(err, store.ErrBadgeTaken):
				redirect("badge_taken")
			case errors.Is(err, store.ErrNotFound):
				redirect("badge_missing")
			default:
				redirect("badge_error")
			}
			return
		}
		a.adminLog(r, "badge.update", fmt.Sprintf("编辑徽标 ID #%d 为「%s」（%s，图标：%s）", id, name, color, iconText(icon)))
		redirect("badges_updated")

	case "delete":
		if id <= 0 {
			redirect("badge_invalid")
			return
		}
		name, err := store.DeleteBadge(r.Context(), sqlDB, id)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrBadgeSystem):
				redirect("badge_system")
			case errors.Is(err, store.ErrNotFound):
				redirect("badge_missing")
			default:
				redirect("badge_error")
			}
			return
		}
		a.adminLog(r, "badge.delete", fmt.Sprintf("删除徽标「%s」（ID #%d），并清理全部授予与佩戴状态", name, id))
		redirect("badges_deleted")

	case "grant_all":
		if id <= 0 {
			redirect("badge_invalid")
			return
		}
		n, err := store.GrantBadgeToAllUsers(r.Context(), sqlDB, id, owner.ID)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrBadgeSystem):
				redirect("badge_system")
			case errors.Is(err, store.ErrNotFound):
				redirect("badge_missing")
			default:
				redirect("badge_error")
			}
			return
		}
		name := ""
		if b, err := store.GetBadgeByID(r.Context(), sqlDB, id); err == nil {
			name = b.Name
		}
		a.adminLog(r, "badge.grant_all", fmt.Sprintf("将徽标「%s」（ID #%d）授予全体现有用户：新增 %d 条授予", name, id, n))
		redirect("badge_granted")

	default:
		redirect("badge_invalid")
	}
}

// handleAdminNotesAction handles POST /admin/notes/action (owner content
// management delete). It never touches another user's private note because
// GetVisibleMemo enforces visibleTo for the owner too.
func (a *App) handleAdminNotesAction(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	owner := userFromCtx(r)
	sqlDB := a.DB()
	redirect := func(code string) {
		http.Redirect(w, r, "/admin/notes?ok="+code, http.StatusSeeOther)
	}
	if owner == nil || !owner.IsOwner() || sqlDB == nil {
		redirect("note_missing")
		return
	}
	if strings.TrimSpace(r.PostFormValue("action")) != "delete" {
		redirect("note_missing")
		return
	}
	id, _ := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("note_id")), 10, 64)
	if id <= 0 {
		redirect("note_missing")
		return
	}
	existing, err := store.GetVisibleMemo(r.Context(), sqlDB, id, owner.ID)
	if err != nil {
		redirect("note_missing")
		return
	}
	// M5: content deletion moves the note to the recycle bin (7-day retention);
	// files and rows are only removed on purge (from /admin/recycle).
	if err := store.SoftDeleteMemo(r.Context(), sqlDB, id, owner.ID, true); err != nil {
		redirect("note_missing")
		return
	}
	_ = existing
	a.adminLog(r, "note.delete", fmt.Sprintf("将笔记 #%d（作者 @%s）移入回收站", id, existing.Username))
	redirect("note_deleted")
}
