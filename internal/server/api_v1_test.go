package server

import (
	"context"
	"fmt"
	"image/color"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/store"
)

// v0.24.0 acceptance (SPEC §3.18 / §4.1 / §9 #26): full personal API v1 with
// per-token scopes, member token issuance, and strict cross-user boundaries.

func apiTestToken(t *testing.T, app *App, userID int64, name string, scopes []string) string {
	t.Helper()
	raw, err := auth.RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	token := apiTokenPrefix + raw
	if _, err := store.CreateAPIToken(context.Background(), app.DB(), userID, name,
		token[:len(apiTokenPrefix)+8], auth.HashToken(token), scopes); err != nil {
		t.Fatalf("CreateAPIToken(%s): %v", name, err)
	}
	return token
}

func apiTestMemo(t *testing.T, app *App, userID int64, content, vis string, tags []string) int64 {
	t.Helper()
	id, err := store.CreateMemo(context.Background(), app.DB(), userID, content, vis, tags)
	if err != nil {
		t.Fatalf("CreateMemo(%q): %v", content, err)
	}
	return id
}

func apiTestScopes(t *testing.T, app *App, token string) string {
	t.Helper()
	var scopes string
	if err := app.DB().QueryRow(`SELECT scopes FROM api_tokens WHERE token_hash = ?`, auth.HashToken(token)).Scan(&scopes); err != nil {
		t.Fatalf("read token scopes: %v", err)
	}
	return scopes
}

func apiTestItems(t *testing.T, j map[string]any) []map[string]any {
	t.Helper()
	raw, ok := j["items"].([]any)
	if !ok {
		t.Fatalf("response missing items array: %v", j)
	}
	out := make([]map[string]any, 0, len(raw))
	for _, it := range raw {
		m, ok := it.(map[string]any)
		if !ok {
			t.Fatalf("item is not an object: %v", it)
		}
		out = append(out, m)
	}
	return out
}

func apiTestHasID(items []map[string]any, id int64) bool {
	for _, it := range items {
		if int64(it["id"].(float64)) == id {
			return true
		}
	}
	return false
}

func apiTestIDs(items []map[string]any) map[int64]bool {
	out := map[int64]bool{}
	for _, it := range items {
		out[int64(it["id"].(float64))] = true
	}
	return out
}

func TestTokenScopesValidation(t *testing.T) {
	// Pure validation rules: canonical order, dedupe, unknown/out-of-cap rejected.
	got, err := store.ValidateTokenScopes([]string{"tags:read", "memos:read", "memories:read"}, "user")
	if err == nil {
		t.Fatalf("unknown scope accepted: %v", got)
	}
	got, err = store.ValidateTokenScopes([]string{"tags:read", "memos:read", "tags:read"}, "user")
	if err != nil || fmt.Sprint(got) != "[memos:read tags:read]" {
		t.Errorf("ValidateTokenScopes = %v, %v; want canonical [memos:read tags:read]", got, err)
	}
	for _, role := range []string{"user", "owner"} {
		if _, err := store.ValidateTokenScopes(nil, role); err == nil {
			t.Errorf("empty scopes allowed for %s", role)
		}
		if _, err := store.ValidateTokenScopes([]string{"admin:all"}, role); err == nil {
			t.Errorf("admin:all allowed for %s", role)
		}
		if _, err := store.ValidateTokenScopes([]string{"memos:delete"}, role); err == nil {
			t.Errorf("fabricated scope allowed for %s", role)
		}
	}
}

func TestSettingsScopedTokensAndAdminIssue(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	sqlDB := app.DB()
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	ownerClient, ownerCSRF := m4OwnerClient(t, base)
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")
	bobClient, bobCSRF := m5MemberClient(t, base, "bob", "BobPass123")
	api := &http.Client{Timeout: 60 * time.Second}

	// Settings form: explicit scopes are stored in canonical form; only the
	// selected scopes are granted.
	values := url.Values{"_csrf": {aliceCSRF}, "name": {"只读令牌"}}
	values["scope"] = []string{"tags:read", "memos:read", "tags:read"}
	if code := m5PostCode(t, aliceClient, base+"/settings/tokens", values, "/settings"); code != "token_created" {
		t.Fatalf("create scoped token = %q, want token_created", code)
	}
	readToken := m5RevealToken(t, aliceClient, base)
	if sc := apiTestScopes(t, app, readToken); sc != "memos:read,tags:read" {
		t.Errorf("stored scopes = %q, want memos:read,tags:read", sc)
	}
	// Settings page shows the scopes of existing tokens.
	_, page := getPage(t, aliceClient, base+"/settings")
	m5Want(t, "settings token scopes", page,
		`data-token-id=`, `memos:read`, `tags:read`, `name="scope"`, `value="memos:read"`, `value="memos:write"`, `value="tags:read"`, "令牌权限")

	// Explicit empty selection is rejected; unknown / elevated scopes are rejected.
	for _, bad := range [][]string{{""}, {"admin:all"}, {"memos:read", "admin:all"}, {"memories:read"}, {"memos:write", "users:read"}} {
		vals := url.Values{"_csrf": {aliceCSRF}, "name": {"越权令牌"}}
		vals["scope"] = bad
		if code := m5PostCode(t, aliceClient, base+"/settings/tokens", vals, "/settings"); code != "token_scope_invalid" {
			t.Errorf("bad scopes %v = %q, want token_scope_invalid", bad, code)
		}
	}
	// Omitted scope field keeps backward compatibility: full basic set.
	if code := m5PostCode(t, aliceClient, base+"/settings/tokens", url.Values{"_csrf": {aliceCSRF}, "name": {"默认令牌"}}, "/settings"); code != "token_created" {
		t.Fatalf("default-scope token create = %q", code)
	}
	defaultToken := m5RevealToken(t, aliceClient, base)
	if sc := apiTestScopes(t, app, defaultToken); sc != "memos:read,memos:write,tags:read" {
		t.Errorf("default token scopes = %q, want full basic set", sc)
	}

	// Owner settings form is capped at the same basic scopes.
	ownVals := url.Values{"_csrf": {ownerCSRF}, "name": {"站主令牌"}}
	ownVals["scope"] = []string{"memos:read", "admin:panel"}
	if code := m5PostCode(t, ownerClient, base+"/settings/tokens", ownVals, "/settings"); code != "token_scope_invalid" {
		t.Errorf("owner elevated scope = %q, want token_scope_invalid", code)
	}

	// --- Admin-issued member tokens (POST /admin/members/token) ---
	before := m5Count(t, app, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ?`, alice.ID)
	// Non-owner is rejected by mwOwner, and no token is created.
	if resp, _ := postForm(t, bobClient, base+"/admin/members/token", url.Values{
		"_csrf": {bobCSRF}, "user_id": {int64Str(alice.ID)}, "name": {"越权签发"}, "scope": {"memos:write"},
	}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("non-owner member token issue = %d, want 403", resp.StatusCode)
	}
	// Missing CSRF is rejected.
	if resp, _ := postForm(t, ownerClient, base+"/admin/members/token", url.Values{
		"user_id": {int64Str(alice.ID)}, "name": {"无令牌"}, "scope": {"memos:write"},
	}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("member token issue without CSRF = %d, want 403", resp.StatusCode)
	}
	// Escalation / empty selection / invalid names rejected.
	for _, tc := range []struct {
		vals url.Values
		want string
	}{
		{url.Values{"_csrf": {ownerCSRF}, "user_id": {int64Str(alice.ID)}, "name": {"越权"}, "scope": {"admin:all"}}, "token_scope_invalid"},
		{url.Values{"_csrf": {ownerCSRF}, "user_id": {int64Str(alice.ID)}, "name": {"空权限"}, "scope": {""}}, "token_scope_invalid"},
		{url.Values{"_csrf": {ownerCSRF}, "user_id": {int64Str(alice.ID)}, "name": {"  "}, "scope": {"memos:read"}}, "token_name_invalid"},
		{url.Values{"_csrf": {ownerCSRF}, "user_id": {"999999"}, "name": {"无此人"}, "scope": {"memos:read"}}, "member_missing"},
	} {
		if code := m5PostCode(t, ownerClient, base+"/admin/members/token", tc.vals, "/admin/members"); code != tc.want {
			t.Errorf("member token issue %v = %q, want %q", tc.vals.Get("name"), code, tc.want)
		}
	}
	if after := m5Count(t, app, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ?`, alice.ID); after != before {
		t.Errorf("rejected admin issues created %d tokens", after-before)
	}

	// Valid issue: 303, plaintext shown exactly once on /admin/members with the
	// member's identity, stored hashed with the chosen scopes.
	okVals := url.Values{"_csrf": {ownerCSRF}, "user_id": {int64Str(alice.ID)}, "name": {"助手 Agent"}}
	okVals["scope"] = []string{"memos:read", "memos:write"}
	if code := m5PostCode(t, ownerClient, base+"/admin/members/token", okVals, "/admin/members"); code != "member_token_created" {
		t.Fatalf("admin issue token = %q, want member_token_created", code)
	}
	_, page = getPage(t, ownerClient, base+"/admin/members?ok=member_token_created")
	m := m5NewTokenRe.FindStringSubmatch(page)
	if len(m) < 2 {
		t.Fatal("admin members page did not reveal the issued token")
	}
	issued := strings.TrimSpace(m[1])
	if !strings.HasPrefix(issued, apiTokenPrefix) || len(issued) != len(apiTokenPrefix)+43 {
		t.Fatalf("issued token format = %q", issued)
	}
	m5Want(t, "admin members token reveal", page,
		`data-new-token-value`, `data-copy-token="`+issued+`"`, `data-token-name="助手 Agent"`,
		"助手 Agent", "@alice", "只显示这一次", `/admin/members/token`, `name="scope"`, `data-member-token-form`)
	var issuedUser int64
	var issuedHash, issuedScopes string
	if err := sqlDB.QueryRow(`SELECT user_id, token_hash, scopes FROM api_tokens WHERE name = ?`, "助手 Agent").Scan(&issuedUser, &issuedHash, &issuedScopes); err != nil {
		t.Fatalf("issued token row: %v", err)
	}
	if issuedUser != alice.ID {
		t.Errorf("issued token owner = %d, want alice %d", issuedUser, alice.ID)
	}
	if issuedHash != auth.HashToken(issued) || strings.Contains(issuedHash, issued) {
		t.Error("issued token not stored as sha256 hash")
	}
	if issuedScopes != "memos:read,memos:write" {
		t.Errorf("issued scopes = %q", issuedScopes)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM admin_logs WHERE action = 'member.token'`); n < 1 {
		t.Error("admin issue missing audit log")
	}
	// Refresh never reveals the plaintext again; token still works as alice.
	_, page = getPage(t, ownerClient, base+"/admin/members")
	m5NotWant(t, "admin members after reveal", page, issued, "data-new-token-value")
	r, j := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", issued, "")
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("issued token /me = %d %v", r.StatusCode, j)
	}
	meUser, _ := j["user"].(map[string]any)
	if meUser["username"] != "alice" {
		t.Errorf("issued token belongs to %v, want alice", meUser["username"])
	}
	if fmt.Sprint(j["scopes"]) != "[memos:read memos:write]" {
		t.Errorf("issued token scopes in /me = %v", j["scopes"])
	}
	r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos", issued, `{"content":"助手第一条 v0240-issued"}`)
	if r.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Errorf("issued token create = %d %v", r.StatusCode, j)
	}
	// Scope cap on the issued token: no tags:read.
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/tags", issued, "")
	if r.StatusCode != http.StatusForbidden || j["error"] != "insufficient_scope" {
		t.Errorf("issued token tags = %d %v, want 403 insufficient_scope", r.StatusCode, j)
	}

	// Revocation immediately invalidates the issued token.
	var issuedID int64
	if err := sqlDB.QueryRow(`SELECT id FROM api_tokens WHERE name = ?`, "助手 Agent").Scan(&issuedID); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeAPIToken(ctx, sqlDB, issuedID, alice.ID); err != nil {
		t.Fatalf("revoke issued: %v", err)
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", issued, "")
	if r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
		t.Errorf("revoked issued token = %d %v, want 401 unauthorized", r.StatusCode, j)
	}
}

func TestAPIReadWriteFlow(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	sqlDB := app.DB()
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	bob := m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")
	api := &http.Client{Timeout: 60 * time.Second}
	allTok := apiTestToken(t, app, alice.ID, "full", store.AllTokenScopes)

	alicePub := apiTestMemo(t, app, alice.ID, "alice 公开 v0240 alpha", "public", []string{"生活"})
	aliceLogin := apiTestMemo(t, app, alice.ID, "alice 仅登录 v0240", "login", nil)
	alicePriv := apiTestMemo(t, app, alice.ID, "alice 私密 v0240", "private", nil)
	bobPub := apiTestMemo(t, app, bob.ID, "bob 公开 v0240", "public", []string{"公共"})
	bobPriv := apiTestMemo(t, app, bob.ID, "bob 私密 v0240", "private", []string{"秘密"})

	// --- GET /api/v1/me ---
	r, j := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", allTok, "")
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("/me = %d %v", r.StatusCode, j)
	}
	meUser, _ := j["user"].(map[string]any)
	if meUser["username"] != "alice" || meUser["displayName"] != "爱丽丝" || meUser["role"] != "user" {
		t.Errorf("/me user = %v", meUser)
	}
	if fmt.Sprint(j["scopes"]) != "[memos:read memos:write tags:read]" {
		t.Errorf("/me scopes = %v", j["scopes"])
	}
	rl, _ := j["rateLimit"].(map[string]any)
	if rl["maxPerHour"] != float64(60) {
		t.Errorf("/me rateLimit = %v, want maxPerHour 60", rl)
	}

	// --- GET /api/v1/memos: filters + visibility isolation + pagination ---
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos", allTok, "")
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("list = %d %v", r.StatusCode, j)
	}
	items := apiTestItems(t, j)
	if len(items) != 4 {
		t.Errorf("alice visible list count = %d, want 4 (own 3 + bob public)", len(items))
	}
	for _, want := range []int64{alicePub, aliceLogin, alicePriv, bobPub} {
		if !apiTestHasID(items, want) {
			t.Errorf("list missing visible memo %d", want)
		}
	}
	if apiTestHasID(items, bobPriv) {
		t.Error("list leaked bob's private memo")
	}
	first := items[0]
	if first["content"] == "" || first["createdAt"] == "" || first["visibility"] == "" {
		t.Errorf("list item missing fields: %v", first)
	}
	author, _ := first["author"].(map[string]any)
	if author["username"] == "" {
		t.Errorf("list item missing author: %v", first)
	}

	for _, tc := range []struct {
		query string
		want  []int64
		not   []int64
	}{
		{"?mine=1", []int64{alicePub, aliceLogin, alicePriv}, []int64{bobPub, bobPriv}},
		{"?visibility=public", []int64{alicePub, bobPub}, []int64{alicePriv, bobPriv}},
		{"?visibility=private", []int64{alicePriv}, []int64{alicePub, bobPriv}},
		{"?tag=" + url.QueryEscape("#生活"), []int64{alicePub}, []int64{aliceLogin, bobPub, bobPriv}},
		{"?tag=" + url.QueryEscape("公共"), []int64{bobPub}, []int64{alicePub}},
		{"?tag=" + url.QueryEscape("秘密"), nil, []int64{bobPriv}},
		{"?q=" + url.QueryEscape("bob"), []int64{bobPub}, []int64{bobPriv, alicePub}},
		{"?mine=1&visibility=private", []int64{alicePriv}, []int64{alicePub, bobPub}},
	} {
		r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos"+tc.query, allTok, "")
		if r.StatusCode != http.StatusOK || j["ok"] != true {
			t.Fatalf("list%s = %d %v", tc.query, r.StatusCode, j)
		}
		got := apiTestItems(t, j)
		for _, id := range tc.want {
			if !apiTestHasID(got, id) {
				t.Errorf("list%s missing %d", tc.query, id)
			}
		}
		for _, id := range tc.not {
			if apiTestHasID(got, id) {
				t.Errorf("list%s must not include %d", tc.query, id)
			}
		}
	}

	// Date range filter (Asia/Shanghai natural day).
	today := time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?from="+today+"&to="+today, allTok, "")
	if r.StatusCode != http.StatusOK || len(apiTestItems(t, j)) != 4 {
		t.Errorf("date filter today = %d %v", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?from=2020-01-01&to=2020-01-02", allTok, "")
	if r.StatusCode != http.StatusOK || len(apiTestItems(t, j)) != 0 {
		t.Errorf("date filter past = %d %v", r.StatusCode, j)
	}

	// Cursor pagination: two pages of 2, disjoint, covers all 4 visible.
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?limit=2", allTok, "")
	if r.StatusCode != http.StatusOK || j["hasMore"] != true {
		t.Fatalf("page1 = %d %v", r.StatusCode, j)
	}
	page1 := apiTestIDs(apiTestItems(t, j))
	cur, _ := j["nextCursor"].(string)
	if cur == "" {
		t.Fatal("page1 missing nextCursor")
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?limit=2&cursor="+url.QueryEscape(cur), allTok, "")
	if r.StatusCode != http.StatusOK || j["hasMore"] != false || j["nextCursor"] != "" {
		t.Fatalf("page2 = %d %v", r.StatusCode, j)
	}
	page2 := apiTestIDs(apiTestItems(t, j))
	if len(page1) != 2 || len(page2) != 2 {
		t.Errorf("page sizes = %d/%d, want 2/2", len(page1), len(page2))
	}
	seen := map[int64]bool{}
	for id := range page1 {
		seen[id] = true
	}
	for id := range page2 {
		if seen[id] {
			t.Errorf("pagination overlap id %d", id)
		}
		seen[id] = true
	}
	for _, id := range []int64{alicePub, aliceLogin, alicePriv, bobPub} {
		if !seen[id] {
			t.Errorf("pagination missed visible memo %d", id)
		}
	}

	// Invalid query parameters -> 400 JSON errors.
	for _, tc := range []struct {
		query string
		code  string
	}{
		{"?limit=0", "invalid_limit"},
		{"?limit=101", "invalid_limit"},
		{"?limit=abc", "invalid_limit"},
		{"?cursor=!!!", "invalid_cursor"},
		{"?cursor=" + "MTIz+"[:3] + "=", "invalid_cursor"},
		{"?visibility=friends", "invalid_visibility"},
		{"?from=2026-13-01", "invalid_date"},
		{"?to=2026-1-1", "invalid_date"},
		{"?from=2026-12-02&to=2026-12-01", "invalid_date"},
		{"?q=" + strings.Repeat("字", 101), "invalid_query"},
	} {
		r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos"+tc.query, allTok, "")
		if r.StatusCode != http.StatusBadRequest || j["ok"] != false || j["error"] != tc.code {
			t.Errorf("list%s = %d %v, want 400 %s", tc.query, r.StatusCode, j, tc.code)
		}
	}

	// --- GET /api/v1/memos/{id} ---
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos/"+int64Str(alicePriv), allTok, "")
	if r.StatusCode != http.StatusOK {
		t.Errorf("get own private = %d %v", r.StatusCode, j)
	}
	memoObj, _ := j["memo"].(map[string]any)
	if memoObj["content"] != "alice 私密 v0240" || memoObj["visibility"] != "private" {
		t.Errorf("get own private memo = %v", memoObj)
	}
	for _, tc := range []struct {
		id     int64
		status int
		code   string
	}{
		{bobPriv, 404, "not_found"}, {999999, 404, "not_found"}, {0, 400, "invalid_id"},
	} {
		r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos/"+int64Str(tc.id), allTok, "")
		if r.StatusCode != tc.status || j["error"] != tc.code {
			t.Errorf("get memo %d = %d %v, want %d %s", tc.id, r.StatusCode, j, tc.status, tc.code)
		}
	}
	if r, _ := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos/abc", allTok, ""); r.StatusCode != http.StatusBadRequest {
		t.Errorf("get memo abc = %d, want 400", r.StatusCode)
	}

	// --- GET /api/v1/tags ---
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/tags", allTok, "")
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("tags = %d %v", r.StatusCode, j)
	}
	tagBody := fmt.Sprint(j["tags"])
	if !strings.Contains(tagBody, "生活") || !strings.Contains(tagBody, "公共") {
		t.Errorf("tags = %s, want visible tags 生活/公共", tagBody)
	}
	if strings.Contains(tagBody, "秘密") {
		t.Errorf("tags leaked bob's private tag: %s", tagBody)
	}

	// --- PATCH /api/v1/memos/{id}: partial update + ownership ---
	r, j = m5APIRequest(t, api, http.MethodPatch, base+"/api/v1/memos/"+int64Str(alicePub),
		allTok, `{"content":"alice 公开已修改 v0240 beta","tags":["改后","#自动"]}`)
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("patch own = %d %v", r.StatusCode, j)
	}
	updated, _ := j["memo"].(map[string]any)
	if updated["content"] != "alice 公开已修改 v0240 beta" || fmt.Sprint(updated["tags"]) != "[改后 自动]" {
		t.Errorf("patched memo = %v", updated)
	}
	if updated["visibility"] != "public" || updated["pinned"] != false {
		t.Errorf("partial update changed untouched fields: %v", updated)
	}
	stored, err := store.GetMemoByID(ctx, sqlDB, alicePub)
	if err != nil || stored.Content != "alice 公开已修改 v0240 beta" || fmt.Sprint(stored.Tags) != "[改后 自动]" {
		t.Errorf("stored patched memo = %+v err=%v", stored, err)
	}
	// Partial update: only visibility, content/tags preserved.
	r, j = m5APIRequest(t, api, http.MethodPatch, base+"/api/v1/memos/"+int64Str(alicePub), allTok, `{"visibility":"private"}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("patch visibility = %d %v", r.StatusCode, j)
	}
	updated, _ = j["memo"].(map[string]any)
	if updated["visibility"] != "private" || updated["content"] != "alice 公开已修改 v0240 beta" || fmt.Sprint(updated["tags"]) != "[改后 自动]" {
		t.Errorf("visibility-only patch = %v", updated)
	}
	// Now private: invisible to guest, still visible to author via API.
	if r, _ := getPage(t, newClient(t, false), base+"/m/"+int64Str(alicePub)); r.StatusCode != http.StatusNotFound {
		t.Errorf("guest can read memo made private via API: %d", r.StatusCode)
	}
	// Invalid patch bodies.
	for _, tc := range []struct {
		label  string
		body   string
		status int
		code   string
	}{
		{"empty object", `{}`, 400, "bad_request"},
		{"malformed", `{`, 400, "bad_request"},
		{"empty content", `{"content":"   "}`, 400, "invalid_content"},
		{"too long", `{"content":"` + strings.Repeat("字", 10001) + `"}`, 413, "content_too_long"},
		{"bad visibility", `{"visibility":"friends"}`, 400, "invalid_visibility"},
		{"bad tag", `{"tags":["带 空格"]}`, 400, "invalid_tags"},
		{"too many tags", `{"tags":["1","2","3","4","5","6","7","8","9","10","11"]}`, 400, "invalid_tags"},
	} {
		r, j = m5APIRequest(t, api, http.MethodPatch, base+"/api/v1/memos/"+int64Str(alicePub), allTok, tc.body)
		if r.StatusCode != tc.status || j["error"] != tc.code {
			t.Errorf("patch %s = %d %v, want %d %s", tc.label, r.StatusCode, j, tc.status, tc.code)
		}
	}
	// Cross-user: bob's public memo is visible to alice, but still not editable.
	r, j = m5APIRequest(t, api, http.MethodPatch, base+"/api/v1/memos/"+int64Str(bobPub), allTok, `{"content":"篡改"}`)
	if r.StatusCode != http.StatusNotFound || j["error"] != "not_found" {
		t.Errorf("patch bob memo = %d %v, want 404", r.StatusCode, j)
	}
	if m, _ := store.GetMemoByID(ctx, sqlDB, bobPub); m == nil || strings.Contains(m.Content, "篡改") {
		t.Error("cross-user patch modified bob's memo")
	}
	if r, _ := m5APIRequest(t, api, http.MethodPatch, base+"/api/v1/memos/"+int64Str(bobPriv), allTok, `{"content":"篡改"}`); r.StatusCode != http.StatusNotFound {
		t.Errorf("patch bob private = %d, want 404", r.StatusCode)
	}

	// --- Pin ---
	r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(alicePub)+"/pin", allTok, `{"pinned":true}`)
	if r.StatusCode != http.StatusOK || j["pinned"] != true {
		t.Fatalf("pin = %d %v", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?mine=1", allTok, "")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("list after pin = %d %v", r.StatusCode, j)
	}
	firstList := apiTestItems(t, j)
	if len(firstList) == 0 || int64(firstList[0]["id"].(float64)) != alicePub || firstList[0]["pinned"] != true {
		t.Errorf("pinned memo not first after pin: %v", firstList)
	}
	r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(alicePub)+"/pin", allTok, `{"pinned":false}`)
	if r.StatusCode != http.StatusOK || j["pinned"] != false {
		t.Errorf("unpin = %d %v", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(alicePub)+"/pin", allTok, `{}`)
	if r.StatusCode != http.StatusOK || j["pinned"] != true {
		t.Errorf("toggle pin = %d %v", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(alicePub)+"/pin", allTok, `{`)
	if r.StatusCode != http.StatusBadRequest || j["error"] != "bad_request" {
		t.Errorf("pin malformed = %d %v", r.StatusCode, j)
	}
	if r, _ := m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(bobPub)+"/pin", allTok, `{"pinned":true}`); r.StatusCode != http.StatusNotFound {
		t.Errorf("pin bob memo = %d, want 404", r.StatusCode)
	}

	// --- Reactions (toggle as the token owner's user identity) ---
	emoji := demo.ReactionWhitelist[0]
	r, j = m5APIRequest(t, api, http.MethodPut, base+"/api/v1/memos/"+int64Str(bobPub)+"/reactions", allTok,
		`{"emoji":"`+emoji+`"}`)
	if r.StatusCode != http.StatusOK || j["active"] != true || j["count"] != float64(1) {
		t.Fatalf("react on = %d %v", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodPut, base+"/api/v1/memos/"+int64Str(bobPub)+"/reactions", allTok,
		`{"emoji":"`+emoji+`"}`)
	if r.StatusCode != http.StatusOK || j["active"] != false || j["count"] != float64(0) {
		t.Errorf("react off = %d %v", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodPut, base+"/api/v1/memos/"+int64Str(bobPub)+"/reactions", allTok, `{"emoji":"🖕"}`)
	if r.StatusCode != http.StatusBadRequest || j["error"] != "invalid_emoji" {
		t.Errorf("react invalid emoji = %d %v", r.StatusCode, j)
	}
	if r, _ := m5APIRequest(t, api, http.MethodPut, base+"/api/v1/memos/"+int64Str(bobPriv)+"/reactions", allTok, `{"emoji":"`+emoji+`"}`); r.StatusCode != http.StatusNotFound {
		t.Errorf("react on bob private = %d, want 404", r.StatusCode)
	}

	// --- Image scope migration on PATCH visibility ---
	status, up := m3Upload(t, aliceClient, base, aliceCSRF, "images", map[string][]byte{
		"v0240.png": m3PNG(t, 64, 64, color.RGBA{40, 120, 200, 255}),
	}, "public")
	if status != 200 || up["ok"] != true {
		t.Fatalf("upload for API patch = %d %v", status, up)
	}
	imgKey := up["images"].([]any)[0].(map[string]any)["key"].(string)
	r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos", allTok,
		`{"content":"API 带图改可见性 v0240","visibility":"public","imageKeys":["`+imgKey+`"]}`)
	if r.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Fatalf("create with image = %d %v", r.StatusCode, j)
	}
	imgMemo := int64(j["id"].(float64))
	r, j = m5APIRequest(t, api, http.MethodPatch, base+"/api/v1/memos/"+int64Str(imgMemo), allTok, `{"visibility":"private"}`)
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("patch visibility private = %d %v", r.StatusCode, j)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memo_images WHERE base_key = ? AND memo_id = ? AND storage_scope = 'private'`, imgKey, imgMemo); n != 1 {
		t.Errorf("image row not migrated to private scope (rows=%d)", n)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "private_uploads", imgKey, "full.webp")); err != nil {
		t.Errorf("image file not in private_uploads after PATCH: %v", err)
	}
	r, j = m5APIRequest(t, api, http.MethodPatch, base+"/api/v1/memos/"+int64Str(imgMemo), allTok, `{"visibility":"public"}`)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("patch visibility public = %d %v", r.StatusCode, j)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memo_images WHERE base_key = ? AND memo_id = ? AND storage_scope = 'public'`, imgKey, imgMemo); n != 1 {
		t.Errorf("image row not migrated back to public scope (rows=%d)", n)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "uploads", imgKey, "full.webp")); err != nil {
		t.Errorf("image file not back in uploads after PATCH: %v", err)
	}

	// --- Delete / restore / purge (soft delete, ownership only) ---
	delTok := apiTestToken(t, app, alice.ID, "delete-flow", store.AllTokenScopes)
	r, j = m5APIRequest(t, api, http.MethodDelete, base+"/api/v1/memos/"+int64Str(alicePub), delTok, "")
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("delete own = %d %v", r.StatusCode, j)
	}
	if _, err := store.GetMemoByID(ctx, sqlDB, alicePub); err == nil {
		t.Error("deleted memo still returned by GetMemoByID (not soft-deleted)")
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos/"+int64Str(alicePub), delTok, "")
	if r.StatusCode != http.StatusNotFound {
		t.Errorf("get deleted memo = %d %v, want 404", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?mine=1", delTok, "")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("list after delete = %d %v", r.StatusCode, j)
	}
	if apiTestHasID(apiTestItems(t, j), alicePub) {
		t.Error("deleted memo still in list")
	}
	// Another user's token can neither delete, restore nor purge it.
	r, j = m5APIRequest(t, api, http.MethodDelete, base+"/api/v1/memos/"+int64Str(bobPub), delTok, "")
	if r.StatusCode != http.StatusNotFound || j["error"] != "not_found" {
		t.Errorf("delete bob memo = %d %v, want 404", r.StatusCode, j)
	}
	if m, _ := store.GetMemoByID(ctx, sqlDB, bobPub); m == nil {
		t.Error("bob's memo was deleted by alice's token")
	}
	bobTok := apiTestToken(t, app, bob.ID, "bob-tok", store.AllTokenScopes)
	if r, _ := m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(alicePub)+"/restore", bobTok, ""); r.StatusCode != http.StatusNotFound {
		t.Errorf("bob restore alice memo = %d, want 404", r.StatusCode)
	}
	if r, _ := m5APIRequest(t, api, http.MethodDelete, base+"/api/v1/memos/"+int64Str(alicePub)+"/purge", bobTok, ""); r.StatusCode != http.StatusNotFound {
		t.Errorf("bob purge alice memo = %d, want 404", r.StatusCode)
	}
	// Author restores, then trashes + purges (files cleaned).
	r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(alicePub)+"/restore", delTok, "")
	if r.StatusCode != http.StatusOK || j["ok"] != true {
		t.Fatalf("restore own = %d %v", r.StatusCode, j)
	}
	if m, err := store.GetMemoByID(ctx, sqlDB, alicePub); err != nil || m.Content == "" {
		t.Errorf("restored memo = %v err=%v", m, err)
	}
	if r, _ := m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos/"+int64Str(alicePub)+"/restore", delTok, ""); r.StatusCode != http.StatusNotFound {
		t.Errorf("restore live memo = %d, want 404", r.StatusCode)
	}
	// Purge the image memo: delete -> purge -> image dir removed.
	r, _ = m5APIRequest(t, api, http.MethodDelete, base+"/api/v1/memos/"+int64Str(imgMemo), delTok, "")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("delete image memo = %d", r.StatusCode)
	}
	r, j = m5APIRequest(t, api, http.MethodDelete, base+"/api/v1/memos/"+int64Str(imgMemo)+"/purge", delTok, "")
	if r.StatusCode != http.StatusOK || j["ok"] != true || j["purgedFiles"] != float64(1) {
		t.Fatalf("purge image memo = %d %v", r.StatusCode, j)
	}
	if _, err := os.Stat(filepath.Join(app.DataDir(), "uploads", imgKey)); !os.IsNotExist(err) {
		t.Errorf("purged image dir still on disk: %v", err)
	}
	if r, _ := m5APIRequest(t, api, http.MethodDelete, base+"/api/v1/memos/"+int64Str(imgMemo)+"/purge", delTok, ""); r.StatusCode != http.StatusNotFound {
		t.Errorf("second purge = %d, want 404", r.StatusCode)
	}

	// Audit trail recorded for API writes.
	for _, action := range []string{"api.memo.create", "api.memo.update", "api.memo.delete", "api.memo.restore", "api.memo.purge", "api.memo.pin"} {
		if n := m5Count(t, app, `SELECT COUNT(*) FROM admin_logs WHERE action = ?`, action); n < 1 {
			t.Errorf("missing audit log action %s", action)
		}
	}

	// --- Scope enforcement ---
	readTok := apiTestToken(t, app, alice.ID, "read-only", []string{store.TokenScopeMemosRead})
	tagsTok := apiTestToken(t, app, alice.ID, "tags-only", []string{store.TokenScopeTagsRead})
	writeTok := apiTestToken(t, app, alice.ID, "write-only", []string{store.TokenScopeMemosWrite})

	r, _ = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos", readTok, "")
	if r.StatusCode != http.StatusOK {
		t.Errorf("read token list = %d", r.StatusCode)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/memos", `{"content":"scope denied"}`},
		{http.MethodPatch, "/api/v1/memos/" + int64Str(alicePriv), `{"content":"scope denied"}`},
		{http.MethodDelete, "/api/v1/memos/" + int64Str(alicePriv), ""},
		{http.MethodPost, "/api/v1/memos/" + int64Str(alicePriv) + "/pin", `{}`},
		{http.MethodPut, "/api/v1/memos/" + int64Str(alicePriv) + "/reactions", `{"emoji":"` + emoji + `"}`},
	} {
		r, j = m5APIRequest(t, api, tc.method, base+tc.path, readTok, tc.body)
		if r.StatusCode != http.StatusForbidden || j["error"] != "insufficient_scope" {
			t.Errorf("read-only %s %s = %d %v, want 403 insufficient_scope", tc.method, tc.path, r.StatusCode, j)
		}
	}
	if r, _ := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/tags", readTok, ""); r.StatusCode != http.StatusForbidden {
		t.Errorf("read-only tags = %d, want 403", r.StatusCode)
	}
	if r, _ := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", readTok, ""); r.StatusCode != http.StatusOK {
		t.Errorf("read-only /me = %d, want 200", r.StatusCode)
	}
	if r, _ := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/tags", tagsTok, ""); r.StatusCode != http.StatusOK {
		t.Errorf("tags-only tags = %d, want 200", r.StatusCode)
	}
	for _, path := range []string{"/api/v1/memos", "/api/v1/memos/" + int64Str(alicePub)} {
		if r, _ := m5APIRequest(t, api, http.MethodGet, base+path, tagsTok, ""); r.StatusCode != http.StatusForbidden {
			t.Errorf("tags-only GET %s = %d, want 403", path, r.StatusCode)
		}
	}
	if r, j = m5APIRequest(t, api, http.MethodPost, base+"/api/v1/memos", writeTok, `{"content":"write-only 可以发布 v0240"}`); r.StatusCode != http.StatusCreated {
		t.Errorf("write-only create = %d %v", r.StatusCode, j)
	}
	if r, _ := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos", writeTok, ""); r.StatusCode != http.StatusForbidden {
		t.Errorf("write-only list = %d, want 403", r.StatusCode)
	}

	// --- auth edges: cookie only, disabled user, unknown path, shared 60/h limit ---
	if r, j := m5APIRequest(t, aliceClient, http.MethodGet, base+"/api/v1/memos", "", ""); r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
		t.Errorf("cookie-only GET = %d %v, want 401", r.StatusCode, j)
	}
	if r, j := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/nope", allTok, ""); r.StatusCode != http.StatusNotFound || j["error"] != "not_found" {
		t.Errorf("unknown API path = %d %v, want 404 not_found", r.StatusCode, j)
	}
	disTok := apiTestToken(t, app, bob.ID, "disabled-user", store.AllTokenScopes)
	if _, err := sqlDB.Exec(`UPDATE users SET status = 'disabled' WHERE id = ?`, bob.ID); err != nil {
		t.Fatal(err)
	}
	if r, j := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", disTok, ""); r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" {
		t.Errorf("disabled user's token = %d %v, want 401", r.StatusCode, j)
	}
	// Shared hourly bucket: prefilling the key makes GET /me 429 too.
	rlTok := apiTestToken(t, app, alice.ID, "rate-test", store.AllTokenScopes)
	var rlID int64
	if err := sqlDB.QueryRow(`SELECT id FROM api_tokens WHERE name = ?`, "rate-test").Scan(&rlID); err != nil {
		t.Fatal(err)
	}
	rlKey := "apitoken:" + int64Str(rlID)
	for i := 0; i <= apiTokenMaxHour+1; i++ {
		if ok, _, _, err := store.HitRateLimit(ctx, sqlDB, rlKey, time.Hour, apiTokenMaxHour, time.Now()); err != nil || !ok {
			break
		}
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", rlTok, "")
	if r.StatusCode != http.StatusTooManyRequests || j["error"] != "rate_limited" {
		t.Errorf("rate limited /me = %d %v, want 429 rate_limited", r.StatusCode, j)
	}
	if r.Header.Get("Retry-After") == "" {
		t.Error("rate limited /me missing Retry-After")
	}
}

// v0.29.1 review fixes: auth error messages distinguish missing header /
// malformed header / invalid token; empty tag and invalid mine are rejected.
func TestAPIReviewFixesAuthAndQueryParams(t *testing.T) {
	app, base := m2InstalledApp(t)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	bob := m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	api := &http.Client{Timeout: 60 * time.Second}
	tok := apiTestToken(t, app, alice.ID, "full", store.AllTokenScopes)
	alicePub := apiTestMemo(t, app, alice.ID, "alice 公开 v0291", "public", []string{"生活"})
	bobPub := apiTestMemo(t, app, bob.ID, "bob 公开 v0291", "public", nil)

	// --- Authorization error messages ---
	r, j := m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", "", "")
	if r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" || j["message"] != "缺少 Authorization: Bearer 令牌" {
		t.Errorf("no auth header = %d %v, want 401 缺少 Authorization: Bearer 令牌", r.StatusCode, j)
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/me", "jotty_pat_definitely-invalid", "")
	if r.StatusCode != http.StatusUnauthorized || j["error"] != "unauthorized" || j["message"] != "令牌无效或已吊销" {
		t.Errorf("invalid bearer = %d %v, want 401 令牌无效或已吊销", r.StatusCode, j)
	}
	if r.Header.Get("WWW-Authenticate") == "" {
		t.Error("invalid bearer missing WWW-Authenticate")
	}
	for _, hdr := range []string{"Basic dXNlcjpwYXNz", "Bearer"} {
		resp, body := m5GetUA(t, api, base+"/api/v1/me", "", map[string]string{"Authorization": hdr})
		if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "Authorization 头格式应为 Bearer") {
			t.Errorf("malformed Authorization %q = %d %s, want 401 format message", hdr, resp.StatusCode, body)
		}
	}

	// --- tag: empty / "#" / overlong -> 400 invalid_tag ---
	for _, raw := range []string{"", "%23", "%20", url.QueryEscape(strings.Repeat("字", 31))} {
		r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?tag="+raw, tok, "")
		if r.StatusCode != http.StatusBadRequest || j["error"] != "invalid_tag" {
			t.Errorf("list ?tag=%s = %d %v, want 400 invalid_tag", raw, r.StatusCode, j)
		}
	}
	r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?tag="+url.QueryEscape("#生活"), tok, "")
	if r.StatusCode != http.StatusOK || !apiTestHasID(apiTestItems(t, j), alicePub) {
		t.Errorf("valid tag filter = %d %v, want alice note", r.StatusCode, j)
	}

	// --- mine: invalid values -> 400 invalid_mine; 0/false/empty mean no filter ---
	for _, v := range []string{"yes", "2", "notabool"} {
		r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?mine="+v, tok, "")
		if r.StatusCode != http.StatusBadRequest || j["error"] != "invalid_mine" {
			t.Errorf("list ?mine=%s = %d %v, want 400 invalid_mine", v, r.StatusCode, j)
		}
	}
	for _, v := range []string{"0", "false", ""} {
		r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?mine="+v, tok, "")
		if r.StatusCode != http.StatusOK {
			t.Fatalf("list ?mine=%s = %d %v, want 200", v, r.StatusCode, j)
		}
		got := apiTestItems(t, j)
		if len(got) != 2 || !apiTestHasID(got, alicePub) || !apiTestHasID(got, bobPub) {
			t.Errorf("list ?mine=%s returned %d items, want both visible notes", v, len(got))
		}
	}
	for _, v := range []string{"1", "true", "TRUE"} {
		r, j = m5APIRequest(t, api, http.MethodGet, base+"/api/v1/memos?mine="+v, tok, "")
		if r.StatusCode != http.StatusOK {
			t.Fatalf("list ?mine=%s = %d %v, want 200", v, r.StatusCode, j)
		}
		got := apiTestItems(t, j)
		if len(got) != 1 || !apiTestHasID(got, alicePub) {
			t.Errorf("list ?mine=%s returned %d items, want only alice note", v, len(got))
		}
	}
}
