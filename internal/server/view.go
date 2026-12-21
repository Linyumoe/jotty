package server

import (
	"fmt"
	"html/template"
	"time"

	"github.com/Linyumoe/jotty/internal/store"
)

// Preset is a built-in seed color choice.
type Preset struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

// Presets lists the 12 built-in dynamic color seeds.
var Presets = []Preset{
	{"紫罗兰", "#6750A4"},
	{"群青", "#3F51B5"},
	{"湖蓝", "#0277BD"},
	{"青碧", "#00838F"},
	{"松石", "#00796B"},
	{"森绿", "#2E7D32"},
	{"橄榄", "#689F38"},
	{"琥珀", "#F9A825"},
	{"暖橙", "#EF6C00"},
	{"玫瑰", "#C2185B"},
	{"葡萄", "#7B1FA2"},
	{"咖啡", "#6D4C41"},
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
	{"sparkle", "星光"},
	{"smart_toy", "机器人"},
	{"star", "星星"},
	{"shield", "盾牌"},
	{"key", "钥匙"},
	{"tag", "标签"},
	{"pin", "图钉"},
	{"public", "地球"},
	{"lock", "锁"},
	{"group", "群组"},
	{"person", "人物"},
	{"check_circle", "对勾"},
	{"article", "笔记"},
	{"send", "纸飞机"},
	{"reaction", "笑脸"},
	{"palette", "调色板"},
	{"image", "图片"},
	{"code", "代码"},
	{"database", "数据库"},
	{"storage", "存储"},
	{"calendar", "日历"},
	{"folder", "文件夹"},
	{"link", "链接"},
	{"bolt", "闪电"},
	{"heart", "爱心"},
	{"bookmark", "书签"},
	{"flag", "旗帜"},
	// v0.27.0 additions (identity / hobby / lifestyle icons).
	{"admin_panel_settings", "管理员"},
	{"crown", "皇冠"},
	{"trophy", "奖杯"},
	{"medal", "奖章"},
	{"diamond", "钻石"},
	{"rocket", "火箭"},
	{"flame", "火焰"},
	{"cloud", "云朵"},
	{"moon", "月亮"},
	{"sun", "太阳"},
	{"coffee", "咖啡"},
	{"music_note", "音乐"},
	{"headphones", "耳机"},
	{"book", "书本"},
	{"school", "学校"},
	{"brush", "画笔"},
	{"camera", "相机"},
	{"movie", "电影"},
	{"gamepad", "游戏"},
	{"paw", "宠物"},
	{"flower", "花朵"},
	{"compass", "指南针"},
	{"map_pin", "定位"},
	{"gift", "礼物"},
	{"bell", "铃铛"},
	{"lightbulb", "灯泡"},
	{"science", "科学"},
	{"terminal", "终端"},
	{"cake", "蛋糕"},
	{"feather", "羽毛"},
	{"leaf", "叶子"},
	{"bug", "虫子"},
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
	SidebarNextLocked bool           // next month is in the future (nav disabled)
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
	IsFuture   bool // date is after today: shown muted, never a link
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
			IsFuture:   key > today,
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
