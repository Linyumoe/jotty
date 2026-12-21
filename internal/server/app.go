package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/store"
	"github.com/Linyumoe/jotty/internal/updater"
	"github.com/Linyumoe/jotty/web"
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

	// v3.42 AI persona runtime: one serialized round at a time.
	// aiNextRound is when the next randomized automatic round is due; it is
	// re-rolled after every round so the cadence never looks mechanical.
	aiMu        sync.Mutex
	aiNextRound time.Time
	aiStop      chan struct{}
	aiDone      chan struct{}

	// Daily maintenance goroutine (pending images, trash retention, stats
	// pruning). Stopped and awaited in Shutdown so it never outlives the App.
	maintStop chan struct{}
	maintDone chan struct{}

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

	// v3.43 self-update runtime: cached "latest release" lookup, single-flight
	// apply guard and the restart hook (overridable in tests).
	updateMu          sync.Mutex
	updater           *updater.Client
	updateCache       *updater.Release
	updateCheckedAt   time.Time
	updateCheckErr    string
	updateApplyMu     sync.Mutex
	updateRestartFn   func(exePath string)
	updateDelay       time.Duration
	updateCanRestart  bool
	updateExeOverride string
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
	a.updater = updater.New()
	a.updateRestartFn = a.restartProcess
	a.updateDelay = 800 * time.Millisecond
	a.updateCanRestart = updater.CanRestart()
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
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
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
	a.startDailyMaintenance()
	a.srvMu.Lock()
	a.ln = ln
	a.httpSrv = srv
	a.activeListen = ln.Addr().String()
	a.srvMu.Unlock()
	a.startAIScheduler()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "err", err)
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

// startDailyMaintenance launches the daily maintenance ticker. It is started
// from App.Start and stopped in Shutdown.
func (a *App) startDailyMaintenance() {
	a.maintStop = make(chan struct{})
	a.maintDone = make(chan struct{})
	stop := a.maintStop
	done := a.maintDone
	go func() {
		defer close(done)
		a.runDailyMaintenance(time.Now())
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.runDailyMaintenance(time.Now())
			}
		}
	}()
}

// stopDailyMaintenance stops the maintenance goroutine and waits for it so no
// background work touches the database after Shutdown closes it.
func (a *App) stopDailyMaintenance() {
	if a.maintStop == nil {
		return
	}
	select {
	case <-a.maintStop:
	default:
		close(a.maintStop)
	}
	if a.maintDone != nil {
		select {
		case <-a.maintDone:
		case <-time.After(3 * time.Second):
		}
	}
	a.maintStop = nil
	a.maintDone = nil
}

// Shutdown gracefully stops the active HTTP server.
func (a *App) Shutdown(ctx context.Context) error {
	a.stopAIScheduler()
	a.stopDailyMaintenance()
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
	newLn, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", newAddr)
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
			slog.Error("server error", "err", err)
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
		heading, msg = "这一页走丢了", "内容不存在，或你没有查看权限。"
	case http.StatusForbidden:
		heading, msg = "没有权限访问", "需要更高权限，或请求已失效。"
	case http.StatusInternalServerError:
		heading, msg = "服务器开了个小差", "服务器出错了，请稍后再试。"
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
