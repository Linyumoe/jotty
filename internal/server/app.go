package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // embed IANA timezone database (needed on Windows / minimal servers)

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
	"github.com/Linyumoe/jotty/web"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

const (
	sessionCookieName = "jotty_session"
	csrfCookieName    = "jotty_csrf"
	sessionTTL        = 30 * 24 * time.Hour
)

type ctxKey int

const (
	ctxKeyNonce ctxKey = iota
	ctxKeyCSRF
	ctxKeyUser
	ctxKeyViewer
	ctxKeySessionHash
)

// App is the Jotty HTTP application and its runtime state.
type App struct {
	dataDir       string
	version       string
	listenDefault string
	startTime     time.Time

	stateMu   sync.RWMutex
	cfg       *config.Config
	db        *sql.DB
	installed bool

	installMu  sync.Mutex
	settingsMu sync.RWMutex
	settings   map[string]string

	loc       *time.Location
	demo      *demo.Dataset
	md        *markdown.Renderer
	templates map[string]*template.Template
	staticFS  http.FileSystem
	handler   http.Handler

	srvMu        sync.Mutex
	ln           net.Listener
	httpSrv      *http.Server
	activeListen string

	// oneTimePwd holds a freshly reset temporary password shown once on the
	// next members page render (M4). Keyed by owner user id; never persisted.
	oneTimeMu  sync.Mutex
	oneTimePwd map[string]oneTimeSecret

	// oneTimeTokens holds freshly created API tokens shown exactly once on the
	// next settings render (M5). Keyed by user id; never persisted.
	oneTimeTokMu  sync.Mutex
	oneTimeTokens map[int64]oneTimeToken

	// adminIssued holds member API tokens issued by the owner from /admin/members;
	// plaintext is shown exactly once on the next members render (v0.24.0).
	adminTokMu  sync.Mutex
	adminIssued map[int64]adminIssuedToken

	// importSummaries holds the one-time result of the latest export ZIP import
	// shown on the next /admin/export render (v0.26.0). Keyed by owner id.
	importMu        sync.Mutex
	importSummaries map[int64]ImportSummary
}

// New loads the data directory state, prepares templates and returns an App.
// listenOverride is the --listen flag value (used for the runtime listener and for
// the config value written by the web install wizard when no config exists yet).
func New(dataDir, version, listenOverride string) (*App, error) {
	abs, err := filepathAbs(dataDir)
	if err != nil {
		return nil, err
	}
	if err := ensureDir0700(abs); err != nil {
		return nil, err
	}
	a := &App{
		dataDir:       abs,
		version:       version,
		listenDefault: config.DefaultListen,
		startTime:     time.Now(),
		md:            markdown.Default(),
		demo:          demo.New(time.Now()),
		templates:     map[string]*template.Template{},
		settings:      store.DefaultSettings,
	}
	if strings.TrimSpace(listenOverride) != "" {
		if err := config.ValidateListen(listenOverride); err != nil {
			return nil, err
		}
		a.listenDefault = listenOverride
	}
	loc, err := time.LoadLocation(config.DefaultTimezone)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	a.loc = loc

	// Load existing config (if any).
	if cfg, err := config.Load(abs); err == nil {
		a.cfg = cfg
		if l, lerr := time.LoadLocation(cfg.Timezone); lerr == nil {
			a.loc = l
		}
		sqlDB, derr := db.Open(abs)
		if derr != nil {
			return nil, derr
		}
		a.db = sqlDB
		n, oerr := store.CountOwners(context.Background(), sqlDB)
		if oerr != nil {
			sqlDB.Close()
			return nil, oerr
		}
		a.installed = n > 0
		if st, serr := store.LoadSettings(context.Background(), sqlDB); serr == nil {
			a.settings = st
		}
	} else if !errors.Is(err, config.ErrNotExist) {
		return nil, err
	}

	a.staticFS = http.FS(web.Static())
	if err := a.loadTemplates(); err != nil {
		return nil, err
	}
	a.handler = a.buildRouter()
	return a, nil
}

func filepathAbs(p string) (string, error) {
	if p == "" {
		p = "./data"
	}
	abs, err := absPath(p)
	if err != nil {
		return "", err
	}
	return abs, nil
}

// --- state accessors ---

// Installed reports whether an owner exists and the site is initialized.
func (a *App) Installed() bool {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.installed
}

// DB returns the open database (nil before installation).
func (a *App) DB() *sql.DB {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.db
}

// DataDir returns the absolute data directory.
func (a *App) DataDir() string { return a.dataDir }

// Config returns a copy of the current config.
func (a *App) Config() *config.Config {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	if a.cfg == nil {
		return nil
	}
	c := *a.cfg
	return &c
}

func (a *App) appURL() string {
	if c := a.Config(); c != nil {
		return c.AppURL
	}
	return ""
}

// Settings returns a copy of the merged settings map.
func (a *App) Settings() map[string]string {
	a.settingsMu.RLock()
	defer a.settingsMu.RUnlock()
	out := make(map[string]string, len(a.settings))
	for k, v := range a.settings {
		out[k] = v
	}
	return out
}

func (a *App) reloadSettings(ctx context.Context) error {
	sqlDB := a.DB()
	if sqlDB == nil {
		return nil
	}
	st, err := store.LoadSettings(ctx, sqlDB)
	if err != nil {
		return err
	}
	a.settingsMu.Lock()
	a.settings = st
	a.settingsMu.Unlock()
	return nil
}

// updateSettings validates, persists and applies settings values.
func (a *App) updateSettings(ctx context.Context, values map[string]string) error {
	sqlDB := a.DB()
	if sqlDB == nil {
		return errors.New("数据库尚未初始化")
	}
	if err := store.SaveSettings(ctx, sqlDB, values); err != nil {
		return err
	}
	a.settingsMu.Lock()
	for k, v := range values {
		if _, ok := store.DefaultSettings[k]; ok {
			a.settings[k] = v
		}
	}
	a.settingsMu.Unlock()
	return nil
}

// StartTime returns process start time.
func (a *App) StartTime() time.Time { return a.startTime }

// Handler returns the root HTTP handler.
func (a *App) Handler() http.Handler { return a.handler }

// --- listener lifecycle ---

// Start binds addr and begins serving in the background. It is used by main and tests.
func (a *App) Start(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           a.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	// M3: daily reaper for pending (unpublished) images older than 24h.
	// M5: same daily pass expires 7-day-old recycle-bin notes and prunes
	// statistics (90-day totals, next-day UV hashes) — SPEC §3.16 / §9 #26.
	go func() {
		a.runDailyMaintenance(time.Now())
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for range t.C {
			a.runDailyMaintenance(time.Now())
		}
	}()
	a.srvMu.Lock()
	a.ln = ln
	a.httpSrv = srv
	a.activeListen = ln.Addr().String()
	a.srvMu.Unlock()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("jotty: server error: %v", err)
		}
	}()
	return nil
}

// ActiveListen returns the normalized address currently being served.
func (a *App) ActiveListen() string {
	a.srvMu.Lock()
	defer a.srvMu.Unlock()
	return a.activeListen
}

// Shutdown gracefully stops the active HTTP server.
func (a *App) Shutdown(ctx context.Context) error {
	a.srvMu.Lock()
	srv := a.httpSrv
	a.srvMu.Unlock()
	if srv != nil {
		if err := srv.Shutdown(ctx); err != nil {
			return err
		}
	}
	a.stateMu.Lock()
	if a.db != nil {
		_ = a.db.Close()
		a.db = nil
	}
	a.stateMu.Unlock()
	return nil
}

// Rebind switches the live HTTP listener to newAddr, persisting config.json first.
// If binding or saving fails, the old listener and config stay untouched (rollback).
func (a *App) Rebind(newAddr string) error {
	newAddr = strings.TrimSpace(newAddr)
	if err := config.ValidateListen(newAddr); err != nil {
		return err
	}
	a.srvMu.Lock()
	defer a.srvMu.Unlock()
	cur := a.Config()
	if cur == nil {
		return errors.New("尚未安装，无法修改监听地址")
	}
	if newAddr == a.activeListen {
		if cur.ListenAddr != newAddr {
			nc := *cur
			nc.ListenAddr = newAddr
			if err := config.Save(a.dataDir, &nc); err != nil {
				return fmt.Errorf("写入配置失败：%w", err)
			}
			a.stateMu.Lock()
			a.cfg = &nc
			a.stateMu.Unlock()
		}
		return nil
	}
	// 1. Try binding the new address first; nothing has changed if it fails.
	newLn, err := net.Listen("tcp", newAddr)
	if err != nil {
		return fmt.Errorf("无法绑定 %s（端口可能被占用或无权限）", newAddr)
	}
	// 2. Persist config; roll back bind on failure.
	nc := *cur
	nc.ListenAddr = newAddr
	if err := config.Save(a.dataDir, &nc); err != nil {
		_ = newLn.Close()
		return fmt.Errorf("写入 config.json 失败，已回滚：%w", err)
	}
	// 3. Swap listener & server, then drain the old server asynchronously.
	oldSrv := a.httpSrv
	srv := &http.Server{Handler: a.handler, ReadHeaderTimeout: 10 * time.Second}
	a.stateMu.Lock()
	a.cfg = &nc
	a.stateMu.Unlock()
	a.httpSrv = srv
	a.ln = newLn
	a.activeListen = newLn.Addr().String()
	go func() {
		if err := srv.Serve(newLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("jotty: server error: %v", err)
		}
	}()
	if oldSrv != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = oldSrv.Shutdown(ctx)
		}()
	}
	return nil
}

// --- context helpers ---

func nonceFromCtx(r *http.Request) string {
	if v, ok := r.Context().Value(ctxKeyNonce).(string); ok {
		return v
	}
	return ""
}

func csrfFromCtx(r *http.Request) string {
	if v, ok := r.Context().Value(ctxKeyCSRF).(string); ok {
		return v
	}
	return ""
}

func viewerFromCtx(r *http.Request) *ViewerView {
	if v, ok := r.Context().Value(ctxKeyViewer).(*ViewerView); ok {
		return v
	}
	return nil
}

func userFromCtx(r *http.Request) *store.User {
	if v, ok := r.Context().Value(ctxKeyUser).(*store.User); ok {
		return v
	}
	return nil
}

func sessionHashFromCtx(r *http.Request) string {
	if v, ok := r.Context().Value(ctxKeySessionHash).(string); ok {
		return v
	}
	return ""
}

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
		DemoMode:    true,
	}
}

// --- templates ---

var pageTemplates = []string{
	"home", "detail", "profile", "login", "register", "recover",
	"settings", "install", "error",
	"admin_dashboard", "admin_site", "admin_appearance", "admin_storage", "admin_members",
	"admin_titles", "admin_badges", "admin_notes", "admin_recycle", "admin_export", "admin_logs", "admin_system",
	"recycle", "timeline_batch",
}

func (a *App) loadTemplates() error {
	fm := template.FuncMap{
		"asset": web.Asset,
		"icon": func(name string, classes ...string) template.HTML {
			return iconHTML(name, classes...)
		},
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
		"homeFilterURL3":   func(q, tag, date string) string { return homeFilterURL3(q, tag, date) },
		"homeFilterURL4":   func(q, tag, date, month string) string { return homeFilterURL4(q, tag, date, month) },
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
			ID:             base.Viewer.ID,
			Username:       base.Viewer.Username,
			DisplayName:    base.Viewer.DisplayName,
			Initial:        base.Viewer.Avatar.Initial,
			Color:          base.Viewer.Avatar.Color,
			IsOwner:        base.Viewer.IsOwner,
			ShowOwnerBadge: base.Viewer.OwnerBadgeVisible,
			AvatarURL:      base.Viewer.Avatar.URL,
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
	// page. render() centralises it so pjax region swaps never drop it.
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
		log.Printf("jotty: render %s: %v", page, err)
	}
}

// --- middleware ---

func (a *App) mwRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("jotty: panic on %s %s: %v", r.Method, r.URL.Path, rec)
				if a.Installed() {
					a.renderError(w, r, http.StatusInternalServerError)
				} else {
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (a *App) mwHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 16)
		_, _ = rand.Read(buf)
		nonce := base64.StdEncoding.EncodeToString(buf)
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyNonce, nonce))
		h := w.Header()
		csp := "default-src 'self'; script-src 'self' 'nonce-" + nonce + "'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; media-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("X-Frame-Options", "DENY")
		if a.isHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) mwInstallGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.Installed() {
			if r.URL.Path == "/install" || r.URL.Path == "/install.php" {
				a.handleNotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		p := r.URL.Path
		switch {
		case p == "/__health":
			next.ServeHTTP(w, r)
		case strings.HasPrefix(p, "/assets/"):
			next.ServeHTTP(w, r)
		case p == "/install" || p == "/install.php":
			next.ServeHTTP(w, r)
		case p == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			a.handleInstallGet(w, r)
		case p == "/media/" || strings.HasPrefix(p, "/media/") || strings.HasPrefix(p, "/avatar/") || p == "/feed.xml":
			a.handleNotFound(w, r)
		default:
			http.Redirect(w, r, "/install", http.StatusFound)
		}
	})
}

func (a *App) mwAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.Installed() {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(sessionCookieName)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		hash := auth.HashToken(c.Value)
		sqlDB := a.DB()
		if sqlDB == nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		u, err := store.GetSessionUser(ctx, sqlDB, hash, time.Now())
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		// Throttled last_seen_at update (best effort, ignore errors).
		_ = store.TouchSession(ctx, sqlDB, hash)
		viewer := a.buildViewer(ctx, u, time.Now())
		ctx = context.WithValue(ctx, ctxKeyUser, u)
		ctx = context.WithValue(ctx, ctxKeyViewer, viewer)
		ctx = context.WithValue(ctx, ctxKeySessionHash, hash)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *App) mwCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.Installed() {
			// Install wizard still needs CSRF protection via the anonymous cookie token.
			a.ensureAnonCSRF(w, r)
			if !isSafeMethod(r.Method) {
				if !a.validateCSRF(w, r) {
					return
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKeyCSRF, a.currentCSRF(r))))
			return
		}
		// M5: /api/v1/* authenticates only with a personal Bearer token (cookie
		// sessions are never consulted), so cookie-based CSRF does not apply to
		// those requests, and the API never mints an anonymous CSRF cookie.
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		if hash := sessionHashFromCtx(r); hash != "" {
			secret := ""
			if c := a.Config(); c != nil {
				secret = c.SessionSecret
			}
			tok := auth.CSRFForSession(secret, hash)
			r = r.WithContext(context.WithValue(r.Context(), ctxKeyCSRF, tok))
		} else {
			a.ensureAnonCSRF(w, r)
		}
		if !isSafeMethod(r.Method) {
			if !a.validateCSRF(w, r) {
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKeyCSRF, a.currentCSRF(r))))
	})
}

func isSafeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// ensureAnonCSRF guarantees an anonymous double-submit CSRF cookie exists.
func (a *App) ensureAnonCSRF(w http.ResponseWriter, r *http.Request) {
	if _, err := r.Cookie(csrfCookieName); err == nil {
		return
	}
	tok, err := auth.RandomToken(24)
	if err != nil {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   12 * 3600,
	})
	// Make the new token visible to this request.
	r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: tok})
}

func (a *App) currentCSRF(r *http.Request) string {
	if v, ok := r.Context().Value(ctxKeyCSRF).(string); ok && v != "" {
		return v
	}
	if hash := sessionHashFromCtx(r); hash != "" {
		secret := ""
		if c := a.Config(); c != nil {
			secret = c.SessionSecret
		}
		return auth.CSRFForSession(secret, hash)
	}
	if c, err := r.Cookie(csrfCookieName); err == nil {
		return c.Value
	}
	return ""
}

// validateCSRF checks the origin hints and the per-session / cookie token.
func (a *App) validateCSRF(w http.ResponseWriter, r *http.Request) bool {
	// Origin / Fetch Metadata checks (when headers are present).
	if origin := r.Header.Get("Origin"); origin != "" {
		if !sameOriginHost(origin, r.Host) {
			a.renderError(w, r, http.StatusForbidden)
			return false
		}
	}
	if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" {
		if sfs != "same-origin" && sfs != "same-site" && sfs != "none" {
			a.renderError(w, r, http.StatusForbidden)
			return false
		}
	}
	// Determine expected token.
	var expected string
	if hash := sessionHashFromCtx(r); hash != "" {
		secret := ""
		if c := a.Config(); c != nil {
			secret = c.SessionSecret
		}
		expected = auth.CSRFForSession(secret, hash)
	} else {
		c, err := r.Cookie(csrfCookieName)
		if err != nil || c.Value == "" {
			a.renderError(w, r, http.StatusForbidden)
			return false
		}
		expected = c.Value
	}
	_ = r.ParseForm()
	// multipart/form-data uploads are not read by ParseForm. For the owner-only
	// import endpoint, parse the multipart body (bounded) so the hidden _csrf
	// field is honoured even without JavaScript; the handler reuses r.MultipartForm.
	if r.MultipartForm == nil && strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		if u := userFromCtx(r); u != nil && u.IsOwner() && r.URL.Path == "/admin/import" {
			r.Body = http.MaxBytesReader(w, r.Body, maxImportUploadBytes)
			_ = r.ParseMultipartForm(importParseMemory)
		}
	}
	got := r.Header.Get("X-CSRF-Token")
	if got == "" {
		got = r.PostFormValue("_csrf")
		if got == "" {
			got = r.FormValue("_csrf")
		}
	}
	if expected == "" || got == "" || !auth.ConstantTimeEqual(expected, got) {
		a.renderError(w, r, http.StatusForbidden)
		return false
	}
	return true
}

func sameOriginHost(origin, host string) bool {
	o := strings.TrimSpace(origin)
	o = strings.TrimPrefix(o, "http://")
	o = strings.TrimPrefix(o, "https://")
	if i := strings.Index(o, "/"); i >= 0 {
		o = o[:i]
	}
	return strings.EqualFold(o, host)
}

// peerIsTrustedProxy reports whether the request peer is in trusted_proxies.
func (a *App) peerIsTrustedProxy(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return a.isTrustedProxy(host)
}

func firstForwarded(v string) string {
	if i := strings.Index(v, ","); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// requestHostPort returns the client-facing host (host[:port]) for this request.
// X-Forwarded-Host is honoured only when the peer is a trusted proxy.
func (a *App) requestHostPort(r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if a.peerIsTrustedProxy(r) {
		if fh := firstForwarded(r.Header.Get("X-Forwarded-Host")); fh != "" {
			host = fh
		}
	}
	return strings.TrimRight(host, "/")
}

// requestScheme returns the client-facing scheme ("http" or "https").
// X-Forwarded-Proto is honoured only when the peer is a trusted proxy.
func (a *App) requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if a.peerIsTrustedProxy(r) {
		if fp := strings.ToLower(firstForwarded(r.Header.Get("X-Forwarded-Proto"))); fp == "https" || fp == "http" {
			return fp
		}
	}
	return "http"
}

// detectRequestURL derives the externally visible base URL from the current
// request: trusted proxy headers first, then request Host + TLS state.
func (a *App) detectRequestURL(r *http.Request) string {
	host := a.requestHostPort(r)
	if host == "" {
		return ""
	}
	return a.requestScheme(r) + "://" + host
}

func (a *App) isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if c := a.Config(); c != nil && strings.HasPrefix(c.AppURL, "https://") {
		return true
	}
	if a.peerIsTrustedProxy(r) {
		if strings.EqualFold(firstForwarded(r.Header.Get("X-Forwarded-Proto")), "https") {
			return true
		}
	}
	return false
}

func (a *App) isTrustedProxy(ip string) bool {
	c := a.Config()
	if c == nil {
		return false
	}
	ip = strings.Trim(ip, "[]")
	for _, p := range c.TrustedProxies {
		if strings.EqualFold(strings.Trim(p, "[]"), ip) {
			return true
		}
	}
	return false
}

// clientIP returns the peer address, honouring X-Forwarded-For only from trusted proxies.
func (a *App) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !a.isTrustedProxy(host) {
		return host
	}
	vals := r.Header.Values("X-Forwarded-For")
	if len(vals) == 0 {
		return host
	}
	var parts []string
	for _, v := range vals {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
	}
	for i := len(parts) - 1; i >= 0; i-- {
		p := strings.Trim(parts[i], "[]")
		if net.ParseIP(p) == nil {
			continue
		}
		if !a.isTrustedProxy(p) {
			return p
		}
	}
	if len(parts) > 0 {
		return strings.Trim(parts[0], "[]")
	}
	return host
}

// --- router ---

func (a *App) buildRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.GetHead)
	r.Use(a.mwRecover)
	r.Use(a.mwHeaders)
	r.Use(a.mwInstallGate)
	r.Use(a.mwAuth)
	r.Use(a.mwCSRF)
	r.Use(a.mwStats)

	r.Get("/__health", a.handleHealth)
	r.Get("/manifest.webmanifest", a.handleManifest)
	r.Get("/sw.js", a.handleServiceWorker)
	r.Get("/", a.handleHome)
	r.Get("/timeline", a.handleTimelineBatch)
	r.Get("/install", a.handleInstallGet)
	r.Post("/install", a.handleInstallPost)
	r.Get("/install.php", a.handleInstallGet)
	r.Post("/install.php", a.handleInstallPost)

	r.Get("/m/{id}", a.handleDetail)
	r.Post("/memo/new", a.handleMemoCreate)
	r.Post("/memo/{id}/edit", a.handleMemoEdit)
	r.Post("/memo/{id}/delete", a.handleMemoDelete)
	r.Post("/memo/{id}/pin", a.handleMemoPin)
	r.Post("/memo/{id}/react", a.handleMemoReact)
	r.Get("/u/{username}", a.handleProfile)
	r.Get("/search", a.handleSearch)
	r.Get("/feed.xml", a.handleFeed)
	r.Get("/media/{key}/{variant}", a.handleMedia)
	r.Get("/avatar/{key}/{variant}", a.handleAvatar)
	r.Post("/media/upload", a.handleMediaUpload)
	r.Post("/media/{key}/delete", a.handleMediaDelete)
	r.Post("/avatar/upload", a.handleAvatarUpload)
	r.Post("/avatar/reset", a.handleAvatarReset)

	r.Get("/login", a.handleLoginGet)
	r.Post("/login", a.handleLoginPost)
	r.Get("/register", a.handleRegisterGet)
	r.Post("/register", a.handleRegisterPost)
	r.Post("/logout", a.handleLogoutPost)
	r.Get("/owner/recover", a.handleRecoverGet)
	r.Post("/owner/recover", a.handleRecoverPost)

	r.Get("/settings", a.handleSettingsGet)
	r.Post("/settings/profile", a.handleSettingsProfile)
	r.Post("/settings/username", a.handleSettingsUsername)
	r.Post("/settings/password", a.handleSettingsPassword)
	r.Post("/settings/title", a.handleSettingsTitle)
	r.Post("/settings/badge", a.handleSettingsBadge)
	r.Post("/settings/owner-badge", a.handleSettingsOwnerBadge)
	r.Get("/recycle", a.handleRecycle)
	r.Post("/recycle/action", a.handleRecycleAction)
	r.Post("/settings/tokens", a.handleSettingsTokenCreate)
	r.Post("/settings/tokens/{id}/revoke", a.handleSettingsTokenRevoke)

	r.Post("/api/preview", a.handlePreview)
	r.Route("/api/v1", func(ar chi.Router) {
		ar.Get("/me", a.handleAPIMe)
		ar.Get("/tags", a.handleAPITags)
		ar.Post("/memos", a.handleAPICreateMemo)
		ar.Get("/memos", a.handleAPIListMemos)
		ar.Get("/memos/{id}", a.handleAPIGetMemo)
		ar.Patch("/memos/{id}", a.handleAPIUpdateMemo)
		ar.Delete("/memos/{id}", a.handleAPIDeleteMemo)
		ar.Post("/memos/{id}/restore", a.handleAPIRestoreMemo)
		ar.Delete("/memos/{id}/purge", a.handleAPIPurgeMemo)
		ar.Post("/memos/{id}/pin", a.handleAPIPinMemo)
		ar.Put("/memos/{id}/reactions", a.handleAPIReactMemo)
	})

	r.Route("/admin", func(ar chi.Router) {
		ar.Use(a.mwOwner)
		ar.Get("/", a.handleAdminDashboard)
		ar.Get("/site", a.handleAdminSite)
		ar.Post("/site", a.handleAdminSitePost)
		ar.Post("/site/app-url", a.handleAdminSiteAppURL)
		ar.Get("/appearance", a.handleAdminAppearance)
		ar.Post("/appearance", a.handleAdminAppearancePost)
		ar.Get("/storage", a.handleAdminStorage)
		ar.Post("/storage", a.handleAdminStoragePost)
		ar.Get("/members", a.handleAdminMembers)
		ar.Post("/members/action", a.handleAdminMembersAction)
		ar.Post("/members/token", a.handleAdminMemberTokenCreate)
		ar.Get("/titles", a.handleAdminTitles)
		ar.Post("/titles/action", a.handleAdminTitlesAction)
		ar.Get("/badges", a.handleAdminBadges)
		ar.Post("/badges/action", a.handleAdminBadgesAction)
		ar.Get("/notes", a.handleAdminNotes)
		ar.Post("/notes/action", a.handleAdminNotesAction)
		ar.Get("/recycle", a.handleAdminRecycle)
		ar.Post("/recycle/action", a.handleRecycleAction)
		ar.Get("/export", a.handleAdminExport)
		ar.Post("/export", a.handleAdminExportPost)
		ar.Post("/import", a.handleAdminImportPost)
		ar.Get("/logs", a.handleAdminLogs)
		ar.Get("/system", a.handleAdminSystem)
		ar.Post("/system/listen", a.handleAdminSystemListen)
	})

	r.Handle("/assets/*", a.staticHandler())
	r.NotFound(a.handleNotFound)
	r.MethodNotAllowed(a.handleNotFound)
	return r
}

func (a *App) staticHandler() http.Handler {
	files := http.FileServer(a.staticFS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/assets/")
		if p == "" || strings.Contains(p, "..") {
			a.handleNotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		clone := r.Clone(r.Context())
		clone.URL.Path = "/" + strings.TrimPrefix(path.Clean("/"+p), "/")
		files.ServeHTTP(w, clone)
	})
}

// mwOwner guards /admin*: guests are redirected to /login (GET) or get 403 (writes),
// non-owner users always get 403.
func (a *App) mwOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := viewerFromCtx(r)
		if v == nil {
			if isSafeMethod(r.Method) {
				nextURL := r.URL.RequestURI()
				http.Redirect(w, r, "/login?next="+urlQueryEscape(nextURL), http.StatusFound)
				return
			}
			a.renderError(w, r, http.StatusForbidden)
			return
		}
		if !v.IsOwner {
			a.renderError(w, r, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func urlQueryEscape(s string) string {
	// tiny local helper to avoid importing net/url in multiple files
	const hexchars = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexchars[c>>4])
			b.WriteByte(hexchars[c&15])
		}
	}
	return b.String()
}

// --- shared handlers ---

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("jotty-health-ok"))
}

func (a *App) renderError(w http.ResponseWriter, r *http.Request, code int) {
	if !a.Installed() {
		http.Error(w, http.StatusText(code), code)
		return
	}
	heading, msg := "出了点小问题", "请稍后再试。"
	switch code {
	case http.StatusNotFound:
		heading, msg = "这一页走丢了", "你要找的笔记可能已被删除、从未存在，或者你没有查看它的权限。"
	case http.StatusForbidden:
		heading, msg = "没有权限访问", "这个页面或操作需要更高的权限，或者请求来源校验未通过。"
	case http.StatusInternalServerError:
		heading, msg = "服务器开了个小差", "我们已经记录了这个问题，请稍后再试。"
	}
	b := a.newBase(r, "error", fmt.Sprintf("%d · %s", code, heading), "")
	page := &ErrorPage{PageBase: b, Code: code, Heading: heading, Message: msg}
	a.render(w, r, "error", code, page)
}

func (a *App) handleNotFound(w http.ResponseWriter, r *http.Request) {
	// Unknown /api/v1 paths stay JSON so API clients never receive an HTML page.
	if strings.HasPrefix(r.URL.Path, "/api/v1/") {
		apiError(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	a.renderError(w, r, http.StatusNotFound)
}

// ErrorPage is the shared error template model.
type ErrorPage struct {
	PageBase
	Code    int
	Heading string
	Message string
}
