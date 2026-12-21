package server

import (
	"context"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/web"
)

func (a *App) newBase(r *http.Request, page, title, active string) PageBase {
	now := time.Now()
	return PageBase{
		Site:        a.siteView(now),
		Viewer:      viewerFromCtx(r),
		Page:        page,
		Title:       title,
		ActiveNav:   active,
		Nonce:       nonceFromCtx(r),
		CSRFToken:   csrfFromCtx(r),
		Version:     a.version,
		CurrentPath: r.URL.Path,
		DemoMode:    !a.Installed(),
	}
}

// --- templates ---

var pageTemplates = []string{
	"home", "detail", "profile", "login", "register", "recover",
	"settings", "install", "error",
	"admin_dashboard", "admin_site", "admin_appearance", "admin_storage", "admin_members",
	"admin_titles", "admin_badges", "admin_notes", "admin_recycle", "admin_export", "admin_logs", "admin_system", "admin_update", "admin_ai",
	"recycle", "timeline_batch",
}

// iconFunc adapts iconHTML to the template.FuncMap signature while keeping
// its template.HTML return type so sprite output is not re-escaped.
func iconFunc(name string, classes ...string) template.HTML {
	return iconHTML(name, classes...)
}

func (a *App) loadTemplates() error {
	fm := template.FuncMap{
		"asset": web.Asset,
		"icon":  iconFunc,
		"add": func(vals ...int) int {
			s := 0
			for _, v := range vals {
				s += v
			}
			return s
		},
		"seq": func(n int) []int {
			out := make([]int, n)
			for i := range out {
				out[i] = i
			}
			return out
		},
		"humanBytes": humanBytes,
		"titleClass": func(c string) string {
			if !ValidTitleColor(c) {
				return "title-chip--auto"
			}
			return "title-chip--" + c
		},
		"titleColorLabel": func(c string) string {
			for _, o := range TitleColorOptions {
				if o.Key == c {
					return o.Label
				}
			}
			return "自动"
		},
		"badgeClass": func(c string) string {
			if !ValidTitleColor(c) {
				return "badge-chip--auto"
			}
			return "badge-chip--" + c
		},
		"badgeIconOptions": func() []BadgeIconOption { return BadgeIconOptions },
		"join":             strings.Join,
		"homeFilterURL3":   homeFilterURL3,
		"homeFilterURL4":   homeFilterURL4,
		"hasPrefix":        strings.HasPrefix,
		"lower":            strings.ToLower,
		"upper":            strings.ToUpper,
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				if k, ok := kv[i].(string); ok {
					m[k] = kv[i+1]
				}
			}
			return m
		},
		"safeHTML":          func(s string) template.HTML { return template.HTML(s) },
		"presets":           func() []Preset { return Presets },
		"visibilityOptions": func() []VisibilityOption { return VisibilityOptions },
		"tokenScopeOptions": func() []TokenScopeOption { return TokenScopeOptions },
		"percent": func(part, total int64) int {
			if total <= 0 {
				return 0
			}
			p := int(part * 100 / total)
			if p > 100 {
				return 100
			}
			return p
		},
	}
	fsys := web.Templates()
	for _, name := range pageTemplates {
		t := template.New("layout").Funcs(fm)
		var parsed *template.Template
		var err error
		if name == "install" {
			parsed, err = t.ParseFS(fsys, "partials/icons.html", "partials/csrf.html", "install.html")
		} else {
			parsed, err = t.ParseFS(fsys, "layout.html", "partials/*.html", name+".html")
		}
		if err != nil {
			return fmt.Errorf("解析模板 %s 失败: %w", name, err)
		}
		a.templates[name] = parsed
	}
	return nil
}

type baseGetter interface{ GetBase() *PageBase }

// render executes a page template inside layout.html.
func (a *App) render(w http.ResponseWriter, r *http.Request, page string, status int, data baseGetter) {
	base := data.GetBase()
	now := time.Now()
	if base.Site.Title == "" {
		base.Site = a.siteView(now)
	}
	// Sidebar data only needs raw memo rows (tags parsed from content and
	// local-day buckets) — no card expansion / reaction / image queries.
	memos := a.visibleMemos(context.Background(), base.Viewer)
	sidebarTags := tagsFromMemos(memos)
	bootTagNames := make([]string, 0, len(sidebarTags))
	for _, t := range sidebarTags {
		bootTagNames = append(bootTagNames, t.Name)
	}
	boot := BootConfig{
		CSRF:               base.CSRFToken,
		Page:               base.Page,
		Demo:               base.DemoMode,
		RegistrationOpen:   base.Site.RegistrationOpen,
		AllowAnonReactions: base.Site.AllowAnonReactions,
		AllowThemeSwitch:   base.Site.AllowThemeSwitch,
		DefaultTheme:       base.Site.DefaultTheme,
		DefaultSeed:        base.Site.DefaultSeed,
		Presets:            Presets,
		Flash:              base.Flash,
		Tags:               bootTagNames,
		Emojis:             allowedEmojis(),
		PreviewURL:         "/api/preview",
		Path:               r.URL.Path,
		AppURL:             a.appURL(),
		SiteTitle:          base.Site.Title,
		SiteSubtitle:       base.Site.Subtitle,
		FooterNote:         base.Site.FooterNote,
		ICP:                base.Site.ICP,
		Police:             base.Site.Police,
	}
	if base.Viewer != nil {
		boot.Viewer = &BootViewer{
			ID:          base.Viewer.ID,
			Username:    base.Viewer.Username,
			DisplayName: base.Viewer.DisplayName,
			Initial:     base.Viewer.Avatar.Initial,
			Color:       base.Viewer.Avatar.Color,
			IsOwner:     base.Viewer.IsOwner,
			AvatarURL:   base.Viewer.Avatar.URL,
		}
		if base.Viewer.Title != nil {
			boot.Viewer.TitleName = base.Viewer.Title.Name
			boot.Viewer.TitleColor = base.Viewer.Title.Color
			boot.Viewer.TitleIcon = base.Viewer.Title.Icon
		}
		if base.Viewer.Badge != nil {
			boot.Viewer.BadgeName = base.Viewer.Badge.Name
			boot.Viewer.BadgeColor = base.Viewer.Badge.Color
			boot.Viewer.BadgeIcon = base.Viewer.Badge.Icon
		}
	}

	// v3.18–v3.21: sidebar data is shell-level and available on every front
	// page. render() centralizes it so pjax region swaps never drop it.
	q := truncateRunes(strings.TrimSpace(r.URL.Query().Get("q")), 100)
	curTag := strings.TrimSpace(r.URL.Query().Get("tag"))
	curDate, _ := a.parseDateParam(r.URL.Query().Get("date"), now)
	monthKey := normalizeSidebarMonth(r.URL.Query().Get("month"), curDate, now, a.loc)
	tags := append([]TagCount(nil), sidebarTags...)
	for i := range tags {
		tags[i].Active = curTag != "" && strings.EqualFold(tags[i].Name, curTag)
		tags[i].Href = homeFilterURL4(q, tags[i].Name, curDate, monthKey)
	}
	base.SidebarTags = tags
	base.SidebarAllURL = homeFilterURL4(q, "", curDate, monthKey)
	base.SidebarCalendar = calendarDaysFromMemos(memos, a.loc)
	base.SidebarQuery = q
	base.SidebarTag = curTag
	base.SidebarDate = curDate
	base.SidebarClearURL = "/"
	base.SidebarMonthKey = monthKey
	if mt, err := time.ParseInLocation("2006-01", monthKey, a.loc); err == nil {
		base.SidebarPrevMonth = mt.AddDate(0, -1, 1).Format("2006-01")
		base.SidebarNextMonth = mt.AddDate(0, 1, 1).Format("2006-01")
	}
	todayKey := now.In(a.loc).Format("2006-01-02")
	base.SidebarNextLocked = base.SidebarNextMonth > todayKey[:7]
	base.SidebarWeeks, base.SidebarMonthLabel = buildSidebarCalendar(monthKey, todayKey, curDate, base.SidebarCalendar, a.loc)

	base.BootJSON = marshalBoot(boot)
	tmpl, ok := a.templates[page]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		slog.Error("render page", "page", page, "err", err)
	}
}

// --- middleware ---
