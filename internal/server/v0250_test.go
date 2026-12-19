package server

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/store"
)

// v0.25.0 acceptance (SPEC §3.19): owner-only badge library, one optional
// built-in icon per title/badge, single worn badge with strict permissions,
// and chip rendering that emits no icon node when no icon was chosen.

func v0250Badge(t *testing.T, app *App, name, color, icon string) int64 {
	t.Helper()
	id, err := store.CreateBadge(context.Background(), app.DB(), name, color, icon)
	if err != nil {
		t.Fatalf("CreateBadge(%q): %v", name, err)
	}
	return id
}

func v0250Title(t *testing.T, app *App, name, color, icon string) int64 {
	t.Helper()
	id, err := store.CreateTitle(context.Background(), app.DB(), name, color, icon)
	if err != nil {
		t.Fatalf("CreateTitle(%q): %v", name, err)
	}
	return id
}

func v0250WornBadge(t *testing.T, app *App, userID int64) int64 {
	t.Helper()
	u, err := store.GetUserByID(context.Background(), app.DB(), userID)
	if err != nil {
		t.Fatalf("GetUserByID(%d): %v", userID, err)
	}
	if !u.BadgeID.Valid {
		return 0
	}
	return u.BadgeID.Int64
}

func v0250AuditHas(t *testing.T, app *App, actions ...string) {
	t.Helper()
	logs, err := store.ListAdminLogs(context.Background(), app.DB(), 200)
	if err != nil {
		t.Fatalf("ListAdminLogs: %v", err)
	}
	seen := map[string]bool{}
	for _, l := range logs {
		seen[l.Action] = true
	}
	for _, a := range actions {
		if !seen[a] {
			t.Errorf("admin_logs missing action %s", a)
		}
	}
}

func TestV0250BadgeLibraryAndGrants(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, csrf := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	bob := m4CreateUser(t, app, "bob", "鲍勃", "BobPass123")
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")

	// Badge library is owner-only, for both reads and writes.
	if resp, _ := getPage(t, aliceClient, base+"/admin/badges"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("member GET /admin/badges = %d, want 403", resp.StatusCode)
	}
	if resp, _ := postForm(t, aliceClient, base+"/admin/badges/action", url.Values{
		"_csrf": {aliceCSRF}, "action": {"create"}, "name": {"越权"}, "color": {"sky"},
	}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("member POST badge action = %d, want 403", resp.StatusCode)
	}
	if resp, _ := postForm(t, owner, base+"/admin/badges/action", url.Values{
		"action": {"create"}, "name": {"无 CSRF"}, "color": {"sky"},
	}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("badge action without CSRF = %d, want 403", resp.StatusCode)
	}
	resp, page := getPage(t, owner, base+"/admin/badges")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner GET /admin/badges = %d", resp.StatusCode)
	}
	// v0.27.0: the badge library always starts with the built-in system badge「站长」.
	m5Want(t, "initial admin badges", page, "徽标管理", "站长", "1 / 50", "系统内置", "新建徽标", "内置图标")
	m5NotWant(t, "initial admin badges", page, "徽标库还是空的")

	// Owner creates a badge with a built-in icon; no icon is stored as "".
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"机器人"}, "color": {"sky"}, "icon": {"smart_toy"},
	}, "/admin/badges"); code != "badges_saved" {
		t.Fatalf("create badge = %q", code)
	}
	badges, err := store.ListBadges(ctx, app.DB())
	if err != nil || len(badges) != 2 || !badges[0].System || badges[0].Name != "站长" || badges[1].Name != "机器人" || badges[1].Color != "sky" || badges[1].Icon != "smart_toy" {
		t.Fatalf("badges after create = %+v err=%v", badges, err)
	}
	b1 := badges[1].ID
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"小助手"}, "color": {"auto"},
	}, "/admin/badges"); code != "badges_saved" {
		t.Fatalf("create badge without icon = %q", code)
	}
	badges, _ = store.ListBadges(ctx, app.DB())
	b2 := badges[len(badges)-1].ID
	if b, err := store.GetBadgeByID(ctx, app.DB(), b2); err != nil || b.Icon != "" {
		t.Fatalf("badge without icon = %+v err=%v", b, err)
	}

	// Validation: bad name / colour / unknown icon never creates a row.
	for _, tc := range []struct{ name, color, icon string }{
		{"", "auto", ""}, {"1234567890123", "auto", ""}, {"a<b", "auto", ""},
		{"a\x00b", "auto", ""}, {"零\u200b宽", "auto", ""},
		{"合法名", "javascript", ""}, {"合法名", "#ff0000", ""},
		{"合法名", "auto", "upload"}, {"合法名", "auto", "i-star"}, {"合法名", "auto", "javascript:alert(1)"},
	} {
		if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
			"_csrf": {csrf}, "action": {"create"}, "name": {tc.name}, "color": {tc.color}, "icon": {tc.icon},
		}, "/admin/badges"); code != "badge_invalid" {
			t.Errorf("bad badge %q/%q/%q = %q, want badge_invalid", tc.name, tc.color, tc.icon, code)
		}
	}
	if list, _ := store.ListBadges(ctx, app.DB()); len(list) != 3 {
		t.Fatalf("invalid badge inputs created rows: %+v", list)
	}
	v0250Badge(t, app, "Robot", "auto", "")
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"robot"}, "color": {"auto"},
	}, "/admin/badges"); code != "badge_taken" {
		t.Errorf("case-insensitive duplicate = %q, want badge_taken", code)
	}
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"update"}, "id": {int64Str(b1)},
		"name": {"AI 助手"}, "color": {"violet"}, "icon": {"bolt"},
	}, "/admin/badges"); code != "badges_updated" {
		t.Fatalf("update badge = %q", code)
	}
	if b, err := store.GetBadgeByID(ctx, app.DB(), b1); err != nil || b.Name != "AI 助手" || b.Color != "violet" || b.Icon != "bolt" {
		t.Fatalf("badge after update = %+v err=%v", b, err)
	}

	// Owner grants badges and chooses the worn one in member management.
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(alice.ID)},
		"granted": {int64Str(b1) + "," + int64Str(b2)}, "badge_id": {int64Str(b1)},
	}, "/admin/members"); code != "badges_granted" {
		t.Fatalf("member badges = %q", code)
	}
	if got := v0250WornBadge(t, app, alice.ID); got != b1 {
		t.Errorf("alice worn badge = %d, want %d", got, b1)
	}
	if granted, _ := store.ListGrantedBadges(ctx, app.DB(), alice.ID); len(granted) != 2 {
		t.Errorf("alice granted badges = %+v, want 2", granted)
	}
	_, page = getPage(t, owner, base+"/admin/badges")
	m5Want(t, "admin badges stats", page, "AI 助手", `data-badge-id="`+int64Str(b1)+`"`, `data-badge-icon="bolt"`, "1 人持有", "1 人佩戴", "无图标")
	_, page = getPage(t, owner, base+"/admin/members")
	m5Want(t, "admin members badge column", page, "当前徽标", `data-badge-granted=`, `data-badge-id="`+int64Str(b1)+`"`, "AI 助手", "2 徽标", "管理徽标")

	// Grant-all adds grants only; nobody's worn badge changes.
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"grant_all"}, "id": {int64Str(b2)},
	}, "/admin/badges"); code != "badge_granted" {
		t.Fatalf("badge grant_all = %q", code)
	}
	for _, u := range []*store.User{alice, bob} {
		granted, _ := store.ListGrantedBadges(ctx, app.DB(), u.ID)
		found := false
		for _, g := range granted {
			if g.ID == b2 {
				found = true
			}
		}
		if !found {
			t.Errorf("user %s missing grant-all badge", u.Username)
		}
	}
	if got := v0250WornBadge(t, app, alice.ID); got != b1 {
		t.Errorf("grant-all changed worn badge to %d, want %d", got, b1)
	}

	// Deleting a badge atomically clears grants and worn state, without
	// touching roles/kinds (badges carry no permissions).
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"delete"}, "id": {int64Str(b1)},
	}, "/admin/badges"); code != "badges_deleted" {
		t.Fatalf("delete badge = %q", code)
	}
	if got := v0250WornBadge(t, app, alice.ID); got != 0 {
		t.Errorf("alice still wears deleted badge %d", got)
	}
	if granted, _ := store.ListGrantedBadges(ctx, app.DB(), alice.ID); len(granted) != 1 || granted[0].ID != b2 {
		t.Errorf("grants after delete = %+v", granted)
	}
	var role string
	if err := app.DB().QueryRow(`SELECT role FROM users WHERE id = ?`, alice.ID).Scan(&role); err != nil || role != "user" {
		t.Errorf("badge delete changed role = %q err=%v", role, err)
	}
	v0250AuditHas(t, app, "badge.create", "badge.update", "badge.delete", "badge.grant_all", "member.badges")
}

func TestV0250BadgeLimit(t *testing.T) {
	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	// The built-in system badge already occupies one of the MaxBadges slots.
	for i := 0; i < store.MaxBadges-1; i++ {
		if _, err := store.CreateBadge(context.Background(), app.DB(), "徽标"+strconv.Itoa(i), "auto", ""); err != nil {
			t.Fatalf("badge #%d: %v", i, err)
		}
	}
	_, page := getPage(t, owner, base+"/admin/badges")
	if !strings.Contains(page, "50 / 50") {
		t.Error("badges page should show 50 / 50 usage")
	}
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"超限"}, "color": {"auto"},
	}, "/admin/badges"); code != "badge_limit" {
		t.Errorf("51st badge = %q, want badge_limit", code)
	}
	if list, _ := store.ListBadges(context.Background(), app.DB()); len(list) != store.MaxBadges {
		t.Errorf("badge count = %d, want %d", len(list), store.MaxBadges)
	}
}

func TestV0250BadgeWearAndDisplay(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, _ := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")

	bPlain := v0250Badge(t, app, "机器人", "sky", "")
	bIcon := v0250Badge(t, app, "AI 助手", "violet", "smart_toy")
	ownerOnly := v0250Badge(t, app, "站长专属", "rose", "bolt")
	tPlain := v0250Title(t, app, "记录者", "amber", "")

	// Ungranted badge cannot be worn and must not persist.
	if resp, data := m4JSONPost2(t, aliceClient, base+"/settings/badge", url.Values{
		"_csrf": {aliceCSRF}, "badge_id": {int64Str(bPlain)},
	}); resp.StatusCode != http.StatusForbidden || data["ok"] == true {
		t.Fatalf("ungranted wear = %d %v, want 403", resp.StatusCode, data)
	}
	if got := v0250WornBadge(t, app, alice.ID); got != 0 {
		t.Fatalf("ungranted wear persisted badge %d", got)
	}
	if err := store.SaveUserBadges(ctx, app.DB(), alice.ID, []int64{bPlain}, 0, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveUserTitles(ctx, app.DB(), alice.ID, []int64{tPlain}, tPlain, 1); err != nil {
		t.Fatal(err)
	}
	_, settings := getPage(t, aliceClient, base+"/settings")
	m5Want(t, "settings badge section", settings, "我的徽标", `data-badge-wear`, `data-badge-id="`+int64Str(bPlain)+`"`, `data-current-badge`)
	m5NotWant(t, "settings badge section", settings, "站长专属")

	// Wearing a granted badge without an icon renders a chip but NO icon node.
	resp, data := m4JSONPost2(t, aliceClient, base+"/settings/badge", url.Values{
		"_csrf": {aliceCSRF}, "badge_id": {int64Str(bPlain)},
	})
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("wear granted badge = %d %v", resp.StatusCode, data)
	}
	if got := v0250WornBadge(t, app, alice.ID); got != bPlain {
		t.Fatalf("worn badge = %d, want %d", got, bPlain)
	}
	memoID := m5Memo(t, app, alice.ID, "徽标展示测试 v0250", "public")
	for _, tc := range []struct {
		label, path string
	}{
		{"home", "/"}, {"profile", "/u/alice"}, {"detail", "/m/" + int64Str(memoID)}, {"settings", "/settings"},
	} {
		_, body := getPage(t, aliceClient, base+tc.path)
		m5Want(t, tc.label+" badge chip", body, "badge-chip--sky", "机器人", "badge-chip__text", "title-chip--amber")
		m5NotWant(t, tc.label+" without icons", body, "badge-chip__icon", "title-chip__icon")
	}
	_, adminMembers := getPage(t, owner, base+"/admin/members")
	m5Want(t, "admin members badge chip", adminMembers, "badge-chip--sky", `data-badge-id="`+int64Str(bPlain)+`"`, "当前徽标")
	_, feed := getPage(t, aliceClient, base+"/feed.xml")
	m5NotWant(t, "RSS must not expose badges", feed, "机器人", "AI 助手")
	_, search := getPage(t, aliceClient, base+"/?q="+url.QueryEscape("机器人"))
	if strings.Contains(search, `data-note-id="`+int64Str(memoID)+`"`) {
		t.Error("search must not match by badge name")
	}

	// A granted badge with an icon renders exactly one icon node.
	if err := store.SaveUserBadges(ctx, app.DB(), alice.ID, []int64{bPlain, bIcon}, bPlain, 1); err != nil {
		t.Fatal(err)
	}
	resp, data = m4JSONPost2(t, aliceClient, base+"/settings/badge", url.Values{
		"_csrf": {aliceCSRF}, "badge_id": {int64Str(bIcon)},
	})
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("wear icon badge = %d %v", resp.StatusCode, data)
	}
	badgeJSON, _ := data["badge"].(map[string]any)
	if badgeJSON["icon"] != "smart_toy" {
		t.Errorf("wear response icon = %v", badgeJSON)
	}
	_, profile := getPage(t, aliceClient, base+"/u/alice")
	m5Want(t, "profile with badge icon", profile, "badge-chip--violet", "badge-chip__icon", "AI 助手")

	// Clear wearing: no badge chip on the profile any more.
	resp, data = m4JSONPost2(t, aliceClient, base+"/settings/badge", url.Values{
		"_csrf": {aliceCSRF}, "badge_id": {"0"},
	})
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("clear badge = %d %v", resp.StatusCode, data)
	}
	if got := v0250WornBadge(t, app, alice.ID); got != 0 {
		t.Errorf("clear persisted badge %d", got)
	}
	_, profile = getPage(t, aliceClient, base+"/u/alice")
	m5NotWant(t, "profile after clear", profile, "badge-chip--violet", "badge-chip__icon")

	// Owner may wear any badge from the whole library, without a grant.
	ownerCSRF := m4CSRF(t, owner, base)
	resp, data = m4JSONPost2(t, owner, base+"/settings/badge", url.Values{
		"_csrf": {ownerCSRF}, "badge_id": {int64Str(ownerOnly)},
	})
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		t.Fatalf("owner wear any badge = %d %v", resp.StatusCode, data)
	}
	ownerUser, _ := store.GetUserByUsername(ctx, app.DB(), "owner")
	if !ownerUser.BadgeID.Valid || ownerUser.BadgeID.Int64 != ownerOnly {
		t.Fatalf("owner worn badge = %+v, want %d", ownerUser.BadgeID, ownerOnly)
	}

	// A stale/deleted badge falls back to not wearing.
	if err := store.SetUserWornBadge(ctx, app.DB(), alice.ID, bIcon); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DeleteBadge(ctx, app.DB(), bIcon); err != nil {
		t.Fatal(err)
	}
	resp, data = m4JSONPost2(t, aliceClient, base+"/settings/badge", url.Values{
		"_csrf": {aliceCSRF}, "badge_id": {int64Str(bIcon)},
	})
	if resp.StatusCode != http.StatusOK || data["cleared"] != true {
		t.Fatalf("stale badge wear = %d %v", resp.StatusCode, data)
	}
	if got := v0250WornBadge(t, app, alice.ID); got != 0 {
		t.Errorf("stale badge should fall back to not wearing, got %d", got)
	}

	// Switching is capped at 20/hour per user, with Retry-After on 429.
	carol := m4CreateUser(t, app, "carol", " Carol ", "CarolPass123")
	carolClient, carolCSRF := m5MemberClient(t, base, "carol", "CarolPass123")
	if err := store.SaveUserBadges(ctx, app.DB(), carol.ID, []int64{bPlain}, 0, 1); err != nil {
		t.Fatal(err)
	}
	rlKey := "badgewear:u:" + int64Str(carol.ID)
	for i := 0; i < 19; i++ {
		if ok, _, _, err := store.HitRateLimit(ctx, app.DB(), rlKey, time.Hour, 20, time.Now()); err != nil || !ok {
			t.Fatalf("prefill #%d = %v err=%v", i, ok, err)
		}
	}
	resp, _ = m4JSONPost2(t, carolClient, base+"/settings/badge", url.Values{
		"_csrf": {carolCSRF}, "badge_id": {int64Str(bPlain)},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("20th badge switch = %d, want 200", resp.StatusCode)
	}
	resp, _ = m4JSONPost2(t, carolClient, base+"/settings/badge", url.Values{
		"_csrf": {carolCSRF}, "badge_id": {"0"},
	})
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Errorf("21st badge switch = %d Retry-After=%q, want 429 with header", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	v0250AuditHas(t, app, "badge.wear")
}

func TestV0250BuiltInIconsAndTitleIcons(t *testing.T) {
	sprite := readTemplate(t, "partials/icons.html")
	for _, o := range BadgeIconOptions {
		if o.Key == "" {
			if ValidBadgeIcon(o.Key) != true {
				t.Error("empty icon key must mean no icon")
			}
			continue
		}
		if !ValidBadgeIcon(o.Key) {
			t.Errorf("built-in icon %q rejected by whitelist", o.Key)
		}
		if !strings.Contains(sprite, `id="i-`+o.Key+`"`) {
			t.Errorf("icon sprite missing symbol i-%s", o.Key)
		}
	}
	for _, bad := range []string{"upload", "i-star", "../star", "sparkle<script>", " "} {
		if ValidBadgeIcon(bad) {
			t.Errorf("non-whitelisted icon %q accepted", bad)
		}
	}

	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	ctx := context.Background()
	if code := m5PostCode(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"机器人"}, "color": {"sky"}, "icon": {"upload"},
	}, "/admin/titles"); code != "title_invalid" {
		t.Errorf("title with unknown icon = %q, want title_invalid", code)
	}
	if code := m5PostCode(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"机器人"}, "color": {"sky"}, "icon": {"bolt"},
	}, "/admin/titles"); code != "titles_saved" {
		t.Fatalf("create title with icon = %q", code)
	}
	titles, _ := store.ListTitles(ctx, app.DB())
	if len(titles) != 1 || titles[0].Icon != "bolt" {
		t.Fatalf("title icon not stored: %+v", titles)
	}
	tid := titles[0].ID
	_, page := getPage(t, owner, base+"/admin/titles")
	m5Want(t, "admin titles icon", page, `data-title-icon="bolt"`, "title-chip__icon", "内置图标")

	if code := m5PostCode(t, owner, base+"/admin/titles/action", url.Values{
		"_csrf": {csrf}, "action": {"update"}, "id": {int64Str(tid)},
		"name": {"机器人"}, "color": {"sky"}, "icon": {""},
	}, "/admin/titles"); code != "titles_updated" {
		t.Fatalf("clear title icon = %q", code)
	}
	if got, err := store.GetTitleByID(ctx, app.DB(), tid); err != nil || got.Icon != "" {
		t.Fatalf("title after clear = %+v err=%v", got, err)
	}
	_, page = getPage(t, owner, base+"/admin/titles")
	m5Want(t, "admin titles empty icon", page, `data-title-icon=""`)
	m5NotWant(t, "admin titles empty icon", page, "title-chip__icon")

	// SSR chip follows the stored icon exactly: present when set, absent when
	// cleared, on both the admin page and real member profiles.
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	aliceClient, _ := m5MemberClient(t, base, "alice", "AlicePass123")
	if err := store.SaveUserTitles(ctx, app.DB(), alice.ID, []int64{tid}, tid, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateTitle(ctx, app.DB(), tid, "机器人", "sky", "smart_toy"); err != nil {
		t.Fatal(err)
	}
	_, profile := getPage(t, aliceClient, base+"/u/alice")
	m5Want(t, "profile title icon", profile, "title-chip__icon", "机器人")
	if err := store.UpdateTitle(ctx, app.DB(), tid, "机器人", "sky", ""); err != nil {
		t.Fatal(err)
	}
	_, profile = getPage(t, aliceClient, base+"/u/alice")
	m5NotWant(t, "profile without title icon", profile, "title-chip__icon")
	m5Want(t, "profile title text", profile, "title-chip__text", "机器人")
}

func TestV0250StaticGuardsAndDocs(t *testing.T) {
	chips := readTemplate(t, "partials/chips.html")
	m5Want(t, "partials/chips.html", chips, `define "title_chip"`, `define "badge_chip"`, `{{if .Icon}}`, "title-chip__text", "badge-chip__text")
	m5NotWant(t, "partials/chips.html", chips, "icon--xs ...", "默认图标")
	for _, name := range []string{
		"web/templates/partials/note_card.html", "web/templates/profile.html",
		"web/templates/partials/sidebar.html", "web/templates/partials/member_card.html",
		"web/templates/admin_members.html", "web/templates/settings.html",
	} {
		body := readTemplate(t, strings.TrimPrefix(name, "web/templates/"))
		m5Want(t, name, body, `template "badge_chip"`)
	}
	settings := readTemplate(t, "settings.html")
	m5Want(t, "settings.html", settings, "我的徽标", `data-badge-wear`, `data-badge-id`, `data-current-badge`)
	nav := readTemplate(t, "partials/admin_nav.html")
	m5Want(t, "admin_nav.html", nav, `href="/admin/badges"`, `eq .AdminTab "badges"`)
	adminBadges := readTemplate(t, "admin_badges.html")
	m5Want(t, "admin_badges.html", adminBadges, `id="badge-action-form"`, `name="icon"`, `data-badge-icon-input`, "icon-choice-grid", "badge-chip", "未选图标")
	adminTitles := readTemplate(t, "admin_titles.html")
	m5Want(t, "admin_titles.html", adminTitles, `name="icon"`, `data-title-icon-input`, "icon-choice-grid")
	members := readTemplate(t, "admin_members.html")
	m5Want(t, "admin_members.html", members, "当前徽标", `data-member-action="badges"`, `data-badge-granted`, "管理徽标")

	js := readStatic(t, "js/app.js")
	m5Want(t, "app.js", js,
		"function chipIconNode", "return null", "function badgeChipNode", "function initAdminBadges",
		"'/settings/badge'", "badge_id: badgeId", `jotty:pjax-after`, "initAdminBadges()", "is-popping")
	css := readStatic(t, "css/app.css")
	m5Want(t, "app.css", css,
		".badge-chip--rose", ".badge-chip--sky", ".badge-chip--violet", ".badge-chip.is-popping",
		".icon-choice-grid", ".badge-chip__icon", "prefers-reduced-motion: reduce")

	appGo, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatal(err)
	}
	m5Want(t, "app.go", string(appGo),
		`"admin_badges"`, `r.Post("/settings/badge", a.handleSettingsBadge)`,
		`ar.Get("/badges", a.handleAdminBadges)`, `ar.Post("/badges/action", a.handleAdminBadgesAction)`,
		`"badgeClass"`, `"badgeIconOptions"`)

	for _, tc := range []struct {
		path    string
		needles []string
	}{
		{filepath.Join("..", "..", "README.md"), []string{"v0.25.0", "徽标", "内置图标"}},
		{filepath.Join("..", "..", "RELEASE_NOTES.md"), []string{"v0.25.0", "徽标", "头衔"}},
		{filepath.Join("..", "..", "SPEC.md"), []string{"3.19", "v3.31", "徽标", "内置图标"}},
	} {
		doc, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatalf("read %s: %v", tc.path, err)
		}
		m5Want(t, filepath.Base(tc.path), string(doc), tc.needles...)
	}
}
