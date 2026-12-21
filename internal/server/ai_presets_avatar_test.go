package server

import (
	"bytes"
	"context"
	"image/color"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/store"
)

func TestAdminAIPresetCardsAndPersonaAvatar(t *testing.T) {
	app, base, _ := aiTestApp(t)
	owner, csrf := m4OwnerClient(t, base)

	_, page := getPage(t, owner, base+"/admin/ai")
	if n := strings.Count(page, "data-ai-preset "); n != 3 && strings.Count(page, "data-ai-preset") < 3 {
		t.Fatalf("expected 3 preset persona cards, got %d", n)
	}
	for _, want := range []string{`data-username="dafeiyu"`, `data-username="xiaoke"`, `data-username="longniang"`, `data-ai-create-form`, `data-ai-presets`} {
		if !strings.Contains(page, want) {
			t.Errorf("/admin/ai missing %s", want)
		}
	}

	// Create a persona to attach an avatar to.
	form := url.Values{
		"_csrf": {csrf}, "username": {"dafeiyu"}, "display_name": {"BigFish"}, "prompt": {"you are a soft fish"},
		"temperature": {"0.9"}, "max_tokens": {"300"}, "daily_limit": {"3"}, "reply_limit": {"10"}, "enabled": {"1"},
	}
	if resp, _ := postForm(t, owner, base+"/admin/ai/personas", form); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("create persona = %d", resp.StatusCode)
	}
	personas, _ := store.ListPersonas(context.Background(), app.DB())
	if len(personas) != 1 {
		t.Fatalf("personas = %d", len(personas))
	}
	pid := personas[0].ID
	avatarURL := base + "/admin/ai/personas/" + int64Str(pid) + "/avatar"
	resetURL := avatarURL + "/reset"

	postMultipart := func(target string, data []byte) *http.Response {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("_csrf", csrf)
		part, _ := mw.CreateFormFile("image", "avatar.png")
		_, _ = part.Write(data)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, target, &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := owner.Do(req)
		if err != nil {
			t.Fatalf("multipart post: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp
	}

	// Bad image -> redirect with error code, no avatar stored.
	resp := postMultipart(avatarURL, []byte("not an image"))
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/ai?err=ai_avatar_bad" {
		t.Fatalf("bad avatar = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	// Valid PNG -> installed on the bound user account.
	resp = postMultipart(avatarURL, m3PNG(t, 240, 240, color.RGBA{30, 120, 200, 255}))
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/ai?ok=ai_avatar_saved" {
		t.Fatalf("avatar upload = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	got, _ := store.GetPersonaByID(context.Background(), app.DB(), pid)
	if !got.AvatarKey.Valid || got.AvatarKey.String == "" {
		t.Fatalf("avatar key not stored on persona user")
	}
	getAvatar := func(target string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Sec-Fetch-Dest", "image")
		resp, err := owner.Do(req)
		if err != nil {
			t.Fatalf("avatar GET: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp
	}
	key := got.AvatarKey.String
	if resp := getAvatar(base + "/avatar/" + key + "/thumb"); resp.StatusCode != http.StatusOK {
		t.Fatalf("uploaded avatar not served: %d", resp.StatusCode)
	}
	_, page = getPage(t, owner, base+"/admin/ai")
	if !strings.Contains(page, "/avatar/"+key+"/thumb") || !strings.Contains(page, `action="`+"/admin/ai/personas/"+int64Str(pid)+`/avatar/reset"`) {
		t.Fatalf("admin page does not show uploaded avatar or reset action")
	}

	// CSRF is required for the upload.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("image", "avatar.png")
	_, _ = part.Write(m3PNG(t, 64, 64, color.RGBA{200, 30, 30, 255}))
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, avatarURL, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	noCSRF, err := owner.Do(req)
	if err != nil {
		t.Fatalf("no-csrf multipart: %v", err)
	}
	noCSRF.Body.Close()
	if noCSRF.StatusCode != http.StatusForbidden {
		t.Fatalf("avatar upload without CSRF = %d, want 403", noCSRF.StatusCode)
	}

	// Non-owner member cannot upload or reset.
	m4CreateUser(t, app, "plainmember", "Plain", "PlainPass123")
	member, memberCSRF := m5MemberClient(t, base, "plainmember", "PlainPass123")
	if resp, _ := postForm(t, member, resetURL, url.Values{"_csrf": {memberCSRF}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member avatar reset = %d, want 403", resp.StatusCode)
	}

	// Reset clears the avatar and deletes old files.
	resp, _ = postForm(t, owner, resetURL, url.Values{"_csrf": {csrf}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/ai?ok=ai_avatar_reset" {
		t.Fatalf("avatar reset = %d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	got, _ = store.GetPersonaByID(context.Background(), app.DB(), pid)
	if got.AvatarKey.Valid && got.AvatarKey.String != "" {
		t.Fatalf("avatar key still set after reset: %+v", got.AvatarKey)
	}
	if resp := getAvatar(base + "/avatar/" + key + "/thumb"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("old avatar should 404 after reset, got %d", resp.StatusCode)
	}
	// Unknown persona is 404.
	if resp, _ := postForm(t, owner, base+"/admin/ai/personas/99999/avatar/reset", url.Values{"_csrf": {csrf}}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("reset missing persona = %d, want 404", resp.StatusCode)
	}
}
