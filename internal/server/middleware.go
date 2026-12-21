package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/store"
)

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

func (a *App) mwRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered", "method", r.Method, "path", r.URL.Path, "panic", rec)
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
	// field is honored even without JavaScript; the handler reuses r.MultipartForm.
	if r.MultipartForm == nil && strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		if u := userFromCtx(r); u != nil && u.IsOwner() {
			if r.URL.Path == "/admin/import" {
				r.Body = http.MaxBytesReader(w, r.Body, maxImportUploadBytes)
				_ = r.ParseMultipartForm(importParseMemory)
			} else if strings.HasPrefix(r.URL.Path, "/admin/ai/") {
				// v3.42: persona avatar upload (max 5MB image) carries _csrf in
				// the multipart body as well as the X-CSRF-Token header.
				r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
				_ = r.ParseMultipartForm(8 << 20)
			}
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
// X-Forwarded-Host is honored only when the peer is a trusted proxy.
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
// X-Forwarded-Proto is honored only when the peer is a trusted proxy.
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

// clientIP returns the peer address, honoring X-Forwarded-For only from trusted proxies.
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
