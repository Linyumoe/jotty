package server

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/store"
)

// Emoji reactions allowed in the picker.
func allowedEmojis() []string { return demo.ReactionWhitelist }

// initialOf returns the first rune used for fallback avatars.
// avatarURL converts a users.avatar_key into its controlled thumb route,
// or empty when no custom avatar is set (template falls back to the initial).
func avatarURL(key sql.NullString) string {
	if key.Valid && key.String != "" {
		return "/avatar/" + key.String + "/thumb"
	}
	return ""
}

func initialOf(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	r, _ := utf8.DecodeRuneInString(name)
	s := strings.ToUpper(string(r))
	return s
}

// humanBytes formats a byte count.
func humanBytes(n int64) string {
	if n < 0 {
		return "不限"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	val := float64(n)
	i := -1
	for val >= unit && i < len(units)-1 {
		val /= unit
		i++
	}
	if val >= 100 {
		return fmt.Sprintf("%.0f %s", val, units[i])
	}
	if val >= 10 {
		return fmt.Sprintf("%.1f %s", val, units[i])
	}
	return fmt.Sprintf("%.2f %s", val, units[i])
}

// formatAbs formats a timestamp in the site timezone.
func formatAbs(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02 15:04")
}

func formatAbsSec(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02 15:04:05")
}

// relTime renders a Chinese relative time for cards.
func relTime(t, now time.Time, loc *time.Location) string {
	lt, ln := t.In(loc), now.In(loc)
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	y1, m1, d1 := lt.Date()
	y2, m2, d2 := ln.Date()
	sameDay := y1 == y2 && m1 == m2 && d1 == d2
	sameYear := y1 == y2
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case sameDay:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	}
	yday := ln.AddDate(0, 0, -1)
	if yy, mm, dd := yday.Date(); yy == y1 && mm == m1 && dd == d1 {
		return "昨天"
	}
	days := int(ln.Sub(time.Date(y1, m1, d1, 0, 0, 0, 0, loc)).Hours() / 24)
	if days >= 0 && days < 7 {
		return fmt.Sprintf("%d 天前", days)
	}
	if sameYear {
		return fmt.Sprintf("%d月%d日", int(m1), d1)
	}
	return fmt.Sprintf("%d年%d月%d日", y1, int(m1), d1)
}

// parseStoredTime parses the canonical DB / demo UTC layout.
func parseStoredTime(s string) time.Time {
	t, err := time.Parse("2006-01-02T15:04:05Z", s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// siteView builds the site settings view model.
func (a *App) siteView(now time.Time) SiteView {
	st := a.Settings()
	return SiteView{
		Title:              st["site_title"],
		Subtitle:           st["site_subtitle"],
		FooterNote:         st["footer_note"],
		ICP:                st["icp_number"],
		Police:             st["police_number"],
		RegistrationOpen:   store.SettingBool(st, "registration_open"),
		AllowAnonReactions: store.SettingBool(st, "allow_anon_reactions"),
		AllowIndexing:      store.SettingBool(st, "allow_indexing"),
		AllowThemeSwitch:   store.SettingBool(st, "allow_theme_switch"),
		DefaultTheme:       st["default_theme"],
		DefaultSeed:        st["default_seed_color"],
		AppURL:             a.appURL(),
		Year:               now.In(a.loc).Year(),
		DefaultQuotaBytes:  store.SettingInt64(st, "default_user_quota_bytes", 209715200),
		MediaRatePerMin:    store.SettingInt(st, "media_rate_per_min", 60),
		MediaRatePer10Min:  store.SettingInt(st, "media_rate_per_10min", 600),
	}
}

// buildViewer creates the viewer view model from a DB user.
func (a *App) buildViewer(ctx context.Context, u *store.User, now time.Time) *ViewerView {
	if u == nil {
		return nil
	}
	v := &ViewerView{
		ID:                 u.ID,
		Username:           u.Username,
		DisplayName:        u.EffectiveDisplayName(),
		Role:               u.Role,
		IsOwner:            u.IsOwner(),
		CreatedAt:          u.CreatedAt,
		CreatedText:        formatAbs(parseStoredTime(u.CreatedAt), a.loc),
		MustChangePassword: u.MustChangePassword,
	}
	v.Avatar = AvatarView{
		Initial: initialOf(v.DisplayName),
		Color:   demo.AvatarColor(u.Username),
		Name:    v.DisplayName,
		Size:    "sm",
		URL:     avatarURL(u.AvatarKey),
	}
	if u.TitleID.Valid && a.db != nil {
		if t, err := store.GetTitleByID(ctx, a.db, u.TitleID.Int64); err == nil {
			tv := TitleView{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon}
			v.Title = &tv
		}
	}
	if a.db != nil {
		if list, err := store.ListGrantedTitles(ctx, a.db, u.ID); err == nil {
			for _, t := range list {
				v.GrantedTitles = append(v.GrantedTitles, TitleView{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon})
			}
		}
		if u.BadgeID.Valid {
			if b, err := store.GetBadgeByID(ctx, a.db, u.BadgeID.Int64); err == nil {
				bv := BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System}
				v.Badge = &bv
			}
		}
		if list, err := store.ListGrantedBadges(ctx, a.db, u.ID); err == nil {
			for _, b := range list {
				v.GrantedBadges = append(v.GrantedBadges, BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System})
			}
		}
	}
	if u.IsOwner() {
		v.QuotaBytes = -1
	} else if u.StorageQuotaBytes.Valid {
		v.QuotaBytes = u.StorageQuotaBytes.Int64
	} else {
		v.QuotaBytes = store.SettingInt64(a.Settings(), "default_user_quota_bytes", 209715200)
	}
	if used, err := store.UsedQuotaBytes(ctx, a.db, u.ID); err == nil {
		v.QuotaUsedBytes = used
	}
	return v
}
