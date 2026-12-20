package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/store"
)

// Tags live in their own column/field instead of "#tag" in the body.
func TestFormTagsAreIndependent(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	sqlDB := app.DB()
	ctx := context.Background()

	// Create through the normal form path: tags come from the separate field,
	// inline #tags are still moved out of the body and merged.
	resp, body := postForm(t, owner, base+"/memo/new", url.Values{
		"_csrf": {csrf}, "content": {"带标签的笔记 #正文标签"}, "visibility": {"public"},
		"tags": {"Go，生活,go"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create with tags = %d %s", resp.StatusCode, body)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(body), &created); err != nil || created["ok"] != true {
		t.Fatalf("create response = %q err=%v", body, err)
	}
	noteID := int64(created["id"].(float64))
	m, err := store.GetMemoByID(ctx, sqlDB, noteID)
	if err != nil {
		t.Fatalf("GetMemoByID: %v", err)
	}
	if m.Content != "带标签的笔记" {
		t.Errorf("stored content = %q, want cleaned body", m.Content)
	}
	if fmt.Sprint(m.Tags) != "[Go 生活 正文标签]" {
		t.Errorf("stored tags = %v, want [Go 生活 正文标签]", m.Tags)
	}

	// Timeline card exposes data-tags and renders chips without a '#' prefix.
	_, home := getPage(t, owner, base+"/")
	card := cardByID(t, home, noteID)
	m5Want(t, "tagged card", card, `data-tags="Go 生活 正文标签"`, `class="tag-chip"`, "正文标签</a>")
	m5NotWant(t, "tagged card", card, "#正文标签")

	// Invalid tag -> 400 with a clear message, nothing created.
	resp, body = postForm(t, owner, base+"/memo/new", url.Values{
		"_csrf": {csrf}, "content": {"非法标签"}, "tags": {"bad!tag"},
	})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "标签格式无效") {
		t.Errorf("invalid tag = %d %q", resp.StatusCode, body)
	}
	// More than 10 tags -> 400.
	tooMany := url.Values{
		"_csrf": {csrf}, "content": {"超多标签"},
		"tags": {"a b c d e f g h i j k"},
	}
	resp, body = postForm(t, owner, base+"/memo/new", tooMany)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, "最多添加 10 个标签") {
		t.Errorf("too many tags = %d %q", resp.StatusCode, body)
	}
	if n := m5Count(t, app, `SELECT COUNT(*) FROM memos`); n != 1 {
		t.Errorf("rejected posts created memos; count = %d", n)
	}

	// Edit via JSON: explicit tags replace the list and inline #tags merge in.
	resp, data := m2JSONPost(t, owner, base+"/memo/"+int64Str(noteID)+"/edit", map[string]any{
		"content": "改过的正文 #行内标签", "visibility": "public", "tags": []string{"显式"},
	}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("edit tags = %d %v", resp.StatusCode, data)
	}
	m, _ = store.GetMemoByID(ctx, sqlDB, noteID)
	if m.Content != "改过的正文" || fmt.Sprint(m.Tags) != "[显式 行内标签]" {
		t.Errorf("after edit content=%q tags=%v", m.Content, m.Tags)
	}

	// Editing with an empty tags array clears the tags.
	resp, data = m2JSONPost(t, owner, base+"/memo/"+int64Str(noteID)+"/edit", map[string]any{
		"content": "不要标签了", "visibility": "public", "tags": []string{},
	}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("clear tags = %d %v", resp.StatusCode, data)
	}
	m, _ = store.GetMemoByID(ctx, sqlDB, noteID)
	if len(m.Tags) != 0 {
		t.Errorf("tags not cleared: %v", m.Tags)
	}
}

func TestAPITags(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	u := m4CreateUser(t, app, "apiuser", "接口用户", "ApiUserPass123")
	raw, err := auth.RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	token := apiTokenPrefix + raw
	if _, err := store.CreateAPIToken(ctx, app.DB(), u.ID, "tag api", token[:len(apiTokenPrefix)+8], auth.HashToken(token), store.AllTokenScopes); err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	api := &http.Client{Timeout: 10 * time.Second}
	apiURL := base + "/api/v1/memos"

	// Explicit tags are validated, deduped, and inline #tags merge into them.
	resp, j := m5APIRequest(t, api, http.MethodPost, apiURL, token,
		`{"content":"API 笔记 #行内","tags":["#Go","生活","go"]}`)
	if resp.StatusCode != http.StatusCreated || j["ok"] != true {
		t.Fatalf("API create = %d %v", resp.StatusCode, j)
	}
	if got := fmt.Sprint(j["tags"]); got != "[Go 生活 行内]" {
		t.Errorf("API response tags = %s, want [Go 生活 行内]", got)
	}
	noteID := int64(j["id"].(float64))
	m, err := store.GetMemoByID(ctx, app.DB(), noteID)
	if err != nil {
		t.Fatalf("GetMemoByID: %v", err)
	}
	if m.Content != "API 笔记" || fmt.Sprint(m.Tags) != "[Go 生活 行内]" {
		t.Errorf("stored API memo content=%q tags=%v", m.Content, m.Tags)
	}

	// Omitted tags -> empty array in both storage and response.
	resp, j = m5APIRequest(t, api, http.MethodPost, apiURL, token, `{"content":"无标签 API 笔记"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("API create plain = %d %v", resp.StatusCode, j)
	}
	if tags, ok := j["tags"].([]any); !ok || len(tags) != 0 {
		t.Errorf("plain API tags = %#v, want empty array", j["tags"])
	}

	// Invalid tag -> 400 invalid_tags.
	resp, j = m5APIRequest(t, api, http.MethodPost, apiURL, token,
		`{"content":"坏标签","tags":["bad!tag"]}`)
	if resp.StatusCode != http.StatusBadRequest || j["error"] != "invalid_tags" {
		t.Errorf("API invalid tag = %d %v", resp.StatusCode, j)
	}
	// Over the 10-tag cap -> 400 invalid_tags.
	resp, j = m5APIRequest(t, api, http.MethodPost, apiURL, token,
		`{"content":"超限","tags":["t1","t2","t3","t4","t5","t6","t7","t8","t9","t10","t11"]}`)
	if resp.StatusCode != http.StatusBadRequest || j["error"] != "invalid_tags" || !strings.Contains(fmt.Sprint(j["message"]), "最多 10 个标签") {
		t.Errorf("API too many tags = %d %v", resp.StatusCode, j)
	}
}

// External link brand logos are rendered by the shared Markdown pipeline in
// cards, detail pages and the editor preview, while RSS stays text-only.
func TestExternalLinkLogosRender(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	ctx := context.Background()

	resp, data := m2JSONPost(t, owner, base+"/memo/new", map[string]any{
		"content":    "看 [GitHub](https://github.com) 和 [示例](https://example.com) 与 [B站](https://www.bilibili.com/video/1)",
		"visibility": "public",
	}, csrf)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("create link note = %d %v", resp.StatusCode, data)
	}
	id := int64(data["id"].(float64))
	if _, err := store.GetMemoByID(ctx, app.DB(), id); err != nil {
		t.Fatalf("GetMemoByID: %v", err)
	}

	// Timeline card: two known logos before the link text, none for example.com.
	_, home := getPage(t, owner, base+"/")
	card := cardByID(t, home, id)
	m5Want(t, "card with links", card,
		`link-logo link-logo--github link-logo--tile`,
		`fill="#181717"`,
		`link-logo link-logo--bilibili`,
		`fill="#00A1D6"`,
		`</svg>GitHub</a>`,
	)
	if n := strings.Count(card, `class="link-logo`); n != 2 {
		t.Errorf("card logo count = %d, want 2", n)
	}
	if i := strings.Index(card, `href="https://example.com"`); i >= 0 {
		seg := card[i:]
		if j := strings.Index(seg, "</a>"); j >= 0 {
			seg = seg[:j]
		}
		if strings.Contains(seg, "link-logo") {
			t.Errorf("unknown domain got a logo in card: %s", seg)
		}
	} else {
		t.Errorf("example.com link missing from card")
	}

	// Detail page uses the same renderer.
	_, detail := getPage(t, owner, base+"/m/"+int64Str(id))
	m5Want(t, "detail links", detail, `link-logo--github`, `link-logo--bilibili`)

	// Editor preview endpoint returns the same HTML fragment.
	presp, pdata := m2JSONPost(t, owner, base+"/api/preview", map[string]any{
		"content": "[GitHub](https://github.com) [未知](https://example.com)",
	}, csrf)
	if presp.StatusCode != http.StatusOK {
		t.Fatalf("preview = %d %v", presp.StatusCode, pdata)
	}
	htmlStr, _ := pdata["html"].(string)
	m5Want(t, "preview", htmlStr, `link-logo--github`, `</svg>GitHub</a>`)
	if n := strings.Count(htmlStr, `class="link-logo`); n != 1 {
		t.Errorf("preview logo count = %d, want 1: %s", n, htmlStr)
	}

	// RSS/Atom stays plain text: no SVG/logo markup in the feed.
	fresp, feed := getPage(t, owner, base+"/feed.xml")
	if fresp.StatusCode != http.StatusOK {
		t.Fatalf("feed status = %d", fresp.StatusCode)
	}
	m5NotWant(t, "feed.xml", feed, "link-logo", "<svg")
	if !strings.Contains(feed, "GitHub") || !strings.Contains(feed, "B站") {
		t.Errorf("feed lost link text: %s", feed)
	}
}
