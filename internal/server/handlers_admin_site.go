package server

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/store"
)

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
	b.setFlash(ok)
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
	b.setFlash(ok)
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
	b.setFlash(ok)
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
