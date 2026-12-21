package server

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

func m4CreateUser(t *testing.T, app *App, username, display, password string) *store.User {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	u, err := store.CreateUser(context.Background(), app.DB(), username, display, hash)
	if err != nil {
		t.Fatalf("CreateUser %s: %v", username, err)
	}
	return u
}

func m4CreateTitle(t *testing.T, app *App, name, color string) int64 {
	t.Helper()
	id, err := store.CreateTitle(context.Background(), app.DB(), name, color, "")
	if err != nil {
		t.Fatalf("CreateTitle %s: %v", name, err)
	}
	return id
}

func m4OwnerClient(t *testing.T, base string) (*http.Client, string) {
	t.Helper()
	c := newClient(t, false)
	m2Login(t, c, base, "owner", "OwnerPass123")
	return c, m2CSRF(t, c, base)
}

func m4CSRF(t *testing.T, c *http.Client, base string) string {
	t.Helper()
	return m2CSRF(t, c, base)
}

// m4LoginAttempt posts a login form with a fresh CSRF token and returns the
// resulting client and status code (303 on success, 200 on rejected login).
func m4LoginAttempt(t *testing.T, base, username, password string) (*http.Client, int) {
	t.Helper()
	c := newClient(t, false)
	_, page := getPage(t, c, base+"/login")
	csrf := mustCSRF(t, page)
	resp, _ := postForm(t, c, base+"/login", url.Values{
		"_csrf": {csrf}, "username": {username}, "password": {password},
	})
	return c, resp.StatusCode
}

func m4PostAction(t *testing.T, c *http.Client, rawURL string, values url.Values) string {
	t.Helper()
	resp, _ := postForm(t, c, rawURL, values)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST %s = %d, want 303", rawURL, resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	if i := strings.Index(loc, "ok="); i >= 0 {
		return []string{loc[i+3:]}[0]
	}
	return ""
}

// --- Titles CRUD / validation / limit / grant-all / delete cleanup ---

func TestM4TitlesCRUDAndGrants(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")

	// Create: valid name, 9-color whitelist accepted.
	resp, body := postForm(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "id": {""}, "name": {"早鸟"}, "color": {"sky"},
	})
	if resp.StatusCode != http.StatusSeeOther || !strings.HasSuffix(resp.Header.Get("Location"), "ok=titles_saved") {
		t.Fatalf("create title = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	_ = body
	titles, _ := store.ListTitles(context.Background(), app.DB())
	if len(titles) != 1 || titles[0].Name != "早鸟" || titles[0].Color != "sky" {
		t.Fatalf("titles after create = %+v", titles)
	}
	tid := titles[0].ID

	// Duplicate name (case-insensitive) rejected.
	resp, _ = postForm(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"Tom"}, "color": {"auto"},
	})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("create Tom = %d", resp.StatusCode)
	}
	resp, _ = postForm(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"tom"}, "color": {"auto"},
	})
	if !strings.HasSuffix(resp.Header.Get("Location"), "ok=title_taken") {
		t.Fatalf("duplicate title location = %s", resp.Header.Get("Location"))
	}

	// Update: rename + recolor; other-row collision rejected.
	resp, _ = postForm(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"update"}, "id": {itoa(int(tid))}, "name": {"夜猫子"}, "color": {"violet"},
	})
	if !strings.HasSuffix(resp.Header.Get("Location"), "ok=titles_updated") {
		t.Fatalf("update title location = %s", resp.Header.Get("Location"))
	}
	got, _ := store.GetTitleByID(context.Background(), app.DB(), tid)
	if got == nil || got.Name != "夜猫子" || got.Color != "violet" {
		t.Fatalf("title after update = %+v", got)
	}

	// Grant to alice and make her wear it.
	resp, _ = postForm(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"titles"}, "user_id": {itoa(int(alice.ID))},
		"granted": {itoa(int(tid))}, "title_id": {itoa(int(tid))},
	})
	if !strings.HasSuffix(resp.Header.Get("Location"), "ok=granted") {
		t.Fatalf("member titles location = %s", resp.Header.Get("Location"))
	}
	au, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID)
	if !au.TitleID.Valid || au.TitleID.Int64 != tid {
		t.Fatalf("alice title_id = %+v, want %d", au.TitleID, tid)
	}
	if list, _ := store.ListGrantedTitles(context.Background(), app.DB(), alice.ID); len(list) != 1 || list[0].ID != tid {
		t.Fatalf("alice granted = %+v", list)
	}

	// Title page reflects real data (holders / wearing counts, no demo titles).
	_, page := getPage(t, owner, base+"/admin/titles")
	if !strings.Contains(page, "夜猫子") || !strings.Contains(page, "1 人持有") || !strings.Contains(page, "1 人佩戴") {
		t.Error("admin titles page missing real stats for the created title")
	}
	if strings.Contains(page, "记录者") || strings.Contains(page, "夜行者") {
		t.Error("admin titles page still renders demo titles")
	}

	// Delete: clears grants and worn title in the same operation.
	resp, _ = postForm(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"delete"}, "id": {itoa(int(tid))},
	})
	if !strings.HasSuffix(resp.Header.Get("Location"), "ok=titles_deleted") {
		t.Fatalf("delete title location = %s", resp.Header.Get("Location"))
	}
	au, _ = store.GetUserByID(context.Background(), app.DB(), alice.ID)
	if au.TitleID.Valid {
		t.Errorf("alice title_id still %d after title delete", au.TitleID.Int64)
	}
	if list, _ := store.ListGrantedTitles(context.Background(), app.DB(), alice.ID); len(list) != 0 {
		t.Errorf("grants not cleaned after title delete: %+v", list)
	}

	// Grant-all: grants every user, never changes worn title.
	t2 := m4CreateTitle(t, app, "全员", "emerald")
	resp, _ = postForm(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"grant_all"}, "id": {itoa(int(t2))},
	})
	if !strings.HasSuffix(resp.Header.Get("Location"), "ok=title_granted") {
		t.Fatalf("grant_all location = %s", resp.Header.Get("Location"))
	}
	users, _ := store.ListUsers(context.Background(), app.DB())
	for _, u := range users {
		list, _ := store.ListGrantedTitles(context.Background(), app.DB(), u.ID)
		found := false
		for _, x := range list {
			if x.ID == t2 {
				found = true
			}
		}
		if !found {
			t.Errorf("user %s missing grant-all title", u.Username)
		}
		if u.ID == alice.ID && u.TitleID.Valid {
			t.Errorf("grant-all must not change worn title (alice wears %d)", u.TitleID.Int64)
		}
	}

	// Audit log recorded title mutations.
	logs, _ := store.ListAdminLogs(context.Background(), app.DB(), 50)
	actions := map[string]bool{}
	for _, l := range logs {
		actions[l.Action] = true
	}
	for _, want := range []string{"title.create", "title.update", "title.delete", "title.grant_all", "member.titles"} {
		if !actions[want] {
			t.Errorf("admin_logs missing action %s", want)
		}
	}
}

func TestM4TitlesValidationAndLimit(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)

	bad := []struct{ name, color string }{
		{"", "auto"},
		{"1234567890123", "auto"}, // 13 runes
		{"a<b", "auto"},
		{"a\x00b", "auto"},
		{"零\u200b宽", "auto"},
		{"合法名", "javascript"},
		{"合法名", "#ff0000"},
	}
	for _, tc := range bad {
		resp, _ := postForm(t, owner, base+"/admin/titles/action", url.Values{
			"_csrf": {csrf}, "action": {"create"}, "name": {tc.name}, "color": {tc.color},
		})
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("invalid title %q status = %d", tc.name, resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); !strings.HasSuffix(loc, "ok=title_invalid") {
			t.Errorf("invalid title %q/%q accepted: %s", tc.name, tc.color, loc)
		}
	}
	if titles, _ := store.ListTitles(context.Background(), app.DB()); len(titles) != 0 {
		t.Fatalf("invalid titles were created: %+v", titles)
	}

	// Fill to the 50-title cap, then the 51st must be rejected with title_limit.
	colors := []string{"auto", "primary", "secondary", "tertiary", "rose", "amber", "emerald", "sky", "violet"}
	for i := 0; i < store.MaxTitles; i++ {
		resp, _ := postForm(t, owner, base+"/admin/titles/action", url.Values{
			"_csrf": {csrf}, "action": {"create"},
			"name": {"头衔" + itoa(i)}, "color": {colors[i%len(colors)]},
		})
		if loc := resp.Header.Get("Location"); !strings.HasSuffix(loc, "ok=titles_saved") {
			t.Fatalf("title #%d create failed: %s", i, loc)
		}
	}
	_, page := getPage(t, owner, base+"/admin/titles")
	if !strings.Contains(page, "50 / 50") {
		t.Error("titles page should show 50 / 50 usage")
	}
	// The new-title button is disabled at the cap (static template check).
	resp, _ := postForm(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"超限"}, "color": {"auto"},
	})
	if !strings.HasSuffix(resp.Header.Get("Location"), "ok=title_limit") {
		t.Fatalf("51st title location = %s", resp.Header.Get("Location"))
	}
	if titles, _ := store.ListTitles(context.Background(), app.DB()); len(titles) != store.MaxTitles {
		t.Fatalf("title count = %d, want %d", len(titles), store.MaxTitles)
	}
	if !strings.Contains(readTemplate(t, "admin_titles.html"), "{{if ge .Used .Limit}} disabled") {
		t.Error("titles template should disable 新建头衔 at the cap")
	}
}

// --- Account settings title wearing ---

func TestM4TitleWearSettings(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, ownerCSRF := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	aliceClient := newClient(t, false)
	m2Login(t, aliceClient, base, "alice", "AlicePass123")

	t1 := m4CreateTitle(t, app, "早鸟", "rose")
	t2 := m4CreateTitle(t, app, "夜猫子", "sky")
	t3 := m4CreateTitle(t, app, "站长专属", "violet")

	aliceCSRF := m4CSRF(t, aliceClient, base)

	// Not granted -> 403.
	resp, data := m4JSONPost2(t, aliceClient, base+"/settings/title", url.Values{
		"_csrf": {aliceCSRF}, "title_id": {itoa(int(t1))},
	})
	if resp.StatusCode != http.StatusForbidden || data["ok"] == true {
		t.Fatalf("ungranted wear = %d %v, want 403", resp.StatusCode, data)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); u.TitleID.Valid {
		t.Fatal("ungranted wear must not persist")
	}

	// Grant t1 only; alice sees only t1 on her settings page.
	if err := store.SaveUserTitles(context.Background(), app.DB(), alice.ID, []int64{t1}, 0, 1); err != nil {
		t.Fatal(err)
	}
	_, settingsPage := getPage(t, aliceClient, base+"/settings")
	if !strings.Contains(settingsPage, `data-title-id="`+itoa(int(t1))+`"`) || strings.Contains(settingsPage, "站长专属") {
		t.Error("settings page should list exactly the granted titles (no ungranted titles)")
	}

	// Wear granted title -> saved.
	resp, data = m4JSONPost2(t, aliceClient, base+"/settings/title", url.Values{
		"_csrf": {aliceCSRF}, "title_id": {itoa(int(t1))},
	})
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("wear granted = %d %v", resp.StatusCode, data)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); !u.TitleID.Valid || u.TitleID.Int64 != t1 {
		t.Fatalf("alice worn title = %+v, want %d", u.TitleID, t1)
	}
	// Sidebar / note card show the worn chip.
	_, home := getPage(t, aliceClient, base+"/")
	if !strings.Contains(home, "早鸟") || !strings.Contains(home, "title-chip--rose") {
		t.Error("worn title chip not rendered in shell/home")
	}
	// Title chip appears on the profile header, the note card and the detail page.
	memoID, _ := store.CreateMemo(context.Background(), app.DB(), alice.ID, "头衔展示测试笔记", "public", nil)
	_, profile := getPage(t, aliceClient, base+"/u/alice")
	if !strings.Contains(profile, "title-chip--rose") || !strings.Contains(profile, "早鸟") {
		t.Error("worn title chip missing on profile header")
	}
	_, detail := getPage(t, aliceClient, base+"/m/"+itoa(int(memoID)))
	if !strings.Contains(detail, "title-chip--rose") {
		t.Error("worn title chip missing on detail author row")
	}
	// RSS and search never match or expose titles.
	_, feed := getPage(t, aliceClient, base+"/feed.xml")
	if strings.Contains(feed, "早鸟") {
		t.Error("RSS feed must not contain title names")
	}
	_, searchPage := getPage(t, aliceClient, base+"/?q="+url.QueryEscape("早鸟"))
	if strings.Contains(searchPage, `data-note-id="`+itoa(int(memoID))+`"`) {
		t.Error("search must not match by title name")
	}

	// Wear another ungranted title -> 403, previous choice kept.
	resp, _ = m4JSONPost2(t, aliceClient, base+"/settings/title", url.Values{
		"_csrf": {aliceCSRF}, "title_id": {itoa(int(t2))},
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wear ungranted t2 = %d", resp.StatusCode)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); u.TitleID.Int64 != t1 {
		t.Error("failed switch must keep previous title")
	}

	// Clear wearing.
	resp, data = m4JSONPost2(t, aliceClient, base+"/settings/title", url.Values{
		"_csrf": {aliceCSRF}, "title_id": {"0"},
	})
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("clear wear = %d %v", resp.StatusCode, data)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); u.TitleID.Valid {
		t.Fatal("cleared title still worn")
	}

	// Owner may wear any title without a grant.
	ownerCSRF2 := m4CSRF(t, owner, base)
	resp, data = m4JSONPost2(t, owner, base+"/settings/title", url.Values{
		"_csrf": {ownerCSRF2}, "title_id": {itoa(int(t3))},
	})
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("owner wear any = %d %v", resp.StatusCode, data)
	}
	ownerUser, _ := store.GetUserByUsername(context.Background(), app.DB(), "owner")
	if !ownerUser.TitleID.Valid || ownerUser.TitleID.Int64 != t3 {
		t.Fatal("owner should wear arbitrary title without grant")
	}

	// A deleted/stale title falls back to "not wearing" automatically.
	if err := store.SetUserWornTitle(context.Background(), app.DB(), alice.ID, t1); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DeleteTitle(context.Background(), app.DB(), t1); err != nil {
		t.Fatal(err)
	}
	resp, data = m4JSONPost2(t, aliceClient, base+"/settings/title", url.Values{
		"_csrf": {aliceCSRF}, "title_id": {itoa(int(t1))},
	})
	if resp.StatusCode != http.StatusOK || data["cleared"] != true {
		t.Fatalf("stale title wear = %d %v", resp.StatusCode, data)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); u.TitleID.Valid {
		t.Fatal("stale title should fall back to not wearing")
	}

	// Audit log recorded wearing.
	logs, _ := store.ListAdminLogs(context.Background(), app.DB(), 80)
	foundWear := false
	for _, l := range logs {
		if l.Action == "title.wear" && l.Username == "alice" {
			foundWear = true
		}
	}
	if !foundWear {
		t.Error("admin_logs missing title.wear for alice")
	}
	_ = ownerCSRF
}

func TestM4TitleWearRateLimit(t *testing.T) {
	app, base := m2InstalledApp(t)
	bob := m4CreateUser(t, app, "bob", "鲍勃", "BobPass1234")
	_ = bob
	t1 := m4CreateTitle(t, app, "慢热", "amber")
	c := newClient(t, false)
	m2Login(t, c, base, "bob", "BobPass1234")
	csrf := m4CSRF(t, c, base)
	if err := store.SaveUserTitles(context.Background(), app.DB(), bob.ID, []int64{t1}, 0, 1); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		resp, _ := m4JSONPost2(t, c, base+"/settings/title", url.Values{
			"_csrf": {csrf}, "title_id": {itoa(int(t1))},
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("switch #%d = %d, want 200", i+1, resp.StatusCode)
		}
	}
	resp, _ := m4JSONPost2(t, c, base+"/settings/title", url.Values{
		"_csrf": {csrf}, "title_id": {"0"},
	})
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("21st switch = %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Error("429 should carry Retry-After")
	}
}

// m4JSONPost2 posts form values and parses a JSON response body.
func m4JSONPost2(t *testing.T, c *http.Client, rawURL string, values url.Values) (*http.Response, map[string]any) {
	t.Helper()
	resp, err := c.PostForm(rawURL, values)
	if err != nil {
		t.Fatalf("POST %s: %v", rawURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

// --- Member management ---

func TestM4MemberActions(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	ownerUser, _ := store.GetUserByUsername(context.Background(), app.DB(), "owner")

	// Seed an image + avatar + memo for cascade-delete checks.
	imgKey := strings.Repeat("1", 32)
	avKey := strings.Repeat("2", 32)
	if _, err := media.WriteFiles(app.DataDir(), "uploads", imgKey, map[string][]byte{"thumb.webp": []byte("t"), "medium.webp": []byte("m"), "full.webp": []byte("f")}); err != nil {
		t.Fatal(err)
	}
	if _, err := media.WriteFiles(app.DataDir(), "avatars", avKey, map[string][]byte{"thumb.webp": []byte("a"), "medium.webp": []byte("b")}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAvatarKey(context.Background(), app.DB(), alice.ID, sql.NullString{String: avKey, Valid: true}); err != nil {
		t.Fatal(err)
	}
	content := "alice 的带图笔记"
	memoID, err := store.CreateMemo(context.Background(), app.DB(), alice.ID, content, "public", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InsertImage(context.Background(), app.DB(), alice.ID, sql.NullInt64{Int64: memoID, Valid: true},
		"public", imgKey, "image/webp", 100, 100, "#fff", 3, 1, 1); err != nil {
		t.Fatal(err)
	}

	// Alice logs in to get a session we can revoke.
	aliceClient := newClient(t, false)
	m2Login(t, aliceClient, base, "alice", "AlicePass123")
	_, aliceHome := getPage(t, aliceClient, base+"/")
	if !strings.Contains(aliceHome, "data-avatar-menu") {
		t.Fatal("alice should be logged in")
	}

	// Disable: session revoked, login blocked, data kept.
	code := m4PostAction(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"disable"}, "user_id": {itoa(int(alice.ID))},
	})
	if code != "member_disabled" {
		t.Fatalf("disable code = %q", code)
	}
	_, aliceHome = getPage(t, aliceClient, base+"/")
	if strings.Contains(aliceHome, "data-avatar-menu") {
		t.Error("disabled member's session should be revoked")
	}
	if _, st := m4LoginAttempt(t, base, "alice", "AlicePass123"); st != http.StatusForbidden {
		t.Errorf("disabled user login status = %d, want 403 (rejected)", st)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); u.Status != "disabled" {
		t.Errorf("alice status = %s", u.Status)
	}

	// Enable again: login works.
	code = m4PostAction(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"enable"}, "user_id": {itoa(int(alice.ID))},
	})
	if code != "member_enabled" {
		t.Fatalf("enable code = %q", code)
	}
	m2Login(t, aliceClient, base, "alice", "AlicePass123")

	// Quota override then restore default.
	code = m4PostAction(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"quota"}, "user_id": {itoa(int(alice.ID))}, "quota_mb": {"50"},
	})
	if code != "member_quota" {
		t.Fatalf("quota code = %q", code)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); !u.StorageQuotaBytes.Valid || u.StorageQuotaBytes.Int64 != 50*1024*1024 {
		t.Fatalf("quota override = %+v", u.StorageQuotaBytes)
	}
	_, membersPage := getPage(t, owner, base+"/admin/members")
	if !strings.Contains(membersPage, "50.0 MB") && !strings.Contains(membersPage, "50 MB") {
		t.Errorf("members page should show 50MB quota override")
	}
	if strings.Contains(membersPage, "演示作者") {
		t.Error("members page should no longer mention demo authors")
	}
	code = m4PostAction(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"quota"}, "user_id": {itoa(int(alice.ID))}, "quota_mb": {""},
	})
	if code != "member_quota_reset" {
		t.Fatalf("quota reset code = %q", code)
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); u.StorageQuotaBytes.Valid {
		t.Fatal("quota override should be cleared")
	}
	code = m4PostAction(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"quota"}, "user_id": {itoa(int(alice.ID))}, "quota_mb": {"0"},
	})
	if code != "member_quota_invalid" {
		t.Fatalf("invalid quota code = %q", code)
	}

	// Reset password: one-time temp password shown once, sessions revoked, must-change set.
	code = m4PostAction(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"reset_password"}, "user_id": {itoa(int(alice.ID))},
	})
	if code != "member_reset" {
		t.Fatalf("reset code = %q", code)
	}
	_, membersPage = getPage(t, owner, base+"/admin/members?ok=member_reset")
	m := regexp.MustCompile(`data-temp-pass-value>([^<]+)<`).FindStringSubmatch(membersPage)
	if len(m) < 2 || len(m[1]) < 12 {
		t.Fatalf("one-time temp password not rendered once: %q", membersPage)
	}
	tempPass := m[1]
	_, again := getPage(t, owner, base+"/admin/members")
	if strings.Contains(again, "data-temp-pass-value") {
		t.Error("temp password must only be shown once")
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), alice.ID); !u.MustChangePassword {
		t.Error("must_change_password should be set after admin reset")
	}
	_, aliceHome = getPage(t, aliceClient, base+"/")
	if strings.Contains(aliceHome, "data-avatar-menu") {
		t.Error("password reset should revoke all sessions")
	}
	// Old password fails; temp password succeeds.
	if _, st := m4LoginAttempt(t, base, "alice", "AlicePass123"); st == http.StatusSeeOther {
		t.Error("old password must stop working after reset")
	}
	if _, st := m4LoginAttempt(t, base, "alice", tempPass); st != http.StatusSeeOther {
		t.Fatalf("temp password login = %d, want 303", st)
	}

	// Owner protection: cannot disable / reset / delete / quota the owner.
	for _, act := range []string{"disable", "reset_password", "delete", "quota"} {
		vals := url.Values{"_csrf": {csrf}, "action": {act}, "user_id": {itoa(int(ownerUser.ID))}}
		if act == "quota" {
			vals.Set("quota_mb", "10")
		}
		code = m4PostAction(t, owner, base+"/admin/members/action", vals)
		if code != "member_protected" {
			t.Errorf("owner protection %s code = %q, want member_protected", act, code)
		}
	}
	if u, _ := store.GetUserByID(context.Background(), app.DB(), ownerUser.ID); u.Status != "active" || !u.IsOwner() {
		t.Fatal("owner account was modified by a protected action")
	}

	// Delete: cascades rows and removes files on disk.
	if avDir := filepath.Join(app.DataDir(), "avatars", avKey); avDir == "" {
		t.Fatal("unreachable")
	}
	code = m4PostAction(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"delete"}, "user_id": {itoa(int(alice.ID))},
	})
	if code != "member_deleted" {
		t.Fatalf("delete code = %q", code)
	}
	if _, err := store.GetUserByID(context.Background(), app.DB(), alice.ID); err == nil {
		t.Error("deleted user still exists")
	}
	if _, err := store.GetMemoByID(context.Background(), app.DB(), memoID); err == nil {
		t.Error("deleted user's memo still exists")
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "uploads", imgKey)); !os.IsNotExist(err) {
		t.Error("deleted user's image dir still exists")
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "avatars", avKey)); !os.IsNotExist(err) {
		t.Error("deleted user's avatar dir still exists")
	}
	logs, _ := store.ListAdminLogs(context.Background(), app.DB(), 80)
	seen := map[string]bool{}
	for _, l := range logs {
		seen[l.Action] = true
	}
	for _, want := range []string{"member.disable", "member.enable", "member.quota", "member.reset_password", "member.delete"} {
		if !seen[want] {
			t.Errorf("admin_logs missing %s", want)
		}
	}
}

// --- Export ZIP ---

func TestM4ExportZip(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	t1 := m4CreateTitle(t, app, "早鸟", "rose")
	if err := store.SaveUserTitles(context.Background(), app.DB(), alice.ID, []int64{t1}, t1, 1); err != nil {
		t.Fatal(err)
	}
	pubID, _ := store.CreateMemo(context.Background(), app.DB(), alice.ID, "公开笔记 export-public #标签", "public", nil)
	privID, _ := store.CreateMemo(context.Background(), app.DB(), alice.ID, "私密笔记 export-private", "private", nil)
	ownerUser, _ := store.GetUserByUsername(context.Background(), app.DB(), "owner")
	if _, err := store.CreateMemo(context.Background(), app.DB(), ownerUser.ID, "站长笔记 export-owner", "public", nil); err != nil {
		t.Fatal(err)
	}
	imgKey := strings.Repeat("a", 32)
	avKey := strings.Repeat("b", 32)
	if _, err := media.WriteFiles(app.DataDir(), "private_uploads", imgKey, map[string][]byte{"thumb.webp": []byte("T"), "medium.webp": []byte("M"), "full.webp": []byte("F")}); err != nil {
		t.Fatal(err)
	}
	if _, err := media.WriteFiles(app.DataDir(), "avatars", avKey, map[string][]byte{"thumb.webp": []byte("A"), "medium.webp": []byte("B")}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAvatarKey(context.Background(), app.DB(), alice.ID, sql.NullString{String: avKey, Valid: true}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertImage(context.Background(), app.DB(), alice.ID, sql.NullInt64{Int64: privID, Valid: true},
		"private", imgKey, "image/webp", 120, 90, "#123", 1, 1, 1); err != nil {
		t.Fatal(err)
	}
	_ = pubID

	_, page := getPage(t, owner, base+"/admin/export")
	if strings.Contains(page, "M1 里程碑") {
		t.Error("export page should not carry the M1 placeholder note")
	}
	if !strings.Contains(page, `data-export-form`) {
		t.Error("export page lost the confirm form")
	}

	req, _ := http.NewRequest(http.MethodPost, base+"/admin/export", strings.NewReader(url.Values{"_csrf": {csrf}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := owner.Do(req)
	if err != nil {
		t.Fatalf("export POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("export content-type = %q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, ".zip") {
		t.Fatalf("export content-disposition = %q", cd)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("export is not a valid zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = b
	}
	for _, want := range []string{
		"manifest.json", "notes.json", "users_public.json",
		"images/" + imgKey + "/thumb.webp", "images/" + imgKey + "/medium.webp", "images/" + imgKey + "/full.webp",
		"avatars/" + avKey + "/thumb.webp", "avatars/" + avKey + "/medium.webp",
	} {
		if _, ok := files[want]; !ok {
			t.Errorf("export zip missing %s (have %v)", want, zipNames(files))
		}
	}

	var notes []map[string]any
	if err := json.Unmarshal(files["notes.json"], &notes); err != nil {
		t.Fatalf("notes.json: %v", err)
	}
	if len(notes) != 3 {
		t.Errorf("notes.json has %d notes, want 3 (incl. private)", len(notes))
	}
	notesRaw := string(files["notes.json"])
	for _, want := range []string{"export-public", "export-private", "export-owner"} {
		if !strings.Contains(notesRaw, want) {
			t.Errorf("notes.json missing %q", want)
		}
	}
	var usersPub []map[string]any
	if err := json.Unmarshal(files["users_public.json"], &usersPub); err != nil {
		t.Fatalf("users_public.json: %v", err)
	}
	var aliceExport map[string]any
	for _, u := range usersPub {
		if u["username"] == "alice" {
			aliceExport = u
		}
	}
	if aliceExport == nil {
		t.Fatal("users_public.json missing alice")
	}
	ct, ok := aliceExport["current_title"].(map[string]any)
	if !ok || ct["name"] != "早鸟" {
		t.Errorf("alice current_title = %v, want 早鸟", aliceExport["current_title"])
	}
	gt, ok := aliceExport["granted_titles"].([]any)
	if !ok || len(gt) != 1 {
		t.Errorf("alice granted_titles = %v, want 1 entry", aliceExport["granted_titles"])
	}

	// Secrets must never be exported.
	hash, _ := store.GetUserByUsername(context.Background(), app.DB(), "alice")
	for _, name := range []string{"notes.json", "users_public.json", "manifest.json"} {
		body := string(files[name])
		for _, forbidden := range []string{"password_hash", "$argon2", "token_hash", "session_secret", "recovery_token"} {
			if strings.Contains(body, forbidden) {
				t.Errorf("%s leaks %q", name, forbidden)
			}
		}
	}
	if hash != nil && strings.Contains(notesRaw+string(files["users_public.json"]), hash.PasswordHash) {
		t.Error("export leaked a password hash value")
	}

	// Non-owner blocked.
	aliceClient := newClient(t, false)
	m2Login(t, aliceClient, base, "alice", "AlicePass123")
	if r, _ := getPage(t, aliceClient, base+"/admin/export"); r.StatusCode != http.StatusForbidden {
		t.Errorf("member GET /admin/export = %d, want 403", r.StatusCode)
	}
	aliceCSRF := m4CSRF(t, aliceClient, base)
	resp2, _ := postForm(t, aliceClient, base+"/admin/export", url.Values{"_csrf": {aliceCSRF}})
	if resp2.StatusCode != http.StatusForbidden {
		t.Errorf("member POST /admin/export = %d, want 403", resp2.StatusCode)
	}
	_ = resp2
}

func zipNames(files map[string][]byte) []string {
	out := make([]string, 0, len(files))
	for k := range files {
		out = append(out, k)
	}
	return out
}

// --- Content management + owner-private rule ---

func TestM4NotesAdminAndOwnerPrivate(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	pubID, _ := store.CreateMemo(context.Background(), app.DB(), alice.ID, "可被站长删除的公开笔记 admin-note-public", "public", nil)
	privID, _ := store.CreateMemo(context.Background(), app.DB(), alice.ID, "别人的私密笔记 admin-note-private", "private", nil)

	_, page := getPage(t, owner, base+"/admin/notes")
	if !strings.Contains(page, `data-note-id="`+itoa(int(pubID))+`"`) {
		t.Error("admin notes page should list visible real notes")
	}
	if strings.Contains(page, `data-note-id="`+itoa(int(privID))+`"`) {
		t.Error("admin notes page must never list another user's private note")
	}
	_, page = getPage(t, owner, base+"/admin/notes?q=admin-note-private")
	if strings.Contains(page, `data-note-id="`+itoa(int(privID))+`"`) {
		t.Error("admin notes search must not leak another user's private note")
	}

	// Owner cannot delete another user's private note.
	code := m4PostAction(t, owner, base+"/admin/notes/action", url.Values{
		"_csrf": {csrf}, "action": {"delete"}, "note_id": {itoa(int(privID))},
	})
	if code != "note_missing" {
		t.Fatalf("private delete code = %q, want note_missing", code)
	}
	if _, err := store.GetMemoByID(context.Background(), app.DB(), privID); err != nil {
		t.Fatal("owner deleted another user's private note")
	}
	// Owner cannot delete another user's private note via the memo API either.
	resp, _ := m2JSONPost(t, owner, base+"/memo/"+itoa(int(privID))+"/delete", map[string]any{}, csrf)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("owner DELETE private via API = %d, want 404", resp.StatusCode)
	}

	// Owner deletes the visible public note through content management.
	// M5: deletion moves the note to the recycle bin (soft delete).
	code = m4PostAction(t, owner, base+"/admin/notes/action", url.Values{
		"_csrf": {csrf}, "action": {"delete"}, "note_id": {itoa(int(pubID))},
	})
	if code != "note_deleted" {
		t.Fatalf("public delete code = %q, want note_deleted", code)
	}
	if _, err := store.GetMemoByID(context.Background(), app.DB(), pubID); err == nil {
		t.Fatal("note should no longer be live after moving to the recycle bin")
	}
	var deletedAt sql.NullString
	if err := app.DB().QueryRow(`SELECT deleted_at FROM memos WHERE id = ?`, pubID).Scan(&deletedAt); err != nil || !deletedAt.Valid {
		t.Fatalf("soft-deleted memo row/deleted_at = %v err=%v", deletedAt, err)
	}
	// Purging from the recycle bin removes the row permanently.
	code = m4PostAction(t, owner, base+"/admin/recycle/action", url.Values{
		"_csrf": {csrf}, "action": {"purge"}, "note_id": {itoa(int(pubID))},
	})
	if code != "note_purged" {
		t.Fatalf("public purge code = %q, want note_purged", code)
	}
	var rowCount int
	if err := app.DB().QueryRow(`SELECT COUNT(*) FROM memos WHERE id = ?`, pubID).Scan(&rowCount); err != nil || rowCount != 0 {
		t.Fatalf("memo row after purge = %d err=%v", rowCount, err)
	}
	logs, _ := store.ListAdminLogs(context.Background(), app.DB(), 20)
	found := false
	for _, l := range logs {
		if l.Action == "note.delete" {
			found = true
		}
	}
	if !found {
		t.Error("note deletion not written to admin_logs")
	}
}

// --- Static wiring checks (no browser): templates + JS must be wired to the
// real M4 endpoints, never the old demo placeholders.

func TestM4StaticWiring(t *testing.T) {
	js := readStatic(t, "js/app.js")
	for _, want := range []string{
		"fetch('/settings/title'",
		"'X-CSRF-Token': csrf",
		"renderProfileTitle(title)",
		"data-profile-title",
		"data-menu-title",
		"action: 'grant_all'",
		"mode === 'grant-all'",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	if strings.Contains(js, "演示模式：头衔佩戴仅在本页预览") {
		t.Error("app.js still has the M1 title-wear preview toast")
	}

	settings := readTemplate(t, "settings.html")
	for _, want := range []string{`data-title-wear`, `data-profile-title`, `aria-checked`} {
		if !strings.Contains(settings, want) {
			t.Errorf("settings.html missing %q", want)
		}
	}

	titles := readTemplate(t, "admin_titles.html")
	for _, want := range []string{`data-title-open="grant-all"`, "授予全体"} {
		if !strings.Contains(titles, want) {
			t.Errorf("admin_titles.html missing %q", want)
		}
	}

	members := readTemplate(t, "admin_members.html")
	if !strings.Contains(members, "data-temp-pass") {
		t.Error("admin_members.html missing one-time temp password alert")
	}
	if strings.Contains(members, "演示作者") {
		t.Error("admin_members.html still mentions demo authors")
	}

	notes := readTemplate(t, "admin_notes.html")
	if !strings.Contains(notes, "同时写入操作日志") {
		t.Error("admin_notes.html still carries the M1 demo hint")
	}
	exp := readTemplate(t, "admin_export.html")
	if strings.Contains(exp, "M1 里程碑") || !strings.Contains(exp, "data-export-form") {
		t.Error("admin_export.html still carries the M1 placeholder note")
	}
}

// --- Permission matrix / admin 403 ---

func TestM4AdminAccessControl(t *testing.T) {
	app, base := m2InstalledApp(t)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	_ = alice
	userClient := newClient(t, false)
	m2Login(t, userClient, base, "alice", "AlicePass123")
	csrf := m4CSRF(t, userClient, base)

	for _, path := range []string{"/admin", "/admin/site", "/admin/appearance", "/admin/storage", "/admin/members", "/admin/titles", "/admin/badges", "/admin/notes", "/admin/export", "/admin/logs", "/admin/system"} {
		resp, _ := getPage(t, userClient, base+path)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("member GET %s = %d, want 403", path, resp.StatusCode)
		}
	}
	for _, path := range []string{"/admin/site", "/admin/appearance", "/admin/storage", "/admin/members/action", "/admin/titles/action", "/admin/badges/action", "/admin/notes/action", "/admin/export", "/admin/system/listen"} {
		resp, _ := postForm(t, userClient, base+path, url.Values{"_csrf": {csrf}, "action": {"create"}})
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("member POST %s = %d, want 403", path, resp.StatusCode)
		}
	}
	// Guest is redirected to login, never sees admin pages.
	guest := newClient(t, false)
	resp, _ := getPage(t, guest, base+"/admin/members")
	if resp.StatusCode != http.StatusFound {
		t.Errorf("guest GET /admin/members = %d, want 302", resp.StatusCode)
	}
	// Member write endpoints for titles/settings are scoped to own account.
	if resp.StatusCode == http.StatusOK {
		t.Error("guest should not access admin")
	}
	_ = time.Now()
}
