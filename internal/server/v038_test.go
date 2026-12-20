package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// v3.38 — settings/admin form saves go through pjax, editor toolbar gains a
// heading level picker, a code-block button, a mobile "more formats" menu and
// a long-press label tip. These guards keep the wiring in place.

func TestV038EditorToolbarWiring(t *testing.T) {
	icons := readTemplate(t, "partials/icons.html")
	for _, id := range []string{`id="i-code_blocks"`, `id="i-more_horiz"`} {
		if !strings.Contains(icons, id) {
			t.Errorf("icons.html missing symbol %s", id)
		}
	}

	editor := readTemplate(t, "partials/editor.html")
	for _, needle := range []string{
		`data-fmt="codeblock"`, `aria-label="代码块"`,
		`data-heading-btn`, `data-heading-menu`, `data-heading-level`,
		`data-heading-pick="0"`, `data-heading-pick="1"`, `data-heading-pick="2"`, `data-heading-pick="3"`,
		`data-toolbar-more`, `data-toolbar-more-menu`,
		`data-fmt="strike"`, `data-fmt="sup"`, `data-fmt="sub"`, `data-fmt="link"`,
		`data-fmt="ul"`, `data-fmt="ol"`, `data-fmt="task"`, `data-fmt="hr"`, `data-fmt="table"`,
		`tool-btn--sec`, `toolbar__sep--sec`, `toolbar__more-btn`,
		`标题 1`, `标题 2`, `标题 3`, `正文`,
	} {
		if !strings.Contains(editor, needle) {
			t.Errorf("partials/editor.html missing %q", needle)
		}
	}
	if n := strings.Count(editor, `class="menu__item toolbar-more__item"`); n != 9 {
		t.Errorf("toolbar more menu items = %d, want 9", n)
	}
	if n := strings.Count(editor, `data-heading-pick=`); n != 4 {
		t.Errorf("heading menu items = %d, want 4", n)
	}

	js := readStatic(t, "js/app-editor.js")
	for _, needle := range []string{
		"function positionToolbarMenu(", "function formatCodeBlock(", "function applyHeading(",
		"case 'codeblock': formatCodeBlock(ta); break;",
		"case 'sup': case 'superscript'", "case 'sub': case 'subscript'",
		"data-heading-pick", "data-toolbar-more-menu", "data-heading-level",
		"function showToolbarTip(", "function hideToolbarTip(", "toolbar-tip", "touchstart",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("app-editor.js missing %q", needle)
		}
	}

	css := readStatic(t, "css/app.css")
	for _, needle := range []string{
		".tool-btn__level {",
		".toolbar .tool-btn.toolbar__more-btn { display: none; }",
		".toolbar .tool-btn.toolbar__more-btn { display: inline-flex; }",
		".toolbar .tool-btn--sec, .toolbar .toolbar__sep--sec { display: none; }",
		".toolbar-more { display: grid; grid-template-columns: 1fr 1fr;",
		".toolbar-tip {",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("app.css missing %q", needle)
		}
	}
}

func TestV038PjaxFormWiring(t *testing.T) {
	// Templates that save through pjax form mode.
	wantCounts := map[string]int{
		"settings.html":              5,
		"admin_members.html":         2,
		"admin_titles.html":          1,
		"admin_badges.html":          1,
		"admin_notes.html":           1,
		"partials/recycle_list.html": 1,
		"admin_site.html":            1,
		"admin_appearance.html":      1,
		"admin_storage.html":         1,
	}
	for page, want := range wantCounts {
		body := readTemplate(t, page)
		if got := strings.Count(body, "data-pjax-form"); got != want {
			t.Errorf("%s data-pjax-form count = %d, want %d", page, got, want)
		}
	}

	// Forms that must stay full-page loads (no pjax interception).
	for _, page := range []string{"admin_system.html", "admin_export.html", "partials/sidebar.html"} {
		body := readTemplate(t, page)
		if strings.Contains(body, "data-pjax-form") {
			t.Errorf("%s must not opt any form into pjax form mode", page)
		}
	}
	if sys := readTemplate(t, "admin_system.html"); !strings.Contains(sys, "data-listen-form") {
		t.Error("admin_system.html missing data-listen-form")
	}
	if exp := readTemplate(t, "admin_export.html"); !strings.Contains(exp, "data-export-form") || !strings.Contains(exp, "data-import-form") {
		t.Error("admin_export.html missing export/import form hooks")
	}

	pjax := readStatic(t, "js/pjax.js")
	if !strings.Contains(pjax, "data-jotty-submitting") {
		t.Error("pjax.js must flag pjax form submissions with data-jotty-submitting")
	}

	boot := readStatic(t, "js/app-boot.js")
	for _, needle := range []string{
		"function notePjaxFormSubmit(", "function restorePjaxBusy(", "function syncSidebarFoot(",
		"function syncSidebarAvatar(", "function syncFormValuesFromDoc(",
		"data-jotty-submitting", "data-jotty-busy", "jotty:pjax-flash",
	} {
		if !strings.Contains(boot, needle) {
			t.Errorf("app-boot.js missing %q", needle)
		}
	}

	pages := readStatic(t, "js/app-pages.js")
	for _, needle := range []string{
		"function pjaxSubmitForm(", "if (pjaxSubmitForm(form)) return;", "pjaxSubmitForm(revokeForm)",
	} {
		if !strings.Contains(pages, needle) {
			t.Errorf("app-pages.js missing %q", needle)
		}
	}

	// v3.38: portalNoteMenus must skip panels removed earlier in the same pass
	// (same-id stale copy) instead of dereferencing a null parent.
	shell := readStatic(t, "js/app-shell.js")
	if !strings.Contains(shell, "if (!panel.isConnected) return;") {
		t.Error("app-shell.js portalNoteMenus must skip disconnected panels")
	}
}

func TestV038FlashKindStyling(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{"title_taken", "error"}, {"title_limit", "error"}, {"badge_system", "error"},
		{"token_limit", "error"}, {"token_name_invalid", "error"}, {"member_quota_invalid", "error"},
		{"note_missing", "error"}, {"import_invalid", "error"}, {"export_failed", "error"},
		{"titles_saved", "success"}, {"badge_granted", "success"}, {"display_name", "success"},
		{"site_saved", "success"}, {"imported", "success"}, {"", "success"},
	} {
		if got := flashKindFor(c.code); got != c.want {
			t.Errorf("flashKindFor(%q) = %q, want %q", c.code, got, c.want)
		}
	}

	flash := readTemplate(t, "partials/flash.html")
	for _, needle := range []string{`eq .FlashKind "error"`, `form-alert--`, `role="{{if eq .FlashKind "error"}}alert{{else}}status{{end}}"`} {
		if !strings.Contains(flash, needle) {
			t.Errorf("partials/flash.html missing %q", needle)
		}
	}

	_, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)

	// Error codes render as error alerts; success codes stay success alerts.
	resp, page := getPage(t, owner, base+"/admin/titles?ok=title_taken")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/titles?ok=title_taken = %d", resp.StatusCode)
	}
	for _, want := range []string{"form-alert--error", `role="alert"`, "该头衔名称已存在", "flash_success"} {
		if want == "flash_success" {
			if strings.Contains(page, `define "flash_success"`) {
				t.Error("admin page leaked the partial source")
			}
			continue
		}
		if !strings.Contains(page, want) {
			t.Errorf("admin error flash missing %q", want)
		}
	}
	if strings.Contains(page, "form-alert--success") {
		t.Error("admin error flash must not use the success style")
	}

	_, page = getPage(t, owner, base+"/admin/titles?ok=titles_saved")
	for _, want := range []string{"form-alert--success", `role="status"`, "头衔已保存"} {
		if !strings.Contains(page, want) {
			t.Errorf("admin success flash missing %q", want)
		}
	}

	// Settings keeps its own kind mapping via the shared helper.
	_, page = getPage(t, owner, base+"/settings?ok=token_limit")
	for _, want := range []string{"form-alert--error", "每个账号最多保留 10 个有效令牌"} {
		if !strings.Contains(page, want) {
			t.Errorf("settings token_limit flash missing %q", want)
		}
	}
	_, page = getPage(t, owner, base+"/settings?ok=display_name")
	for _, want := range []string{"form-alert--success", "显示名已更新"} {
		if !strings.Contains(page, want) {
			t.Errorf("settings display_name flash missing %q", want)
		}
	}

	// Live duplicate-title POST lands on the error-styled flash page.
	v := url.Values{"_csrf": {csrf}, "action": {"create"}, "id": {""}, "name": {"无刷新头衔"}, "color": {"auto"}}
	resp, _ = postForm(t, owner, base+"/admin/titles/action", v)
	if resp.StatusCode != http.StatusSeeOther || !strings.HasSuffix(resp.Header.Get("Location"), "ok=titles_saved") {
		t.Fatalf("create title = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, _ = postForm(t, owner, base+"/admin/titles/action", v)
	loc := resp.Header.Get("Location")
	if !strings.HasSuffix(loc, "ok=title_taken") {
		t.Fatalf("duplicate title location = %q", loc)
	}
	_, page = getPage(t, owner, base+loc)
	if !strings.Contains(page, "form-alert--error") || !strings.Contains(page, "该头衔名称已存在") {
		t.Error("duplicate title page should show the error flash")
	}
}
