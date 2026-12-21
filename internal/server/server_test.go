package server

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/ops"
)

var csrfRe = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)

func newTestApp(t *testing.T, dir, listenOverride string) *App {
	t.Helper()
	app, err := New(dir, "test-version", listenOverride)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = app.Shutdown(ctx)
	})
	return app
}

func newClient(t *testing.T, follow bool) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	// 60s, not 10s: under `go test -race` the pure-Go WebP encode of a
	// 1200x800 upload (three variants) can take ~9s locally and occasionally
	// more than 10s on a slow CI runner, which used to flake the media tests.
	c := &http.Client{Jar: jar, Timeout: 60 * time.Second}
	if !follow {
		c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return c
}

func getPage(t *testing.T, c *http.Client, rawURL string) (*http.Response, string) {
	t.Helper()
	resp, err := c.Get(rawURL)
	if err != nil {
		t.Fatalf("GET %s: %v", rawURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", rawURL, err)
	}
	return resp, string(body)
}

func postForm(t *testing.T, c *http.Client, rawURL string, values url.Values) (*http.Response, string) {
	t.Helper()
	resp, err := c.PostForm(rawURL, values)
	if err != nil {
		t.Fatalf("POST %s: %v", rawURL, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func mustCSRF(t *testing.T, page string) string {
	t.Helper()
	m := csrfRe.FindStringSubmatch(page)
	if len(m) < 2 {
		t.Fatalf("no CSRF token found in page")
	}
	return m[1]
}

func TestFreshInstallFlow(t *testing.T) {
	dir := t.TempDir()
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	// Uninstalled behavior: health, install page at / and /install, redirect elsewhere.
	if resp, body := getPage(t, c, base+"/__health"); resp.StatusCode != http.StatusOK || body != "jotty-health-ok" {
		t.Fatalf("health = %d %q", resp.StatusCode, body)
	}
	if resp, body := getPage(t, c, base+"/"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "创建你的站点") || !strings.Contains(body, `action="/install"`) {
		t.Fatalf("fresh / = %d, missing install wizard", resp.StatusCode)
	}
	if resp, _ := getPage(t, c, base+"/m/1001"); resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/install" {
		t.Fatalf("uninstalled /m/1001 = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := getPage(t, c, base+"/feed.xml"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("uninstalled /feed.xml = %d, want 404", resp.StatusCode)
	}
	if resp, _ := getPage(t, c, base+"/assets/css/app.css"); resp.StatusCode != http.StatusOK {
		t.Fatalf("uninstalled static asset = %d, want 200", resp.StatusCode)
	}
	resp, body := getPage(t, c, base+"/install.php")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /install.php = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, body)

	// CSRF token mismatch is rejected.
	bad := url.Values{
		"_csrf": {"wrong-token"}, "site_url": {base}, "username": {"owner1"},
		"display_name": {"站长"}, "password": {"Passw0rd!234"}, "password_confirm": {"Passw0rd!234"},
	}
	if resp, _ := postForm(t, c, base+"/install", bad); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("install with bad CSRF = %d, want 403", resp.StatusCode)
	}
	// Validation errors keep the form on the page.
	bad.Set("_csrf", csrf)
	bad.Set("password_confirm", "different")
	if resp, body := postForm(t, c, base+"/install", bad); resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "两次输入的密码不一致") {
		t.Fatalf("mismatched confirm = %d, body lacks error", resp.StatusCode)
	}

	form := url.Values{
		"_csrf": {csrf}, "site_url": {base}, "username": {"owner1"},
		"display_name": {"站长"}, "password": {"Passw0rd!234"}, "password_confirm": {"Passw0rd!234"},
	}
	resp, _ = postForm(t, c, base+"/install", form)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("install POST = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	cookies := resp.Cookies()
	foundSession := false
	for _, ck := range cookies {
		if ck.Name == "jotty_session" && ck.Value != "" {
			foundSession = true
		}
	}
	if !foundSession {
		t.Fatalf("install did not issue session cookie: %v", cookies)
	}
	if !app.Installed() {
		t.Fatal("app should be installed after wizard")
	}
	if cfg, err := config.Load(dir); err != nil || cfg.ListenAddr != "127.0.0.1:0" && cfg.ListenAddr == "" {
		t.Fatalf("config after install: %+v, %v", cfg, err)
	}

	// Owner is logged in automatically and can reach the admin area.
	if resp, body := getPage(t, c, base+"/"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "data-avatar-menu") {
		t.Fatalf("home after install = %d, missing viewer chrome", resp.StatusCode)
	}
	if resp, body := getPage(t, c, base+"/admin"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "后台概览") {
		t.Fatalf("admin after install = %d", resp.StatusCode)
	}
	// Install endpoints become 404 after installation.
	for _, p := range []string{"/install", "/install.php"} {
		if resp, _ := getPage(t, c, base+p); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s after install = %d, want 404", p, resp.StatusCode)
		}
	}
	if resp, _ := postForm(t, c, base+"/install", form); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /install after install = %d, want 404", resp.StatusCode)
	}
	// Recovery page is disabled when recovery_token is empty.
	if resp, _ := getPage(t, c, base+"/owner/recover"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("recover without token = %d, want 404", resp.StatusCode)
	}
	// Health still works.
	if resp, body := getPage(t, c, base+"/__health"); resp.StatusCode != http.StatusOK || body != "jotty-health-ok" {
		t.Fatalf("health after install = %d %q", resp.StatusCode, body)
	}
}

func TestAuthCSRFPreviewAndSettings(t *testing.T) {
	dir := t.TempDir()
	owner, err := ops.Init(dir, "127.0.0.1:28123", "http://127.0.0.1:28123", "owner", "OwnerPass123", "站长")
	if err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	// Installed sites render real rows only; seed public / login / private notes.
	publicID := m5Memo(t, app, owner.ID, "公开便签 #Jotty", "public")
	other := m4CreateUser(t, app, "otheruser", "其他成员", "OtherPass123")
	loginID := m5Memo(t, app, other.ID, "登录可见便签", "login")
	privateID := m5Memo(t, app, other.ID, "他人的私密便签", "private")

	// Guest: admin redirects to login; preview forbidden.
	guest := newClient(t, false)
	if resp, _ := getPage(t, guest, base+"/admin"); resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Fatalf("guest /admin = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	// v3.12: /search is only a compatibility entry that 303s to the home filter.
	if resp, _ := getPage(t, guest, base+"/search?q=Jotty"); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/?q=Jotty" {
		t.Fatalf("guest /search = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, body := getPage(t, guest, base+"/?q=Jotty"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "共找到") {
		t.Fatalf("home search filter = %d", resp.StatusCode)
	}
	if resp, _ := getPage(t, guest, base+"/m/"+int64Str(publicID)); resp.StatusCode != http.StatusOK {
		t.Fatalf("guest should see public note %d, got %d", publicID, resp.StatusCode)
	}
	// Login-only and private notes are hidden from guests (404, no existence leak).
	for _, id := range []int64{loginID, privateID} {
		if resp, _ := getPage(t, guest, base+"/m/"+int64Str(id)); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("guest should get 404 for restricted note %d, got %d", id, resp.StatusCode)
		}
	}

	// Login: wrong password then correct.
	resp, loginPage := getPage(t, guest, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /login = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, loginPage)
	resp, _ = postForm(t, guest, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"WrongPass123"}, "next": {"/admin"}})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password login = %d, want 401", resp.StatusCode)
	}
	// Missing CSRF on login is rejected.
	if resp, _ := postForm(t, guest, base+"/login", url.Values{"username": {"owner"}, "password": {"OwnerPass123"}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("login without CSRF = %d, want 403", resp.StatusCode)
	}
	resp, _ = postForm(t, guest, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/admin"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin" {
		t.Fatalf("owner login = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, body := getPage(t, guest, base+"/admin"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "后台概览") {
		t.Fatalf("owner /admin = %d", resp.StatusCode)
	}
	// Logged-in users can read login-only notes, but not other people's private notes.
	if resp, _ := getPage(t, guest, base+"/m/"+int64Str(loginID)); resp.StatusCode != http.StatusOK {
		t.Fatalf("logged-in owner should see login-only note %d, got %d", loginID, resp.StatusCode)
	}
	if resp, _ := getPage(t, guest, base+"/m/"+int64Str(privateID)); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("owner should get 404 for another user's private note %d, got %d", privateID, resp.StatusCode)
	}

	// Admin site settings require CSRF and persist to settings.
	_, sitePage := getPage(t, guest, base+"/admin/site")
	siteCSRF := mustCSRF(t, sitePage)
	newValues := url.Values{
		"site_title": {"小记测试站"}, "site_subtitle": {"测试副标题"}, "footer_note": {"页脚说明"},
		"icp_number": {""}, "police_number": {""}, "app_url": {base},
		"registration_open": {"1"}, "allow_anon_reactions": {"1"},
	}
	if resp, _ := postForm(t, guest, base+"/admin/site", newValues); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("admin site POST without CSRF = %d, want 403", resp.StatusCode)
	}
	newValues.Set("_csrf", siteCSRF)
	if resp, _ := postForm(t, guest, base+"/admin/site", newValues); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/site?ok=site_saved" {
		t.Fatalf("admin site POST = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, body := getPage(t, guest, base+"/"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "小记测试站") || !strings.Contains(body, "测试副标题") {
		t.Fatalf("home after site settings update missing new title")
	}

	// Preview API: sanitized markdown via session CSRF header.
	_, homePage := getPage(t, guest, base+"/")
	bootCSRF := mustCSRF(t, homePage)
	payload, _ := json.Marshal(map[string]string{"content": "**ok** ^sup^ <script>alert(1)</script> [x](javascript:alert(1))"})
	req, _ := http.NewRequest(http.MethodPost, base+"/api/preview", strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", bootCSRF)
	presp, err := guest.Do(req)
	if err != nil {
		t.Fatalf("preview request: %v", err)
	}
	var out struct {
		HTML string `json:"html"`
	}
	_ = json.NewDecoder(presp.Body).Decode(&out)
	presp.Body.Close()
	if presp.StatusCode != http.StatusOK || !strings.Contains(out.HTML, "<strong>ok</strong>") || !strings.Contains(out.HTML, "<sup>sup</sup>") || strings.Contains(strings.ToLower(out.HTML), "<script") || strings.Contains(strings.ToLower(out.HTML), "javascript:") {
		t.Fatalf("preview sanitization failed: %d %q", presp.StatusCode, out.HTML)
	}

	// Register a normal member and verify non-owner cannot access admin.
	member := newClient(t, false)
	_, regPage := getPage(t, member, base+"/register")
	regCSRF := mustCSRF(t, regPage)
	resp, _ = postForm(t, member, base+"/register", url.Values{
		"_csrf": {regCSRF}, "username": {"member1"}, "display_name": {"成员一"}, "password": {"MemberPass123"}, "password_confirm": {"MemberPass123"},
	})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("register = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := getPage(t, member, base+"/admin"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member /admin = %d, want 403", resp.StatusCode)
	}
	if resp, _ := getPage(t, member, base+"/admin/members"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member /admin/members = %d, want 403", resp.StatusCode)
	}
	// Members can change their display name and password (real in M1).
	_, settingsPage := getPage(t, member, base+"/settings")
	settingsCSRF := mustCSRF(t, settingsPage)
	resp, _ = postForm(t, member, base+"/settings/profile", url.Values{"_csrf": {settingsCSRF}, "display_name": {"新名字"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("update display name = %d", resp.StatusCode)
	}
	if resp, body := getPage(t, member, base+"/settings"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "新名字") {
		t.Fatalf("settings after display name update missing value")
	}
	resp, _ = postForm(t, member, base+"/settings/password", url.Values{
		"_csrf": {settingsCSRF}, "current_password": {"MemberPass123"}, "new_password": {"MemberPass456"}, "password_confirm": {"MemberPass456"},
	})
	if resp.StatusCode != http.StatusSeeOther || !strings.Contains(resp.Header.Get("Location"), "ok=password") {
		t.Fatalf("change password = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestRuntimePortRebind(t *testing.T) {
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28124", "http://127.0.0.1:28124", "owner", "OwnerPass123", ""); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	c := newClient(t, false)

	_, loginPage := getPage(t, c, base+"/login")
	csrf := mustCSRF(t, loginPage)
	if resp, _ := postForm(t, c, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {"/admin/system"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}
	_, sysPage := getPage(t, c, base+"/admin/system")
	sysCSRF := mustCSRF(t, sysPage)

	// Pick a free port for the new listener.
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	newAddr := probe.Addr().String()
	probe.Close()

	// Busy address: bind failure must leave the old listener and config untouched.
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	busyAddr := busyLn.Addr().String()
	defer busyLn.Close()
	resp, body := postForm(t, c, base+"/admin/system/listen", url.Values{"_csrf": {sysCSRF}, "listen_addr": {busyAddr}})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "无法绑定") {
		t.Fatalf("busy rebind = %d, body lacks bind error", resp.StatusCode)
	}
	if app.ActiveListen() != strings.TrimPrefix(base, "http://") {
		t.Fatalf("active listener changed after failed rebind: %s", app.ActiveListen())
	}

	// Invalid address is rejected with 400.
	resp, _ = postForm(t, c, base+"/admin/system/listen", url.Values{"_csrf": {sysCSRF}, "listen_addr": {"not-an-address"}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid rebind = %d, want 400", resp.StatusCode)
	}

	// Valid rebind: switches live traffic, persists config.json and reports success.
	resp, body = postForm(t, c, base+"/admin/system/listen", url.Values{"_csrf": {sysCSRF}, "listen_addr": {newAddr}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "监听地址已更新并立即生效") {
		t.Fatalf("valid rebind = %d", resp.StatusCode)
	}
	if app.ActiveListen() != newAddr {
		t.Fatalf("ActiveListen = %q, want %q", app.ActiveListen(), newAddr)
	}
	cfg, err := config.Load(dir)
	if err != nil || cfg.ListenAddr != newAddr {
		t.Fatalf("config listen after rebind = %+v, %v", cfg, err)
	}
	newBase := "http://" + newAddr
	if resp, body := getPage(t, c, newBase+"/__health"); resp.StatusCode != http.StatusOK || body != "jotty-health-ok" {
		t.Fatalf("health on new port = %d %q", resp.StatusCode, body)
	}
	// Old listener must be gone.
	oldClient := &http.Client{Timeout: 600 * time.Millisecond}
	if resp, err := oldClient.Get(base + "/__health"); err == nil {
		resp.Body.Close()
		t.Fatalf("old listener still answered on %s with %d", base, resp.StatusCode)
	}
	// Admin system page reflects the new address.
	if resp, body := getPage(t, c, newBase+"/admin/system"); resp.StatusCode != http.StatusOK || !strings.Contains(body, newAddr) {
		t.Fatalf("system page missing new listen address")
	}
}

func TestVisibilityForGuestsAndMembers(t *testing.T) {
	dir := t.TempDir()
	owner, err := ops.Init(dir, "127.0.0.1:28125", "http://127.0.0.1:28125", "owner", "OwnerPass123", "站长")
	if err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	base := "http://" + app.ActiveListen()
	publicID := m5Memo(t, app, owner.ID, "公开便签", "public")
	other := m4CreateUser(t, app, "author2", "作者二", "AuthorPass123")
	loginID := m5Memo(t, app, other.ID, "登录可见便签", "login")
	privateID := m5Memo(t, app, other.ID, "他人的私密便签", "private")

	// Guest sees public notes only; login-only and private notes 404.
	guest := newClient(t, false)
	if resp, _ := getPage(t, guest, base+"/m/"+int64Str(publicID)); resp.StatusCode != http.StatusOK {
		t.Fatalf("guest /m/%d = %d", publicID, resp.StatusCode)
	}
	for _, id := range []int64{loginID, privateID} {
		if resp, _ := getPage(t, guest, base+"/m/"+int64Str(id)); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("guest /m/%d = %d, want 404", id, resp.StatusCode)
		}
	}

	// A regular member must log in to see login-only notes; another user's private note stays 404.
	member := newClient(t, false)
	_, regPage := getPage(t, member, base+"/register")
	regCSRF := mustCSRF(t, regPage)
	resp, _ := postForm(t, member, base+"/register", url.Values{
		"_csrf": {regCSRF}, "username": {"member2"}, "display_name": {"成员二"}, "password": {"MemberPass123"}, "password_confirm": {"MemberPass123"},
	})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("register = %d", resp.StatusCode)
	}
	if resp, _ := getPage(t, member, base+"/m/"+int64Str(loginID)); resp.StatusCode != http.StatusOK {
		t.Fatalf("member /m/%d = %d, want 200", loginID, resp.StatusCode)
	}
	if resp, _ := getPage(t, member, base+"/m/"+int64Str(privateID)); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("member /m/%d = %d, want 404", privateID, resp.StatusCode)
	}
}

// v0.29.1 review fixes: login next must stay same-origin; control characters
// and backslashes are rejected (browsers strip tabs/newlines, treat "\\" as "/").
func TestSafeNextRejectsOpenRedirects(t *testing.T) {
	cases := map[string]string{
		"":                      "/",
		"/":                     "/",
		"/settings":             "/settings",
		"/admin/titles?x=1#top": "/admin/titles?x=1#top",
		"https://evil.example":  "/",
		"//evil.example":        "/",
		"/\\evil.example":       "/",
		"/foo\\bar":             "/",
		"/\t/evil.example":      "/",
		"/\n/evil.example":      "/",
		"/\r/evil.example":      "/",
		"/\x7f":                 "/",
		"/\x00foo":              "/",
		"javascript:alert(1)":   "/",
	}
	for in, want := range cases {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoginNextCannotRedirectOffSite(t *testing.T) {
	_, base := m2InstalledApp(t)
	loginWithNext := func(next string) string {
		t.Helper()
		c := newClient(t, false)
		resp, page := getPage(t, c, base+"/login")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /login = %d", resp.StatusCode)
		}
		csrf := mustCSRF(t, page)
		resp, _ = postForm(t, c, base+"/login", url.Values{
			"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}, "next": {next},
		})
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("POST /login next=%q = %d", next, resp.StatusCode)
		}
		return resp.Header.Get("Location")
	}
	if loc := loginWithNext("https://evil.example/phish"); loc != "/" {
		t.Errorf("external next redirected to %q, want /", loc)
	}
	if loc := loginWithNext("//evil.example"); loc != "/" {
		t.Errorf("protocol-relative next redirected to %q, want /", loc)
	}
	if loc := loginWithNext("\t//evil.example"); loc != "/" {
		t.Errorf("tab-prefixed next redirected to %q, want /", loc)
	}
	if loc := loginWithNext("/settings"); loc != "/settings" {
		t.Errorf("internal next = %q, want /settings", loc)
	}
	// Logged-in GET /login?next=... is clamped the same way.
	c := newClient(t, false)
	_, page := getPage(t, c, base+"/login")
	csrf := mustCSRF(t, page)
	resp, _ := postForm(t, c, base+"/login", url.Values{"_csrf": {csrf}, "username": {"owner"}, "password": {"OwnerPass123"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login = %d", resp.StatusCode)
	}
	if resp, _ := getPage(t, c, base+"/login?next=https://evil.example"); resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Errorf("logged-in /login?next=external = %d %q, want 302 /", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := getPage(t, c, base+"/login?next=/admin"); resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/admin" {
		t.Errorf("logged-in /login?next=/admin = %d %q, want 302 /admin", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// v0.29.1 review fix: boot.demo must reflect the real install state, not a
// hardcoded true on initialized sites.
func TestBootDemoFlagFollowsInstallState(t *testing.T) {
	_, base := m2InstalledApp(t)
	c := newClient(t, false)
	_, home := getPage(t, c, base+"/")
	if got, ok := extractBootJSON(t, home)["demo"]; !ok || got != false {
		t.Errorf("installed site boot.demo = %v (present=%v), want false", got, ok)
	}
	preview := newTestApp(t, t.TempDir(), "")
	r, _ := http.NewRequest(http.MethodGet, "http://example.test/", nil)
	if b := preview.newBase(r, "home", "首页", "home"); !b.DemoMode {
		t.Error("uninstalled preview page must set DemoMode=true")
	}
}
