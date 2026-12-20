package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
)

// Preset is a built-in seed color choice.
type Preset struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

// Presets lists the 12 built-in dynamic color seeds.
var Presets = []Preset{
	{"紫罗兰", "#6750A4"}, {"群青", "#3F51B5"}, {"湖蓝", "#0277BD"}, {"青碧", "#00838F"},
	{"松石", "#00796B"}, {"森绿", "#2E7D32"}, {"橄榄", "#689F38"}, {"琥珀", "#F9A825"},
	{"暖橙", "#EF6C00"}, {"玫瑰", "#C2185B"}, {"葡萄", "#7B1FA2"}, {"咖啡", "#6D4C41"},
}

// TitleColorOptions are the 9 allowed title palette classes.
type TitleColorOption struct {
	Key   string
	Label string
	Hex   string
}

// TitleColorOptions is the canonical whitelist order.
var TitleColorOptions = []TitleColorOption{
	{"auto", "自动", "#6750A4"},
	{"primary", "主题色", "#6750A4"},
	{"secondary", "次主题", "#7D5260"},
	{"tertiary", "第三主题", "#7D5260"},
	{"rose", "玫红", "#C2185B"},
	{"amber", "琥珀", "#F9A825"},
	{"emerald", "翠绿", "#2E7D32"},
	{"sky", "天蓝", "#0277BD"},
	{"violet", "紫罗兰", "#7B1FA2"},
}

// ValidTitleColor reports whether c is an allowed title color key.
func ValidTitleColor(c string) bool {
	for _, o := range TitleColorOptions {
		if o.Key == c {
			return true
		}
	}
	return false
}

// BadgeIconOption is one selectable built-in sprite icon (empty key = none).
// The whitelist is shared by titles and badges: no upload, no arbitrary CSS.
type BadgeIconOption struct {
	Key   string
	Label string
}

// BadgeIconOptions is the canonical order shown in the admin pickers.
// v0.27.0 expands the shared title/badge icon set to 59 built-in icons.
var BadgeIconOptions = []BadgeIconOption{
	{"", "无图标"},
	{"sparkle", "星光"}, {"smart_toy", "机器人"}, {"star", "星星"},
	{"shield", "盾牌"}, {"key", "钥匙"}, {"tag", "标签"}, {"pin", "图钉"},
	{"public", "地球"}, {"lock", "锁"}, {"group", "群组"}, {"person", "人物"},
	{"check_circle", "对勾"}, {"article", "笔记"}, {"send", "纸飞机"}, {"reaction", "笑脸"},
	{"palette", "调色板"}, {"image", "图片"}, {"code", "代码"}, {"database", "数据库"},
	{"storage", "存储"}, {"calendar", "日历"}, {"folder", "文件夹"}, {"link", "链接"},
	{"bolt", "闪电"}, {"heart", "爱心"}, {"bookmark", "书签"}, {"flag", "旗帜"},
	// v0.27.0 additions (identity / hobby / lifestyle icons).
	{"admin_panel_settings", "管理员"}, {"crown", "皇冠"}, {"trophy", "奖杯"}, {"medal", "奖章"},
	{"diamond", "钻石"}, {"rocket", "火箭"}, {"flame", "火焰"}, {"cloud", "云朵"},
	{"moon", "月亮"}, {"sun", "太阳"}, {"coffee", "咖啡"}, {"music_note", "音乐"},
	{"headphones", "耳机"}, {"book", "书本"}, {"school", "学校"}, {"brush", "画笔"},
	{"camera", "相机"}, {"movie", "电影"}, {"gamepad", "游戏"}, {"paw", "宠物"},
	{"flower", "花朵"}, {"compass", "指南针"}, {"map_pin", "定位"}, {"gift", "礼物"},
	{"bell", "铃铛"}, {"lightbulb", "灯泡"}, {"science", "科学"}, {"terminal", "终端"},
	{"cake", "蛋糕"}, {"feather", "羽毛"}, {"leaf", "叶子"}, {"bug", "虫子"},
}

// ValidBadgeIcon reports whether icon is "" (no icon at all) or one of the
// built-in sprite keys. Unknown keys are rejected at write time and never
// leave an empty <svg> placeholder in a template.
func ValidBadgeIcon(icon string) bool {
	if icon == "" {
		return true
	}
	for _, o := range BadgeIconOptions {
		if o.Key == icon {
			return HasIcon(icon)
		}
	}
	return false
}

// Visibility options for the editor menu.
type VisibilityOption struct {
	Value string
	Label string
	Icon  string
}

// VisibilityOptions is the canonical 3-choice list.
var VisibilityOptions = []VisibilityOption{
	{"public", "公开", "public"},
	{"login", "登录可见", "group"},
	{"private", "仅自己可见", "lock"},
}

// TitleView is a rendered title chip. Icon is optional; when empty the
// template emits no icon node at all.
type TitleView struct {
	ID    int64
	Name  string
	Color string
	Icon  string
}

// BadgeView is a rendered badge chip (v0.25.0). System marks the built-in
// 「站长」badge (v0.27.0).
type BadgeView struct {
	ID     int64
	Name   string
	Color  string
	Icon   string
	System bool
}

// Class returns the CSS palette class for the badge color.
func (b BadgeView) Class() string {
	if !ValidTitleColor(b.Color) {
		return "badge-chip--auto"
	}
	return "badge-chip--" + b.Color
}

// TokenScopeOption describes one API token scope for the token forms (v0.24.0).
type TokenScopeOption struct {
	Key   string
	Label string
	Desc  string
}

// TokenScopeOptions is the canonical order shown in settings / admin forms.
var TokenScopeOptions = []TokenScopeOption{
	{store.TokenScopeMemosRead, "读取笔记", "列表、详情、搜索与筛选：自己的全部 + 他人公开"},
	{store.TokenScopeMemosWrite, "写入笔记", "发布、编辑、置顶、表情、删除/恢复/彻底删除自己的笔记"},
	{store.TokenScopeTagsRead, "读取标签", "标签列表与计数"},
}

// Class returns the CSS class for the title color.
func (t TitleView) Class() string {
	if !ValidTitleColor(t.Color) {
		return "title-chip--auto"
	}
	return "title-chip--" + t.Color
}

// AvatarView describes the avatar widget data for partial "avatar".
type AvatarView struct {
	URL     string // custom avatar thumb URL (empty in M1 — no uploads yet)
	Initial string
	Color   string
	Name    string
	Size    string // sm | md | lg | xl
}

// AuthorView is the public author block on notes and profiles.
type AuthorView struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
	IsOwner     bool
	IsViewer    bool
	Avatar      AvatarView
	Title       *TitleView
	Badge       *BadgeView
	ProfileURL  string
}

// SiteView exposes site settings to templates and boot JS.
type SiteView struct {
	Title              string
	Subtitle           string
	FooterNote         string
	ICP                string
	Police             string
	RegistrationOpen   bool
	AllowAnonReactions bool
	AllowIndexing      bool
	AllowThemeSwitch   bool
	DefaultTheme       string
	DefaultSeed        string
	AppURL             string
	Year               int
	DefaultQuotaBytes  int64
	MediaRatePerMin    int
	MediaRatePer10Min  int
}

// ViewerView is the logged-in user as seen by templates.
type ViewerView struct {
	ID                 int64
	Username           string
	DisplayName        string
	Role               string
	IsOwner            bool
	Avatar             AvatarView
	Title              *TitleView
	GrantedTitles      []TitleView
	Badge              *BadgeView
	GrantedBadges      []BadgeView
	CreatedAt          string
	CreatedText        string
	QuotaBytes         int64 // -1 = unlimited
	QuotaUsedBytes     int64
	MustChangePassword bool
}

// ReactionView is one emoji pill.
type ReactionView struct {
	Emoji  string
	Count  int
	Active bool
}

// ImageView is one image rendered in a card, detail or lightbox.
type ImageView struct {
	URL       string // thumb (list tile)
	MediumURL string // lightbox initial (M3)
	FullURL   string // lightbox zoom / GIF animation
	Width     int
	Height    int
	Color     string
	Alt       string
	IsGIF     bool
	IsDemo    bool
}

// NoteView is everything a card or detail page needs.
type NoteView struct {
	ID              int64
	Author          AuthorView
	ContentHTML     template.HTML
	ContentRaw      string
	Plain           string
	CreatedAt       time.Time
	TimeISO         string
	TimeText        string
	TimeAbs         string
	Visibility      string
	VisibilityLabel string
	VisibilityIcon  string
	Tags            []string
	TagsAttr        string // space-separated tags for data-tags
	Images          []ImageView
	Foldable        bool
	Pinned          bool
	Reactions       []ReactionView
	ReactionTotal   int
	CanCopy         bool
	CanEdit         bool
	CanPin          bool
	CanDelete       bool
	ActionCount     int
	IsOwn           bool
	IsDemo          bool
	DetailURL       string
	CharCount       int
	ImageCount      int
	PinnedLabel     string
}

// PageBase is embedded in every full-page template.
type PageBase struct {
	Site        SiteView
	Viewer      *ViewerView
	Page        string
	Title       string
	ActiveNav   string
	Nonce       string
	CSRFToken   string
	BootJSON    template.JS
	Version     string
	CurrentPath string
	DemoMode    bool
	Flash       string
	FlashKind   string // "success" (default) | "error"
	AdminTab    string
	SearchQuery string

	// Sidebar (v3.18–v3.21): shared across every front-shell page so the
	// navigation sidebar is shell-level and survives pjax morphing.
	SidebarTags       []TagCount     // chips: 全部 + #name + count, sorted by count
	SidebarAllURL     string         // reset tag filter
	SidebarCalendar   []CalendarDay  // days with notes, for the mini month grid
	SidebarWeeks      []CalendarWeek // Monday-first month grid
	SidebarMonthLabel string         // e.g. 2026年12月
	SidebarMonthKey   string         // YYYY-MM of the calendar month being shown
	SidebarPrevMonth  string         // ?date= link to previous month (first day)
	SidebarNextMonth  string         // ?date= link to next month (first day)
	SidebarQuery      string         // current ?q= (keeps the sidebar input in sync)
	SidebarTag        string         // current ?tag=
	SidebarDate       string         // current ?date=YYYY-MM-DD
	SidebarClearURL   string         // clear all sidebar filters
}

// CalendarDay marks a date that has at least one visible note.
type CalendarDay struct {
	Key   string // YYYY-MM-DD
	Count int
}

// CalendarCell is one day square in the sidebar mini calendar.
type CalendarCell struct {
	Day        int
	Key        string
	HasNotes   bool
	Count      int
	IsToday    bool
	IsSelected bool
	IsBlank    bool
}

// CalendarWeek is one Monday-first row of the mini calendar.
type CalendarWeek struct {
	Cells []CalendarCell
}

// buildSidebarCalendar renders a month as Monday-first weeks. monthKey is
// YYYY-MM; days carries dates with notes; today/selected are YYYY-MM-DD.
func buildSidebarCalendar(monthKey, today, selected string, days []CalendarDay, loc *time.Location) ([]CalendarWeek, string) {
	first, err := time.ParseInLocation("2006-01", monthKey, loc)
	if err != nil {
		first = time.Now().In(loc)
		monthKey = first.Format("2006-01")
	}
	year, month, _ := first.Date()
	label := first.Format("2006年1月")
	counts := map[string]int{}
	for _, d := range days {
		counts[d.Key] = d.Count
	}
	// Monday-first leading blanks.
	lead := (int(first.Weekday()) + 6) % 7
	daysInMonth := time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()

	cells := []CalendarCell{}
	for i := 0; i < lead; i++ {
		cells = append(cells, CalendarCell{IsBlank: true})
	}
	for day := 1; day <= daysInMonth; day++ {
		key := fmt.Sprintf("%s-%02d", monthKey, day)
		c := counts[key]
		cells = append(cells, CalendarCell{
			Day:        day,
			Key:        key,
			HasNotes:   c > 0,
			Count:      c,
			IsToday:    key == today,
			IsSelected: key == selected,
		})
	}
	for len(cells)%7 != 0 {
		cells = append(cells, CalendarCell{IsBlank: true})
	}
	weeks := []CalendarWeek{}
	for i := 0; i < len(cells); i += 7 {
		end := i + 7
		if end > len(cells) {
			end = len(cells)
		}
		weeks = append(weeks, CalendarWeek{Cells: cells[i:end]})
	}
	return weeks, label
}

// GetBase lets render() locate the shared base via an interface.
func (b *PageBase) GetBase() *PageBase { return b }

// BootConfig is serialized into <script id="jotty-boot" type="application/json">.
type BootConfig struct {
	CSRF               string      `json:"csrf"`
	Page               string      `json:"page"`
	Demo               bool        `json:"demo"`
	RegistrationOpen   bool        `json:"registrationOpen"`
	AllowAnonReactions bool        `json:"allowAnonReactions"`
	AllowThemeSwitch   bool        `json:"allowThemeSwitch"`
	DefaultTheme       string      `json:"defaultTheme"`
	DefaultSeed        string      `json:"defaultSeed"`
	Presets            []Preset    `json:"presets"`
	Flash              string      `json:"flash,omitempty"`
	Viewer             *BootViewer `json:"viewer,omitempty"`
	Tags               []string    `json:"tags"`
	Emojis             []string    `json:"emojis"`
	PreviewURL         string      `json:"previewUrl"`
	Path               string      `json:"path"`
	AppURL             string      `json:"appUrl,omitempty"`
	// v0.17.0-m1: shell-level site chrome. Always emitted (no omitempty) so a
	// cleared value arrives as "" instead of being dropped by Object.assign.
	SiteTitle    string `json:"siteTitle"`
	SiteSubtitle string `json:"siteSubtitle"`
	FooterNote   string `json:"footerNote"`
	ICP          string `json:"icp"`
	Police       string `json:"police"`
}

// BootViewer is the minimal viewer info exposed to JS.
type BootViewer struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Initial     string `json:"initial"`
	Color       string `json:"color"`
	IsOwner     bool   `json:"isOwner"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
	TitleName   string `json:"titleName,omitempty"`
	TitleColor  string `json:"titleColor,omitempty"`
	TitleIcon   string `json:"titleIcon,omitempty"`
	BadgeName   string `json:"badgeName,omitempty"`
	BadgeColor  string `json:"badgeColor,omitempty"`
	BadgeIcon   string `json:"badgeIcon,omitempty"`
}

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

// authorViewFromDemo converts a demo author into an AuthorView.
func authorViewFromDemo(a *demo.Author, viewer *ViewerView) AuthorView {
	av := AuthorView{
		ID:          a.ID,
		Username:    a.Username,
		DisplayName: a.DisplayName,
		Role:        a.Role,
		IsOwner:     a.Role == "owner",
		ProfileURL:  "/u/" + a.Username,
	}
	av.Avatar = AvatarView{Initial: initialOf(a.DisplayName), Color: demo.AvatarColor(a.Username), Name: a.DisplayName}
	if a.TitleName != "" && a.TitleColor != "" {
		if c, ok := demoColors(a.TitleName, a.TitleColor); ok {
			av.Title = &TitleView{Name: a.TitleName, Color: c}
		} else {
			av.Title = &TitleView{Name: a.TitleName, Color: a.TitleColor}
		}
	}
	// Demo mode has no database: show the built-in「站长」badge on the demo
	// owner so the card looks the same as an installed site (v0.27.0).
	if a.Role == "owner" {
		av.Badge = &BadgeView{Name: store.SystemBadgeName, Color: store.SystemBadgeColor, Icon: store.SystemBadgeIcon, System: true}
	}
	return av
}

func demoColors(name, color string) (string, bool) {
	for _, o := range TitleColorOptions {
		if o.Key == color {
			return color, true
		}
	}
	return "auto", false
}

// authorViewFromViewer converts the logged-in real user into an AuthorView.
func authorViewFromViewer(v *ViewerView) AuthorView {
	av := AuthorView{
		ID:          v.ID,
		Username:    v.Username,
		DisplayName: v.DisplayName,
		Role:        v.Role,
		IsOwner:     v.IsOwner,
		IsViewer:    true,
		Avatar:      AvatarView{Initial: v.Avatar.Initial, Color: v.Avatar.Color, Name: v.DisplayName, URL: v.Avatar.URL},
		ProfileURL:  "/u/" + v.Username,
	}
	if v.Title != nil {
		t := *v.Title
		av.Title = &t
	}
	if v.Badge != nil {
		b := *v.Badge
		av.Badge = &b
	}
	return av
}

// viewerDemoNoteID returns the deterministic ID of a viewer-authored demo note.
func viewerDemoNoteID(viewerID int64, variant int) int64 {
	return 800000 + viewerID*10 + int64(variant)
}

// viewerDemoNotes builds the two notes authored by the logged-in viewer (one public, one private).
func (a *App) viewerDemoNotes(viewer *ViewerView, now time.Time) []NoteView {
	if viewer == nil {
		return nil
	}
	author := authorViewFromViewer(viewer)
	public := demo.Note{
		ID:         viewerDemoNoteID(viewer.ID, 0),
		Content:    "## 欢迎来到 Jotty\n\n这是属于 **" + viewer.DisplayName + "** 的一份演示便签。登录之后，卡片右上角会出现完整的四个操作：*复制链接*、*编辑*、*置顶*、*删除*。\n\n- 试试格式工具栏：**加粗**、*斜体*、~~删除线~~、`行内代码`\n- 支持表格、任务清单与引用\n\n> 写下第一条想法吧，剩下的交给 Jotty。\n\n#Jotty #上手指南",
		Visibility: "public",
		Pinned:     false,
		CreatedAt:  now.Add(-14 * time.Minute),
		Reactions:  map[string]int{"👍": 2, "🎉": 1},
	}
	private := demo.Note{
		ID:         viewerDemoNoteID(viewer.ID, 1),
		Content:    "这是一条**仅自己可见**的演示便签。\n\n除了你，任何人（包括其他管理员）都看不到它；退出登录后访问它的详情页会得到 404。\n\n#私密 #演示",
		Visibility: "private",
		Pinned:     false,
		CreatedAt:  now.Add(-4 * time.Minute),
		Reactions:  map[string]int{"✨": 1},
	}
	out := make([]NoteView, 0, 2)
	for _, n := range []demo.Note{public, private} {
		nn := n
		nn.AuthorID = viewer.ID
		// Demo notes keep #tags in their source text; show the cleaned body
		// and the extracted tags (same split as real notes).
		nn.Content, nn.Tags = markdown.ScanTagsAndClean(nn.Content)
		out = append(out, a.buildNoteFromDemo(&nn, author, viewer, now, true))
	}
	return out
}

func visibilityMeta(vis string) (label, icon string) {
	switch vis {
	case "login":
		return "登录可见", "group"
	case "private":
		return "仅自己可见", "lock"
	default:
		return "", ""
	}
}

// buildNoteFromDemo renders a demo note for a viewer, computing permissions.
func (a *App) buildNoteFromDemo(n *demo.Note, author AuthorView, viewer *ViewerView, now time.Time, isOwn bool) NoteView {
	html := a.md.Render(n.Content)
	plain := markdown.PlainText(html)
	loc := a.loc
	chars := markdown.CountChars(plain)
	lines := estimateLines(n.Content)
	nv := NoteView{
		ID:          n.ID,
		Author:      author,
		ContentHTML: template.HTML(html),
		ContentRaw:  n.Content,
		Plain:       plain,
		CreatedAt:   n.CreatedAt,
		TimeISO:     n.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		TimeText:    relTime(n.CreatedAt, now, loc),
		TimeAbs:     formatAbs(n.CreatedAt, loc),
		Visibility:  n.Visibility,
		Tags:        n.Tags,
		TagsAttr:    strings.Join(n.Tags, " "),
		Pinned:      n.Pinned,
		Foldable:    chars > 600 || lines > 12,
		IsOwn:       isOwn,
		IsDemo:      true,
		DetailURL:   fmt.Sprintf("/m/%d", n.ID),
		CharCount:   chars,
		ImageCount:  len(n.Images),
		PinnedLabel: "取消置顶",
	}
	if !n.Pinned {
		nv.PinnedLabel = "置顶"
	}
	nv.VisibilityLabel, nv.VisibilityIcon = visibilityMeta(n.Visibility)
	for _, im := range n.Images {
		nv.Images = append(nv.Images, ImageView{URL: im.Src(), FullURL: im.Src(), Width: im.Width, Height: im.Height, Color: im.Color, Alt: im.Alt, IsDemo: true})
	}
	// Stable reaction ordering: demo map order is random, so sort by whitelist first then count desc.
	keys := make([]string, 0, len(n.Reactions))
	for k := range n.Reactions {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		wi, wj := emojiRank(keys[i]), emojiRank(keys[j])
		if wi != wj {
			return wi < wj
		}
		return n.Reactions[keys[i]] > n.Reactions[keys[j]]
	})
	for _, k := range keys {
		cnt := n.Reactions[k]
		nv.Reactions = append(nv.Reactions, ReactionView{Emoji: k, Count: cnt})
		nv.ReactionTotal += cnt
	}
	applyPermissions(&nv, viewer)
	return nv
}

func emojiRank(e string) int {
	for i, w := range demo.ReactionWhitelist {
		if w == e {
			return i
		}
	}
	return len(demo.ReactionWhitelist) + 1
}

func applyPermissions(n *NoteView, viewer *ViewerView) {
	n.CanCopy, n.CanEdit, n.CanPin, n.CanDelete = false, false, false, false
	if viewer == nil {
		n.CanCopy = true
		n.ActionCount = 1
		return
	}
	n.CanCopy = true
	if n.Author.ID == viewer.ID {
		n.CanEdit, n.CanPin, n.CanDelete = true, true, true
		n.IsOwn = true
	} else if viewer.IsOwner && n.Visibility != "private" {
		n.CanDelete = true
	}
	n.ActionCount = b2i(n.CanCopy) + b2i(n.CanEdit) + b2i(n.CanPin) + b2i(n.CanDelete)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// estimateLines estimates rendered visual lines for the fold heuristic.
func estimateLines(md string) int {
	lines := 0
	inCode := false
	for _, ln := range strings.Split(md, "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "```") {
			inCode = !inCode
			lines++
			continue
		}
		if t == "" {
			continue
		}
		if inCode {
			lines++
			continue
		}
		if strings.HasPrefix(t, "|") && strings.Contains(t, "---") {
			continue
		}
		r := utf8.RuneCountInString(t)
		per := 40
		if strings.HasPrefix(t, "#") {
			per = 26
		}
		n := (r + per - 1) / per
		if n < 1 {
			n = 1
		}
		lines += n
	}
	return lines
}

// visibleDemoNotes returns every demo note visible to the viewer, sorted pinned-first then newest.
func (a *App) visibleDemoNotes(viewer *ViewerView, now time.Time) []NoteView {
	out := make([]NoteView, 0, len(a.demo.Notes)+2)
	for i := range a.demo.Notes {
		n := &a.demo.Notes[i]
		author := a.demo.Author(n.AuthorID)
		if author == nil {
			continue
		}
		visible := false
		switch n.Visibility {
		case "public":
			visible = true
		case "login":
			visible = viewer != nil
		case "private":
			visible = viewer != nil && n.AuthorID == viewer.ID
		}
		if !visible {
			continue
		}
		av := authorViewFromDemo(author, viewer)
		out = append(out, a.buildNoteFromDemo(n, av, viewer, now, false))
	}
	out = append(out, a.viewerDemoNotes(viewer, now)...)
	sortNotes(out)
	return out
}

func sortNotes(notes []NoteView) {
	sort.SliceStable(notes, func(i, j int) bool {
		if notes[i].Pinned != notes[j].Pinned {
			return notes[i].Pinned
		}
		if !notes[i].CreatedAt.Equal(notes[j].CreatedAt) {
			return notes[i].CreatedAt.After(notes[j].CreatedAt)
		}
		return notes[i].ID > notes[j].ID
	})
}

// findVisibleNote returns one visible note by ID (nil = not found -> 404).
func (a *App) findVisibleNote(viewer *ViewerView, id int64, now time.Time) *NoteView {
	for i := range a.demo.Notes {
		n := &a.demo.Notes[i]
		if n.ID != id {
			continue
		}
		visible := false
		switch n.Visibility {
		case "public":
			visible = true
		case "login":
			visible = viewer != nil
		case "private":
			visible = viewer != nil && n.AuthorID == viewer.ID
		}
		if !visible {
			return nil
		}
		author := a.demo.Author(n.AuthorID)
		if author == nil {
			return nil
		}
		av := authorViewFromDemo(author, viewer)
		nv := a.buildNoteFromDemo(n, av, viewer, now, false)
		return &nv
	}
	vnotes := a.viewerDemoNotes(viewer, now)
	for i := range vnotes {
		if vnotes[i].ID == id {
			nv := vnotes[i]
			return &nv
		}
	}
	return nil
}

// NoteGroup is a date-grouped batch of cards.
type NoteGroup struct {
	Key     string
	Label   string
	Weekday string
	Notes   []NoteView
}

// groupByDate groups ordered notes by local calendar day (site timezone on server;
// the client regroups by browser timezone on boot).
func groupByDate(notes []NoteView, now time.Time, loc *time.Location) []NoteGroup {
	var groups []NoteGroup
	ln := now.In(loc)
	todayKey := ln.Format("2006-01-02")
	ydayKey := ln.AddDate(0, 0, -1).Format("2006-01-02")
	for _, n := range notes {
		lt := n.CreatedAt.In(loc)
		key := lt.Format("2006-01-02")
		if len(groups) == 0 || groups[len(groups)-1].Key != key {
			label := fmt.Sprintf("%d月%d日", int(lt.Month()), lt.Day())
			switch key {
			case todayKey:
				label = "今天"
			case ydayKey:
				label = "昨天"
			default:
				if lt.Year() != ln.Year() {
					label = fmt.Sprintf("%d年%d月%d日", lt.Year(), int(lt.Month()), lt.Day())
				}
			}
			weekday := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[int(lt.Weekday())]
			groups = append(groups, NoteGroup{Key: key, Label: label, Weekday: weekday})
		}
		groups[len(groups)-1].Notes = append(groups[len(groups)-1].Notes, n)
	}
	return groups
}

// TagCount is a tag with a count for the home filter bar.
type TagCount struct {
	Name   string
	Count  int
	Active bool
	Href   string // v3.12: home filter URL for this tag
}

// setFlash sets the flash message and its kind from a query code.
func (b *PageBase) setFlash(code string) {
	b.Flash = flashFor(code)
	b.FlashKind = flashKindFor(code)
}

// flashKindFor classifies a flash query code as "error" or "success".
func flashKindFor(code string) string {
	switch code {
	case "title_taken", "title_limit", "title_invalid", "title_missing", "title_error", "titles_invalid",
		"badge_taken", "badge_limit", "badge_invalid", "badge_missing", "badge_error", "badge_system", "badges_invalid",
		"member_quota_invalid", "member_protected", "member_missing", "member_error",
		"note_missing", "note_trash_missing",
		"token_name_invalid", "token_scope_invalid", "token_limit", "token_missing", "token_error",
		"export_failed", "import_missing", "import_too_large", "import_invalid", "import_failed":
		return "error"
	}
	return "success"
}

// flashFor maps query codes to user-facing messages.
func flashFor(code string) string {
	switch code {
	case "site_saved":
		return "站点设置已保存并立即生效"
	case "appearance_saved":
		return "外观设置已保存"
	case "storage_saved":
		return "存储设置已保存"
	case "display_name":
		return "显示名已更新"
	case "username":
		return "用户名已更新"
	case "password":
		return "密码已修改，其他设备已退出登录"
	case "port":
		return "监听地址已更新并立即生效"
	case "titles_saved":
		return "头衔已保存"
	case "titles_updated":
		return "头衔已更新"
	case "titles_deleted":
		return "头衔已删除，相关授予与佩戴状态已清理"
	case "title_taken":
		return "该头衔名称已存在（不区分大小写）"
	case "title_limit":
		return "头衔库已达 50 个上限"
	case "title_invalid":
		return "头衔名称或颜色不合法"
	case "title_missing":
		return "头衔不存在或已被删除"
	case "title_error":
		return "头衔操作失败，请稍后重试"
	case "title_granted":
		return "已授予全体现有用户（不改变当前佩戴）"
	case "titles_invalid":
		return "头衔参数无效"
	case "badges_saved":
		return "徽标已保存"
	case "badges_updated":
		return "徽标已更新"
	case "badges_deleted":
		return "徽标已删除，相关授予与佩戴状态已清理"
	case "badge_taken":
		return "该徽标名称已存在（不区分大小写）"
	case "badge_limit":
		return "徽标库已达 50 个上限"
	case "badge_invalid":
		return "徽标名称、颜色或内置图标不合法"
	case "badge_missing":
		return "徽标不存在或已被删除"
	case "badge_error":
		return "徽标操作失败，请稍后重试"
	case "badge_granted":
		return "已将徽标授予全体现有用户（不改变当前佩戴）"
	case "badge_system":
		return "系统徽标「站长」仅站长可佩戴，不可改名、删除或授予他人（可调整颜色与图标）"
	case "badges_invalid":
		return "徽标参数无效"
	case "badges_granted":
		return "徽标授予与佩戴状态已保存"
	case "granted":
		return "头衔授予与佩戴状态已保存"
	case "member_updated":
		return "成员信息已更新"
	case "member_enabled":
		return "成员已启用"
	case "member_disabled":
		return "成员已禁用，其全部会话已吊销"
	case "member_reset":
		return "已生成临时密码，请转交成员"
	case "member_deleted":
		return "成员及其全部数据已删除"
	case "member_quota":
		return "成员配额已更新"
	case "member_quota_reset":
		return "已恢复为默认配额"
	case "member_quota_invalid":
		return "配额需为 1–102400 MB 的整数"
	case "member_protected":
		return "不可对站长账号执行此操作"
	case "member_missing":
		return "成员不存在或已被删除"
	case "member_error":
		return "操作失败，请稍后重试"
	case "note_deleted":
		return "笔记已移入回收站，7 天内可恢复或彻底删除"
	case "note_missing":
		return "笔记不存在或无权删除"
	case "note_restored":
		return "笔记已从回收站恢复"
	case "note_purged":
		return "笔记已彻底删除，图片文件已清理"
	case "note_trash_missing":
		return "回收站中没有这条笔记"
	case "token_created":
		return "API 令牌已创建，请立即复制保存——它只显示这一次"
	case "member_token_created":
		return "已为成员签发 API 令牌，请立即复制保存——明文只显示这一次"
	case "token_revoked":
		return "API 令牌已吊销"
	case "token_name_invalid":
		return "令牌名称需为 1–40 个可见字符"
	case "token_scope_invalid":
		return "令牌作用域无效：至少选择一项，且不能超出当前账号的权限范围"
	case "token_limit":
		return "每个账号最多保留 10 个有效令牌"
	case "token_missing":
		return "令牌不存在或无权操作"
	case "token_error":
		return "令牌操作失败，请稍后重试"
	case "title_worn":
		return "头衔已更新"
	case "export_ready":
		return "导出文件已生成"
	case "export_failed":
		return "导出失败，请检查数据目录权限后重试"
	case "imported":
		return "导入完成：导出包中的数据已恢复到当前站点"
	case "import_missing":
		return "请选择要导入的导出 ZIP 文件"
	case "import_too_large":
		return "导入失败：文件超过 512 MB 或解压后体积过大"
	case "import_invalid":
		return "导入失败：不是有效的 Jotty 导出包，或 ZIP 内容损坏、格式不受支持"
	case "import_failed":
		return "导入失败：写入数据库或文件时出错，未做任何更改"
	case "demo":
		return "演示模式：该操作在 M1 仅作界面预览，不会写入数据库"
	}
	return ""
}

// marshalBoot serializes boot config safely for embedding in a script tag.
func marshalBoot(b BootConfig) template.JS {
	data, err := json.Marshal(b)
	if err != nil {
		return template.JS("{}")
	}
	// json.Marshal already escapes <, > and & to \u00xx, making "</script>" impossible.
	return template.JS(data)
}
