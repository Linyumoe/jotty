package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/store"
)

// v0.26.1 acceptance: the owner can take off / re-show the built-in「站长」
// identity chip (display-only; role, admin access and every permission stay
// unchanged). The preference is stored in settings.owner_badge_hidden, can be
// toggled from account settings and from the admin members badge dialog, and
// is carried through export v2 -> import.

func v0261Between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	j := strings.Index(s[i:], end)
	if j < 0 {
		return ""
	}
	return s[i : i+j]
}

// v0261NoteCardOwnerChip detects the owner chip inside note cards only (the
// avatar-menu slot uses the owner-badge--menu class and must be ignored).
func v0261NoteCardOwnerChip(page string) bool {
	return strings.Contains(page, `class="owner-badge" title="站长" aria-label="站长"`)
}

func v0261ProfileOwnerChip(page string) bool {
	row := v0261Between(page, "profile-card__name-row", "profile-card__handle")
	return strings.Contains(row, "owner-badge")
}

func v0261BootShowOwnerBadge(t *testing.T, page string) (bool, bool) {
	t.Helper()
	boot := extractBootJSON(t, page)
	v, ok := boot["viewer"].(map[string]any)
	if !ok {
		return false, false
	}
	b, ok := v["showOwnerBadge"].(bool)
	return b, ok
}

func TestV0261OwnerBadgeHideToggle(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, csrf := m4OwnerClient(t, base)
	ownerUser, err := store.GetUserByUsername(ctx, app.DB(), "owner")
	if err != nil {
		t.Fatalf("owner lookup: %v", err)
	}
	if _, err := store.CreateMemo(ctx, app.DB(), ownerUser.ID, "站长身份标识测试笔记 v0261", "public", nil); err != nil {
		t.Fatalf("create owner memo: %v", err)
	}
	// A custom worn badge must stay untouched by hiding the owner chip.
	badgeID := v0250Badge(t, app, "AI助手", "violet", "smart_toy")
	if err := store.SaveUserBadges(ctx, app.DB(), ownerUser.ID, []int64{badgeID}, badgeID, ownerUser.ID); err != nil {
		t.Fatalf("owner wear custom badge: %v", err)
	}

	toggle := func(c *http.Client, token, hidden string) (int, string, http.Header) {
		vals := url.Values{"hidden": {hidden}}
		if token != "" {
			vals.Set("_csrf", token)
		}
		resp, body := postForm(t, c, base+"/settings/owner-badge", vals)
		return resp.StatusCode, body, resp.Header
	}

	// --- 1. default: the 站长 chip is shown everywhere ---
	_, home := getPage(t, owner, base+"/")
	if !v0261NoteCardOwnerChip(home) {
		t.Error("default: owner note card missing 站长 chip")
	}
	if !strings.Contains(home, `data-menu-owner-badge title="站长">`) {
		t.Error("default: avatar menu slot should be visible (not hidden)")
	}
	if v, ok := v0261BootShowOwnerBadge(t, home); !ok || !v {
		t.Errorf("default: boot.viewer.showOwnerBadge = %v (present=%v), want true", v, ok)
	}
	_, profile := getPage(t, owner, base+"/u/owner")
	if !v0261ProfileOwnerChip(profile) {
		t.Error("default: owner profile missing 站长 chip")
	}
	_, settings := getPage(t, owner, base+"/settings")
	m5Want(t, "default settings owner mark", settings,
		"站长身份标识", "data-owner-mark-toggle", "data-owner-mark-state>显示中",
		"摘下站长标识", `data-profile-owner-badge title="站长">`)
	_, members := getPage(t, owner, base+"/admin/members")
	if !strings.Contains(members, `data-owner-badge-visible="1"`) || !strings.Contains(members, `class="owner-badge"`) {
		t.Error("default: admin members missing owner chip / visible flag")
	}
	m5Want(t, "default members dialog owner row", members, "data-owner-mark-row", "data-owner-mark-visible", `name="owner_badge_visible"`)

	// --- 2. permission / validation guards ---
	if code, _, _ := toggle(owner, "", "1"); code != http.StatusForbidden {
		t.Errorf("toggle without CSRF = %d, want 403", code)
	}
	bob := m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	_ = bob
	bobClient, bobCSRF := m5MemberClient(t, base, "bob", "BobPass123")
	if _, err := store.GetUserByUsername(ctx, app.DB(), "bob"); err != nil {
		t.Fatalf("bob lookup: %v", err)
	}
	if code, body, _ := toggle(bobClient, bobCSRF, "1"); code != http.StatusForbidden || !strings.Contains(body, "仅站长") {
		t.Errorf("non-owner toggle = %d %s, want 403 仅站长", code, body)
	}
	if code, body, _ := toggle(owner, csrf, "2"); code != http.StatusBadRequest {
		t.Errorf("invalid hidden param = %d %s, want 400", code, body)
	}
	if app.ownerBadgeHidden() {
		t.Error("guards should not have changed owner_badge_hidden")
	}
	// Non-owner settings page must not expose the owner mark toggle.
	_, bobSettings := getPage(t, bobClient, base+"/settings")
	if strings.Contains(bobSettings, "data-owner-mark-toggle") || strings.Contains(bobSettings, "站长身份标识") {
		t.Error("regular member settings page must not show the owner mark toggle")
	}

	// --- 3. take off from settings ---
	code, body, _ := toggle(owner, csrf, "1")
	if code != http.StatusOK || !strings.Contains(body, `"ok":true`) || !strings.Contains(body, `"hidden":true`) || !strings.Contains(body, "已摘下站长身份标识") {
		t.Fatalf("owner hide = %d %s", code, body)
	}
	settingsMap, _ := store.LoadSettings(ctx, app.DB())
	if settingsMap["owner_badge_hidden"] != "1" || !app.ownerBadgeHidden() {
		t.Errorf("owner_badge_hidden = %q (app=%v), want 1/true", settingsMap["owner_badge_hidden"], app.ownerBadgeHidden())
	}
	logs, _ := store.ListAdminLogs(ctx, app.DB(), 20)
	foundHideLog := false
	for _, l := range logs {
		if l.Action == "owner_badge.toggle" && strings.Contains(l.Detail, "摘下站长身份标识") {
			foundHideLog = true
		}
	}
	if !foundHideLog {
		t.Error("admin_logs missing owner_badge.toggle 摘下站长身份标识")
	}

	// Hidden state: the chip is gone from note cards / profile / admin members,
	// the menu + settings slots are rendered hidden, and the custom badge stays.
	_, home = getPage(t, owner, base+"/")
	if v0261NoteCardOwnerChip(home) {
		t.Error("hidden: owner note card still shows 站长 chip")
	}
	if !strings.Contains(home, `data-menu-owner-badge title="站长" hidden>`) {
		t.Error("hidden: avatar menu slot should carry hidden")
	}
	if v, ok := v0261BootShowOwnerBadge(t, home); !ok || v {
		t.Errorf("hidden: boot.viewer.showOwnerBadge = %v (present=%v), want false", v, ok)
	}
	if !strings.Contains(home, "AI助手") || !strings.Contains(home, "badge-chip") {
		t.Error("hidden: owner custom worn badge should remain visible")
	}
	_, guestHome := getPage(t, newClient(t, false), base+"/")
	if strings.Contains(guestHome, "owner-badge") {
		t.Error("hidden: guest home still renders an owner-badge element")
	}
	if !strings.Contains(guestHome, "站长身份标识测试笔记 v0261") {
		t.Error("hidden: guest home lost the owner's public note")
	}
	_, profile = getPage(t, owner, base+"/u/owner")
	if v0261ProfileOwnerChip(profile) {
		t.Error("hidden: owner profile still shows 站长 chip")
	}
	_, settings = getPage(t, owner, base+"/settings")
	m5Want(t, "hidden settings owner mark", settings,
		"data-owner-mark-state>已摘下", "显示站长标识", `data-profile-owner-badge title="站长" hidden>`)
	if strings.Contains(settings, ">摘下站长标识<") {
		t.Error("hidden: settings toggle label should read 显示站长标识")
	}
	_, members = getPage(t, owner, base+"/admin/members")
	if !strings.Contains(members, `data-owner-badge-visible="0"`) {
		t.Error("hidden: admin members row flag should be 0")
	}
	if strings.Contains(members, `class="owner-badge"`) {
		t.Error("hidden: admin members still renders an owner-badge chip")
	}
	m5Want(t, "hidden members page role column", members, "owner", "成员管理")
	// Permissions are unchanged: the owner can still open admin pages.
	if resp, adminPage := getPage(t, owner, base+"/admin/export"); resp.StatusCode != http.StatusOK || !strings.Contains(adminPage, "全站导出与导入") {
		t.Errorf("owner lost admin access after hiding: %d", resp.StatusCode)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); !got.IsOwner() {
		t.Error("owner role changed after hiding the chip")
	}

	// --- 4. show again from settings ---
	code, body, _ = toggle(owner, csrf, "0")
	if code != http.StatusOK || !strings.Contains(body, `"ok":true`) || !strings.Contains(body, `"hidden":false`) || !strings.Contains(body, "已显示站长身份标识") {
		t.Fatalf("owner show = %d %s", code, body)
	}
	if app.ownerBadgeHidden() {
		t.Error("owner_badge_hidden should be 0 after re-showing")
	}
	_, home = getPage(t, owner, base+"/")
	if !v0261NoteCardOwnerChip(home) || !strings.Contains(home, `data-menu-owner-badge title="站长">`) {
		t.Error("re-shown: 站长 chip should be back on home")
	}
	if v, _ := v0261BootShowOwnerBadge(t, home); !v {
		t.Error("re-shown: boot.viewer.showOwnerBadge should be true")
	}
	_, settings = getPage(t, owner, base+"/settings")
	m5Want(t, "re-shown settings", settings, "data-owner-mark-state>显示中", "摘下站长标识", `data-profile-owner-badge title="站长">`)
	logs, _ = store.ListAdminLogs(ctx, app.DB(), 20)
	foundShowLog := false
	for _, l := range logs {
		if l.Action == "owner_badge.toggle" && strings.Contains(l.Detail, "显示站长身份标识") {
			foundShowLog = true
		}
	}
	if !foundShowLog {
		t.Error("admin_logs missing owner_badge.toggle 显示站长身份标识")
	}

	// --- 5. toggle from the admin members badge dialog (action=badges) ---
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {int64Str(badgeID)}, "badge_id": {int64Str(badgeID)}, "owner_badge_visible": {"0"},
	}, "/admin/members"); code != "badges_granted" {
		t.Fatalf("admin hide owner mark = %q", code)
	}
	if !app.ownerBadgeHidden() {
		t.Error("admin dialog hide should set owner_badge_hidden=1")
	}
	// The worn custom badge is untouched by hiding the owner chip.
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); !got.BadgeID.Valid || got.BadgeID.Int64 != badgeID {
		t.Errorf("owner custom badge after hiding chip = %+v, want %d", got.BadgeID, badgeID)
	}
	logs, _ = store.ListAdminLogs(ctx, app.DB(), 20)
	foundAdminHide := false
	for _, l := range logs {
		if l.Action == "member.badges" && strings.Contains(l.Detail, "站长身份标识：已摘下") {
			foundAdminHide = true
		}
	}
	if !foundAdminHide {
		t.Error("admin_logs missing member.badges 站长身份标识：已摘下")
	}
	_, members = getPage(t, owner, base+"/admin/members")
	if strings.Contains(members, `class="owner-badge"`) || !strings.Contains(members, `data-owner-badge-visible="0"`) {
		t.Error("admin members page should hide the chip after dialog save")
	}

	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {int64Str(badgeID)}, "badge_id": {int64Str(badgeID)}, "owner_badge_visible": {"1"},
	}, "/admin/members"); code != "badges_granted" {
		t.Fatalf("admin show owner mark = %q", code)
	}
	if app.ownerBadgeHidden() {
		t.Error("admin dialog show should set owner_badge_hidden=0")
	}
	logs, _ = store.ListAdminLogs(ctx, app.DB(), 20)
	foundAdminShow := false
	for _, l := range logs {
		if l.Action == "member.badges" && strings.Contains(l.Detail, "站长身份标识：显示") {
			foundAdminShow = true
		}
	}
	if !foundAdminShow {
		t.Error("admin_logs missing member.badges 站长身份标识：显示")
	}
	_, members = getPage(t, owner, base+"/admin/members")
	if !strings.Contains(members, `data-owner-badge-visible="1"`) || !strings.Contains(members, `class="owner-badge"`) {
		t.Error("admin members page should show the chip again")
	}

	// --- 6. settings endpoint rate limit: 20 changes / hour, then 429 ---
	saw429 := false
	for i := 0; i < 25; i++ {
		code, body, hdr := toggle(owner, csrf, "0")
		if code == http.StatusTooManyRequests {
			saw429 = true
			if !strings.Contains(body, "过于频繁") || hdr.Get("Retry-After") == "" {
				t.Errorf("429 response missing rate-limit details: %s hdr=%v", body, hdr)
			}
			break
		}
		if code != http.StatusOK {
			t.Fatalf("rate-limit loop iteration %d = %d %s", i, code, body)
		}
	}
	if !saw429 {
		t.Error("owner badge toggle rate limit (20/hour) did not trigger")
	}
}

func TestV0261OwnerBadgeHiddenExportImport(t *testing.T) {
	app1, base1 := m2InstalledApp(t)
	ctx := context.Background()
	owner, csrf := m4OwnerClient(t, base1)
	ownerUser, _ := store.GetUserByUsername(ctx, app1.DB(), "owner")
	if _, err := store.CreateMemo(ctx, app1.DB(), ownerUser.ID, "站长隐藏导出笔记 v0261", "public", nil); err != nil {
		t.Fatalf("create owner memo: %v", err)
	}
	// Hide the chip on the source site, then export.
	if resp, body := postForm(t, owner, base1+"/settings/owner-badge", url.Values{"_csrf": {csrf}, "hidden": {"1"}}); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"hidden":true`) {
		t.Fatalf("hide on source = %d %s", resp.StatusCode, body)
	}
	rawHidden := v0260ExportZip(t, app1)
	files := v0260ZipFiles(t, rawHidden)
	var man exportManifest
	if err := json.Unmarshal(files["manifest.json"], &man); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if !man.OwnerBadgeHidden {
		t.Error("export manifest owner_badge_hidden = false, want true")
	}
	if !strings.Contains(string(files["manifest.json"]), `"owner_badge_hidden": true`) {
		t.Errorf("manifest.json missing owner_badge_hidden: true: %s", string(files["manifest.json"]))
	}
	if strings.Contains(string(files["users_public.json"]), "owner_badge_hidden") {
		t.Error("owner_badge_hidden must live in manifest.json only")
	}

	// Fresh site: chip visible before import, hidden after importing the archive.
	app2, base2 := m2InstalledApp(t)
	owner2, csrf2 := m4OwnerClient(t, base2)
	_, home2 := getPage(t, owner2, base2+"/")
	if !strings.Contains(home2, `data-menu-owner-badge title="站长">`) || app2.ownerBadgeHidden() {
		t.Error("fresh site should start with a visible owner chip")
	}
	resp, _ := v0260PostImport(t, owner2, base2, v0260Upload{filename: "hidden.zip", data: rawHidden, csrfBody: csrf2})
	if code := v0260ImportCode(resp); code != "imported" {
		t.Fatalf("import hidden archive = %q, want imported", code)
	}
	if !app2.ownerBadgeHidden() {
		t.Error("import should restore owner_badge_hidden=1 on the fresh site")
	}
	_, home2 = getPage(t, owner2, base2+"/")
	if v0261NoteCardOwnerChip(home2) || !strings.Contains(home2, `data-menu-owner-badge title="站长" hidden>`) {
		t.Error("after import: owner chip should be hidden on the fresh site")
	}
	_, members2 := getPage(t, owner2, base2+"/admin/members")
	if strings.Contains(members2, `class="owner-badge"`) || !strings.Contains(members2, `data-owner-badge-visible="0"`) {
		t.Error("after import: admin members should hide the owner chip")
	}
	_, settings2 := getPage(t, owner2, base2+"/settings")
	m5Want(t, "fresh site after import", settings2, "data-owner-mark-state>已摘下", "显示站长标识")
	// Owner role / admin access on the fresh site are unchanged.
	if resp, adminPage := getPage(t, owner2, base2+"/admin/export"); resp.StatusCode != http.StatusOK || !strings.Contains(adminPage, "全站导出与导入") {
		t.Errorf("fresh site owner lost admin access: %d", resp.StatusCode)
	}

	// A visible export (no owner_badge_hidden in manifest) must NOT un-hide a
	// site whose owner already took the chip off.
	if resp, body := postForm(t, owner, base1+"/settings/owner-badge", url.Values{"_csrf": {csrf}, "hidden": {"0"}}); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"hidden":false`) {
		t.Fatalf("show on source = %d %s", resp.StatusCode, body)
	}
	rawVisible := v0260ExportZip(t, app1)
	visFiles := v0260ZipFiles(t, rawVisible)
	if strings.Contains(string(visFiles["manifest.json"]), "owner_badge_hidden") {
		t.Errorf("visible export should omit owner_badge_hidden: %s", string(visFiles["manifest.json"]))
	}
	resp, _ = v0260PostImport(t, owner2, base2, v0260Upload{filename: "visible.zip", data: rawVisible, csrfBody: csrf2})
	if code := v0260ImportCode(resp); code != "imported" {
		t.Fatalf("import visible archive = %q, want imported", code)
	}
	if !app2.ownerBadgeHidden() {
		t.Error("importing a visible export must not un-hide the owner chip")
	}
}

func TestV0261StaticGuards(t *testing.T) {
	settings := readTemplate(t, "settings.html")
	m5Want(t, "settings.html owner mark", settings,
		"站长身份标识", "data-owner-mark-pref", "data-owner-mark-toggle", "data-owner-mark-state",
		"data-profile-owner-badge", "摘下站长标识", "显示站长标识", "不在徽标库中")
	m5NotWant(t, "settings.html owner mark", settings, "data-owner-mark-label")
	if !strings.Contains(settings, `data-owner-mark-toggle data-hidden="{{if .Viewer.OwnerBadgeVisible}}0{{else}}1{{end}}"`) {
		t.Error("settings.html owner mark toggle should be wired to OwnerBadgeVisible")
	}
	sidebar := readTemplate(t, "partials/sidebar.html")
	m5Want(t, "sidebar.html owner mark", sidebar, "data-menu-owner-badge", `if not .Viewer.OwnerBadgeVisible}} hidden{{end}}`)
	card := readTemplate(t, "partials/note_card.html")
	m5Want(t, "note_card.html owner chip", card, "{{if .Author.ShowOwnerBadge}}")
	profile := readTemplate(t, "profile.html")
	m5Want(t, "profile.html owner chip", profile, "{{if .Profile.Author.ShowOwnerBadge}}")
	members := readTemplate(t, "admin_members.html")
	m5Want(t, "admin_members.html owner mark", members,
		"data-owner-badge-visible", "{{if .ShowOwnerBadge}}", `name="owner_badge_visible"`,
		"data-owner-mark-row", "data-owner-mark-visible", "显示「站长」身份标识")
	memberCard := readTemplate(t, "partials/member_card.html")
	m5Want(t, "member_card.html owner mark", memberCard, "data-owner-badge-visible", "{{if .ShowOwnerBadge}}")

	pagesJS := readStatic(t, "js/app-pages.js")
	m5Want(t, "app-pages.js owner mark", pagesJS,
		"/settings/owner-badge", "applyOwnerMark", "setOwnerMarkButtonLabel",
		"data-owner-mark-visible", "owner_badge_visible", "row.dataset.ownerBadgeVisible")
	editorJS := readStatic(t, "js/app-editor.js")
	m5Want(t, "app-editor.js owner chip", editorJS, "v.showOwnerBadge ?")
	m5NotWant(t, "app-editor.js owner chip", editorJS, "v.isOwner ?")

	appJS := readStatic(t, "js/app.js")
	m5Want(t, "app.js boot viewer flag", appJS, "boot.viewer")

	docs := []struct {
		file string
		want []string
	}{
		{"README.md", []string{"v0.26.1", "站长身份标识"}},
		{"RELEASE_NOTES.md", []string{"v0.26.1", "站长身份标识"}},
		{"SPEC.md", []string{"v3.33", "站长身份标识"}},
	}
	for _, d := range docs {
		data, err := os.ReadFile(filepath.Join("..", "..", d.file))
		if err != nil {
			t.Fatalf("read %s: %v", d.file, err)
		}
		m5Want(t, d.file, string(data), d.want...)
	}
}
