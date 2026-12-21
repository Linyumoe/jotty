package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"image/color"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	jdb "github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
	"github.com/Linyumoe/jotty/web"
)

// compile-time intent: M5 acceptance (SPEC §3.16 / §9 #26) via httptest only —
// recycle bin, cookie-less PV/UV stats, PWA manifest + static-only service
// worker, personal API tokens and POST /api/v1/memos. No browser automation.

var m5NewTokenRe = regexp.MustCompile(`data-new-token-value>([^<]+)</code>`)

func m5Memo(t *testing.T, app *App, userID int64, content, vis string) int64 {
	t.Helper()
	id, err := store.CreateMemo(context.Background(), app.DB(), userID, content, vis, nil)
	if err != nil {
		t.Fatalf("CreateMemo(%q): %v", content, err)
	}
	return id
}

func m5MemberClient(t *testing.T, base, username, password string) (*http.Client, string) {
	t.Helper()
	c := newClient(t, false)
	m2Login(t, c, base, username, password)
	return c, m4CSRF(t, c, base)
}

// m5PostCode posts a form and requires the 303 redirect to
// "<wantPath>?ok=<code>[#anchor]", returning <code>.
func m5PostCode(t *testing.T, c *http.Client, rawURL string, values url.Values, wantPath string) string {
	t.Helper()
	resp, _ := postForm(t, c, rawURL, values)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST %s = %d, want 303", rawURL, resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	prefix := wantPath + "?ok="
	if !strings.HasPrefix(loc, prefix) {
		t.Fatalf("POST %s Location = %q, want prefix %q", rawURL, loc, prefix)
	}
	code := strings.TrimPrefix(loc, prefix)
	if i := strings.Index(code, "#"); i >= 0 {
		code = code[:i]
	}
	return code
}

func m5Count(t *testing.T, app *App, query string, args ...any) int {
	t.Helper()
	var n int
	if err := app.DB().QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count query %q: %v", query, err)
	}
	return n
}

func m5GetUA(t *testing.T, c *http.Client, rawURL, ua string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", rawURL, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func m5APIRequest(t *testing.T, c *http.Client, method, rawURL, bearer, body string) (*http.Response, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, rawURL, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

func m5Want(t *testing.T, label, body string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(body, n) {
			t.Errorf("%s missing %q", label, n)
		}
	}
}

func m5NotWant(t *testing.T, label, body string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if strings.Contains(body, n) {
			t.Errorf("%s must not contain %q", label, n)
		}
	}
}

// --- Recycle bin: author flow (soft delete -> hidden everywhere -> restore -> purge) ---

func TestM5RecycleBinOwnFlow(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	sqlDB := app.DB()
	owner, _ := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	_ = m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")
	bobClient, bobCSRF := m5MemberClient(t, base, "bob", "BobPass123")
	guest := newClient(t, false)

	liveID := m5Memo(t, app, alice.ID, "alice 未删除的公开笔记 recycle-live", "public")
	pubID := m5Memo(t, app, alice.ID, "alice 的公开笔记 recycle-public", "public")
	privID := m5Memo(t, app, alice.ID, "alice 的私密笔记 recycle-private", "private")
	if _, err := sqlDB.Exec(`UPDATE memos SET pinned = 1 WHERE id = ?`, pubID); err != nil {
		t.Fatal(err)
	}
	imgKey := strings.Repeat("a1", 16)
	if _, err := media.WriteFiles(app.DataDir(), "uploads", imgKey, map[string][]byte{
		"thumb.webp": []byte("t"), "medium.webp": []byte("m"), "full.webp": []byte("f"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertImage(ctx, sqlDB, alice.ID, sql.NullInt64{Int64: pubID, Valid: true},
		"public", imgKey, "image/webp", 100, 100, "#fff", 3, 1, 1); err != nil {
		t.Fatal(err)
	}

	// Non-owner cannot delete someone else's live note.
	if resp, _ := m2JSONPost(t, bobClient, base+"/memo/"+int64Str(liveID)+"/delete", map[string]any{}, bobCSRF); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bob delete alice note = %d, want 403", resp.StatusCode)
	}
	if _, err := store.GetMemoByID(ctx, sqlDB, liveID); err != nil {
		t.Fatal("rejected delete removed the note")
	}

	// Author deletes -> moved to the recycle bin (soft delete).
	resp, data := m2JSONPost(t, aliceClient, base+"/memo/"+int64Str(pubID)+"/delete", map[string]any{}, aliceCSRF)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("author delete = %d %v", resp.StatusCode, data)
	}
	if msg, _ := data["message"].(string); !strings.Contains(msg, "回收站") {
		t.Errorf("delete message = %q, want 回收站 hint", msg)
	}
	if _, err := store.GetMemoByID(ctx, sqlDB, pubID); err == nil {
		t.Fatal("GetMemoByID must exclude trashed memos")
	}
	if _, err := store.GetVisibleMemo(ctx, sqlDB, pubID, alice.ID); err == nil {
		t.Fatal("GetVisibleMemo must exclude trashed memos")
	}
	var delAt sql.NullString
	if err := sqlDB.QueryRow(`SELECT deleted_at FROM memos WHERE id = ?`, pubID).Scan(&delAt); err != nil || !delAt.Valid {
		t.Fatalf("deleted_at = %v err=%v, want a timestamp", delAt, err)
	}

	// Gone from every read surface: detail, home, search, profile, RSS.
	for _, who := range []struct {
		name string
		c    *http.Client
	}{{"alice", aliceClient}, {"owner", owner}, {"guest", guest}} {
		if r, _ := getPage(t, who.c, base+"/m/"+int64Str(pubID)); r.StatusCode != http.StatusNotFound {
			t.Errorf("%s GET /m/<trashed> = %d, want 404", who.name, r.StatusCode)
		}
	}
	marker := `data-note-id="` + int64Str(pubID) + `"`
	for _, tc := range []struct{ label, path string }{
		{"home", "/"}, {"search", "/search?q=recycle"}, {"profile", "/u/alice"},
	} {
		if _, body := getPage(t, guest, base+tc.path); strings.Contains(body, marker) {
			t.Errorf("trashed note card still rendered on %s", tc.label)
		}
	}
	if _, feed := getPage(t, guest, base+"/feed.xml"); strings.Contains(feed, "recycle-public") {
		t.Error("trashed note still present in feed.xml")
	}

	// /recycle requires login.
	if r, _ := getPage(t, guest, base+"/recycle"); r.StatusCode != http.StatusFound || r.Header.Get("Location") != "/login?next=/recycle" {
		t.Fatalf("guest /recycle = %d %q, want 302 /login?next=/recycle", r.StatusCode, r.Header.Get("Location"))
	}

	// Author sees the trashed note with image count + restore/purge buttons.
	r, page := getPage(t, aliceClient, base+"/recycle")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("alice /recycle = %d", r.StatusCode)
	}
	m5Want(t, "alice /recycle", page,
		`data-recycle-id="`+int64Str(pubID)+`"`, `data-recycle-action="restore"`, `data-recycle-action="purge"`,
		"recycle-public", "@alice", "我的笔记", "1 张图片", `id="recycle-action-form"`, `action="/recycle/action"`)
	if !regexp.MustCompile(`剩 [67] 天`).MatchString(page) {
		t.Error("/recycle missing remaining-days hint (want 剩 6/7 天)")
	}
	// Owner's personal recycle bin lists only the owner's own notes.
	if _, opage := getPage(t, owner, base+"/recycle"); strings.Contains(opage, `data-recycle-id="`+int64Str(pubID)+`"`) {
		t.Error("owner /recycle leaked another member's trashed note")
	}

	// CSRF still required; other members can neither restore nor purge.
	if r, _ := postForm(t, bobClient, base+"/recycle/action", url.Values{"action": {"restore"}, "note_id": {int64Str(pubID)}}); r.StatusCode != http.StatusForbidden {
		t.Errorf("recycle action without CSRF = %d, want 403", r.StatusCode)
	}
	if code := m5PostCode(t, bobClient, base+"/recycle/action", url.Values{"_csrf": {bobCSRF}, "action": {"restore"}, "note_id": {int64Str(pubID)}}, "/recycle"); code != "note_trash_missing" {
		t.Errorf("bob restore = %q, want note_trash_missing", code)
	}
	if code := m5PostCode(t, bobClient, base+"/recycle/action", url.Values{"_csrf": {bobCSRF}, "action": {"purge"}, "note_id": {int64Str(pubID)}}, "/recycle"); code != "note_trash_missing" {
		t.Errorf("bob purge = %q, want note_trash_missing", code)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ?`, pubID); n != 1 {
		t.Fatal("non-author purged the note")
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "uploads", imgKey, "full.webp")); err != nil {
		t.Fatalf("non-author purge removed image files: %v", err)
	}
	// Unknown action / invalid id are rejected without side effects.
	for _, bad := range []url.Values{
		{"_csrf": {aliceCSRF}, "action": {"bogus"}, "note_id": {int64Str(pubID)}},
		{"_csrf": {aliceCSRF}, "action": {"restore"}, "note_id": {"0"}},
		{"_csrf": {aliceCSRF}, "action": {"purge"}, "note_id": {"abc"}},
	} {
		if code := m5PostCode(t, aliceClient, base+"/recycle/action", bad, "/recycle"); code != "note_trash_missing" {
			t.Errorf("bad recycle action %v = %q, want note_trash_missing", bad, code)
		}
	}

	// Restore: note comes back with pin + visibility + image intact.
	if code := m5PostCode(t, aliceClient, base+"/recycle/action", url.Values{"_csrf": {aliceCSRF}, "action": {"restore"}, "note_id": {int64Str(pubID)}}, "/recycle"); code != "note_restored" {
		t.Fatalf("restore code = %q, want note_restored", code)
	}
	restored, err := store.GetMemoByID(ctx, sqlDB, pubID)
	if err != nil {
		t.Fatalf("restored memo not readable: %v", err)
	}
	if !restored.Pinned || restored.Visibility != "public" || restored.UserID != alice.ID {
		t.Errorf("restored memo lost state: pinned=%v vis=%q user=%d", restored.Pinned, restored.Visibility, restored.UserID)
	}
	if r, body := getPage(t, guest, base+"/m/"+int64Str(pubID)); r.StatusCode != http.StatusOK || !strings.Contains(body, "recycle-public") {
		t.Fatalf("restored note not visible to guests: %d", r.StatusCode)
	}
	_, page = getPage(t, aliceClient, base+"/recycle?ok=note_restored")
	if strings.Contains(page, `data-recycle-id="`+int64Str(pubID)+`"`) {
		t.Error("restored note still listed in /recycle")
	}
	m5Want(t, "/recycle?ok=note_restored", page, "form-alert--success")

	// Trash again, then purge permanently: rows + image files are removed.
	resp, data = m2JSONPost(t, aliceClient, base+"/memo/"+int64Str(pubID)+"/delete", map[string]any{}, aliceCSRF)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("second delete = %d %v", resp.StatusCode, data)
	}
	if code := m5PostCode(t, aliceClient, base+"/recycle/action", url.Values{"_csrf": {aliceCSRF}, "action": {"purge"}, "note_id": {int64Str(pubID)}}, "/recycle"); code != "note_purged" {
		t.Fatalf("purge code = %q, want note_purged", code)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ?`, pubID); n != 0 {
		t.Errorf("memo rows after purge = %d, want 0", n)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memo_images WHERE base_key = ?`, imgKey); n != 0 {
		t.Errorf("image rows after purge = %d, want 0", n)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "uploads", imgKey)); !os.IsNotExist(err) {
		t.Errorf("image dir still on disk after purge: %v", err)
	}
	if r, _ := getPage(t, aliceClient, base+"/m/"+int64Str(pubID)); r.StatusCode != http.StatusNotFound {
		t.Errorf("purged note still resolves: %d", r.StatusCode)
	}
	if code := m5PostCode(t, aliceClient, base+"/recycle/action", url.Values{"_csrf": {aliceCSRF}, "action": {"purge"}, "note_id": {int64Str(pubID)}}, "/recycle"); code != "note_trash_missing" {
		t.Errorf("second purge = %q, want note_trash_missing", code)
	}
	// Untouched notes (live public / private) are unaffected.
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ?`, liveID); n != 1 {
		t.Error("live note affected by recycle actions")
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ? AND deleted_at IS NULL`, privID); n != 1 {
		t.Error("private note affected by recycle actions")
	}

	// Audit trail.
	logs, _ := store.ListAdminLogs(ctx, sqlDB, 50)
	actions := map[string]bool{}
	for _, l := range logs {
		actions[l.Action] = true
	}
	for _, want := range []string{"note.restore", "note.purge"} {
		if !actions[want] {
			t.Errorf("admin_logs missing %q", want)
		}
	}
}

// --- Recycle bin: owner scope + another member's private note stays private ---

func TestM5RecycleAdminScopeAndOwnerPrivate(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	sqlDB := app.DB()
	owner, ownerCSRF := m4OwnerClient(t, base)
	ownerUser, _ := store.GetUserByUsername(ctx, sqlDB, "owner")
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	_ = m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")
	_, bobCSRF := m5MemberClient(t, base, "bob", "BobPass123")
	guest := newClient(t, false)

	aPub := m5Memo(t, app, alice.ID, "alice 公开回收站笔记 admin-recycle-public", "public")
	aLogin := m5Memo(t, app, alice.ID, "alice 仅登录回收站笔记 admin-recycle-login", "login")
	aPriv := m5Memo(t, app, alice.ID, "alice 私密回收站笔记 admin-recycle-private", "private")
	aPub2 := m5Memo(t, app, alice.ID, "alice 将被后台删除 admin-note-deleted", "public")
	ownerNote := m5Memo(t, app, ownerUser.ID, "站长自己的回收站笔记 admin-recycle-owner", "public")

	// Owner may trash visible notes (public/login) but never another member's private note.
	if err := store.SoftDeleteMemo(ctx, sqlDB, aPriv, ownerUser.ID, true); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("owner soft delete another's private = %v, want ErrNotFound", err)
	}
	if err := store.SoftDeleteMemo(ctx, sqlDB, aPub, ownerUser.ID, true); err != nil {
		t.Fatalf("owner soft delete public: %v", err)
	}
	if err := store.SoftDeleteMemo(ctx, sqlDB, aLogin, ownerUser.ID, true); err != nil {
		t.Fatalf("owner soft delete login: %v", err)
	}
	if err := store.SoftDeleteMemo(ctx, sqlDB, aPriv, alice.ID, false); err != nil {
		t.Fatalf("author soft delete private: %v", err)
	}
	if err := store.SoftDeleteMemo(ctx, sqlDB, ownerNote, ownerUser.ID, true); err != nil {
		t.Fatalf("owner soft delete own: %v", err)
	}
	if err := store.SoftDeleteMemo(ctx, sqlDB, aPub, ownerUser.ID, true); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("soft deleting an already trashed note = %v, want ErrNotFound", err)
	}

	// Owner sees own + other members' public/login trashed notes, never their private one.
	resp, page := getPage(t, owner, base+"/admin/recycle")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner /admin/recycle = %d", resp.StatusCode)
	}
	m5Want(t, "/admin/recycle", page, `href="/admin/recycle"`, "回收站", `action="/admin/recycle/action"`)
	for _, id := range []int64{aPub, aLogin, ownerNote} {
		if !strings.Contains(page, `data-recycle-id="`+int64Str(id)+`"`) {
			t.Errorf("/admin/recycle missing trashed note %d", id)
		}
	}
	if strings.Contains(page, `data-recycle-id="`+int64Str(aPriv)+`"`) || strings.Contains(page, "admin-recycle-private") {
		t.Error("/admin/recycle leaked another member's private note")
	}
	// Backend notes search leaks nothing either.
	if _, notes := getPage(t, owner, base+"/admin/notes?q=admin-recycle-private"); strings.Contains(notes, `data-note-id="`+int64Str(aPriv)+`"`) {
		t.Error("/admin/notes search leaked another member's trashed private note")
	}

	// Members are blocked from every admin recycle endpoint.
	if r, _ := getPage(t, aliceClient, base+"/admin/recycle"); r.StatusCode != http.StatusForbidden {
		t.Errorf("member GET /admin/recycle = %d, want 403", r.StatusCode)
	}
	for _, path := range []string{"/admin/recycle/action", "/admin/notes/action"} {
		r, _ := postForm(t, aliceClient, base+path, url.Values{"_csrf": {aliceCSRF}, "action": {"restore"}, "note_id": {int64Str(aPub)}})
		if r.StatusCode != http.StatusForbidden {
			t.Errorf("member POST %s = %d, want 403", path, r.StatusCode)
		}
	}
	if r, _ := postForm(t, newClient(t, false), base+"/admin/recycle/action", url.Values{"_csrf": {bobCSRF}, "action": {"restore"}, "note_id": {int64Str(aPub)}}); r.StatusCode != http.StatusForbidden {
		t.Errorf("bob POST /admin/recycle/action = %d, want 403", r.StatusCode)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ? AND deleted_at IS NOT NULL`, aPub); n != 1 {
		t.Fatal("non-owner admin recycle request changed the note")
	}

	// Owner restores alice's login-only note through the admin recycle bin:
	// it reappears for members but stays hidden from guests.
	if code := m5PostCode(t, owner, base+"/admin/recycle/action", url.Values{"_csrf": {ownerCSRF}, "action": {"restore"}, "note_id": {int64Str(aLogin)}}, "/admin/recycle"); code != "note_restored" {
		t.Fatalf("admin restore = %q, want note_restored", code)
	}
	if r, _ := getPage(t, guest, base+"/m/"+int64Str(aLogin)); r.StatusCode != http.StatusNotFound {
		t.Errorf("restored login-only note visible to guest: %d", r.StatusCode)
	}
	if r, body := getPage(t, aliceClient, base+"/m/"+int64Str(aLogin)); r.StatusCode != http.StatusOK || !strings.Contains(body, "admin-recycle-login") {
		t.Errorf("restored login-only note not visible to author: %d", r.StatusCode)
	}

	// Owner permanently deletes alice's public trashed note.
	if code := m5PostCode(t, owner, base+"/admin/recycle/action", url.Values{"_csrf": {ownerCSRF}, "action": {"purge"}, "note_id": {int64Str(aPub)}}, "/admin/recycle"); code != "note_purged" {
		t.Fatalf("admin purge = %q, want note_purged", code)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ?`, aPub); n != 0 {
		t.Errorf("admin-purged memo rows = %d, want 0", n)
	}

	// Owner can neither restore nor purge another member's private trashed note.
	for _, act := range []string{"restore", "purge"} {
		code := m5PostCode(t, owner, base+"/admin/recycle/action", url.Values{"_csrf": {ownerCSRF}, "action": {act}, "note_id": {int64Str(aPriv)}}, "/admin/recycle")
		if code != "note_trash_missing" {
			t.Errorf("owner %s another's private trashed note = %q, want note_trash_missing", act, code)
		}
	}
	var privDel sql.NullString
	if err := sqlDB.QueryRow(`SELECT deleted_at FROM memos WHERE id = ?`, aPriv).Scan(&privDel); err != nil || !privDel.Valid {
		t.Fatalf("owner removed another member's private trashed note: %v valid=%v", err, privDel.Valid)
	}

	// Alice's own recycle bin lists her private note but not the owner's note.
	_, apage := getPage(t, aliceClient, base+"/recycle")
	if !strings.Contains(apage, `data-recycle-id="`+int64Str(aPriv)+`"`) {
		t.Error("alice /recycle missing her own private note")
	}
	if strings.Contains(apage, `data-recycle-id="`+int64Str(ownerNote)+`"`) {
		t.Error("alice /recycle leaked the owner's note")
	}
	// Alice cannot restore or purge the owner's trashed note via her own scope.
	for _, act := range []string{"restore", "purge"} {
		code := m5PostCode(t, aliceClient, base+"/recycle/action", url.Values{"_csrf": {aliceCSRF}, "action": {act}, "note_id": {int64Str(ownerNote)}}, "/recycle")
		if code != "note_trash_missing" {
			t.Errorf("alice %s owner's trashed note = %q, want note_trash_missing", act, code)
		}
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ? AND deleted_at IS NOT NULL`, ownerNote); n != 1 {
		t.Error("owner's trashed note changed by alice")
	}

	// Owner deletes a live public note via content management: it moves to the
	// recycle bin, is logged, and shows up in /admin/recycle.
	if code := m5PostCode(t, owner, base+"/admin/notes/action", url.Values{"_csrf": {ownerCSRF}, "action": {"delete"}, "note_id": {int64Str(aPub2)}}, "/admin/notes"); code != "note_deleted" {
		t.Fatalf("admin notes delete = %q, want note_deleted", code)
	}
	if _, page := getPage(t, owner, base+"/admin/recycle"); !strings.Contains(page, `data-recycle-id="`+int64Str(aPub2)+`"`) {
		t.Error("/admin/recycle missing note deleted through content management")
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ? AND deleted_at IS NOT NULL`, aPub2); n != 1 {
		t.Error("admin notes delete should soft delete into the recycle bin")
	}

	// Alice purges her own private note.
	if code := m5PostCode(t, aliceClient, base+"/recycle/action", url.Values{"_csrf": {aliceCSRF}, "action": {"purge"}, "note_id": {int64Str(aPriv)}}, "/recycle"); code != "note_purged" {
		t.Fatalf("alice purge own private = %q, want note_purged", code)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ?`, aPriv); n != 0 {
		t.Error("author purge left the private note row behind")
	}

	// Owner restores their own note through the admin endpoint too.
	if code := m5PostCode(t, owner, base+"/admin/recycle/action", url.Values{"_csrf": {ownerCSRF}, "action": {"restore"}, "note_id": {int64Str(ownerNote)}}, "/admin/recycle"); code != "note_restored" {
		t.Errorf("owner restore own note = %q, want note_restored", code)
	}

	logs, _ := store.ListAdminLogs(ctx, sqlDB, 80)
	actions := map[string]bool{}
	for _, l := range logs {
		actions[l.Action] = true
	}
	for _, want := range []string{"note.delete", "note.restore", "note.purge"} {
		if !actions[want] {
			t.Errorf("admin_logs missing %q", want)
		}
	}
}

// --- Recycle bin: 7-day automatic expiry + daily maintenance ---

func TestM5RecycleExpiryAndDailyMaintenance(t *testing.T) {
	app, _ := m2InstalledApp(t)
	ctx := context.Background()
	sqlDB := app.DB()
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")

	oldID := m5Memo(t, app, alice.ID, "过期回收站笔记 old-trash", "public")
	freshID := m5Memo(t, app, alice.ID, "新回收站笔记 fresh-trash", "public")
	imgKey := strings.Repeat("c3", 16)
	if _, err := media.WriteFiles(app.DataDir(), "uploads", imgKey, map[string][]byte{
		"thumb.webp": []byte("t"), "medium.webp": []byte("m"), "full.webp": []byte("f"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertImage(ctx, sqlDB, alice.ID, sql.NullInt64{Int64: oldID, Valid: true},
		"public", imgKey, "image/webp", 100, 100, "#fff", 3, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.SoftDeleteMemo(ctx, sqlDB, oldID, alice.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := store.SoftDeleteMemo(ctx, sqlDB, freshID, alice.ID, false); err != nil {
		t.Fatal(err)
	}
	// Backdate the first note beyond the 7-day retention window.
	if _, err := sqlDB.Exec(`UPDATE memos SET deleted_at = ? WHERE id = ?`,
		jdb.FormatTime(time.Now().Add(-8*24*time.Hour)), oldID); err != nil {
		t.Fatal(err)
	}

	app.cleanupExpiredTrash(time.Now())

	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ?`, oldID); n != 0 {
		t.Errorf("expired trashed memo rows = %d, want 0", n)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memo_images WHERE memo_id = ?`, oldID); n != 0 {
		t.Errorf("expired trashed image rows = %d, want 0", n)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "uploads", imgKey)); !os.IsNotExist(err) {
		t.Errorf("expired image dir still on disk: %v", err)
	}
	var freshDel sql.NullString
	if err := sqlDB.QueryRow(`SELECT deleted_at FROM memos WHERE id = ?`, freshID).Scan(&freshDel); err != nil || !freshDel.Valid {
		t.Errorf("fresh trashed memo removed too early: %v valid=%v", err, freshDel.Valid)
	}

	// Once the fresh note is older than 7 days it is purged by the next pass.
	if _, err := sqlDB.Exec(`UPDATE memos SET deleted_at = ? WHERE id = ?`,
		jdb.FormatTime(time.Now().Add(-7*24*time.Hour-time.Minute)), freshID); err != nil {
		t.Fatal(err)
	}
	app.cleanupExpiredTrash(time.Now())
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE id = ?`, freshID); n != 0 {
		t.Errorf("fresh trashed memo rows after expiry = %d, want 0", n)
	}

	// The single daily maintenance entry point runs all passes safely.
	app.runDailyMaintenance(time.Now())
}

// --- Cookie-less PV/UV statistics + admin dashboard visit card ---

func TestM5VisitStatsNoCookiesAndDashboard(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	sqlDB := app.DB()
	now := time.Now()
	today := now.In(app.loc).Format("2006-01-02")

	daily := func() (pv, uv int) {
		err := sqlDB.QueryRow(`SELECT pv, uv FROM stats_daily WHERE date = ?`, today).Scan(&pv, &uv)
		if err != nil {
			return 0, 0
		}
		return pv, uv
	}
	if pv, uv := daily(); pv != 0 || uv != 0 {
		t.Fatalf("fresh install already has stats %d/%d", pv, uv)
	}

	// Same IP + same UA twice -> 2 PV, 1 UV.
	clientA := newClient(t, false)
	for i := 0; i < 2; i++ {
		if r, _ := m5GetUA(t, clientA, base+"/", "m5-ua-a", nil); r.StatusCode != http.StatusOK {
			t.Fatalf("GET / = %d", r.StatusCode)
		}
	}
	if pv, uv := daily(); pv != 2 || uv != 1 {
		t.Fatalf("after 2 views by UA-A = %d PV / %d UV, want 2/1", pv, uv)
	}
	// Different UA (even from the same IP, fresh cookies) -> 2 more PV, +1 UV.
	clientB := newClient(t, false)
	for i := 0; i < 2; i++ {
		m5GetUA(t, clientB, base+"/", "m5-ua-b", nil)
	}
	if pv, uv := daily(); pv != 4 || uv != 2 {
		t.Fatalf("after 2 views by UA-B = %d PV / %d UV, want 4/2", pv, uv)
	}

	// Skipped endpoints, prefetch hints, errors and non-GET requests never count.
	for _, s := range []struct {
		path string
		hdr  map[string]string
	}{
		{"/manifest.webmanifest", nil},
		{"/sw.js", nil},
		{"/__health", nil},
		{"/feed.xml", nil},
		{"/assets/css/app.css", nil},
		{"/favicon.svg", nil},
		{"/", map[string]string{"Purpose": "prefetch"}},
		{"/", map[string]string{"Sec-Purpose": "prefetch;prerender"}},
	} {
		m5GetUA(t, newClient(t, false), base+s.path, "m5-ua-c", s.hdr)
	}
	if r, _ := m5GetUA(t, clientA, base+"/definitely-missing", "m5-ua-a", nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("missing page = %d, want 404", r.StatusCode)
	}
	if r, _ := m5GetUA(t, clientA, base+"/m/987654321", "m5-ua-a", nil); r.StatusCode != http.StatusNotFound {
		t.Fatalf("missing note = %d, want 404", r.StatusCode)
	}
	if r, _ := postForm(t, clientA, base+"/api/preview", url.Values{"markdown": {"**x**"}}); r.StatusCode == http.StatusOK {
		t.Fatal("guest preview unexpectedly succeeded; test wants a non-counted POST")
	}
	if pv, uv := daily(); pv != 4 || uv != 2 {
		t.Fatalf("skipped/error/non-GET requests were counted: %d PV / %d UV, want 4/2", pv, uv)
	}

	// Privacy: the stats tables hold no raw IP / user agent, only a daily
	// salted 64-hex hash; guests never get a session row.
	tableCols := func(table string) []string {
		rows, err := sqlDB.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			t.Fatalf("pragma %s: %v", table, err)
		}
		defer rows.Close()
		var cols []string
		for rows.Next() {
			var cid, notNull, pk int
			var name, ctype string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
				t.Fatal(err)
			}
			cols = append(cols, name)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("pragma %s rows: %v", table, err)
		}
		return cols
	}
	if cols := strings.Join(tableCols("stats_daily"), ","); cols != "date,pv,uv" {
		t.Errorf("stats_daily columns = %s, want date,pv,uv", cols)
	}
	if cols := strings.Join(tableCols("stats_uv_hashes"), ","); cols != "date,hash" {
		t.Errorf("stats_uv_hashes columns = %s, want date,hash", cols)
	}
	hashRe := regexp.MustCompile(`^[0-9a-f]{64}$`)
	hashes := map[string]bool{}
	hrows, err := sqlDB.Query(`SELECT date, hash FROM stats_uv_hashes`)
	if err != nil {
		t.Fatal(err)
	}
	for hrows.Next() {
		var d, h string
		if err := hrows.Scan(&d, &h); err != nil {
			t.Fatal(err)
		}
		if d != today {
			t.Errorf("uv hash row date = %q, want %q", d, today)
		}
		if !hashRe.MatchString(h) {
			t.Errorf("uv hash %q is not 64 hex chars", h)
		}
		if strings.Contains(h, "127.0.0.1") || strings.Contains(strings.ToLower(h), "m5-ua") {
			t.Errorf("uv hash leaks raw IP/UA: %q", h)
		}
		hashes[h] = true
	}
	if err := hrows.Err(); err != nil {
		t.Fatal(err)
	}
	defer hrows.Close()
	if len(hashes) != 2 {
		t.Errorf("stats_uv_hashes rows = %d, want 2", len(hashes))
	}
	// The stored values are exactly the daily-salted HMAC of IP+UA (not raw IP/UA).
	if want := app.uvHash(today, "127.0.0.1", "m5-ua-a"); !hashes[want] {
		t.Errorf("UA-A hash %s not among stored hashes", want)
	}
	if want := app.uvHash(today, "127.0.0.1", "m5-ua-b"); !hashes[want] {
		t.Errorf("UA-B hash %s not among stored hashes", want)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM sessions`); n != 0 {
		t.Errorf("anonymous page views created %d session rows", n)
	}

	// Owner signs in (GET /login + GET / add two views with the default Go UA
	// -> 6 PV / 3 UV) and the dashboard shows today's numbers + 7 day rows.
	owner, _ := m4OwnerClient(t, base)
	prePV, preUV := daily()
	if prePV != 6 || preUV != 3 {
		t.Fatalf("stats before dashboard = %d PV / %d UV, want 6/3", prePV, preUV)
	}
	resp, dash := getPage(t, owner, base+"/admin")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin = %d", resp.StatusCode)
	}
	m5Want(t, "dashboard", dash,
		"今日 PV", "今日 UV", "无 Cookie 页面访问量", "每日盐哈希 IP", "UA 去重",
		"访问统计（近 7 天）", "无 Cookie · 每日盐哈希 IP+UA，不保存原始 IP · 保留 90 天",
		`href="/admin/recycle"`, "管理回收站",
		"近 1 天累计 PV 6 · UV 3 · 成功登录累计 1 次 · 当前有效会话 1 · 回收站 0 条",
	)
	if n := strings.Count(dash, "data-visit-row"); n != 7 {
		t.Errorf("dashboard renders %d visit rows, want 7", n)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM sessions`); n != 1 {
		t.Errorf("owner login sessions = %d, want 1", n)
	}
	// Owner's login + CSRF page loads use Go's default UA -> a third daily hash.
	if n := m5Count(t, app, `SELECT COUNT(*) FROM stats_uv_hashes WHERE date = ?`, today); n != 3 {
		t.Errorf("today's UV hash rows before prune = %d, want 3", n)
	}

	// Retention: daily totals kept 90 days, UV hashes only for today.
	day := func(off int) string { return now.In(app.loc).AddDate(0, 0, off).Format("2006-01-02") }
	oldDate, keepDate, yday := day(-100), day(-30), day(-1)
	for _, d := range []string{oldDate, keepDate, yday} {
		if _, err := store.RecordPageView(ctx, sqlDB, d, "prune-hash-"+d); err != nil {
			t.Fatalf("seed stats %s: %v", d, err)
		}
	}
	app.pruneVisitStats(time.Now())
	if n := m5Count(t, app, `SELECT COUNT(*) FROM stats_daily WHERE date = ?`, oldDate); n != 0 {
		t.Error("stats older than 90 days were not pruned")
	}
	for _, d := range []string{keepDate, yday, today} {
		if n := m5Count(t, app, `SELECT COUNT(*) FROM stats_daily WHERE date = ?`, d); n != 1 {
			t.Errorf("stats_daily row for %s = %d, want 1 (kept)", d, n)
		}
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM stats_uv_hashes WHERE date <> ?`, today); n != 0 {
		t.Errorf("previous-day UV hash rows = %d, want 0", n)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM stats_uv_hashes WHERE date = ?`, today); n != 3 {
		t.Errorf("today's UV hash rows = %d, want 3", n)
	}
	// Daily maintenance runs the prune pass without breaking today's data.
	app.runDailyMaintenance(time.Now())
	if n := m5Count(t, app, `SELECT COUNT(*) FROM stats_daily WHERE date = ?`, today); n != 1 {
		t.Error("runDailyMaintenance pruned today's stats")
	}
}

// --- PWA: manifest + static-only service worker ---

func TestM5PWAManifestAndServiceWorker(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	guest := newClient(t, false)

	type manifestIcon struct {
		Src     string `json:"src"`
		Sizes   string `json:"sizes"`
		Type    string `json:"type"`
		Purpose string `json:"purpose"`
	}
	type manifest struct {
		Name            string         `json:"name"`
		ShortName       string         `json:"short_name"`
		Description     string         `json:"description"`
		Lang            string         `json:"lang"`
		StartURL        string         `json:"start_url"`
		Scope           string         `json:"scope"`
		Display         string         `json:"display"`
		BackgroundColor string         `json:"background_color"`
		ThemeColor      string         `json:"theme_color"`
		Icons           []manifestIcon `json:"icons"`
	}
	fetchManifest := func() (manifest, *http.Response, string) {
		t.Helper()
		resp, body := m5GetUA(t, guest, base+"/manifest.webmanifest", "", nil)
		var m manifest
		if err := json.Unmarshal([]byte(body), &m); err != nil {
			t.Fatalf("manifest JSON: %v (%s)", err, body)
		}
		return m, resp, body
	}

	man, resp, body := fetchManifest()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /manifest.webmanifest = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/manifest+json") {
		t.Errorf("manifest Content-Type = %q, want application/manifest+json", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("manifest Cache-Control = %q, want no-cache", cc)
	}
	st := app.Settings()
	if man.Name != st["site_title"] || man.Name == "" {
		t.Errorf("manifest name = %q, want %q", man.Name, st["site_title"])
	}
	if man.Lang != "zh-CN" || man.StartURL != "/" || man.Scope != "/" || man.Display != "standalone" {
		t.Errorf("manifest identity fields = %+v", man)
	}
	if man.BackgroundColor != "#fff7fd" {
		t.Errorf("manifest background_color = %q", man.BackgroundColor)
	}
	if want := strings.ToLower(st["default_seed_color"]); man.ThemeColor != want {
		t.Errorf("manifest theme_color = %q, want %q", man.ThemeColor, want)
	}
	if rc := len([]rune(man.ShortName)); rc == 0 || rc > 12 {
		t.Errorf("manifest short_name %q rune length = %d, want 1-12", man.ShortName, rc)
	}
	if len(man.Icons) != 2 {
		t.Fatalf("manifest icons = %d, want 2", len(man.Icons))
	}
	for i, ic := range man.Icons {
		if !strings.HasPrefix(ic.Src, "/assets/favicon.svg?v=") {
			t.Errorf("icon[%d].src = %q, want hashed /assets/favicon.svg", i, ic.Src)
		}
		if ic.Sizes != "any" || ic.Type != "image/svg+xml" {
			t.Errorf("icon[%d] = %+v", i, ic)
		}
	}
	if man.Icons[0].Purpose != "any" || man.Icons[1].Purpose != "maskable" {
		t.Errorf("icon purposes = %q/%q, want any/maskable", man.Icons[0].Purpose, man.Icons[1].Purpose)
	}
	m5NotWant(t, "manifest", body, "<script", "javascript:")

	// Manifest reflects live settings; long titles are cut to 12 runes and an
	// invalid seed color falls back to the default Jotty seed.
	longTitle := "一二三四五六七八九十甲乙丙丁"
	if err := store.SaveSettings(ctx, app.DB(), map[string]string{
		"site_title": longTitle, "site_subtitle": "副标题", "default_seed_color": "#1122AA",
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.reloadSettings(ctx); err != nil {
		t.Fatal(err)
	}
	man, _, _ = fetchManifest()
	if man.Name != longTitle {
		t.Errorf("manifest name after save = %q, want %q", man.Name, longTitle)
	}
	if want := string([]rune(longTitle)[:12]); man.ShortName != want {
		t.Errorf("manifest short_name = %q, want %q", man.ShortName, want)
	}
	if man.Description != "副标题" {
		t.Errorf("manifest description = %q, want 副标题", man.Description)
	}
	if man.ThemeColor != "#1122aa" {
		t.Errorf("manifest theme_color = %q, want lowercased #1122aa", man.ThemeColor)
	}
	if err := store.SaveSettings(ctx, app.DB(), map[string]string{"default_seed_color": "not-a-color"}); err != nil {
		t.Fatal(err)
	}
	if err := app.reloadSettings(ctx); err != nil {
		t.Fatal(err)
	}
	man, _, _ = fetchManifest()
	if man.ThemeColor != "#6750a4" {
		t.Errorf("invalid theme color fallback = %q, want #6750a4", man.ThemeColor)
	}
	for _, tc := range []struct {
		in   string
		want bool
	}{{"#1122aa", true}, {"#1122AA", false}, {"1122aa", false}, {"#12345", false}, {"#12345g", false}, {"#1234567", false}} {
		if got := isHexColor(tc.in); got != tc.want {
			t.Errorf("isHexColor(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	// Service worker: secret-free static script, root scope, never cached by HTTP.
	resp, sw := m5GetUA(t, guest, base+"/sw.js", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /sw.js = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("/sw.js Content-Type = %q", ct)
	}
	if v := resp.Header.Get("Service-Worker-Allowed"); v != "/" {
		t.Errorf("Service-Worker-Allowed = %q, want /", v)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("/sw.js Cache-Control = %q, want no-cache", cc)
	}
	if sw != string(web.ServiceWorker()) {
		t.Error("/sw.js body differs from the embedded worker script")
	}
	m5Want(t, "sw.js", sw, "skipWaiting", "clients.claim", "caches.open(CACHE)",
		"req.method !== 'GET'", "url.origin !== self.location.origin", "url.pathname.startsWith('/assets/')")
	// Scope of caching is /assets/ only: the fetch handler bails out for
	// everything else (HTML, API, admin, media, manifest, non-GET).
	fetchAt := strings.Index(sw, "self.addEventListener('fetch'")
	if fetchAt < 0 {
		t.Fatal("sw.js has no fetch handler")
	}
	fetchPart := sw[fetchAt:]
	m5Want(t, "sw.js fetch handler", fetchPart,
		"req.method !== 'GET'", "url.origin !== self.location.origin",
		"url.pathname.startsWith('/assets/')", "cache.match(req)", "resp.ok && resp.type === 'basic'")
	m5NotWant(t, "sw.js fetch handler", fetchPart, "text/html", "navigate", "/api/", "/admin", "/media/", "manifest", "index.html")
}

// --- Personal API tokens + POST /api/v1/memos ---

func TestM5APITokensLifecycle(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	sqlDB := app.DB()
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	bob := m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")
	bobClient, bobCSRF := m5MemberClient(t, base, "bob", "BobPass123")
	guest := newClient(t, false)
	api := &http.Client{Timeout: 10 * time.Second} // no cookie jar at all
	apiURL := base + "/api/v1/memos"

	// Settings page: real token section, no M5 placeholder.
	resp, page := getPage(t, aliceClient, base+"/settings")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /settings = %d", resp.StatusCode)
	}
	m5Want(t, "settings", page,
		`id="set-tokens"`, `action="/settings/tokens"`, `name="name"`, `maxlength="40"`,
		`href="/recycle"`, "还没有创建过 API 令牌")
	m5NotWant(t, "settings", page, "M5 开放", "敬请期待", "soon-badge")

	// CSRF protected.
	if r, _ := postForm(t, aliceClient, base+"/settings/tokens", url.Values{"name": {"无令牌"}}); r.StatusCode != http.StatusForbidden {
		t.Errorf("token create without CSRF = %d, want 403", r.StatusCode)
	}
	// Invalid names: empty, whitespace, zero-width, control chars, > 40 runes.
	for _, bad := range []string{"", "   ", "带\u200b零宽", "控制\x07字符", strings.Repeat("长", 41)} {
		if code := m5PostCode(t, aliceClient, base+"/settings/tokens", url.Values{"_csrf": {aliceCSRF}, "name": {bad}}, "/settings"); code != "token_name_invalid" {
			t.Errorf("token name %q = %q, want token_name_invalid", bad, code)
		}
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ?`, alice.ID); n != 0 {
		t.Fatalf("invalid names created %d tokens", n)
	}

	// Valid create: plaintext revealed exactly once on the next render.
	name := "手机快捷指令"
	if code := m5PostCode(t, aliceClient, base+"/settings/tokens", url.Values{"_csrf": {aliceCSRF}, "name": {name}}, "/settings"); code != "token_created" {
		t.Fatalf("create token code = %q, want token_created", code)
	}
	_, page = getPage(t, aliceClient, base+"/settings")
	m := m5NewTokenRe.FindStringSubmatch(page)
	if len(m) < 2 {
		t.Fatal("settings page did not reveal the one-time plaintext token")
	}
	token := strings.TrimSpace(m[1])
	if !strings.HasPrefix(token, apiTokenPrefix) || len(token) != len(apiTokenPrefix)+43 {
		t.Fatalf("token format = %q (len %d), want %s + 43 base64url chars", token, len(token), apiTokenPrefix)
	}
	m5Want(t, "token reveal", page,
		`data-copy-token="`+token+`"`, `data-token-name="`+name+`"`, "只显示这一次")

	// Only the SHA-256 hash + short prefix are persisted; plaintext is nowhere.
	var tokID int64
	var prefix, hash string
	if err := sqlDB.QueryRow(`SELECT id, token_prefix, token_hash FROM api_tokens WHERE user_id = ? AND name = ?`, alice.ID, name).
		Scan(&tokID, &prefix, &hash); err != nil {
		t.Fatalf("api_tokens row: %v", err)
	}
	if hash != auth.HashToken(token) || hash == token || len(hash) != 64 {
		t.Errorf("token_hash is not the sha256 of the plaintext (len %d)", len(hash))
	}
	if prefix != token[:len(apiTokenPrefix)+8] || strings.HasSuffix(prefix, "…") {
		t.Errorf("token_prefix = %q, want %q", prefix, token[:len(apiTokenPrefix)+8])
	}
	if len(prefix) >= len(token) {
		t.Error("prefix exposes the whole token")
	}
	rows, err := sqlDB.Query(`SELECT COALESCE(name,'') || '|' || COALESCE(token_prefix,'') || '|' || token_hash || '|' || COALESCE(last_used_at,'') || '|' || COALESCE(revoked_at,'') FROM api_tokens`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(row, token) {
			t.Error("plaintext token stored in api_tokens")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	// A refresh never reveals the plaintext again; only the prefix row remains.
	_, page = getPage(t, aliceClient, base+"/settings")
	m5NotWant(t, "settings after reveal", page, token, "data-new-token")
	m5Want(t, "settings after reveal", page,
		`data-token-id="`+int64Str(tokID)+`"`, prefix+"…", "有效", "从未使用",
		`data-token-revoke="`+int64Str(tokID)+`"`, name, `id="token-revoke-form"`, "/settings/tokens/")

	// Missing / wrong credentials -> 401 JSON with a Bearer challenge.
	r1, j1 := m5APIRequest(t, api, http.MethodPost, apiURL, "", `{"content":"x"}`)
	if r1.StatusCode != http.StatusUnauthorized || j1["ok"] != false || j1["error"] != "unauthorized" {
		t.Errorf("no token = %d %v, want 401 unauthorized", r1.StatusCode, j1)
	}
	if wa := r1.Header.Get("WWW-Authenticate"); !strings.Contains(wa, "Bearer") {
		t.Errorf("WWW-Authenticate = %q, want Bearer challenge", wa)
	}
	for _, bad := range []string{"jotty_pat_wrongwrongwrongwrong", token + "x", strings.ToUpper(token)} {
		r, j := m5APIRequest(t, api, http.MethodPost, apiURL, bad, `{"content":"x"}`)
		if r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
			t.Errorf("bad token %.12q = %d %v, want 401 unauthorized", bad, r.StatusCode, j)
		}
	}

	// Valid token, no cookies, no CSRF header -> 201 and the memo is live.
	r, j := m5APIRequest(t, api, http.MethodPost, apiURL, token, `{"content":"通过 API 发布的公开笔记 api-memo-public #api","visibility":"public"}`)
	if r.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Fatalf("API create = %d %v, want 201 ok", r.StatusCode, j)
	}
	if j["visibility"] != "public" {
		t.Errorf("API create visibility = %v, want public", j["visibility"])
	}
	apiMemoID := int64(j["id"].(float64))
	if author, _ := j["author"].(map[string]any); author["username"] != "alice" {
		t.Errorf("API create author = %v, want alice", j["author"])
	}
	if len(r.Header.Values("Set-Cookie")) != 0 {
		t.Errorf("API token request minted cookies: %v", r.Header.Values("Set-Cookie"))
	}
	memo, err := store.GetMemoByID(ctx, sqlDB, apiMemoID)
	if err != nil || memo.UserID != alice.ID || memo.Visibility != "public" || !strings.Contains(memo.Content, "api-memo-public") {
		t.Fatalf("API-created memo = %+v err=%v", memo, err)
	}
	if r, body := getPage(t, guest, base+"/m/"+int64Str(apiMemoID)); r.StatusCode != http.StatusOK || !strings.Contains(body, "api-memo-public") {
		t.Errorf("API memo not visible to guest: %d", r.StatusCode)
	}
	var lastUsed sql.NullString
	if err := sqlDB.QueryRow(`SELECT last_used_at FROM api_tokens WHERE id = ?`, tokID).Scan(&lastUsed); err != nil || !lastUsed.Valid {
		t.Errorf("last_used_at = %v err=%v, want a timestamp after API use", lastUsed, err)
	}

	// Default visibility is public; private/login scopes follow visibleTo.
	r, j = m5APIRequest(t, api, http.MethodPost, apiURL, token, `{"content":"默认可见性 api-memo-default"}`)
	if r.StatusCode != http.StatusCreated || j["visibility"] != "public" {
		t.Errorf("default visibility = %d %v, want 201 public", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodPost, apiURL, token, `{"content":"私密 API 笔记 api-memo-private","visibility":"private"}`)
	if r.StatusCode != http.StatusCreated || j["visibility"] != "private" {
		t.Fatalf("private API memo = %d %v", r.StatusCode, j)
	}
	privAPI := int64(j["id"].(float64))
	if r, _ := getPage(t, guest, base+"/m/"+int64Str(privAPI)); r.StatusCode != http.StatusNotFound {
		t.Errorf("guest can read API private memo: %d", r.StatusCode)
	}
	if r, body := getPage(t, aliceClient, base+"/m/"+int64Str(privAPI)); r.StatusCode != http.StatusOK || !strings.Contains(body, "api-memo-private") {
		t.Errorf("author cannot read API private memo: %d", r.StatusCode)
	}
	r, j = m5APIRequest(t, api, http.MethodPost, apiURL, token, `{"content":"仅登录 API 笔记 api-memo-login","visibility":"login"}`)
	if r.StatusCode != http.StatusCreated || j["visibility"] != "login" {
		t.Fatalf("login API memo = %d %v", r.StatusCode, j)
	}
	loginAPI := int64(j["id"].(float64))
	if r, _ := getPage(t, guest, base+"/m/"+int64Str(loginAPI)); r.StatusCode != http.StatusNotFound {
		t.Errorf("guest can read API login-only memo: %d", r.StatusCode)
	}
	if r, _ := getPage(t, bobClient, base+"/m/"+int64Str(loginAPI)); r.StatusCode != http.StatusOK {
		t.Errorf("member cannot read API login-only memo: %d", r.StatusCode)
	}

	// Validation failures: 4xx JSON errors, never a stored memo.
	for _, tc := range []struct {
		label  string
		body   string
		status int
		code   string
	}{
		{"invalid visibility", `{"content":"x","visibility":"friends"}`, 400, "invalid_visibility"},
		{"empty content", `{"content":"   "}`, 400, "invalid_content"},
		{"too long", `{"content":"` + strings.Repeat("字", 10001) + `"}`, 413, "content_too_long"},
		{"malformed JSON", `{`, 400, "bad_request"},
		{"too many images", `{"content":"x","imageKeys":["a","b","c","d","e"]}`, 400, "invalid_images"},
		{"bad image key", `{"content":"x","imageKeys":["../etc/passwd"]}`, 400, "invalid_images"},
		{"unknown image key", `{"content":"未知图片不应建笔记 api-unknown-img","imageKeys":["` + strings.Repeat("f", 32) + `"]}`, 400, "invalid_images"},
	} {
		r, j := m5APIRequest(t, api, http.MethodPost, apiURL, token, tc.body)
		if r.StatusCode != tc.status || j["ok"] != false || j["error"] != tc.code {
			t.Errorf("%s = %d %v, want %d error=%s", tc.label, r.StatusCode, j, tc.status, tc.code)
		}
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE content LIKE '%api-unknown-img%'`); n != 0 {
		t.Error("memo persisted even though image binding failed")
	}

	// Image binding: a pending image uploaded under public visibility is moved
	// to private_uploads when bound to a private API memo (disk stays in sync).
	status, up := m3Upload(t, aliceClient, base, aliceCSRF, "images", map[string][]byte{
		"api.png": m3PNG(t, 64, 64, color.RGBA{50, 120, 200, 255}),
	}, "public")
	if status != 200 || up["ok"] != true {
		t.Fatalf("upload for API = %d %v", status, up)
	}
	imgKey := up["images"].([]any)[0].(map[string]any)["key"].(string)
	r, j = m5APIRequest(t, api, http.MethodPost, apiURL, token,
		`{"content":"API 带图笔记 api-memo-image","visibility":"private","imageKeys":["`+imgKey+`"]}`)
	if r.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Fatalf("API image memo = %d %v", r.StatusCode, j)
	}
	imgMemo := int64(j["id"].(float64))
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memo_images WHERE base_key = ? AND memo_id = ? AND user_id = ? AND storage_scope = 'private'`,
		imgKey, imgMemo, alice.ID); n != 1 {
		t.Errorf("image not bound to API memo with private scope (rows=%d)", n)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "private_uploads", imgKey, "full.webp")); err != nil {
		t.Errorf("mismatched-visibility image was not moved to private_uploads: %v", err)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "uploads", imgKey)); !os.IsNotExist(err) {
		t.Errorf("image still present in public uploads dir: %v", err)
	}
	// Purge through the recycle bin removes the private image files as well.
	if resp, data := m2JSONPost(t, aliceClient, base+"/memo/"+int64Str(imgMemo)+"/delete", map[string]any{}, aliceCSRF); resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("delete image memo = %d %v", resp.StatusCode, data)
	}
	if code := m5PostCode(t, aliceClient, base+"/recycle/action", url.Values{"_csrf": {aliceCSRF}, "action": {"purge"}, "note_id": {int64Str(imgMemo)}}, "/recycle"); code != "note_purged" {
		t.Fatalf("purge image memo = %q", code)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "private_uploads", imgKey)); !os.IsNotExist(err) {
		t.Errorf("purged private image dir still on disk: %v", err)
	}

	// Same-session cookie without a Bearer header never authenticates the API:
	// /api/v1/* ignores cookie auth (and CSRF), so the request is 401 and no
	// memo is created from the cookie alone.
	if r, j := m5APIRequest(t, aliceClient, http.MethodPost, apiURL, "", `{"content":"cookie without csrf"}`); r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
		t.Errorf("cookie-only POST /api/v1/memos = %d %v, want 401 unauthorized", r.StatusCode, j)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE content LIKE '%cookie without csrf%'`); n != 0 {
		t.Error("cookie-only API request created a memo")
	}
	// Bearer requests work even when the client also carries a session cookie.
	if r, j := m5APIRequest(t, aliceClient, http.MethodPost, apiURL, token, `{"content":"带 Cookie 的 Bearer 请求 api-memo-bearer"}`); r.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Errorf("Bearer + cookie POST = %d %v, want 201", r.StatusCode, j)
	}
	// Settings now shows the token as recently used.
	_, page = getPage(t, aliceClient, base+"/settings")
	m5NotWant(t, "settings after use", page, "从未使用")

	// Rate limit: 60 requests/hour per token -> 429 + Retry-After.
	rlKey := "apitoken:" + strconv.FormatInt(tokID, 10)
	filled := 0
	for {
		ok, _, _, err := store.HitRateLimit(ctx, sqlDB, rlKey, time.Hour, apiTokenMaxHour, time.Now())
		if err != nil {
			t.Fatalf("prefill rate limit: %v", err)
		}
		if !ok {
			break
		}
		filled++
		if filled > apiTokenMaxHour {
			t.Fatal("rate limit with key apitoken:<id> never triggers")
		}
	}
	r, j = m5APIRequest(t, api, http.MethodPost, apiURL, token, `{"content":"超出频率限制 api-rate-limited"}`)
	if r.StatusCode != http.StatusTooManyRequests || j["error"] != "rate_limited" {
		t.Fatalf("rate limited request = %d %v, want 429 rate_limited", r.StatusCode, j)
	}
	if ra := r.Header.Get("Retry-After"); ra == "" {
		t.Error("429 response missing Retry-After")
	} else if secs, err := strconv.Atoi(ra); err != nil || secs <= 0 {
		t.Errorf("Retry-After = %q, want positive seconds", ra)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos WHERE content LIKE '%api-rate-limited%'`); n != 0 {
		t.Error("rate-limited request still created a memo")
	}

	// A second token has its own hourly bucket and plaintext reveal.
	if code := m5PostCode(t, aliceClient, base+"/settings/tokens", url.Values{"_csrf": {aliceCSRF}, "name": {"备用令牌"}}, "/settings"); code != "token_created" {
		t.Fatalf("second token create = %q", code)
	}
	_, page = getPage(t, aliceClient, base+"/settings")
	m = m5NewTokenRe.FindStringSubmatch(page)
	if len(m) < 2 {
		t.Fatal("second token plaintext not revealed")
	}
	token2 := strings.TrimSpace(m[1])
	if token2 == token {
		t.Fatal("two created tokens share the same plaintext")
	}
	var tok2ID int64
	if err := sqlDB.QueryRow(`SELECT id FROM api_tokens WHERE token_hash = ?`, auth.HashToken(token2)).Scan(&tok2ID); err != nil {
		t.Fatalf("second token row: %v", err)
	}
	if r, j := m5APIRequest(t, api, http.MethodPost, apiURL, token2, `{"content":"第二个令牌独立限流 api-memo-token2"}`); r.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Errorf("second token request = %d %v, want 201 (independent bucket)", r.StatusCode, j)
	}

	// Ownership: bob cannot revoke alice's token; alice can.
	if code := m5PostCode(t, bobClient, base+"/settings/tokens/"+int64Str(tok2ID)+"/revoke", url.Values{"_csrf": {bobCSRF}}, "/settings"); code != "token_missing" {
		t.Errorf("bob revoke alice's token = %q, want token_missing", code)
	}
	var rev sql.NullString
	if err := sqlDB.QueryRow(`SELECT revoked_at FROM api_tokens WHERE id = ?`, tok2ID).Scan(&rev); err != nil || rev.Valid {
		t.Fatalf("token 2 revoked by another user: %v valid=%v", err, rev.Valid)
	}
	if r, _ := postForm(t, aliceClient, base+"/settings/tokens/"+int64Str(tok2ID)+"/revoke", url.Values{}); r.StatusCode != http.StatusForbidden {
		t.Errorf("revoke without CSRF = %d, want 403", r.StatusCode)
	}
	if code := m5PostCode(t, aliceClient, base+"/settings/tokens/"+int64Str(tok2ID)+"/revoke", url.Values{"_csrf": {aliceCSRF}}, "/settings"); code != "token_revoked" {
		t.Fatalf("revoke token 2 = %q, want token_revoked", code)
	}
	if r, j := m5APIRequest(t, api, http.MethodPost, apiURL, token2, `{"content":"吊销后的令牌"}`); r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
		t.Errorf("revoked token = %d %v, want 401 unauthorized", r.StatusCode, j)
	}
	if code := m5PostCode(t, aliceClient, base+"/settings/tokens/"+int64Str(tok2ID)+"/revoke", url.Values{"_csrf": {aliceCSRF}}, "/settings"); code != "token_missing" {
		t.Errorf("second revoke = %q, want token_missing", code)
	}
	// Token 1 is still active but rate-limited: revoking it also yields 401.
	if err := store.RevokeAPIToken(ctx, sqlDB, tokID, alice.ID); err != nil {
		t.Fatalf("revoke token 1: %v", err)
	}
	if r, j := m5APIRequest(t, api, http.MethodPost, apiURL, token, `{"content":"吊销后即使限流也先 401"}`); r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
		t.Errorf("revoked+rate-limited token = %d %v, want 401", r.StatusCode, j)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL`, alice.ID); n != 0 {
		t.Errorf("alice still has %d active tokens after revoking all", n)
	}

	// Per-user cap: 10 active tokens; revoked ones free a slot.
	if code := m5PostCode(t, bobClient, base+"/settings/tokens", url.Values{"_csrf": {bobCSRF}, "name": {"有效性检查"}}, "/settings"); code != "token_created" {
		t.Fatalf("bob first token = %q", code)
	}
	tokenB := m5RevealToken(t, bobClient, base)
	var bobTokID int64
	if err := sqlDB.QueryRow(`SELECT id FROM api_tokens WHERE token_hash = ?`, auth.HashToken(tokenB)).Scan(&bobTokID); err != nil {
		t.Fatalf("bob token row: %v", err)
	}
	// Disabled members' tokens stop working; re-enabling restores them.
	if _, err := sqlDB.Exec(`UPDATE users SET status = 'disabled' WHERE id = ?`, bob.ID); err != nil {
		t.Fatal(err)
	}
	if r, j := m5APIRequest(t, api, http.MethodPost, apiURL, tokenB, `{"content":"禁用成员的令牌"}`); r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
		t.Errorf("token of disabled user = %d %v, want 401", r.StatusCode, j)
	}
	if _, err := sqlDB.Exec(`UPDATE users SET status = 'active' WHERE id = ?`, bob.ID); err != nil {
		t.Fatal(err)
	}
	if r, j := m5APIRequest(t, api, http.MethodPost, apiURL, tokenB, `{"content":"重新启用后的令牌 api-memo-bob"}`); r.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Errorf("token after re-enabling user = %d %v, want 201", r.StatusCode, j)
	}
	// Fill up to 10 active tokens.
	for i := 1; i <= 9; i++ {
		nm := "批量令牌" + strconv.Itoa(i)
		if code := m5PostCode(t, bobClient, base+"/settings/tokens", url.Values{"_csrf": {bobCSRF}, "name": {nm}}, "/settings"); code != "token_created" {
			t.Fatalf("bob token %d = %q, want token_created", i, code)
		}
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL`, bob.ID); n != 10 {
		t.Fatalf("bob active tokens = %d, want 10", n)
	}
	if code := m5PostCode(t, bobClient, base+"/settings/tokens", url.Values{"_csrf": {bobCSRF}, "name": {"第十一个令牌"}}, "/settings"); code != "token_limit" {
		t.Errorf("11th active token = %q, want token_limit", code)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ?`, bob.ID); n != 10 {
		t.Errorf("bob token rows after limit = %d, want 10", n)
	}
	// Revoking one frees a slot.
	var limID int64
	if err := sqlDB.QueryRow(`SELECT id FROM api_tokens WHERE user_id = ? AND name = '批量令牌1'`, bob.ID).Scan(&limID); err != nil {
		t.Fatal(err)
	}
	if code := m5PostCode(t, bobClient, base+"/settings/tokens/"+int64Str(limID)+"/revoke", url.Values{"_csrf": {bobCSRF}}, "/settings"); code != "token_revoked" {
		t.Fatalf("revoke lim1 = %q", code)
	}
	if code := m5PostCode(t, bobClient, base+"/settings/tokens", url.Values{"_csrf": {bobCSRF}, "name": {"替补令牌"}}, "/settings"); code != "token_created" {
		t.Errorf("replacement token after revoke = %q, want token_created", code)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL`, bob.ID); n != 10 {
		t.Errorf("bob active tokens after replacement = %d, want 10", n)
	}

	// Audit logs record token lifecycle events.
	logs, _ := store.ListAdminLogs(ctx, sqlDB, 100)
	counts := map[string]int{}
	for _, l := range logs {
		counts[l.Action]++
	}
	if counts["token.create"] < 2 {
		t.Errorf("admin_logs token.create = %d, want >= 2", counts["token.create"])
	}
	if counts["token.revoke"] < 2 {
		t.Errorf("admin_logs token.revoke = %d, want >= 2", counts["token.revoke"])
	}
}

func m5RevealToken(t *testing.T, c *http.Client, base string) string {
	t.Helper()
	_, page := getPage(t, c, base+"/settings")
	m := m5NewTokenRe.FindStringSubmatch(page)
	if len(m) < 2 {
		t.Fatalf("settings page did not reveal a one-time token")
	}
	return strings.TrimSpace(m[1])
}

// --- Static wiring checks (no browser) ---

func TestM5StaticWiring(t *testing.T) {
	settings := readTemplate(t, "settings.html")
	m5Want(t, "settings.html", settings,
		"data-token-list", `action="/settings/tokens"`, "data-token-revoke", "data-copy-token",
		"data-new-token", "data-new-token-value", `id="token-revoke-form"`, `href="/recycle"`, "回收站")
	m5NotWant(t, "settings.html", settings, "M5 开放", "敬请期待", "soon-badge", "disabled")

	recycle := readTemplate(t, "recycle.html")
	m5Want(t, "recycle.html", recycle, `template "recycle_list"`, `/recycle/action`, "/settings", "7 天")
	adminRecycle := readTemplate(t, "admin_recycle.html")
	m5Want(t, "admin_recycle.html", adminRecycle, `template "recycle_list"`, "/admin/recycle/action", "/admin/notes")
	list := readTemplate(t, "partials/recycle_list.html")
	m5Want(t, "partials/recycle_list.html", list,
		"data-recycle-list", `data-recycle-action="restore"`, `data-recycle-action="purge"`, `id="recycle-action-form"`,
		`template "csrf_field"`, `name="action"`, `name="note_id"`, "回收站是空的")
	csrf := readTemplate(t, "partials/csrf.html")
	m5Want(t, "partials/csrf.html", csrf, `define "csrf_field"`, `name="_csrf"`, `.CSRFToken`)
	nav := readTemplate(t, "partials/admin_nav.html")
	m5Want(t, "admin_nav.html", nav, `href="/admin/recycle"`, "回收站", `{{if eq .AdminTab "recycle"}} is-active{{end}}`)
	if n := strings.Count(nav, `href="/admin/recycle"`); n != 1 {
		t.Errorf("admin_nav.html should contain exactly one /admin/recycle tab, got %d", n)
	}

	layout := readTemplate(t, "layout.html")
	m5Want(t, "layout.html", layout, `rel="manifest" href="/manifest.webmanifest"`, `name="application-name"`)
	dash := readTemplate(t, "admin_dashboard.html")
	m5Want(t, "admin_dashboard.html", dash, "data-visit-row", "近 7 天发布", "回收站", `href="/admin/recycle"`, "无 Cookie")
	notes := readTemplate(t, "admin_notes.html")
	m5Want(t, "admin_notes.html", notes, "回收站", "同时写入操作日志")

	pjax := readStatic(t, "js/pjax.js")
	m5Want(t, "pjax.js", pjax, "'/admin/notes', '/admin/recycle'")
	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css", css, ".recycle-item", ".recycle-list", ".token-row", ".token-reveal", ".visit-row", "@media (max-width: 599px)")

	appJS := readStatic(t, "js/app.js")
	m5Want(t, "app.js", appJS,
		"DRAFT_PREFIX = 'jotty_draft_v2:'", "function draftKeyFor(", "function readDraft(", "function writeDraft(",
		"function clearDraft(", "function draftLabel(", "navigator.onLine === false",
		"草稿已保存在本机", "当前离线：草稿已保存在本机，联网后再发布", "当前离线：草稿已保存在本机，联网后再保存",
		"已恢复上次草稿", "已恢复未保存的草稿", "移入回收站", "已移入回收站，7 天内可恢复",
		"function initRecycle()", "function initSettingsTokens()", "function registerServiceWorker()",
		"navigator.serviceWorker.register('/sw.js'", "isSecureContext", "registerServiceWorker();",
		"closest('[data-recycle-action]')", "closest('[data-token-revoke]')", "$('[data-copy-token]')",
		"window.addEventListener(evt, () => {")
	for call, min := range map[string]int{"initRecycle();": 2, "initSettingsTokens();": 2, "registerServiceWorker();": 1} {
		if n := strings.Count(appJS, call); n < min {
			t.Errorf("app.js should call %s at least %d time(s) (init + pjax-after), found %d", call, min, n)
		}
	}
	// Init + pjax-after must all be inside init()/pjax-after, and drafts stay local.
	m5NotWant(t, "app.js", appJS,
		"演示模式：头衔佩戴仅在本页预览",
		"删除后笔记将被永久删除", "永久删除笔记后无法恢复")

	// Drafts are local-only: no draft content ever goes to the service worker
	// or to a remote endpoint.
	m5NotWant(t, "app.js drafts", appJS, "serviceWorker.postMessage", "jotty_draft_v2:' + content")

	sw := string(web.ServiceWorker())
	m5Want(t, "sw.js", sw,
		"const CACHE = 'jotty-assets-v1'", "req.method !== 'GET'", "url.origin !== self.location.origin",
		"url.pathname.startsWith('/assets/')", "cache.match(req)", "resp.ok && resp.type === 'basic'", "skipWaiting", "clients.claim")
	if fetchAt := strings.Index(sw, "self.addEventListener('fetch'"); fetchAt < 0 {
		t.Error("sw.js has no fetch handler")
	} else {
		fetchPart := sw[fetchAt:]
		m5Want(t, "sw.js fetch handler", fetchPart, "url.pathname.startsWith('/assets/')", "caches.open(CACHE)", "cache.match(req)")
		m5NotWant(t, "sw.js fetch handler", fetchPart, "text/html", "navigate", "/api/", "/admin", "/media/", "manifest", "index.html")
	}
	m5NotWant(t, "sw.js", sw, "importScripts", "eval(", "XMLHttpRequest")
}
