package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
	"github.com/Linyumoe/jotty/web"
)

// M5: daily maintenance, cookie-less PV/UV statistics middleware and PWA
// endpoints (manifest + static-only service worker). SPEC §3.16 / §9 #26.

// runDailyMaintenance is the once-a-day background pass started by Start():
// pending images (24h), recycle-bin notes past the 7-day retention, and
// statistics retention (90-day totals, next-day UV hashes).
func (a *App) runDailyMaintenance(now time.Time) {
	a.cleanupPendingImages(now)
	a.cleanupExpiredTrash(now)
	a.pruneVisitStats(now)
}

// cleanupExpiredTrash permanently removes recycle-bin notes older than
// TrashRetentionDays and deletes their image files from disk.
func (a *App) cleanupExpiredTrash(now time.Time) {
	sqlDB := a.DB()
	if sqlDB == nil || !a.Installed() {
		return
	}
	cutoff := now.Add(-time.Duration(store.TrashRetentionDays) * 24 * time.Hour)
	n, refs, err := store.PurgeExpiredTrash(context.Background(), sqlDB, cutoff)
	if err != nil {
		log.Printf("jotty: purge expired trash: %v", err)
		return
	}
	for _, ref := range refs {
		_ = media.RemoveDir(a.DataDir(), ref.Scope, ref.Key)
	}
	if n > 0 {
		log.Printf("jotty: purged %d expired trash notes", n)
	}
}

// pruneVisitStats enforces the 90-day retention for stats_daily and removes
// yesterday's (and older) UV hash rows.
func (a *App) pruneVisitStats(now time.Time) {
	sqlDB := a.DB()
	if sqlDB == nil || !a.Installed() {
		return
	}
	today := now.In(a.loc).Format("2006-01-02")
	if err := store.PruneStats(context.Background(), sqlDB, today, 90); err != nil {
		log.Printf("jotty: prune stats: %v", err)
	}
}

// uvHash computes the daily-salted visitor hash: HMAC-SHA256 with a per-day
// key derived from the session secret over "client IP \n user agent". Neither
// the IP nor the user agent is ever stored.
func (a *App) uvHash(date, ip, ua string) string {
	secret := ""
	if c := a.Config(); c != nil {
		secret = c.SessionSecret
	}
	saltMAC := hmac.New(sha256.New, []byte(secret))
	saltMAC.Write([]byte("jotty-uv-salt:" + date))
	salt := saltMAC.Sum(nil)
	m := hmac.New(sha256.New, salt)
	m.Write([]byte(ip))
	m.Write([]byte{'\n'})
	m.Write([]byte(ua))
	return hex.EncodeToString(m.Sum(nil))
}

// statsSkippedPath lists GET paths that are not page views.
func statsSkippedPath(p string) bool {
	switch {
	case p == "/__health", p == "/feed.xml", p == "/manifest.webmanifest", p == "/sw.js", p == "/timeline":
		return true
	case strings.HasPrefix(p, "/assets/"), strings.HasPrefix(p, "/media/"),
		strings.HasPrefix(p, "/avatar/"), strings.HasPrefix(p, "/api/"),
		strings.HasPrefix(p, "/favicon"):
		return true
	}
	return false
}

type statsRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statsRecorder) WriteHeader(code int) {
	if !s.wrote {
		s.status = code
		s.wrote = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statsRecorder) Write(b []byte) (int, error) {
	if !s.wrote {
		s.status = http.StatusOK
		s.wrote = true
	}
	return s.ResponseWriter.Write(b)
}

// mwStats records one page view (PV) and, via a daily-salted hash of IP + UA,
// one unique visitor (UV) per day. No cookies are set and no raw IP/UA is
// stored. Non-GET requests, static/media/API paths and error responses are
// skipped; failed DB writes never affect the response.
func (a *App) mwStats(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !a.Installed() || a.DB() == nil || statsSkippedPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Purpose") != "" || strings.Contains(strings.ToLower(r.Header.Get("Sec-Purpose")), "prefetch") {
			next.ServeHTTP(w, r)
			return
		}
		rec := &statsRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if rec.status >= 400 {
			return
		}
		now := time.Now()
		date := now.In(a.loc).Format("2006-01-02")
		hash := a.uvHash(date, a.clientIP(r), r.UserAgent())
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = store.RecordPageView(ctx, a.DB(), date, hash)
	})
}

// --- PWA: web app manifest + service worker ---

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

type webManifest struct {
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Description     string         `json:"description,omitempty"`
	Lang            string         `json:"lang"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Icons           []manifestIcon `json:"icons"`
}

func (a *App) handleManifest(w http.ResponseWriter, r *http.Request) {
	st := a.Settings()
	title := strings.TrimSpace(st["site_title"])
	if title == "" {
		title = "Jotty 小记"
	}
	short := []rune(title)
	if len(short) > 12 {
		short = short[:12]
	}
	theme := strings.ToLower(strings.TrimSpace(st["default_seed_color"]))
	if !isHexColor(theme) {
		theme = "#6750a4"
	}
	m := webManifest{
		Name:            title,
		ShortName:       string(short),
		Description:     strings.TrimSpace(st["site_subtitle"]),
		Lang:            "zh-CN",
		StartURL:        "/",
		Scope:           "/",
		Display:         "standalone",
		BackgroundColor: "#fff7fd",
		ThemeColor:      theme,
		Icons: []manifestIcon{
			{Src: web.Asset("favicon.svg"), Sizes: "any", Type: "image/svg+xml", Purpose: "any"},
			{Src: web.Asset("favicon.svg"), Sizes: "any", Type: "image/svg+xml", Purpose: "maskable"},
		},
	}
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(m)
}

func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func (a *App) handleServiceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(web.ServiceWorker())
}
