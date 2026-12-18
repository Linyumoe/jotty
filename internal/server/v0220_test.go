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

// v0.22.0 — tags live in their own column/field instead of "#tag" in the body.
func TestV0220FormTagsAreIndependent(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	sqlDB := app.DB()
	ctx := context.Background()

	// Create through the normal form path: tags come from the separate field,
	// legacy inline #tags are still moved out of the body and merged.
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
	card := v020CardByID(t, home, noteID)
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

func TestV0220APITags(t *testing.T) {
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

// Static guards for the tag editor UI and the mobile icon-only controls.
func TestV0220TagsUIAndIconButtons(t *testing.T) {
	editor := readTemplate(t, "partials/editor.html")
	m5Want(t, "editor.html", editor,
		`data-editor-tags`, `data-tag-list`, `data-tag-input`, `placeholder="输入标签，按 Enter 或逗号添加…"`,
		`data-draft-state role="status" aria-live="polite"`,
		`class="icon-btn icon-btn--sm editor__cancel" data-editor-cancel hidden aria-label="取消编辑" title="取消编辑"`,
		`class="icon-btn icon-btn--sm icon-btn--tonal editor__image-btn" data-editor-image aria-label="添加图片"`,
	)
	m5NotWant(t, "editor.html", editor, "支持 Markdown 与 #标签", `data-editor-cancel hidden>{{icon "close" "icon--sm"}}取消编辑`, ">图片</button>")

	card := readTemplate(t, "partials/note_card.html")
	m5Want(t, "note_card.html", card,
		`data-tags="{{.TagsAttr}}"`,
		`aria-label="展开全文" title="展开全文">{{icon "expand_more" "icon--sm"}}</button>`,
	)
	m5NotWant(t, "note_card.html", card, `"icon--sm"}}展开全文`)

	detail := readTemplate(t, "detail.html")
	m5Want(t, "detail.html", detail,
		`detail__back-desktop`, `class="icon-btn icon-btn--sm detail__back-mobile" href="/" aria-label="返回时间线" title="返回时间线"`,
	)
	recycle := readTemplate(t, "partials/recycle_list.html")
	m5Want(t, "recycle_list.html", recycle,
		`class="icon-btn icon-btn--sm recycle-item__restore" data-recycle-action="restore" data-note-id="{{.ID}}" aria-label="恢复笔记" title="恢复笔记"`,
		`class="icon-btn icon-btn--sm icon-btn--danger recycle-item__purge" data-recycle-action="purge" data-note-id="{{.ID}}" aria-label="彻底删除" title="彻底删除"`,
	)
	settings := readTemplate(t, "settings.html")
	m5Want(t, "settings.html", settings,
		`class="icon-btn icon-btn--tonal" data-copy-token="{{.NewToken}}" aria-label="复制令牌" title="复制令牌"`,
		`class="icon-btn icon-btn--sm icon-btn--danger token-row__revoke" data-token-revoke="{{.ID}}" data-token-name="{{.Name}}" aria-label="吊销令牌" title="吊销令牌"`,
	)

	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css", css,
		".editor__draft.is-offline", ".editor__tag-wrap", ".tag-pop", ".editor__tag-input",
		".icon-btn--tonal", ".detail__bar .detail__back-mobile { display: none; }",
		".vis-btn__label { display: none; }", ".detail__bar .detail__back-desktop { display: none; }",
		".detail__bar .detail__back-mobile { display: inline-flex; }", ".note-card__fold-btn { width: 40px; height: 40px; }",
	)

	core := readStatic(t, "js/core.js")
	for _, want := range []string{"function splitTagInput", "function normalizeTag", "function mergeTags", "function parseTagsAttr", "parseTagsAttr: parseTagsAttr"} {
		if !strings.Contains(core, want) {
			t.Errorf("core.js missing %q", want)
		}
	}
	app := readStatic(t, "js/app.js")
	for _, want := range []string{
		"function renderEditorTags",
		"function addEditorTags",
		"JottyCore.mergeTags(st.tags || [], raw, 10)",
		"JottyCore.parseTagsAttr(card.dataset.tags || '')",
		"label.innerHTML = svgIcon(offline ? 'warning' : 'check_circle', 'icon icon--xs')",
		"actionEl.setAttribute('aria-label', expanded ? '收起全文' : '展开全文')",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	if strings.Contains(app, "setBtnText(actionEl") {
		t.Error("fold button should switch aria-label/title only, not text")
	}
}
