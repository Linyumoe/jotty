package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Linyumoe/jotty/internal/ai"
	"github.com/Linyumoe/jotty/internal/ops"
	"github.com/Linyumoe/jotty/internal/store"
)

func aiTestApp(t *testing.T) (*App, string, int64) {
	t.Helper()
	dir := t.TempDir()
	owner, err := ops.Init(dir, "127.0.0.1:28123", "http://127.0.0.1:28123", "owner", "OwnerPass123", "Owner")
	if err != nil {
		t.Fatalf("ops.Init: %v", err)
	}
	app := newTestApp(t, dir, "")
	return app, "http://" + app.ActiveListen(), owner.ID
}

func TestCommentsFlowPermissions(t *testing.T) {
	app, base, ownerID := aiTestApp(t)
	memoID := m5Memo(t, app, ownerID, "comment test public note", "public")
	noteURL := base + "/m/" + int64Str(memoID)
	action := base + "/memo/" + int64Str(memoID) + "/comments"

	// Guest sees the login prompt instead of the form, and posting bounces to login.
	guest := newClient(t, false)
	if resp, body := getPage(t, guest, noteURL); resp.StatusCode != http.StatusOK || !strings.Contains(body, "comments__guest") || strings.Contains(body, "data-comment-form") {
		t.Fatalf("guest detail missing login prompt or leaked comment form (status=%d)", resp.StatusCode)
	}
	_, loginPage := getPage(t, guest, base+"/login")
	guestCSRF := mustCSRF(t, loginPage)
	resp, _ := postForm(t, guest, action, url.Values{"_csrf": {guestCSRF}, "content": {"guest cannot comment"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?next=%2Fm%2F"+int64Str(memoID) {
		t.Fatalf("guest comment = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// Member creates a comment.
	m4CreateUser(t, app, "commenter", "Commenter", "CommentPass123")
	member, csrf := m5MemberClient(t, base, "commenter", "CommentPass123")
	resp, _ = postForm(t, member, action, url.Values{"_csrf": {csrf}, "content": {"first comment"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/m/"+int64Str(memoID)+"#comments" {
		t.Fatalf("member comment = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	_, body := getPage(t, member, noteURL)
	for _, want := range []string{"first comment", `data-ai="0"`, "data-comment-form"} {
		if !strings.Contains(body, want) {
			t.Errorf("detail after comment missing %q", want)
		}
	}
	if strings.Contains(body, "sticker-opt") || strings.Contains(body, "assets/stickers") {
		t.Errorf("detail still exposes stickers after removal")
	}

	comments, err := store.ListComments(context.Background(), app.DB(), memoID)
	if err != nil || len(comments) != 1 {
		t.Fatalf("comments = %d err=%v", len(comments), err)
	}
	topID := comments[0].ID

	// One-level reply is accepted.
	resp, _ = postForm(t, member, action, url.Values{"_csrf": {csrf}, "content": {"reply one"}, "parent_id": {int64Str(topID)}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("reply to top-level = %d", resp.StatusCode)
	}
	comments, _ = store.ListComments(context.Background(), app.DB(), memoID)
	var replyID int64
	for _, c := range comments {
		if c.ParentID.Valid {
			replyID = c.ID
		}
	}
	if replyID == 0 {
		t.Fatalf("reply was not inserted")
	}
	// Reply to a reply is rejected (max one reply level).
	resp, _ = postForm(t, member, action, url.Values{"_csrf": {csrf}, "content": {"nested reply"}, "parent_id": {int64Str(replyID)}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reply to reply = %d, want 400", resp.StatusCode)
	}
	// Validation: empty, too long, missing CSRF.
	if resp, _ := postForm(t, member, action, url.Values{"_csrf": {csrf}, "content": {"   "}}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty comment = %d, want 400", resp.StatusCode)
	}
	if resp, _ := postForm(t, member, action, url.Values{"_csrf": {csrf}, "content": {strings.Repeat("x", 501)}}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("too long comment = %d, want 400", resp.StatusCode)
	}
	if resp, _ := postForm(t, member, action, url.Values{"content": {"no token"}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("comment without CSRF = %d, want 403", resp.StatusCode)
	}

	// Another member cannot delete someone else's comment.
	m4CreateUser(t, app, "other2", "Other2", "OtherPass123")
	other, otherCSRF := m5MemberClient(t, base, "other2", "OtherPass123")
	delURL := base + "/memo/" + int64Str(memoID) + "/comments/" + int64Str(topID) + "/delete"
	resp, raw := postForm(t, other, delURL, url.Values{"_csrf": {otherCSRF}})
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(raw, `"ok":false`) {
		t.Fatalf("other member delete = %d body=%s", resp.StatusCode, raw)
	}
	// Author deletes own reply via normal form -> 303 back to the note.
	resp, _ = postForm(t, member, base+"/memo/"+int64Str(memoID)+"/comments/"+int64Str(replyID)+"/delete", url.Values{"_csrf": {csrf}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/m/"+int64Str(memoID)+"#comments" {
		t.Fatalf("own delete form = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	// Owner can delete any comment (JSON response when requested).
	owner, ownerCSRF := m4OwnerClient(t, base)
	req, _ := http.NewRequest(http.MethodPost, delURL, strings.NewReader(url.Values{"_csrf": {ownerCSRF}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	jresp, err := owner.Do(req)
	if err != nil {
		t.Fatalf("owner JSON delete: %v", err)
	}
	var out map[string]any
	_ = json.NewDecoder(jresp.Body).Decode(&out)
	jresp.Body.Close()
	if jresp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("owner JSON delete = %d %v", jresp.StatusCode, out)
	}
	// Deleting a missing comment is 404.
	if resp, _ := postForm(t, owner, delURL, url.Values{"_csrf": {ownerCSRF}}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing comment = %d, want 404", resp.StatusCode)
	}
}

func TestParseAIOutputAndClient(t *testing.T) {
	text, err := parseAIOutput("```json\n{\"text\":\"hello there\"}\n```", 100)
	if err != nil || text != "hello there" {
		t.Fatalf("fenced parse = %q %v", text, err)
	}
	text, err = parseAIOutput("just plain text", 100)
	if err != nil || text != "just plain text" {
		t.Fatalf("raw fallback = %q %v", text, err)
	}
	// Compatible models may use content/message/reply instead of text.
	for _, alias := range []string{"content", "message", "reply"} {
		in := `{"` + alias + `":"别名回复"}`
		got, e := parseAIOutput(in, 100)
		if e != nil || got != "别名回复" {
			t.Errorf("alias %s parse = %q %v", alias, got, e)
		}
	}
	// text still wins when several fields are present.
	if got, e := parseAIOutput(`{"text":"正文","content":"次要"}`, 100); e != nil || got != "正文" {
		t.Errorf("text precedence = %q %v", got, e)
	}
	if _, err := parseAIOutput(`{"text":""}`, 100); err == nil {
		t.Fatalf("empty model output should error")
	}
	// Failure reason includes a sanitized snippet of the raw reply.
	reason := aiFailureReason(errors.New("模型未返回可用内容"), " {\"content\":\"\"} \n 多余 ")
	if !strings.Contains(reason, "原始返回") || strings.Contains(reason, "\n") {
		t.Errorf("failure reason not diagnosable: %q", reason)
	}
	if _, err := ai.NewClient(ai.Config{BaseURL: "ftp://x", Model: "m"}); err == nil {
		t.Fatalf("non-http base URL should be rejected")
	}
	if _, err := ai.NewClient(ai.Config{BaseURL: "https://example.com", Model: ""}); err == nil {
		t.Fatalf("empty model should be rejected")
	}
}

func TestAIRunRoundWithFakeModel(t *testing.T) {
	app, _, ownerID := aiTestApp(t)
	var calls int32
	var authSeen int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected model path %s", r.URL.Path)
		}
		if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer sk-") {
			atomic.StoreInt32(&authSeen, 1)
		}
		content := `{"text":"windy day but fine at home"}`
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
			"usage":   map[string]any{"prompt_tokens": 11, "completion_tokens": 7},
		})
	}))
	defer fake.Close()

	ctx := context.Background()
	if err := app.updateSettings(ctx, map[string]string{
		"ai_enabled": "1", "ai_api_base": fake.URL + "/v1", "ai_api_key": "sk-test", "ai_model": "fake-model",
		"ai_daily_calls": "20", "ai_interval_min": "30", "ai_interval_max": "180", "ai_post_gap_min": "240", "ai_post_gap_max": "720", "ai_reply_cooldown": "0",
	}); err != nil {
		t.Fatalf("updateSettings: %v", err)
	}
	personaUser := m4CreateUser(t, app, "dafeiyu", "BigFish", "PersonaPass123")
	persona, err := store.CreatePersona(ctx, app.DB(), personaUser.ID, "you are a soft fish", true, 80, 300, 3, 10)
	if err != nil {
		t.Fatalf("CreatePersona: %v", err)
	}

	// Forced single post.
	outcome, _, err := app.runAIRound(ctx, "speak", persona.ID)
	if err != nil || outcome != "posted" {
		t.Fatalf("speak run = %q %v", outcome, err)
	}
	if atomic.LoadInt32(&calls) != 1 || atomic.LoadInt32(&authSeen) != 1 {
		t.Fatalf("model calls=%d authSeen=%d", calls, authSeen)
	}
	runs, err := store.ListRecentAIRuns(ctx, app.DB(), 5)
	if err != nil || len(runs) != 1 || !runs[0].OK || runs[0].Action != "post" || runs[0].PromptTokens != 11 {
		t.Fatalf("ai_runs after speak = %+v err=%v", runs, err)
	}
	// The post is a public memo authored by the persona account.
	personaMemo, err := store.PickRandomPublicMemo(ctx, app.DB(), ownerID)
	if err != nil || personaMemo.UserID != personaUser.ID {
		t.Fatalf("persona memo missing err=%v cue=%+v", err, personaMemo)
	}
	// Human comment on the persona's memo creates a pending trigger.
	humanID, err := store.CreateComment(ctx, app.DB(), personaMemo.ID, ownerID, 0, "hello fish", false)
	if err != nil {
		t.Fatalf("human comment: %v", err)
	}
	triggers, _ := store.ListPendingTriggers(ctx, app.DB(), 10)
	if len(triggers) != 1 || triggers[0].CommentID != humanID {
		t.Fatalf("pending triggers = %+v", triggers)
	}
	// A free round answers the human trigger first (reply, is_ai=1, parent=human comment).
	outcome, _, err = app.runAIRound(ctx, "free", 0)
	if err != nil || outcome != "replied" {
		t.Fatalf("free run = %q %v", outcome, err)
	}
	comments, _ := store.ListComments(ctx, app.DB(), personaMemo.ID)
	var aiReply *store.Comment
	for _, c := range comments {
		if c.IsAI {
			aiReply = c
		}
	}
	if aiReply == nil || aiReply.ParentID.Int64 != humanID || aiReply.Content == "" {
		t.Fatalf("AI reply missing or incorrect: %+v", aiReply)
	}
	if left, _ := store.ListPendingTriggers(ctx, app.DB(), 10); len(left) != 0 {
		t.Fatalf("trigger should be done, left=%d", len(left))
	}
	// AI comments never create triggers, so the bot cannot reply to itself.
	before, _ := store.ListPendingTriggers(ctx, app.DB(), 10)
	if _, err := store.CreateComment(ctx, app.DB(), personaMemo.ID, personaUser.ID, 0, "bot top comment", true); err != nil {
		t.Fatalf("AI comment: %v", err)
	}
	after, _ := store.ListPendingTriggers(ctx, app.DB(), 10)
	if len(after) != len(before) {
		t.Fatalf("AI comment created a trigger: %d -> %d", len(before), len(after))
	}
	// Human reply to an AI top-level comment triggers that persona again.
	aiTop, err := store.CreateComment(ctx, app.DB(), personaMemo.ID, personaUser.ID, 0, "bot top comment 2", true)
	if err != nil {
		t.Fatalf("AI top comment: %v", err)
	}
	if _, err := store.CreateComment(ctx, app.DB(), personaMemo.ID, ownerID, aiTop, "human reply", false); err != nil {
		t.Fatalf("human reply: %v", err)
	}
	triggers, _ = store.ListPendingTriggers(ctx, app.DB(), 10)
	if len(triggers) != 1 {
		t.Fatalf("reply to AI top-level should trigger persona, got %d", len(triggers))
	}
	// Budget guard: total call limit already reached blocks further calls.
	_ = app.updateSettings(ctx, map[string]string{"ai_daily_calls": "1"})
	if outcome, _, _ := app.runAIRound(ctx, "free", 0); outcome != "budget" {
		t.Fatalf("budget guard outcome = %q", outcome)
	}
	// Global switch off blocks calls.
	_ = app.updateSettings(ctx, map[string]string{"ai_enabled": "0", "ai_daily_calls": "20"})
	if outcome, _, _ := app.runAIRound(ctx, "free", 0); outcome != "disabled" {
		t.Fatalf("disabled outcome = %q", outcome)
	}
}

// TestAIRunRoundCompatibleReplies proves the two failure modes from the admin
// run log are fixed end-to-end: a model that answers with {"content": ...}
// instead of {"text": ...}, and a reasoning model that leaves content empty
// and puts the whole reply in reasoning_content.
func TestAIRunRoundCompatibleReplies(t *testing.T) {
	for i, tc := range []struct {
		name string
		msg  map[string]any
	}{
		{"json_content_field", map[string]any{"content": `{"content":"别名字段的回复"}`}},
		{"reasoning_only", map[string]any{"content": "", "reasoning_content": `{"text":"思考链的回复"}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _, _ := aiTestApp(t)
			fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": tc.msg}},
					"usage":   map[string]any{"prompt_tokens": 1, "completion_tokens": 1},
				})
			}))
			defer fake.Close()
			ctx := context.Background()
			if err := app.updateSettings(ctx, map[string]string{
				"ai_enabled": "1", "ai_api_base": fake.URL + "/v1", "ai_api_key": "sk-test", "ai_model": "fake",
				"ai_daily_calls": "20", "ai_interval_min": "30", "ai_interval_max": "180", "ai_post_gap_min": "240", "ai_post_gap_max": "720", "ai_reply_cooldown": "0",
			}); err != nil {
				t.Fatal(err)
			}
			uid := m4CreateUser(t, app, fmt.Sprintf("bot%d", i), "Bot", "PersonaPass123")
			persona, err := store.CreatePersona(ctx, app.DB(), uid.ID, "test persona", true, 80, 300, 3, 10)
			if err != nil {
				t.Fatal(err)
			}
			outcome, msg, err := app.runAIRound(ctx, "speak", persona.ID)
			if err != nil || outcome != "posted" {
				t.Fatalf("compatible reply run = %q %q %v", outcome, msg, err)
			}
			runs, _ := store.ListRecentAIRuns(ctx, app.DB(), 5)
			if len(runs) != 1 || !runs[0].OK {
				t.Fatalf("run should be recorded OK, got %+v", runs)
			}
		})
	}
}

func TestAdminAIPageSettingsAndPersonas(t *testing.T) {
	app, base, _ := aiTestApp(t)
	owner, _ := m4OwnerClient(t, base)
	_, page := getPage(t, owner, base+"/admin/ai")
	for _, want := range []string{`action="/admin/ai/settings"`, `action="/admin/ai/personas"`, `action="/admin/ai/cards"`, "最近"} {
		if !strings.Contains(page, want) {
			t.Errorf("/admin/ai missing %q", want)
		}
	}
	csrf := mustCSRF(t, page)
	// Non-owner cannot open or post.
	m4CreateUser(t, app, "plainmember", "Plain", "PlainPass123")
	member, _ := m5MemberClient(t, base, "plainmember", "PlainPass123")
	if resp, _ := getPage(t, member, base+"/admin/ai"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member /admin/ai = %d", resp.StatusCode)
	}

	// Settings: missing CSRF, invalid base, then valid save.
	form := url.Values{
		"ai_enabled": {"1"}, "ai_api_base": {"https://api.example.com/v1"}, "ai_api_key": {"sk-secret-123"},
		"ai_model": {"deepseek-chat"}, "ai_daily_calls": {"25"}, "ai_interval_min": {"15"}, "ai_interval_max": {"90"}, "ai_post_gap_min": {"120"}, "ai_post_gap_max": {"360"}, "ai_reply_cooldown": {"3"},
	}
	if resp, _ := postForm(t, owner, base+"/admin/ai/settings", cloneValues(form)); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("settings without CSRF = %d", resp.StatusCode)
	}
	bad := cloneValues(form)
	bad.Set("ai_api_base", "ftp://bad")
	bad.Set("_csrf", csrf)
	if resp, _ := postForm(t, owner, base+"/admin/ai/settings", bad); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid base settings = %d, want 400", resp.StatusCode)
	}
	form.Set("_csrf", csrf)
	resp, _ := postForm(t, owner, base+"/admin/ai/settings", form)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/ai?ok=ai_saved" {
		t.Fatalf("valid settings = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if st := app.Settings(); st["ai_enabled"] != "1" || st["ai_api_key"] != "sk-secret-123" || st["ai_model"] != "deepseek-chat" || st["ai_daily_calls"] != "25" || st["ai_interval_min"] != "15" || st["ai_interval_max"] != "90" || st["ai_post_gap_max"] != "360" {
		t.Fatalf("saved settings mismatch: %+v", st)
	}
	// Page never echoes the stored key but marks it as set.
	_, page = getPage(t, owner, base+"/admin/ai")
	if strings.Contains(page, "sk-secret-123") || !strings.Contains(page, "ai_api_key_clear") {
		t.Fatalf("api key leaked or set-state checkbox missing")
	}
	// Blank key keeps the stored one; clear checkbox removes it.
	keep := cloneValues(form)
	keep.Set("ai_api_key", "")
	keep.Set("_csrf", mustCSRF(t, page))
	if resp, _ := postForm(t, owner, base+"/admin/ai/settings", keep); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("keep key save = %d", resp.StatusCode)
	}
	if got := app.Settings()["ai_api_key"]; got != "sk-secret-123" {
		t.Fatalf("blank api key should keep stored key, got %q", got)
	}
	clearV := cloneValues(form)
	clearV.Set("ai_api_key", "")
	clearV.Set("ai_api_key_clear", "1")
	clearV.Set("_csrf", mustCSRF(t, page))
	if resp, _ := postForm(t, owner, base+"/admin/ai/settings", clearV); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("clear key save = %d", resp.StatusCode)
	}
	if got := app.Settings()["ai_api_key"]; got != "" {
		t.Fatalf("cleared api key still %q", got)
	}

	// Persona create through the admin form.
	personaForm := url.Values{
		"_csrf": {csrf}, "username": {"dafeiyu"}, "display_name": {"BigFish"}, "prompt": {"you are a soft fish"},
		"temperature": {"0.8"}, "max_tokens": {"300"}, "daily_limit": {"3"}, "reply_limit": {"10"}, "enabled": {"1"},
	}
	if resp, _ := postForm(t, owner, base+"/admin/ai/personas", personaForm); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/ai?ok=ai_persona_created" {
		t.Fatalf("create persona = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	personas, _ := store.ListPersonas(context.Background(), app.DB())
	if len(personas) != 1 || personas[0].Username != "dafeiyu" || !personas[0].Enabled {
		t.Fatalf("persona not created: %+v", personas)
	}
	pid := personas[0].ID
	// Duplicate username is a 400, not a second persona.
	dup := cloneValues(personaForm)
	dup.Set("display_name", "BigFishTwo")
	if resp, _ := postForm(t, owner, base+"/admin/ai/personas", dup); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("duplicate persona username = %d, want 400", resp.StatusCode)
	}
	// Update persona.
	upd := url.Values{
		"_csrf": {csrf}, "prompt": {"updated persona prompt"}, "temperature": {"1.1"}, "max_tokens": {"400"},
		"daily_limit": {"5"}, "reply_limit": {"8"}, "enabled": {"1"},
	}
	if resp, _ := postForm(t, owner, base+"/admin/ai/personas/"+int64Str(pid), upd); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/ai?ok=ai_persona_saved" {
		t.Fatalf("update persona = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	got, _ := store.GetPersonaByID(context.Background(), app.DB(), pid)
	if got.Prompt != "updated persona prompt" || got.Temperature != 110 || got.DailyLimit != 5 || got.ReplyLimit != 8 {
		t.Fatalf("persona update mismatch: %+v", got)
	}
	// Topic cards add/delete.
	cardForm := url.Values{"_csrf": {csrf}, "content": {"a song on repeat"}}
	if resp, _ := postForm(t, owner, base+"/admin/ai/cards", cardForm); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/ai?ok=ai_card_added" {
		t.Fatalf("add card = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	cards, _ := store.ListTopicCards(context.Background(), app.DB())
	if len(cards) != 1 {
		t.Fatalf("cards = %d", len(cards))
	}
	if resp, _ := postForm(t, owner, base+"/admin/ai/cards/"+int64Str(cards[0].ID)+"/delete", url.Values{"_csrf": {csrf}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete card = %d", resp.StatusCode)
	}
	// Unbind persona keeps the normal account.
	if resp, _ := postForm(t, owner, base+"/admin/ai/personas/"+int64Str(pid)+"/delete", url.Values{"_csrf": {csrf}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete persona = %d", resp.StatusCode)
	}
	if _, err := store.GetPersonaByID(context.Background(), app.DB(), pid); err == nil {
		t.Fatalf("persona still exists after unbind")
	}
	user, err := store.GetUserByUsername(context.Background(), app.DB(), "dafeiyu")
	if err != nil || user == nil {
		t.Fatalf("persona user account should remain after unbind: %v", err)
	}
}

func cloneValues(in url.Values) url.Values {
	out := url.Values{}
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}
