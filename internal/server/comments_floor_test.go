package server

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/store"
)

// SPEC v3.49 / v3.54 — the discussion is a flat forum floor list inside one
// rounded surface card: circular avatars, pill text actions and a full-width
// reply composer toggled by 回复. These guards keep the removed card language /
// indentation rails from coming back through a CSS or template edit.
func TestForumFloorLayoutStaticGuards(t *testing.T) {
	css := readStatic(t, "css/app.css")
	tpl := readTemplate(t, "detail.html")

	for _, gone := range []string{
		".comment__row", ".comment-replies", ".comment__spine",
		".comments { padding: 14px 13px; border-radius: 20px; }",
		".comment__actions", ".comment__reply > summary", ".comment__reply[open]",
	} {
		if strings.Contains(css, gone) {
			t.Errorf("app.css still contains removed card/rail/action rule %q", gone)
		}
	}
	for _, want := range []string{
		"v3.54 wraps it in the same",
		".comment__floor {", ".comment__quote {",
		".comment__act {", ".comment__act--danger {",
		".comment__act[aria-expanded=\"true\"] {",
		".comment-form--reply[hidden] { display: none; }",
		".comment-form__send { display: flex; justify-content: flex-end; }",
		"  border-radius: var(--md-shape-lg);\n  box-shadow: var(--surface-raised-shadow);\n}",
		"border-radius: var(--md-shape-full); font-size: var(--md-type-body-medium-size); }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css missing forum floor rule %q", want)
		}
	}
	for _, gone := range []string{
		"class=\"comment__row\"", "comment-replies", "{{range .Comments}}", "{{range .Replies}}",
		"name=\"parent_id\" value=\"{{.ID}}\"",
		"<details class=\"comment__reply\">", "<summary class=\"link-btn\">回复</summary>",
		"link-btn link-btn--danger", "btn btn--tonal btn--sm\" type=\"submit\"",
	} {
		if strings.Contains(tpl, gone) {
			t.Errorf("detail.html still contains removed nested-card / old action markup %q", gone)
		}
	}
	for _, want := range []string{
		"{{range .FlatComments}}", "comment__floor", "#{{.Floor}}",
		"comment__quote", "回复 @{{.ReplyTo}}",
		"name=\"parent_id\" value=\"{{.ThreadID}}\"",
		"{{if or $.CanComment .CanDelete}}",
		"class=\"comment__foot\"", "class=\"comment__acts\"",
		"data-reply-toggle aria-expanded=\"false\" aria-controls=\"reply-{{.ID}}\"",
		"class=\"comment-form comment-form--reply\" id=\"reply-{{.ID}}\"",
		"<form class=\"comment-form comment-form--reply\" id=\"reply-{{.ID}}\" method=\"post\" action=\"{{$.CommentAction}}\" data-comment-form hidden>",
		"class=\"comment-form__send\"",
		"class=\"btn btn--filled btn--sm\" type=\"submit\">{{icon \"send\" \"icon--sm\"}}发送回复</button>",
		"{{icon \"reply\" \"icon--xs\"}}回复</button>",
		"class=\"comment__act comment__act--danger\" type=\"submit\">{{icon \"delete\" \"icon--xs\"}}删除</button>",
	} {
		if !strings.Contains(tpl, want) {
			t.Errorf("detail.html missing forum floor markup %q", want)
		}
	}
}

var (
	floorNumRe   = regexp.MustCompile(`class="comment__floor">(#\d+)</span>`)
	floorQuoteRe = regexp.MustCompile(`class="comment__quote">回复 @([^<]+)</div>`)
	parentIDRe   = regexp.MustCompile(`name="parent_id" value="(\d+)"`)
)

// SPEC v3.49 — floors are numbered across the whole thread, replies carry the
// parent author's name as a quote, and every reply form targets the thread head
// so the single-level reply rule holds even when replying from a reply floor.
func TestForumFloorRenderingAndThreadID(t *testing.T) {
	app, base, ownerID := aiTestApp(t)
	memoID := m5Memo(t, app, ownerID, "forum floor note", "public")
	ctx := context.Background()
	sqlDB := app.DB()

	top1, err := store.CreateComment(ctx, sqlDB, memoID, ownerID, 0, "top one", false)
	if err != nil {
		t.Fatalf("CreateComment(top one): %v", err)
	}
	_, err = store.CreateComment(ctx, sqlDB, memoID, ownerID, top1, "reply one", false)
	if err != nil {
		t.Fatalf("CreateComment(reply one): %v", err)
	}
	top2, err := store.CreateComment(ctx, sqlDB, memoID, ownerID, 0, "top two", false)
	if err != nil {
		t.Fatalf("CreateComment(top two): %v", err)
	}

	owner, _ := m4OwnerClient(t, base)
	resp, body := getPage(t, owner, base+"/m/"+int64Str(memoID))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("detail status = %d", resp.StatusCode)
	}
	if got := floorNumRe.FindAllStringSubmatch(body, -1); len(got) != 3 ||
		got[0][1] != "#1" || got[1][1] != "#2" || got[2][1] != "#3" {
		t.Errorf("floor numbers = %v, want #1 #2 #3", got)
	}
	if got := floorQuoteRe.FindAllStringSubmatch(body, -1); len(got) != 1 || got[0][1] != "Owner" {
		t.Errorf("quote lines = %v, want one 回复 @Owner", got)
	}
	want := []string{int64Str(top1), int64Str(top1), int64Str(top2)}
	got := []string{}
	for _, m := range parentIDRe.FindAllStringSubmatch(body, -1) {
		got = append(got, m[1])
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("reply form parent_id = %v, want %v (thread head for every floor)", got, want)
	}
	if n := strings.Count(body, "data-comment-id="); n != 3 {
		t.Errorf("rendered floors = %d, want 3", n)
	}
	// v3.64: the signed-in composer carries the viewer avatar, a labeled
	// textarea and a live counter slot; guest pages never render it.
	if !strings.Contains(body, `id="comment-content"`) ||
		!strings.Contains(body, `data-comment-counter aria-hidden="true"`) ||
		!strings.Contains(body, `data-comment-input`) {
		t.Errorf("composer is missing its v3.64 counter / input hooks")
	}
	if !strings.Contains(body, `class="comment-form__avatar"`) {
		t.Errorf("signed-in composer is missing the viewer avatar")
	}
}

// SPEC v3.64 — tonal M3 comment detail: tinted composer panel with avatar and
// live counter, tonal floor pills / quote chips, tonal reply sub-cards with
// :target highlight, icon+text action buttons, and a 200ms reply composer
// entrance canceled under prefers-reduced-motion.
func TestCommentTonalDetailsStaticGuards(t *testing.T) {
	css := readStatic(t, "css/app.css")
	tpl := readTemplate(t, "detail.html")
	for _, want := range []string{
		".comment-form:not(.comment-form--reply) {",
		".comment-form__counter {",
		".comment-form__counter.is-over { color: var(--md-error); }",
		".comment-form__row { display: flex; align-items: flex-start; gap: 10px; min-width: 0; }",
		".comment--reply {",
		".comment:target {",
		".comment--reply:target {",
		"background-color: var(--md-primary);",
		".comment__act .icon { width: 16px; height: 16px; }",
		".comment__act:active { background: color-mix(in srgb, var(--md-primary) 10%, transparent); transform: scale(0.96); }",
		".comment__act:focus-visible { outline: 2px solid var(--md-primary); outline-offset: 2px; }",
		"animation: comment-reply-in var(--md-dur-short4) var(--md-ease-standard);",
		"@keyframes comment-reply-in {",
		"  .comment__act { transition: none; }",
		"  .comment__act:active { transform: none; }",
		"  .comment-form--reply { animation: none; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css missing v3.64 comment rule %q", want)
		}
	}
	for _, want := range []string{
		`id="comment-content"`, `comment-form__hint`, `comment-form__row`,
		`class="comment-form__avatar"`, `data-comment-input`,
		`data-comment-counter aria-hidden="true"`,
		`class="comments__guest-icon"`, `class="comments__guest-title"`,
		`class="comments__empty-icon"`,
		`{{icon "reply" "icon--xs"}}回复</button>`,
		`{{icon "delete" "icon--xs"}}删除</button>`,
	} {
		if !strings.Contains(tpl, want) {
			t.Errorf("detail.html missing v3.64 comment markup %q", want)
		}
	}
	for _, gone := range []string{
		`class="field"`, `<em>1–500 字符 · 仅登录账号可评论</em>`,
		`class="comment__actions"`,
	} {
		if strings.Contains(tpl, gone) {
			t.Errorf("detail.html still contains old composer / action markup %q", gone)
		}
	}
	notesJS := readStatic(t, "js/app-notes.js")
	bootJS := readStatic(t, "js/app-boot.js")
	if !strings.Contains(notesJS, "function initCommentForms()") ||
		!strings.Contains(notesJS, "function syncCommentCounter(form)") ||
		!strings.Contains(notesJS, "data-comment-counter") ||
		!strings.Contains(notesJS, "commentCharCount") {
		t.Errorf("app-notes.js is missing the live comment counter wiring")
	}
	if !strings.Contains(bootJS, "initCommentForms();") {
		t.Errorf("app-boot.js never initializes comment counters")
	}
}
