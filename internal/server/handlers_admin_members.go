package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/store"
)

// MemberRow is one member in the admin table.
type MemberRow struct {
	ID                int64
	Username          string
	DisplayName       string
	Role              string
	Status            string
	IsOwner           bool
	IsDemo            bool
	IsSelf            bool
	Avatar            AvatarView
	Title             *TitleView
	Badge             *BadgeView
	GrantedCount      int
	GrantedCSV        string
	CurrentTitleID    int64
	BadgeGrantedCount int
	BadgeGrantedCSV   string
	CurrentBadgeID    int64
	CreatedText       string
	MustChange        bool
	QuotaText         string
	UsedText          string
	QuotaPercent      int
}

// AdminMembersPage is the member management model.
type AdminMembersPage struct {
	PageBase
	Members  []MemberRow
	Titles   []TitleView
	Badges   []BadgeView
	Query    string
	Total    int
	TempUser string // one-time temporary password shown after a reset (M4)
	TempPass string
	// v0.24.0: one-time plaintext of a member API token issued by the owner.
	NewToken         string
	NewTokenName     string
	NewTokenUsername string
	NewTokenUserID   int64
}

func (a *App) buildAdminMembers(r *http.Request, ok, q string) *AdminMembersPage {
	loc := a.loc
	b := a.newBase(r, "admin_members", "成员管理", "admin")
	b.setFlash(ok)
	b.AdminTab = "members"
	st := a.Settings()
	defaultQuota := store.SettingInt64(st, "default_user_quota_bytes", 209715200)
	viewer := viewerFromCtx(r)
	sqlDB := a.DB()

	var titles []TitleView
	if list, err := store.ListTitles(r.Context(), sqlDB); err == nil {
		for _, t := range list {
			titles = append(titles, TitleView{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon})
		}
	}
	var badges []BadgeView
	if list, err := store.ListBadges(r.Context(), sqlDB); err == nil {
		for _, b := range list {
			badges = append(badges, BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System})
		}
	}
	ql := strings.ToLower(strings.TrimSpace(q))

	var rows []MemberRow
	if users, err := store.ListUsers(r.Context(), sqlDB); err == nil {
		for _, u := range users {
			row := MemberRow{
				ID:          u.ID,
				Username:    u.Username,
				DisplayName: u.EffectiveDisplayName(),
				Role:        u.Role,
				Status:      u.Status,
				IsOwner:     u.IsOwner(),
				IsSelf:      viewer != nil && viewer.ID == u.ID,
				Avatar:      AvatarView{Initial: initialOf(u.EffectiveDisplayName()), Color: demo.AvatarColor(u.Username), Name: u.EffectiveDisplayName(), URL: avatarURL(u.AvatarKey)},
				CreatedText: formatAbs(parseStoredTime(u.CreatedAt), loc),
				MustChange:  u.MustChangePassword,
			}
			if u.TitleID.Valid {
				if t, err := store.GetTitleByID(r.Context(), sqlDB, u.TitleID.Int64); err == nil {
					tv := TitleView{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon}
					row.Title = &tv
					row.CurrentTitleID = t.ID
				}
			}
			var ids []string
			if granted, err := store.ListGrantedTitles(r.Context(), sqlDB, u.ID); err == nil {
				row.GrantedCount = len(granted)
				for _, t := range granted {
					ids = append(ids, strconv.FormatInt(t.ID, 10))
				}
			}
			row.GrantedCSV = strings.Join(ids, ",")
			if u.BadgeID.Valid {
				if b, err := store.GetBadgeByID(r.Context(), sqlDB, u.BadgeID.Int64); err == nil {
					bv := BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System}
					row.Badge = &bv
					row.CurrentBadgeID = b.ID
				}
			}
			var badgeIDs []string
			if granted, err := store.ListGrantedBadges(r.Context(), sqlDB, u.ID); err == nil {
				row.BadgeGrantedCount = len(granted)
				for _, b := range granted {
					badgeIDs = append(badgeIDs, strconv.FormatInt(b.ID, 10))
				}
			}
			row.BadgeGrantedCSV = strings.Join(badgeIDs, ",")
			used, _ := store.UsedQuotaBytes(r.Context(), sqlDB, u.ID)
			row.UsedText = humanBytes(used)
			if u.IsOwner() {
				row.QuotaText = "不限"
			} else {
				quota := defaultQuota
				if u.StorageQuotaBytes.Valid {
					quota = u.StorageQuotaBytes.Int64
				}
				row.QuotaText = humanBytes(quota)
				if quota > 0 && used > 0 {
					pct := int(used * 100 / quota)
					if pct > 100 {
						pct = 100
					}
					if pct == 0 {
						pct = 1
					}
					row.QuotaPercent = pct
				}
			}
			if !matchesMemberQuery(ql, u.ID, u.Username, row.DisplayName, row.Role) {
				continue
			}
			rows = append(rows, row)
		}
	}
	page := &AdminMembersPage{
		PageBase: b,
		Members:  rows,
		Titles:   titles,
		Badges:   badges,
		Query:    q,
		Total:    len(rows),
	}
	if viewer != nil {
		if sec, ok := a.popOneTimeSecret(viewer.ID); ok {
			page.TempUser = sec.Username
			page.TempPass = sec.Password
		}
		if tok, ok := a.popAdminIssuedToken(viewer.ID); ok {
			page.NewToken = tok.Token
			page.NewTokenName = tok.Name
			page.NewTokenUsername = tok.Username
			page.NewTokenUserID = tok.UserID
		}
	}
	return page
}

func matchesMemberQuery(ql string, id int64, username, display, role string) bool {
	if ql == "" {
		return true
	}
	hay := strings.ToLower(fmt.Sprintf("%d %s %s %s", id, username, display, role))
	return strings.Contains(hay, ql)
}

func (a *App) handleAdminMembers(w http.ResponseWriter, r *http.Request) {
	page := a.buildAdminMembers(r, r.URL.Query().Get("ok"), r.URL.Query().Get("q"))
	a.render(w, r, "admin_members", http.StatusOK, page)
}

// --- Titles ---

// TitleRow is a row on the titles admin page.
type TitleRow struct {
	ID         int64
	Name       string
	Color      string
	Icon       string
	Class      string
	Holders    int
	Wearing    int
	CreatedTxt string
}

// BadgeRow is a row on the badges admin page.
type BadgeRow struct {
	ID         int64
	Name       string
	Color      string
	Icon       string
	Class      string
	Holders    int
	Wearing    int
	System     bool
	CreatedTxt string
}

// AdminBadgesPage is the badge library model.
type AdminBadgesPage struct {
	PageBase
	Badges []BadgeRow
	Colors []TitleColorOption
	Icons  []BadgeIconOption
	Used   int
	Limit  int
}

// AdminTitlesPage is the title library model.
type AdminTitlesPage struct {
	PageBase
	Titles []TitleRow
	Colors []TitleColorOption
	Icons  []BadgeIconOption
	Used   int
	Limit  int
}

func (a *App) buildAdminTitles(r *http.Request, ok string) *AdminTitlesPage {
	loc := a.loc
	b := a.newBase(r, "admin_titles", "头衔管理", "admin")
	b.setFlash(ok)
	b.AdminTab = "titles"
	var rows []TitleRow
	if stats, err := store.ListTitlesWithStats(r.Context(), a.DB()); err == nil {
		for _, st := range stats {
			c := st.Color
			if !ValidTitleColor(c) {
				c = "auto"
			}
			icon := st.Icon
			if !ValidBadgeIcon(icon) {
				icon = ""
			}
			rows = append(rows, TitleRow{
				ID:         st.ID,
				Name:       st.Name,
				Color:      c,
				Icon:       icon,
				Class:      "title-chip--" + c,
				Holders:    st.Holders,
				Wearing:    st.Wearing,
				CreatedTxt: formatAbs(parseStoredTime(st.CreatedAt), loc),
			})
		}
	}
	used := len(rows)
	return &AdminTitlesPage{
		PageBase: b,
		Titles:   rows,
		Colors:   TitleColorOptions,
		Icons:    BadgeIconOptions,
		Used:     used,
		Limit:    store.MaxTitles,
	}
}

func (a *App) handleAdminTitles(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_titles", http.StatusOK, a.buildAdminTitles(r, r.URL.Query().Get("ok")))
}

func (a *App) buildAdminBadges(r *http.Request, ok string) *AdminBadgesPage {
	loc := a.loc
	b := a.newBase(r, "admin_badges", "徽标管理", "admin")
	b.setFlash(ok)
	b.AdminTab = "badges"
	var rows []BadgeRow
	if stats, err := store.ListBadgesWithStats(r.Context(), a.DB()); err == nil {
		for _, st := range stats {
			c := st.Color
			if !ValidTitleColor(c) {
				c = "auto"
			}
			icon := st.Icon
			if !ValidBadgeIcon(icon) {
				icon = ""
			}
			rows = append(rows, BadgeRow{
				ID:         st.ID,
				Name:       st.Name,
				Color:      c,
				Icon:       icon,
				Class:      "badge-chip--" + c,
				Holders:    st.Holders,
				Wearing:    st.Wearing,
				System:     st.System,
				CreatedTxt: formatAbs(parseStoredTime(st.CreatedAt), loc),
			})
		}
	}
	return &AdminBadgesPage{
		PageBase: b,
		Badges:   rows,
		Colors:   TitleColorOptions,
		Icons:    BadgeIconOptions,
		Used:     len(rows),
		Limit:    store.MaxBadges,
	}
}

func (a *App) handleAdminBadges(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_badges", http.StatusOK, a.buildAdminBadges(r, r.URL.Query().Get("ok")))
}

// --- Content (notes) ---

// AdminNotesPage is the content management model.
type AdminNotesPage struct {
	PageBase
	Notes []NoteView
	Query string
	Total int
}

func (a *App) handleAdminNotes(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	viewer := viewerFromCtx(r)
	notes := a.visibleRealNotes(r.Context(), viewer, now)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	ql := strings.ToLower(q)
	if ql != "" {
		var filtered []NoteView
		for _, n := range notes {
			hay := strings.ToLower(n.Plain + "\n" + n.ContentRaw + "\n" + n.Author.Username + "\n" + n.Author.DisplayName)
			if strings.Contains(hay, ql) {
				filtered = append(filtered, n)
			}
		}
		notes = filtered
	}
	page := &AdminNotesPage{
		PageBase: a.newBase(r, "admin_notes", "内容管理", "admin"),
		Notes:    notes,
		Query:    q,
		Total:    len(notes),
	}
	page.AdminTab = "notes"
	a.render(w, r, "admin_notes", http.StatusOK, page)
}

// --- Export ---

// AdminExportPage is the full-site export / import model.
type AdminExportPage struct {
	PageBase
	NoteCount     int
	UserCount     int
	ImageCount    int
	AvatarCount   int
	TitleCount    int
	BadgeCount    int
	ImportSummary *ImportSummary
	ImportMaxMB   int
}

func (a *App) handleAdminExport(w http.ResponseWriter, r *http.Request) {
	page := &AdminExportPage{
		PageBase:    a.newBase(r, "admin_export", "全站导出", "admin"),
		ImportMaxMB: maxImportUploadBytes >> 20,
	}
	if sqlDB := a.DB(); sqlDB != nil {
		if users, err := store.ListUsers(r.Context(), sqlDB); err == nil {
			page.UserCount = len(users)
			for _, u := range users {
				if u.AvatarKey.Valid && u.AvatarKey.String != "" {
					page.AvatarCount++
				}
			}
		}
		if memos, err := store.ListAllMemosForExport(r.Context(), sqlDB); err == nil {
			page.NoteCount = len(memos)
		}
		if images, err := store.ListAllImages(r.Context(), sqlDB); err == nil {
			page.ImageCount = len(images)
		}
		if titles, err := store.ListTitles(r.Context(), sqlDB); err == nil {
			page.TitleCount = len(titles)
		}
		if badges, err := store.ListBadges(r.Context(), sqlDB); err == nil {
			page.BadgeCount = len(badges)
		}
	}
	okCode := r.URL.Query().Get("ok")
	if okCode == "imported" {
		if owner := userFromCtx(r); owner != nil {
			if summary, ok := a.popImportSummary(owner.ID); ok {
				page.ImportSummary = &summary
			}
		}
	}
	page.AdminTab = "export"
	page.setFlash(okCode)
	a.render(w, r, "admin_export", http.StatusOK, page)
}

// --- Logs ---
