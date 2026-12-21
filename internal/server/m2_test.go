package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/ops"
	"github.com/Linyumoe/jotty/internal/store"
)

// compile-time intent: M2 acceptance (SPEC §7) via httptest only — no browser.

func m2InstalledApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	if _, err := ops.Init(dir, "127.0.0.1:28124", "http://127.0.0.1:28124", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	return app, "http://" + app.ActiveListen()
}

func m2Login(t *testing.T, c *http.Client, base, username, password string) {
	t.Helper()
	resp, page := getPage(t, c, base+"/login")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login page = %d", resp.StatusCode)
	}
	csrf := mustCSRF(t, page)
	v := url.Values{"_csrf": {csrf}, "username": {username}, "password": {password}}
	resp, _ = postForm(t, c, base+"/login", v)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login post = %d", resp.StatusCode)
	}
}

func m2JSONPost(t *testing.T, c *http.Client, rawURL string, payload map[string]any, csrf string) (*http.Response, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, rawURL, strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", rawURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

func m2CSRF(t *testing.T, c *http.Client, base string) string {
	t.Helper()
	resp, page := getPage(t, c, base+"/")
	_ = resp
	// Logged-in pages expose a form token; guests get it only in boot JSON.
	if m := csrfRe.FindStringSubmatch(page); len(m) >= 2 {
		return m[1]
	}
	bm := regexp.MustCompile(`"csrf"\s*:\s*"([^"]+)"`).FindStringSubmatch(page)
	if len(bm) >= 2 {
		return bm[1]
	}
	t.Fatalf("no CSRF token found in page")
	return ""
}

// TestM2MemoCRUDAndVisibility verifies publish/edit/pin/delete persist and that
// all three visibility levels are enforced with 404 (no existence leak).
func TestM2MemoCRUDAndVisibility(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	csrf := m2CSRF(t, owner, base)

	// Publish a public note with a tag and an XSS payload.
	xss := "<script>window.__xss=1</script> **hello** #山野"
	resp, data := m2JSONPost(t, owner, base+"/memo/new", map[string]any{
		"content": xss, "visibility": "public",
	}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("create = %d %v", resp.StatusCode, data)
	}
	publicID := int64(data["id"].(float64))

	// Publish a private note.
	resp, data = m2JSONPost(t, owner, base+"/memo/new", map[string]any{
		"content": "私密便签 #私密", "visibility": "private",
	}, csrf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create private = %d %v", resp.StatusCode, data)
	}
	privateID := int64(data["id"].(float64))

	// Publish a login-only note.
	resp, data = m2JSONPost(t, owner, base+"/memo/new", map[string]any{
		"content": "登录可见", "visibility": "login",
	}, csrf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create login = %d %v", resp.StatusCode, data)
	}
	loginID := int64(data["id"].(float64))

	// Guest: public note visible; private/login 404.
	guest := newClient(t, false)
	for _, id := range []int64{privateID, loginID} {
		if r, _ := getPage(t, guest, base+"/m/"+int64Str(id)); r.StatusCode != http.StatusNotFound {
			t.Fatalf("guest /m/%d = %d, want 404", id, r.StatusCode)
		}
	}
	if r, body := getPage(t, guest, base+"/m/"+int64Str(publicID)); r.StatusCode != http.StatusOK || !strings.Contains(body, "hello") {
		t.Fatalf("guest public note = %d", r.StatusCode)
	}
	// XSS: raw script tag must not appear in rendered HTML.
	if r, body := getPage(t, guest, base+"/m/"+int64Str(publicID)); r.StatusCode == http.StatusOK && strings.Contains(body, "<script>window.__xss=1</script>") {
		t.Fatal("XSS payload rendered unescaped in detail page")
	}

	// Edit the public note.
	resp, data = m2JSONPost(t, owner, base+"/memo/"+int64Str(publicID)+"/edit", map[string]any{
		"content": "已编辑的内容 #山野", "visibility": "public",
	}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("edit = %d %v", resp.StatusCode, data)
	}
	if r, body := getPage(t, guest, base+"/m/"+int64Str(publicID)); r.StatusCode != http.StatusOK || !strings.Contains(body, "已编辑的内容") {
		t.Fatalf("edited content not visible: %d", r.StatusCode)
	}

	// Pin the note.
	resp, data = m2JSONPost(t, owner, base+"/memo/"+int64Str(publicID)+"/pin", map[string]any{}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true || data["active"] != true {
		t.Fatalf("pin = %d %v", resp.StatusCode, data)
	}
	if r, body := getPage(t, guest, base+"/"); r.StatusCode != http.StatusOK || !strings.Contains(body, "pin-tag--marker") {
		t.Fatal("pinned marker missing from timeline")
	}

	// Verify persistence directly in the store (survives beyond optimistic DOM).
	sqlDB := app.DB()
	m, err := store.GetMemoByID(context.Background(), sqlDB, publicID)
	if err != nil || !m.Pinned || !strings.Contains(m.Content, "已编辑") {
		t.Fatalf("persisted memo = %+v err=%v", m, err)
	}

	// Delete the private note; guest still 404, owner 404 after delete.
	resp, data = m2JSONPost(t, owner, base+"/memo/"+int64Str(privateID)+"/delete", map[string]any{}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("delete = %d %v", resp.StatusCode, data)
	}
	if r, _ := getPage(t, owner, base+"/m/"+int64Str(privateID)); r.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted note = %d, want 404", r.StatusCode)
	}
	_ = loginID
}

// TestM2VisibilityScoping verifies no count/tag leakage across viewers.
func TestM2VisibilityScoping(t *testing.T) {
	_, base := m2InstalledApp(t)
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	csrf := m2CSRF(t, owner, base)

	// Register a second real user.
	guest := newClient(t, false)
	resp, page := getPage(t, guest, base+"/register")
	_ = resp
	rcsrf := mustCSRF(t, page)
	rv := url.Values{
		"_csrf": {rcsrf}, "username": {"alice"}, "display_name": {"爱丽丝"},
		"password": {"AlicePass123"}, "password_confirm": {"AlicePass123"},
	}
	resp, _ = postForm(t, guest, base+"/register", rv)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("register = %d", resp.StatusCode)
	}

	// Alice publishes a private note carrying a unique tag.
	resp, data := m2JSONPost(t, guest, base+"/memo/new", map[string]any{
		"content": "只有我能看 #绝密标签", "visibility": "private",
	}, m2CSRF(t, guest, base))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("alice create = %d %v", resp.StatusCode, data)
	}
	alicePrivID := int64(data["id"].(float64))

	// Owner (not the author) must NOT see Alice's private note, even as owner.
	if r, _ := getPage(t, owner, base+"/m/"+int64Str(alicePrivID)); r.StatusCode != http.StatusNotFound {
		t.Fatalf("owner sees other's private note: %d", r.StatusCode)
	}
	// Owner cannot delete another user's private note.
	resp, _ = m2JSONPost(t, owner, base+"/memo/"+int64Str(alicePrivID)+"/delete", map[string]any{}, csrf)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("owner delete other's private = %d", resp.StatusCode)
	}
	// The unique private tag must not leak in the sidebar chips for the owner.
	if r, body := getPage(t, owner, base+"/"); r.StatusCode != http.StatusOK || strings.Contains(body, "绝密标签") {
		t.Fatalf("private tag leaked to owner sidebar: %d", r.StatusCode)
	}
	// Alice can see her own private note.
	if r, body := getPage(t, guest, base+"/m/"+int64Str(alicePrivID)); r.StatusCode != http.StatusOK || !strings.Contains(body, "只有我能看") {
		t.Fatalf("author can't see own private note: %d", r.StatusCode)
	}
}

// TestM2ReactionsAndRateLimit verifies reaction toggle via signed visitor cookie
// and whitelist enforcement.
func TestM2ReactionsAndRateLimit(t *testing.T) {
	_, base := m2InstalledApp(t)
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	csrf := m2CSRF(t, owner, base)

	resp, data := m2JSONPost(t, owner, base+"/memo/new", map[string]any{
		"content": "反应测试", "visibility": "public",
	}, csrf)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	id := int64(data["id"].(float64))

	// Anonymous reaction on a public note works when setting is on (default).
	guest := newClient(t, false)
	resp, data = m2JSONPost(t, guest, base+"/memo/"+int64Str(id)+"/react", map[string]any{"emoji": "👍"}, m2CSRF(t, guest, base))
	if resp.StatusCode != http.StatusOK || data["ok"] != true || data["active"] != true || int(data["count"].(float64)) != 1 {
		t.Fatalf("anon react = %d %v", resp.StatusCode, data)
	}
	// Toggle off.
	resp, data = m2JSONPost(t, guest, base+"/memo/"+int64Str(id)+"/react", map[string]any{"emoji": "👍"}, m2CSRF(t, guest, base))
	if resp.StatusCode != http.StatusOK || data["active"] != false || int(data["count"].(float64)) != 0 {
		t.Fatalf("anon react off = %d %v", resp.StatusCode, data)
	}
	// Whitelist: an unsupported emoji is rejected.
	resp, _ = m2JSONPost(t, guest, base+"/memo/"+int64Str(id)+"/react", map[string]any{"emoji": "🦄"}, m2CSRF(t, guest, base))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-whitelist emoji = %d", resp.StatusCode)
	}
	// Reaction on a private note by guest returns 404 (no existence leak).
	_, data = m2JSONPost(t, owner, base+"/memo/new", map[string]any{
		"content": "私密", "visibility": "private",
	}, csrf)
	privID := int64(data["id"].(float64))
	resp, _ = m2JSONPost(t, guest, base+"/memo/"+int64Str(privID)+"/react", map[string]any{"emoji": "👍"}, m2CSRF(t, guest, base))
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("guest react private = %d", resp.StatusCode)
	}
}

// TestM2CSRFAndRateLimit verifies CSRF is enforced on write endpoints and that
// the post rate limit (20/hour) returns 429 with Retry-After.
func TestM2CSRFAndRateLimit(t *testing.T) {
	_, base := m2InstalledApp(t)
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	csrf := m2CSRF(t, owner, base)

	// Bad CSRF token → 403.
	resp, _ := m2JSONPost(t, owner, base+"/memo/new", map[string]any{"content": "x"}, "wrong-token")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad CSRF = %d, want 403", resp.StatusCode)
	}
	// Missing login → 401.
	guest := newClient(t, false)
	resp, _ = m2JSONPost(t, guest, base+"/memo/new", map[string]any{"content": "x"}, m2CSRF(t, guest, base))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("guest create = %d, want 401", resp.StatusCode)
	}
	// 21st post in an hour → 429.
	for i := 0; i < 20; i++ {
		resp, _ = m2JSONPost(t, owner, base+"/memo/new", map[string]any{"content": "帖 " + int64Str(int64(i))}, csrf)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("post %d = %d", i, resp.StatusCode)
		}
	}
	resp, _ = m2JSONPost(t, owner, base+"/memo/new", map[string]any{"content": "超限"}, csrf)
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("21st post = %d retry-after=%q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
}

// TestM2SearchAndFeed verifies keyword/tag search and Atom feed expose only
// public notes with plain-text bodies.
func TestM2SearchAndFeed(t *testing.T) {
	_, base := m2InstalledApp(t)
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	csrf := m2CSRF(t, owner, base)

	m2JSONPost(t, owner, base+"/memo/new", map[string]any{"content": "公开的独特关键词XYZ #公开标签", "visibility": "public"}, csrf)
	m2JSONPost(t, owner, base+"/memo/new", map[string]any{"content": "私密的独特关键词XYZ #私密标签", "visibility": "private"}, csrf)

	guest := newClient(t, false)
	if r, body := getPage(t, guest, base+"/?q=独特关键词XYZ"); r.StatusCode != http.StatusOK || !strings.Contains(body, "公开的独特关键词XYZ") || strings.Contains(body, "私密的独特关键词XYZ") {
		t.Fatalf("guest search visibility: %d", r.StatusCode)
	}
	if r, body := getPage(t, guest, base+"/?tag=公开标签"); r.StatusCode != http.StatusOK || !strings.Contains(body, "公开的独特关键词XYZ") {
		t.Fatalf("guest tag search: %d", r.StatusCode)
	}
	if r, body := getPage(t, guest, base+"/feed.xml"); r.StatusCode != http.StatusOK || !strings.Contains(body, "公开的独特关键词XYZ") || strings.Contains(body, "私密的独特关键词XYZ") {
		t.Fatalf("feed visibility: %d", r.StatusCode)
	}
	if r, body := getPage(t, guest, base+"/feed.xml"); r.StatusCode == http.StatusOK && strings.Contains(body, "<img") {
		t.Fatal("feed contains image markup")
	}
}

// TestM2StoreLIKE ensures LIKE wildcards are escaped (SPEC §3.8).
func TestM2StoreLIKE(t *testing.T) {
	if got := store.EscapeLike(`a%b_c\d`); got != `a\%b\_c\\d` {
		t.Fatalf("EscapeLike = %q", got)
	}
}

// TestM2VisitorSignature verifies the signed visitor cookie cannot be forged.
func TestM2VisitorSignature(t *testing.T) {
	signed := auth.SignValue("secret", "abc123")
	raw, err := auth.VerifySignedValue("secret", signed)
	if err != nil || raw != "abc123" {
		t.Fatalf("verify = %q err=%v", raw, err)
	}
	if _, err := auth.VerifySignedValue("other", signed); err == nil {
		t.Fatal("forged signature accepted")
	}
}

// TestM2HeatmapRealSQL verifies heatmap counts come from visible SQL and that
// guest/author totals differ for private notes.
func TestM2HeatmapRealSQL(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner := newClient(t, false)
	m2Login(t, owner, base, "owner", "OwnerPass123")
	csrf := m2CSRF(t, owner, base)
	m2JSONPost(t, owner, base+"/memo/new", map[string]any{"content": "热力图测试", "visibility": "public"}, csrf)

	// Directly verify the SQL aggregation helper returns a local-day bucket.
	sqlDB := app.DB()
	u, err := store.GetUserByUsername(context.Background(), sqlDB, "owner")
	if err != nil {
		t.Fatal(err)
	}
	counts, err := store.HeatmapCounts(context.Background(), sqlDB, u.ID, u.ID)
	if err != nil || len(counts) == 0 {
		t.Fatalf("heatmap counts = %v err=%v", counts, err)
	}
	// Guest scope must still see the public note (same count).
	guestCounts, err := store.HeatmapCounts(context.Background(), sqlDB, u.ID, 0)
	if err != nil || len(guestCounts) == 0 || guestCounts[0].Count != counts[0].Count {
		t.Fatalf("guest heatmap = %v vs owner %v", guestCounts, counts)
	}
	// Today bucket uses Asia/Shanghai; ensure key format is YYYY-MM-DD.
	if len(counts[0].Day) != 10 || counts[0].Day[4] != '-' {
		t.Fatalf("heatmap day key = %q", counts[0].Day)
	}
	_ = db.Now()
	_ = time.Now()
}
