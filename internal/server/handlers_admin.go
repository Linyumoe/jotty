package server

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/store"
)

func (a *App) adminLog(r *http.Request, action, detail string) {
	if u := userFromCtx(r); u != nil {
		if sqlDB := a.DB(); sqlDB != nil {
			_ = store.InsertAdminLog(r.Context(), sqlDB, u.ID, action, detail, a.clientIP(r))
		}
	}
}

// LogRowView is one row on the logs page.
type LogRowView struct {
	TimeText string
	TimeAbs  string
	Username string
	Action   string
	Detail   string
	IP       string
	IsDemo   bool
}

func (a *App) logRows(r *http.Request, now time.Time, limit int) []LogRowView {
	loc := a.loc
	var rows []LogRowView
	seenSignatures := map[string]bool{}
	if sqlDB := a.DB(); sqlDB != nil {
		realLogs, err := store.ListAdminLogs(r.Context(), sqlDB, limit)
		if err == nil {
			for _, l := range realLogs {
				t := parseStoredTime(l.CreatedAt)
				rows = append(rows, LogRowView{
					TimeText: relTime(t, now, loc),
					TimeAbs:  formatAbs(t, loc),
					Username: l.Username,
					Action:   l.Action,
					Detail:   l.Detail,
					IP:       l.IP,
				})
				seenSignatures[l.Action+"|"+l.Detail] = true
			}
		}
	}
	if !a.Installed() {
		for _, d := range a.demo.Logs(now) {
			if seenSignatures[d.Action+"|"+d.Detail] {
				continue
			}
			rows = append(rows, LogRowView{
				TimeText: relTime(d.CreatedAt, now, loc),
				TimeAbs:  formatAbs(d.CreatedAt, loc),
				Username: d.Username,
				Action:   d.Action,
				Detail:   d.Detail,
				IP:       d.IP,
				IsDemo:   true,
			})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		// Rows are already formatted; sort by absolute timestamp descending as a good approximation.
		return rows[i].TimeAbs > rows[j].TimeAbs
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

// --- Dashboard ---

// AdminStat is a metric card.
type AdminStat struct {
	Label string
	Value string
	Hint  string
	Icon  string
}

// AdminBar is one bar in the 7-day activity chart.
type AdminBar struct {
	Label string
	Count int
	Pct   int
	Today bool
}

// VisitRow is one day of the cookie-less PV/UV visit statistics (M5).
type VisitRow struct {
	Label string
	PV    int
	UV    int
	PctPV int
	PctUV int
	Today bool
}

// AdminDashboardPage is the overview page model.
type AdminDashboardPage struct {
	PageBase
	Stats     []AdminStat
	Bars      []AdminBar
	MaxBar    int
	Recent    []NoteView
	Logs      []LogRowView
	SiteTitle string
	UserCount int
	NoteCount int
	// M5: recycle bin + cookie-less visit statistics + login overview.
	TrashCount   int
	VisitRows    []VisitRow
	TodayPV      int
	TodayUV      int
	TotalPV      int
	TotalUV      int
	TotalDays    int
	LoginCount   int
	SessionCount int
}

func (a *App) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	loc := a.loc
	viewer := viewerFromCtx(r)
	notes := a.visibleRealNotes(r.Context(), viewer, now)

	realUsers, _ := store.ListUsers(r.Context(), a.DB())
	userCount := len(realUsers)
	imageCount := 0
	if images, err := store.ListAllImages(r.Context(), a.DB()); err == nil {
		imageCount = len(images)
	}

	// 7-day activity (visible notes per day in site tz).
	today := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)
	todayKey := today.Format("2006-01-02")
	dayCounts := map[string]int{}
	for _, n := range notes {
		dayCounts[n.CreatedAt.In(loc).Format("2006-01-02")]++
	}
	var bars []AdminBar
	maxCount := 1
	for i := 6; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		key := d.Format("2006-01-02")
		c := dayCounts[key]
		if c > maxCount {
			maxCount = c
		}
		bars = append(bars, AdminBar{Label: d.Format("1/2"), Count: c, Today: i == 0})
	}
	for i := range bars {
		bars[i].Pct = bars[i].Count * 100 / maxCount
		if bars[i].Count > 0 && bars[i].Pct < 8 {
			bars[i].Pct = 8
		}
	}

	// M5: recycle bin count (owner scope: own + non-private others).
	trashCount := 0
	if viewer != nil && a.DB() != nil {
		if n, err := store.CountTrash(r.Context(), a.DB(), viewer.ID, true); err == nil {
			trashCount = n
		}
	}

	// M5: cookie-less PV/UV statistics (last 90 days retained; 7 days shown).
	statsByDay := map[string]store.DailyStats{}
	totalPV, totalUV := 0, 0
	since90 := today.AddDate(0, 0, -89).Format("2006-01-02")
	if a.DB() != nil {
		if rows, err := store.ListDailyStats(r.Context(), a.DB(), since90, todayKey); err == nil {
			for _, row := range rows {
				statsByDay[row.Date] = row
				totalPV += row.PV
				totalUV += row.UV
			}
		}
	}
	var visits []VisitRow
	maxPV, maxUV := 1, 1
	for i := 6; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		key := d.Format("2006-01-02")
		s := statsByDay[key]
		if s.PV > maxPV {
			maxPV = s.PV
		}
		if s.UV > maxUV {
			maxUV = s.UV
		}
		visits = append(visits, VisitRow{Label: d.Format("1/2"), PV: s.PV, UV: s.UV, Today: i == 0})
	}
	for i := range visits {
		visits[i].PctPV = visits[i].PV * 100 / maxPV
		visits[i].PctUV = visits[i].UV * 100 / maxUV
	}
	todayStats := statsByDay[todayKey]
	loginCount, sessionCount := 0, 0
	if a.DB() != nil {
		loginCount, _ = store.CountSuccessfulLogins(r.Context(), a.DB())
		sessionCount, _ = store.CountActiveSessions(r.Context(), a.DB(), now)
	}

	recent := notes
	if len(recent) > 5 {
		recent = recent[:5]
	}
	page := &AdminDashboardPage{
		PageBase:  a.newBase(r, "admin_dashboard", "后台概览", "admin"),
		SiteTitle: a.Settings()["site_title"],
		UserCount: userCount,
		NoteCount: len(notes),
		Stats: []AdminStat{
			{Label: "成员", Value: itoa(userCount), Hint: "含站长与全部注册成员", Icon: "group"},
			{Label: "笔记", Value: itoa(len(notes)), Hint: "当前可见范围（不含他人仅自己，已排除回收站）", Icon: "article"},
			{Label: "图片", Value: itoa(imageCount), Hint: "全部图片（含待发布与回收站内）", Icon: "image"},
			{Label: "回收站", Value: itoa(trashCount), Hint: "7 天内可恢复 / 彻底删除", Icon: "delete"},
			{Label: "今日 PV", Value: itoa(todayStats.PV), Hint: "无 Cookie 页面访问量", Icon: "reaction"},
			{Label: "今日 UV", Value: itoa(todayStats.UV), Hint: "每日盐哈希 IP+UA 去重", Icon: "shield"},
		},
		Bars:         bars,
		MaxBar:       maxCount,
		Recent:       recent,
		Logs:         a.logRows(r, now, 6),
		TrashCount:   trashCount,
		VisitRows:    visits,
		TodayPV:      todayStats.PV,
		TodayUV:      todayStats.UV,
		TotalPV:      totalPV,
		TotalUV:      totalUV,
		TotalDays:    len(statsByDay),
		LoginCount:   loginCount,
		SessionCount: sessionCount,
	}
	page.PageBase.AdminTab = "overview"
	a.render(w, r, "admin_dashboard", http.StatusOK, page)
}

// --- Site settings ---

// AdminSitePage is the site settings form model.
type AdminSitePage struct {
	PageBase
	TitleVal         string
	Subtitle         string
	FooterNote       string
	ICP              string
	Police           string
	AppURL           string
	CurrentURL       string
	AppURLWarn       []string
	SuggestAppURL    string
	RegistrationOpen bool
	AllowAnon        bool
	AllowIndexing    bool
	Errors           map[string]string
}

// normalizeHostPort lowercases a host[:port] and drops default http/https ports.
func normalizeHostPort(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ":80")
	s = strings.TrimSuffix(s, ":443")
	return s
}

func hostPortEqual(a, b string) bool {
	return normalizeHostPort(a) == normalizeHostPort(b)
}

// appURLWarnings lists problems with the configured public site URL:
// IP / intranet / localhost / http:// or a host different from the current request.
func appURLWarnings(appURL, currentURL string) []string {
	appURL = strings.TrimSpace(appURL)
	if appURL == "" {
		return nil
	}
	u, err := url.Parse(appURL)
	if err != nil || u.Host == "" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	var issues []string
	if u.Scheme != "https" {
		issues = append(issues, "站点地址当前是 http://，公开访问建议改为 https://")
	}
	switch {
	case host == "localhost" || strings.HasSuffix(host, ".localhost"):
		issues = append(issues, "站点地址是 localhost，仅适合本机调试")
	case net.ParseIP(host) != nil:
		if ip := net.ParseIP(host); ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()) {
			issues = append(issues, "站点地址是 IP / 内网地址，公网访客无法访问")
		} else {
			issues = append(issues, "站点地址是 IP 地址，建议改为 https 域名")
		}
	case !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home") || strings.HasSuffix(host, ".corp") || strings.HasSuffix(host, ".intranet"):
		issues = append(issues, "站点地址是内网主机名，公网访客无法访问")
	}
	if cur, err := url.Parse(strings.TrimSpace(currentURL)); err == nil && cur.Host != "" {
		if !hostPortEqual(u.Host, cur.Host) {
			issues = append(issues, "站点地址与当前访问域名 "+cur.Host+" 不一致")
		}
	}
	return issues
}

func (p *AdminSitePage) refreshAppURLState() {
	p.AppURLWarn = appURLWarnings(p.AppURL, p.CurrentURL)
	if p.CurrentURL != "" {
		p.SuggestAppURL = "https://" + normalizeHostNoScheme(p.CurrentURL)
	} else {
		p.SuggestAppURL = ""
	}
}

func normalizeHostNoScheme(u string) string {
	u = strings.TrimSpace(u)
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	if i := strings.Index(u, "/"); i >= 0 {
		u = u[:i]
	}
	return u
}

func (a *App) buildAdminSite(r *http.Request, ok string, errs map[string]string) *AdminSitePage {
	st := a.Settings()
	b := a.newBase(r, "admin_site", "站点设置", "admin")
	b.Flash = flashFor(ok)
	b.AdminTab = "site"
	if errs == nil {
		errs = map[string]string{}
	}
	page := &AdminSitePage{
		PageBase:         b,
		TitleVal:         st["site_title"],
		Subtitle:         st["site_subtitle"],
		FooterNote:       st["footer_note"],
		ICP:              st["icp_number"],
		Police:           st["police_number"],
		AppURL:           a.appURL(),
		CurrentURL:       a.detectRequestURL(r),
		RegistrationOpen: store.SettingBool(st, "registration_open"),
		AllowAnon:        store.SettingBool(st, "allow_anon_reactions"),
		AllowIndexing:    store.SettingBool(st, "allow_indexing"),
		Errors:           errs,
	}
	page.refreshAppURLState()
	return page
}

func (a *App) handleAdminSite(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_site", http.StatusOK, a.buildAdminSite(r, r.URL.Query().Get("ok"), nil))
}

func (a *App) handleAdminSitePost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	page := a.buildAdminSite(r, "", map[string]string{})
	page.TitleVal = strings.TrimSpace(r.PostFormValue("site_title"))
	page.Subtitle = strings.TrimSpace(r.PostFormValue("site_subtitle"))
	page.FooterNote = strings.TrimSpace(r.PostFormValue("footer_note"))
	page.ICP = strings.TrimSpace(r.PostFormValue("icp_number"))
	page.Police = strings.TrimSpace(r.PostFormValue("police_number"))
	page.AppURL = strings.TrimSpace(r.PostFormValue("app_url"))
	page.RegistrationOpen = r.PostFormValue("registration_open") == "1"
	page.AllowAnon = r.PostFormValue("allow_anon_reactions") == "1"
	page.AllowIndexing = r.PostFormValue("allow_indexing") == "1"

	if n := len([]rune(page.TitleVal)); n < 1 || n > 40 {
		page.Errors["site_title"] = "站点名称需为 1–40 个字符"
	}
	if len([]rune(page.Subtitle)) > 120 {
		page.Errors["site_subtitle"] = "副标题不能超过 120 个字符"
	}
	if len([]rune(page.FooterNote)) > 200 {
		page.Errors["footer_note"] = "页脚说明不能超过 200 个字符"
	}
	if len([]rune(page.ICP)) > 60 {
		page.Errors["icp_number"] = "ICP 备案号不能超过 60 个字符"
	}
	if len([]rune(page.Police)) > 60 {
		page.Errors["police_number"] = "公安备案号不能超过 60 个字符"
	}
	appURL, err := config.ValidateAppURL(page.AppURL)
	if err != nil {
		page.Errors["app_url"] = err.Error()
	} else {
		page.AppURL = appURL
	}
	page.refreshAppURLState()
	if len(page.Errors) > 0 {
		a.render(w, r, "admin_site", http.StatusBadRequest, page)
		return
	}
	if old := a.Config(); old != nil && old.AppURL != appURL {
		nc := *old
		nc.AppURL = appURL
		if err := config.Save(a.dataDir, &nc); err != nil {
			page.Errors["app_url"] = "写入 config.json 失败，请检查数据目录权限"
			a.render(w, r, "admin_site", http.StatusInternalServerError, page)
			return
		}
		a.stateMu.Lock()
		a.cfg = &nc
		a.stateMu.Unlock()
	}
	vals := map[string]string{
		"site_title":           page.TitleVal,
		"site_subtitle":        page.Subtitle,
		"footer_note":          page.FooterNote,
		"icp_number":           page.ICP,
		"police_number":        page.Police,
		"registration_open":    boolBit(page.RegistrationOpen),
		"allow_anon_reactions": boolBit(page.AllowAnon),
		"allow_indexing":       boolBit(page.AllowIndexing),
	}
	if err := a.updateSettings(r.Context(), vals); err != nil {
		page.Errors["general"] = "保存失败，请稍后重试"
		a.render(w, r, "admin_site", http.StatusInternalServerError, page)
		return
	}
	a.adminLog(r, "site.settings", "更新站点设置：站点名称、副标题、页脚与开关")
	http.Redirect(w, r, "/admin/site?ok=site_saved", http.StatusSeeOther)
}

func boolBit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// handleAdminSiteAppURL is the one-click "改为 https://当前域名" action
// (SPEC v3.9 #32): it really persists app_url and answers with JSON so the page
// can update the input, drop the warning bar and show a toast.
func (a *App) handleAdminSiteAppURL(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	target := strings.TrimSpace(r.PostFormValue("app_url"))
	if target == "" {
		target = "https://" + normalizeHostNoScheme(a.detectRequestURL(r))
	}
	appURL, err := config.ValidateAppURL(target)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if old := a.Config(); old != nil && old.AppURL != appURL {
		nc := *old
		nc.AppURL = appURL
		if err := config.Save(a.dataDir, &nc); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"ok": false, "error": "写入 config.json 失败，请检查数据目录权限",
			})
			return
		}
		a.stateMu.Lock()
		a.cfg = &nc
		a.stateMu.Unlock()
	}
	a.adminLog(r, "site.app_url", "一键更新站点地址为 "+appURL)
	page := a.buildAdminSite(r, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"appUrl":     appURL,
		"message":    "站点地址已更新",
		"currentUrl": page.CurrentURL,
		"warnings":   page.AppURLWarn,
	})
}

// --- Appearance ---

// AdminAppearancePage is the appearance settings model.
type AdminAppearancePage struct {
	PageBase
	DefaultTheme     string
	DefaultSeed      string
	AllowThemeSwitch bool
	Errors           map[string]string
}

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (a *App) buildAdminAppearance(r *http.Request, ok string, errs map[string]string) *AdminAppearancePage {
	st := a.Settings()
	b := a.newBase(r, "admin_appearance", "外观设置", "admin")
	b.Flash = flashFor(ok)
	b.AdminTab = "appearance"
	if errs == nil {
		errs = map[string]string{}
	}
	return &AdminAppearancePage{
		PageBase:         b,
		DefaultTheme:     st["default_theme"],
		DefaultSeed:      st["default_seed_color"],
		AllowThemeSwitch: store.SettingBool(st, "allow_theme_switch"),
		Errors:           errs,
	}
}

func (a *App) handleAdminAppearance(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_appearance", http.StatusOK, a.buildAdminAppearance(r, r.URL.Query().Get("ok"), nil))
}

func (a *App) handleAdminAppearancePost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	page := a.buildAdminAppearance(r, "", map[string]string{})
	page.DefaultTheme = strings.TrimSpace(r.PostFormValue("default_theme"))
	page.DefaultSeed = strings.ToLower(strings.TrimSpace(r.PostFormValue("default_seed_color")))
	page.AllowThemeSwitch = r.PostFormValue("allow_theme_switch") == "1"
	switch page.DefaultTheme {
	case "light", "dark", "system":
	default:
		page.Errors["default_theme"] = "请选择亮色、暗色或跟随系统"
	}
	if !hexColorRe.MatchString(page.DefaultSeed) {
		page.Errors["default_seed_color"] = "种子色必须是 #RRGGBB 格式的十六进制颜色"
	}
	if len(page.Errors) > 0 {
		a.render(w, r, "admin_appearance", http.StatusBadRequest, page)
		return
	}
	vals := map[string]string{
		"default_theme":      page.DefaultTheme,
		"default_seed_color": page.DefaultSeed,
		"allow_theme_switch": boolBit(page.AllowThemeSwitch),
	}
	if err := a.updateSettings(r.Context(), vals); err != nil {
		page.Errors["general"] = "保存失败，请稍后重试"
		a.render(w, r, "admin_appearance", http.StatusInternalServerError, page)
		return
	}
	a.adminLog(r, "appearance.save", fmt.Sprintf("更新默认外观：%s · %s · 允许访客切换=%s", page.DefaultTheme, page.DefaultSeed, boolBit(page.AllowThemeSwitch)))
	http.Redirect(w, r, "/admin/appearance?ok=appearance_saved", http.StatusSeeOther)
}

// --- Storage ---

// AdminStoragePage is the storage/quota settings model.
type AdminStoragePage struct {
	PageBase
	QuotaMB          int
	MediaPerMin      int
	MediaPer10Min    int
	Errors           map[string]string
	DefaultQuotaText string
}

func (a *App) buildAdminStorage(r *http.Request, ok string, errs map[string]string) *AdminStoragePage {
	st := a.Settings()
	b := a.newBase(r, "admin_storage", "存储设置", "admin")
	b.Flash = flashFor(ok)
	b.AdminTab = "storage"
	if errs == nil {
		errs = map[string]string{}
	}
	qb := store.SettingInt64(st, "default_user_quota_bytes", 209715200)
	return &AdminStoragePage{
		PageBase:         b,
		QuotaMB:          int(qb / (1024 * 1024)),
		MediaPerMin:      store.SettingInt(st, "media_rate_per_min", 60),
		MediaPer10Min:    store.SettingInt(st, "media_rate_per_10min", 600),
		Errors:           errs,
		DefaultQuotaText: humanBytes(qb),
	}
}

func (a *App) handleAdminStorage(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_storage", http.StatusOK, a.buildAdminStorage(r, r.URL.Query().Get("ok"), nil))
}

func (a *App) handleAdminStoragePost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	page := a.buildAdminStorage(r, "", map[string]string{})
	quotaMB, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("quota_mb")))
	if err != nil || quotaMB < 1 || quotaMB > 102400 {
		page.Errors["quota_mb"] = "默认配额需为 1–102400 MB 之间的整数"
	} else {
		page.QuotaMB = quotaMB
	}
	perMin, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("media_rate_per_min")))
	if err != nil || perMin < 5 || perMin > 10000 {
		page.Errors["media_rate_per_min"] = "每分钟阈值需为 5–10000 之间的整数"
	} else {
		page.MediaPerMin = perMin
	}
	per10, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("media_rate_per_10min")))
	if err != nil || per10 < 10 || per10 > 100000 {
		page.Errors["media_rate_per_10min"] = "每 10 分钟阈值需为 10–100000 之间的整数"
	} else {
		page.MediaPer10Min = per10
	}
	if len(page.Errors) > 0 {
		a.render(w, r, "admin_storage", http.StatusBadRequest, page)
		return
	}
	vals := map[string]string{
		"default_user_quota_bytes": strconv.FormatInt(int64(page.QuotaMB)*1024*1024, 10),
		"media_rate_per_min":       strconv.Itoa(page.MediaPerMin),
		"media_rate_per_10min":     strconv.Itoa(page.MediaPer10Min),
	}
	if err := a.updateSettings(r.Context(), vals); err != nil {
		page.Errors["general"] = "保存失败，请稍后重试"
		a.render(w, r, "admin_storage", http.StatusInternalServerError, page)
		return
	}
	a.adminLog(r, "storage.save", fmt.Sprintf("更新存储设置：默认配额 %d MB，媒体限流 %d/分、%d/10 分", page.QuotaMB, page.MediaPerMin, page.MediaPer10Min))
	http.Redirect(w, r, "/admin/storage?ok=storage_saved", http.StatusSeeOther)
}

// --- Members ---

// MemberRow is one member in the admin table.
type MemberRow struct {
	ID                int64
	Username          string
	DisplayName       string
	Role              string
	Status            string
	IsOwner           bool
	ShowOwnerBadge    bool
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
	b.Flash = flashFor(ok)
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
			badges = append(badges, BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon})
		}
	}
	ql := strings.ToLower(strings.TrimSpace(q))
	ownerBadgeHidden := a.ownerBadgeHidden()

	var rows []MemberRow
	if users, err := store.ListUsers(r.Context(), sqlDB); err == nil {
		for _, u := range users {
			row := MemberRow{
				ID:             u.ID,
				Username:       u.Username,
				DisplayName:    u.EffectiveDisplayName(),
				Role:           u.Role,
				Status:         u.Status,
				IsOwner:        u.IsOwner(),
				ShowOwnerBadge: u.IsOwner() && !ownerBadgeHidden,
				IsSelf:         viewer != nil && viewer.ID == u.ID,
				Avatar:         AvatarView{Initial: initialOf(u.EffectiveDisplayName()), Color: demo.AvatarColor(u.Username), Name: u.EffectiveDisplayName(), URL: avatarURL(u.AvatarKey)},
				CreatedText:    formatAbs(parseStoredTime(u.CreatedAt), loc),
				MustChange:     u.MustChangePassword,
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
					bv := BadgeView{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon}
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
	b.Flash = flashFor(ok)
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
	b.Flash = flashFor(ok)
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
	page.Flash = flashFor(okCode)
	a.render(w, r, "admin_export", http.StatusOK, page)
}

// --- Logs ---

// AdminLogsPage is the admin log model.
type AdminLogsPage struct {
	PageBase
	Rows []LogRowView
}

func (a *App) handleAdminLogs(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	page := &AdminLogsPage{
		PageBase: a.newBase(r, "admin_logs", "操作日志", "admin"),
		Rows:     a.logRows(r, now, 60),
	}
	page.AdminTab = "logs"
	a.render(w, r, "admin_logs", http.StatusOK, page)
}

// --- System ---

// AdminSystemPage is the system/services model.
type AdminSystemPage struct {
	PageBase
	Version       string
	DataDir       string
	ConfigPath    string
	ListenAddr    string
	ActiveListen  string
	Uptime        string
	StartText     string
	GoVersion     string
	OSArch        string
	DBSize        string
	ListenError   string
	JustChanged   bool
	NewAddr       string
	NewAccessHint string
	AppURL        string
}

func (a *App) uptimeText() string {
	d := time.Since(a.startTime).Truncate(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%d 小时 %d 分 %d 秒", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%d 分 %d 秒", m, s)
	}
	return fmt.Sprintf("%d 秒", s)
}

func (a *App) dbSizeText() string {
	total := int64(0)
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if fi, err := os.Stat(db.FilePath(a.dataDir) + suffix); err == nil {
			total += fi.Size()
		}
	}
	return humanBytes(total)
}

func (a *App) buildAdminSystem(r *http.Request, ok string) *AdminSystemPage {
	cfg := a.Config()
	listen := ""
	if cfg != nil {
		listen = cfg.ListenAddr
	}
	page := &AdminSystemPage{
		PageBase:     a.newBase(r, "admin_system", "系统", "admin"),
		Version:      a.version,
		DataDir:      a.dataDir,
		ConfigPath:   config.Path(a.dataDir),
		ListenAddr:   listen,
		ActiveListen: a.ActiveListen(),
		Uptime:       a.uptimeText(),
		StartText:    formatAbsSec(a.startTime, a.loc),
		GoVersion:    runtime.Version(),
		OSArch:       runtime.GOOS + "/" + runtime.GOARCH,
		DBSize:       a.dbSizeText(),
		AppURL:       a.appURL(),
	}
	page.AdminTab = "system"
	page.Flash = flashFor(ok)
	return page
}

func (a *App) handleAdminSystem(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_system", http.StatusOK, a.buildAdminSystem(r, r.URL.Query().Get("ok")))
}

func (a *App) newAccessHint(r *http.Request, newAddr string) string {
	host, port, err := net.SplitHostPort(newAddr)
	if err != nil {
		return ""
	}
	scheme := "http"
	if c := a.Config(); c != nil && strings.HasPrefix(c.AppURL, "https://") {
		scheme = "https"
	}
	if host == "0.0.0.0" || host == "::" || host == "" {
		reqHost := r.Host
		if h, _, err := net.SplitHostPort(reqHost); err == nil {
			reqHost = h
		}
		host = reqHost
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}

func (a *App) handleAdminSystemListen(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	newAddr := strings.TrimSpace(r.PostFormValue("listen_addr"))
	page := a.buildAdminSystem(r, "")
	page.ListenAddr = newAddr // keep user's attempted value in the input
	if err := config.ValidateListen(newAddr); err != nil {
		page.ListenError = err.Error()
		page.Flash = ""
		a.render(w, r, "admin_system", http.StatusBadRequest, page)
		return
	}
	oldAddr := ""
	if c := a.Config(); c != nil {
		oldAddr = c.ListenAddr
	}
	if err := a.Rebind(newAddr); err != nil {
		page.ListenError = err.Error()
		page.Flash = ""
		a.render(w, r, "admin_system", http.StatusBadRequest, page)
		return
	}
	a.adminLog(r, "system.listen", fmt.Sprintf("监听地址由 %s 更新为 %s", oldAddr, newAddr))
	fresh := a.buildAdminSystem(r, "port")
	fresh.JustChanged = true
	fresh.NewAddr = newAddr
	fresh.NewAccessHint = a.newAccessHint(r, newAddr)
	a.render(w, r, "admin_system", http.StatusOK, fresh)
}

var _ = auth.HashToken
