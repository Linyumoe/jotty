package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/store"
)

// v0.27.0 acceptance (SPEC §3.19):
//  1. The built-in「站长」identity is a system badge in the badge library:
//     created with the owner, granted / worn by default, rendered as a normal
//     badge chip everywhere (no separate owner-badge markup).
//  2. Strict single-badge rule: the owner also wears at most one badge; wearing
//     another badge hides「站长」, and「站长」can be taken off / re-worn like any
//     other badge from settings and the admin members dialog.
//  3. System badge rules: cannot be deleted, renamed, granted to all or held
//     by a non-owner; color and icon stay editable.
//  4. The shared title/badge icon set is expanded to 60 selectable icons (none + 59).
//  5. Export / import keeps exactly one local system badge and never lets a
//     regular member hold or wear it; owner's explicit worn badge is restored.

func v0270SystemBadge(t *testing.T, app *App) store.Badge {
	t.Helper()
	badges, err := store.ListBadges(context.Background(), app.DB())
	if err != nil {
		t.Fatalf("ListBadges: %v", err)
	}
	var found *store.Badge
	for i := range badges {
		if badges[i].System {
			if found != nil {
				t.Fatalf("multiple system badges: %+v", badges)
			}
			b := badges[i]
			found = &b
		}
	}
	if found == nil {
		t.Fatalf("system badge missing: %+v", badges)
	}
	return *found
}

func v0270OwnerGrants(t *testing.T, app *App, userID int64) []store.Badge {
	t.Helper()
	granted, err := store.ListGrantedBadges(context.Background(), app.DB(), userID)
	if err != nil {
		t.Fatalf("ListGrantedBadges: %v", err)
	}
	return granted
}

func TestV0270SystemBadgeBuiltInAndRendered(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, _ := m4OwnerClient(t, base)
	ownerUser, err := store.GetUserByUsername(ctx, app.DB(), "owner")
	if err != nil {
		t.Fatalf("owner lookup: %v", err)
	}

	// Installed site starts with exactly one badge: the system「站长」badge.
	badges, err := store.ListBadges(ctx, app.DB())
	if err != nil || len(badges) != 1 {
		t.Fatalf("initial badges = %+v err=%v, want only the system badge", badges, err)
	}
	sys := v0270SystemBadge(t, app)
	if sys.Name != store.SystemBadgeName || sys.Color != store.SystemBadgeColor || sys.Icon != store.SystemBadgeIcon {
		t.Errorf("system badge = %+v, want 站长/amber/admin_panel_settings", sys)
	}
	if !sys.System {
		t.Error("system badge not flagged as system")
	}

	// Owner holds and wears it by default.
	var sysID int64 = sys.ID
	if !ownerUser.BadgeID.Valid || ownerUser.BadgeID.Int64 != sysID {
		t.Fatalf("owner badge_id = %+v, want system #%d", ownerUser.BadgeID, sysID)
	}
	granted := v0270OwnerGrants(t, app, ownerUser.ID)
	if len(granted) != 1 || granted[0].ID != sysID || !granted[0].System {
		t.Fatalf("owner grants = %+v, want only system badge", granted)
	}

	// Admin badge library lists it as a system badge with no grant-all/delete
	// actions (only edit stays available).
	_, badgesPage := getPage(t, owner, base+"/admin/badges")
	m5Want(t, "admin badges system card", badgesPage,
		"徽标管理", "站长", `data-badge-system="1"`, `data-badge-id="`+int64Str(sysID)+`"`,
		"系统内置 · 不可删除 / 改名 / 授予他人", "1 / 50", `data-badge-open="edit"`,
		"系统徽标「站长」自动内置，仅站长持有、仅站长可佩戴")
	m5NotWant(t, "admin badges system card", badgesPage,
		`data-badge-open="grant-all"`, `data-badge-open="delete"`)

	// Settings page: the system badge is an ordinary option in「我的徽标」;
	// the old dedicated owner-identity block is gone.
	_, settings := getPage(t, owner, base+"/settings")
	m5Want(t, "owner settings badges", settings,
		"我的徽标", `data-badge-wear`, `data-badge-id="`+int64Str(sysID)+`"`,
		"当前佩戴：<span data-current-badge>站长</span>",
		"站长可佩戴全库任意徽标", "系统内置的「站长」徽标")
	m5NotWant(t, "owner settings badges", settings,
		"data-owner-mark-toggle", "owner-mark-pref", "data-profile-owner-badge", "站长身份标识")

	// A public note by the owner renders「站长」as a normal badge chip.
	m5Memo(t, app, ownerUser.ID, "站长徽标渲染测试 v0270", "public")
	_, home := getPage(t, owner, base+"/")
	m5Want(t, "home owner chip", home,
		`badge-chip badge-chip--amber`, `title="徽标：站长"`, `aria-label="徽标：站长"`,
		`#i-admin_panel_settings`, `badge-chip__text`)
	m5NotWant(t, "home owner chip", home, "owner-badge")
	_, profile := getPage(t, owner, base+"/u/owner")
	m5Want(t, "profile owner chip", profile, `badge-chip badge-chip--amber`, `title="徽标：站长"`)
	m5NotWant(t, "profile owner chip", profile, "owner-badge")

	// Admin members page: badge dialog exposes the system row; the owner row
	// is granted the system badge and the member table shows the chip.
	_, members := getPage(t, owner, base+"/admin/members")
	m5Want(t, "admin members system badge", members,
		`data-badge-system="1"`, "系统内置徽标：仅站长持有与佩戴",
		`data-badge-granted="`+int64Str(sysID)+`"`, `data-badge-id="`+int64Str(sysID)+`"`,
		"系统徽标「站长」仅站长持有")
	m5NotWant(t, "admin members old owner toggle", members, "owner_badge_visible", "data-owner-mark", "owner-mark-grant", "data-owner-badge-visible")

	// The CLI / ops install path (ops.Init) is what created this site, so the
	// fresh-install guarantee is covered here too: exactly one system badge.
	if n := m5Count(t, app, `SELECT COUNT(*) FROM badges WHERE system = 1`); n != 1 {
		t.Errorf("system badge rows = %d, want 1", n)
	}
}

func TestV0270OwnerWearsOnlyOneBadge(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, csrf := m4OwnerClient(t, base)
	ownerUser, _ := store.GetUserByUsername(ctx, app.DB(), "owner")
	sys := v0270SystemBadge(t, app)
	b1 := v0250Badge(t, app, "机器人", "sky", "smart_toy")
	m5Memo(t, app, ownerUser.ID, "站长单徽标规则测试 v0270", "public")

	wear := func(id int64) (int, map[string]any) {
		resp, data := m4JSONPost2(t, owner, base+"/settings/badge", url.Values{
			"_csrf": {csrf}, "badge_id": {int64Str(id)},
		})
		return resp.StatusCode, data
	}

	// Default: wearing「站长」.
	if got := v0250WornBadge(t, app, ownerUser.ID); got != sys.ID {
		t.Fatalf("owner default worn badge = %d, want system #%d", got, sys.ID)
	}

	// Owner wears a custom badge from the full library ->「站长」disappears.
	if code, data := wear(b1); code != http.StatusOK || data["ok"] != true || data["badgeId"] != float64(b1) {
		t.Fatalf("owner wear custom badge = %d %v", code, data)
	}
	if got := v0250WornBadge(t, app, ownerUser.ID); got != b1 {
		t.Fatalf("owner worn badge = %d, want %d", got, b1)
	}
	_, home := getPage(t, owner, base+"/")
	m5Want(t, "home custom owner badge", home, `title="徽标：机器人"`, `badge-chip badge-chip--sky`)
	m5NotWant(t, "home custom owner badge", home, `title="徽标：站长"`, `badge-chip badge-chip--amber`)
	_, settings := getPage(t, owner, base+"/settings")
	m5Want(t, "settings custom worn", settings, "当前佩戴：<span data-current-badge>机器人</span>")
	m5NotWant(t, "settings custom worn", settings, "当前佩戴：<span data-current-badge>站长</span>")

	// Wear「站长」again -> custom badge disappears.
	if code, data := wear(sys.ID); code != http.StatusOK || data["ok"] != true || data["badgeId"] != float64(sys.ID) {
		t.Fatalf("owner wear system badge = %d %v", code, data)
	}
	_, home = getPage(t, owner, base+"/")
	m5Want(t, "home system owner badge", home, `title="徽标：站长"`, `badge-chip badge-chip--amber`)
	m5NotWant(t, "home system owner badge", home, `title="徽标：机器人"`, `badge-chip badge-chip--sky`)

	// Take「站长」off like any other badge (badge_id=0) -> no chip at all.
	if code, data := wear(0); code != http.StatusOK || data["ok"] != true || data["badgeId"] != float64(0) {
		t.Fatalf("owner remove badge = %d %v", code, data)
	}
	if got := v0250WornBadge(t, app, ownerUser.ID); got != 0 {
		t.Fatalf("owner worn badge after remove = %d, want none", got)
	}
	_, home = getPage(t, owner, base+"/")
	m5NotWant(t, "home after owner remove", home, `title="徽标：站长"`, `title="徽标：机器人"`, `badge-chip badge-chip--amber`)
	_, settings = getPage(t, owner, base+"/settings")
	m5Want(t, "settings after owner remove", settings, "当前佩戴：<span data-current-badge>不显示</span>")

	// Admin members self-service: the owner always keeps the system grant even
	// when a save omits it, and can pick custom / none / system.
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {int64Str(b1)}, "badge_id": {int64Str(b1)},
	}, "/admin/members"); code != "badges_granted" {
		t.Fatalf("owner self badges save = %q", code)
	}
	if got := v0250WornBadge(t, app, ownerUser.ID); got != b1 {
		t.Fatalf("owner worn badge after admin save = %d, want %d", got, b1)
	}
	granted := v0270OwnerGrants(t, app, ownerUser.ID)
	if len(granted) != 2 {
		t.Fatalf("owner grants after admin save = %+v, want system + b1", granted)
	}
	hasSys, hasB1 := false, false
	for _, g := range granted {
		if g.System && g.ID == sys.ID {
			hasSys = true
		}
		if g.ID == b1 {
			hasB1 = true
		}
	}
	if !hasSys || !hasB1 {
		t.Fatalf("owner grants after admin save = %+v, want system + b1", granted)
	}

	// Even granting nothing to the owner cannot revoke the system badge; the
	// worn badge becomes empty.
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {""}, "badge_id": {"0"},
	}, "/admin/members"); code != "badges_granted" {
		t.Fatalf("owner self badges clear = %q", code)
	}
	if got := v0250WornBadge(t, app, ownerUser.ID); got != 0 {
		t.Fatalf("owner worn badge after clear = %d, want none", got)
	}
	granted = v0270OwnerGrants(t, app, ownerUser.ID)
	if len(granted) != 1 || granted[0].ID != sys.ID || !granted[0].System {
		t.Fatalf("owner grants after clear = %+v, want system only", granted)
	}
}

func TestV0270SystemBadgeRules(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, csrf := m4OwnerClient(t, base)
	alice := m4CreateUser(t, app, "alice", "爱丽丝", "AlicePass123")
	aliceClient, aliceCSRF := m5MemberClient(t, base, "alice", "AlicePass123")
	sys := v0270SystemBadge(t, app)
	b1 := v0250Badge(t, app, "机器人", "sky", "smart_toy")
	ownerUser, _ := store.GetUserByUsername(ctx, app.DB(), "owner")

	// --- a regular member can never wear or receive the system badge ---
	resp, data := m4JSONPost2(t, aliceClient, base+"/settings/badge", url.Values{
		"_csrf": {aliceCSRF}, "badge_id": {int64Str(sys.ID)},
	})
	if resp.StatusCode != http.StatusForbidden || data["ok"] == true {
		t.Errorf("member wear system badge = %d %v, want 403", resp.StatusCode, data)
	}
	msg, _ := data["message"].(string)
	if !strings.Contains(msg, "尚未获得") {
		t.Errorf("member wear system badge message = %q, want 尚未获得", msg)
	}
	if err := store.SetUserWornBadge(ctx, app.DB(), alice.ID, sys.ID); !errors.Is(err, store.ErrBadgeSystem) {
		t.Errorf("store.SetUserWornBadge(alice, system) = %v, want ErrBadgeSystem", err)
	}
	if got := v0250WornBadge(t, app, alice.ID); got != 0 {
		t.Errorf("alice wears badge %d after rejected system wear", got)
	}

	// Admin member save: granting/wearing the system badge for a member is rejected.
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(alice.ID)},
		"granted": {int64Str(sys.ID) + "," + int64Str(b1)}, "badge_id": {int64Str(sys.ID)},
	}, "/admin/members"); code != "badge_system" {
		t.Errorf("grant system badge to member = %q, want badge_system", code)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), alice.ID); got.BadgeID.Valid {
		t.Errorf("alice badge_id = %+v after rejected grant", got.BadgeID)
	}
	if granted := v0270OwnerGrants(t, app, alice.ID); len(granted) != 0 {
		t.Errorf("alice grants = %+v after rejected grant, want none", granted)
	}
	// Wearing the system badge for a member is also rejected even when omitted
	// from the granted list.
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(alice.ID)},
		"granted": {int64Str(b1)}, "badge_id": {int64Str(sys.ID)},
	}, "/admin/members"); code != "badge_system" {
		t.Errorf("member wear system via admin = %q, want badge_system", code)
	}
	if err := store.SaveUserBadges(ctx, app.DB(), alice.ID, []int64{sys.ID}, 0, ownerUser.ID); !errors.Is(err, store.ErrBadgeSystem) {
		t.Errorf("store.SaveUserBadges(alice, system) = %v, want ErrBadgeSystem", err)
	}

	// The owner row of the admin members dialog exposes the system row.
	_, membersPage := getPage(t, owner, base+"/admin/members?ok=badge_system")
	m5Want(t, "members flash system", membersPage, "系统徽标「站长」仅站长可佩戴")

	// --- admin badge library actions are rejected for the system badge ---
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"delete"}, "id": {int64Str(sys.ID)},
	}, "/admin/badges"); code != "badge_system" {
		t.Errorf("delete system badge = %q, want badge_system", code)
	}
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"grant_all"}, "id": {int64Str(sys.ID)},
	}, "/admin/badges"); code != "badge_system" {
		t.Errorf("grant_all system badge = %q, want badge_system", code)
	}
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"update"}, "id": {int64Str(sys.ID)},
		"name": {"超级站长"}, "color": {"violet"}, "icon": {"crown"},
	}, "/admin/badges"); code != "badge_system" {
		t.Errorf("rename system badge = %q, want badge_system", code)
	}
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"create"}, "name": {"站长"}, "color": {"auto"},
	}, "/admin/badges"); code != "badge_taken" {
		t.Errorf("create badge named 站长 = %q, want badge_taken", code)
	}
	if _, err := store.DeleteBadge(ctx, app.DB(), sys.ID); !errors.Is(err, store.ErrBadgeSystem) {
		t.Errorf("store.DeleteBadge(system) = %v, want ErrBadgeSystem", err)
	}
	if _, err := store.GrantBadgeToAllUsers(ctx, app.DB(), sys.ID, ownerUser.ID); !errors.Is(err, store.ErrBadgeSystem) {
		t.Errorf("store.GrantBadgeToAllUsers(system) = %v, want ErrBadgeSystem", err)
	}
	if err := store.UpdateBadge(ctx, app.DB(), sys.ID, "改名", "violet", "crown"); !errors.Is(err, store.ErrBadgeSystem) {
		t.Errorf("store.UpdateBadge(system rename) = %v, want ErrBadgeSystem", err)
	}

	// Nothing above removed or renamed the system badge, and nobody else holds it.
	if got := v0270SystemBadge(t, app); got.ID != sys.ID || got.Name != store.SystemBadgeName {
		t.Fatalf("system badge changed unexpectedly: %+v", got)
	}
	if granted := v0270OwnerGrants(t, app, alice.ID); len(granted) != 0 {
		t.Errorf("alice grants after rejected actions = %+v, want none", granted)
	}

	// --- colour and icon remain editable ---
	if code := m5PostCode(t, owner, base+"/admin/badges/action", url.Values{
		"_csrf": {csrf}, "action": {"update"}, "id": {int64Str(sys.ID)},
		"name": {"站长"}, "color": {"violet"}, "icon": {"crown"},
	}, "/admin/badges"); code != "badges_updated" {
		t.Fatalf("edit system badge colour/icon = %q, want badges_updated", code)
	}
	got := v0270SystemBadge(t, app)
	if got.Name != "站长" || got.Color != "violet" || got.Icon != "crown" || !got.System {
		t.Fatalf("system badge after edit = %+v, want 站长/violet/crown system", got)
	}
	m5Memo(t, app, ownerUser.ID, "站长徽标改色测试 v0270", "public")
	_, home := getPage(t, owner, base+"/")
	m5Want(t, "home recoloured owner chip", home,
		`badge-chip badge-chip--violet`, `title="徽标：站长"`, `#i-crown`)
	// The stored preference for the owner's worn badge is unchanged by edits.
	if gotBadge := v0250WornBadge(t, app, ownerUser.ID); gotBadge != sys.ID {
		t.Errorf("owner worn badge after system edit = %d, want %d", gotBadge, sys.ID)
	}
	// A flash hint exists for the rejected system actions.
	_, badgesErrPage := getPage(t, owner, base+"/admin/badges?ok=badge_system")
	m5Want(t, "badge_system flash", badgesErrPage, "系统徽标「站长」仅站长可佩戴")
}

func TestV0270IconCatalogExpanded(t *testing.T) {
	if len(BadgeIconOptions) != 60 {
		t.Fatalf("BadgeIconOptions = %d entries, want 60 (none + 59 built-in icons)", len(BadgeIconOptions))
	}
	icons := readTemplate(t, "partials/icons.html")
	seen := map[string]bool{}
	newKeys := []struct{ key, label string }{
		{"admin_panel_settings", "管理员"}, {"crown", "皇冠"}, {"trophy", "奖杯"}, {"medal", "奖章"},
		{"diamond", "钻石"}, {"rocket", "火箭"}, {"flame", "火焰"}, {"cloud", "云朵"},
		{"moon", "月亮"}, {"sun", "太阳"}, {"coffee", "咖啡"}, {"music_note", "音乐"},
		{"headphones", "耳机"}, {"book", "书本"}, {"school", "学校"}, {"brush", "画笔"},
		{"camera", "相机"}, {"movie", "电影"}, {"gamepad", "游戏"}, {"paw", "宠物"},
		{"flower", "花朵"}, {"compass", "指南针"}, {"map_pin", "定位"}, {"gift", "礼物"},
		{"bell", "铃铛"}, {"lightbulb", "灯泡"}, {"science", "科学"}, {"terminal", "终端"},
		{"cake", "蛋糕"}, {"feather", "羽毛"}, {"leaf", "叶子"}, {"bug", "虫子"},
	}
	labels := map[string]string{}
	for _, o := range BadgeIconOptions {
		if seen[o.Key] {
			t.Errorf("duplicate icon key %q", o.Key)
		}
		seen[o.Key] = true
		labels[o.Key] = o.Label
		if o.Key == "" {
			continue
		}
		if o.Label == "" {
			t.Errorf("icon %q has no label", o.Key)
		}
		if !ValidBadgeIcon(o.Key) {
			t.Errorf("ValidBadgeIcon(%q) = false", o.Key)
		}
		if !strings.Contains(icons, `id="i-`+o.Key+`"`) {
			t.Errorf("sprite icons.html missing symbol i-%s", o.Key)
		}
	}
	for _, n := range newKeys {
		if !seen[n.key] {
			t.Errorf("BadgeIconOptions missing new icon %q", n.key)
		}
		if labels[n.key] != n.label {
			t.Errorf("label for %q = %q, want %q", n.key, labels[n.key], n.label)
		}
	}
	if seen["admin_panel_settings"] != true || ValidBadgeIcon("not_an_icon") || ValidBadgeIcon("upload") {
		t.Error("icon whitelist validation is broken")
	}

	// Admin titles + badges pickers render the expanded icon set.
	_, base := m2InstalledApp(t)
	owner, _ := m4OwnerClient(t, base)
	_, titlesPage := getPage(t, owner, base+"/admin/titles")
	m5Want(t, "admin titles icons", titlesPage,
		`data-title-icon-input`, `value="crown"`, "皇冠", `value="rocket"`, "火箭", `value="admin_panel_settings"`, "管理员")
	_, badgesPage := getPage(t, owner, base+"/admin/badges")
	m5Want(t, "admin badges icons", badgesPage,
		`data-badge-icon-input`, `value="camera"`, "相机", `value="gamepad"`, "游戏", `value="bug"`, "虫子")
}

func TestV0270ExportImportSystemBadge(t *testing.T) {
	ctx := context.Background()

	// --- round trip of a site whose owner wears the system badge ---
	app1, base1 := m2InstalledApp(t)
	_, _ = m4OwnerClient(t, base1)
	alice1 := m4CreateUser(t, app1, "alice", "爱丽丝", "AlicePass123")
	owner1, _ := store.GetUserByUsername(ctx, app1.DB(), "owner")
	sys1 := v0270SystemBadge(t, app1)
	b1 := v0250Badge(t, app1, "机器人", "sky", "smart_toy")
	if err := store.SaveUserBadges(ctx, app1.DB(), alice1.ID, []int64{b1}, b1, owner1.ID); err != nil {
		t.Fatal(err)
	}
	raw := v0260ExportZip(t, app1)
	files := v0260ZipFiles(t, raw)

	// manifest no longer carries the legacy owner_badge_hidden flag.
	if strings.Contains(string(files["manifest.json"]), "owner_badge_hidden") {
		t.Error("manifest.json still contains owner_badge_hidden")
	}
	var expBadges []exportBadge
	if err := json.Unmarshal(files["badges.json"], &expBadges); err != nil {
		t.Fatalf("badges.json: %v", err)
	}
	sysExports := 0
	for _, b := range expBadges {
		if b.System {
			sysExports++
			if b.Name != store.SystemBadgeName {
				t.Errorf("exported system badge name = %q", b.Name)
			}
		}
	}
	if len(expBadges) != 2 || sysExports != 1 {
		t.Fatalf("badges.json = %+v, want 站长(system) + 机器人", expBadges)
	}
	var expUsers []exportUser
	if err := json.Unmarshal(files["users_public.json"], &expUsers); err != nil {
		t.Fatalf("users_public.json: %v", err)
	}
	var ownerExport *exportUser
	for i := range expUsers {
		if expUsers[i].Username == "owner" {
			ownerExport = &expUsers[i]
		}
	}
	if ownerExport == nil || ownerExport.CurrentBadge == nil || ownerExport.CurrentBadge.Name != store.SystemBadgeName || !ownerExport.CurrentBadge.System {
		t.Fatalf("exported owner = %+v, want current_badge 站长(system)", ownerExport)
	}

	// Import into a fresh site: still exactly one system badge, worn by its owner.
	app2, base2 := m2InstalledApp(t)
	owner2, csrf2 := m4OwnerClient(t, base2)
	owner2User, _ := store.GetUserByUsername(ctx, app2.DB(), "owner")
	resp, _ := v0260PostImport(t, owner2, base2, v0260Upload{filename: "v0270.zip", data: raw, csrfBody: csrf2})
	if code := v0260ImportCode(resp); code != "imported" {
		t.Fatalf("import v0270 export = %q, want imported", code)
	}
	sys2 := v0270SystemBadge(t, app2)
	if sys2.ID == sys1.ID {
		// IDs are local; both being 1 is fine, but the row must be the local one.
	}
	badges2, _ := store.ListBadges(ctx, app2.DB())
	if len(badges2) != 2 {
		t.Fatalf("imported badges = %+v, want 站长 + 机器人", badges2)
	}
	sysCount := 0
	for _, b := range badges2 {
		if b.System {
			sysCount++
		}
	}
	if sysCount != 1 {
		t.Fatalf("imported system badges = %d, want 1", sysCount)
	}
	// Local owner still wears the system badge (fresh default; archive owner
	// also wore it) and holds its grant.
	if got, _ := store.GetUserByID(ctx, app2.DB(), owner2User.ID); !got.BadgeID.Valid || got.BadgeID.Int64 != sys2.ID {
		t.Errorf("imported owner2 worn badge = %+v, want system #%d", got.BadgeID, sys2.ID)
	}
	granted2 := v0270OwnerGrants(t, app2, owner2User.ID)
	hasSys2 := false
	for _, g := range granted2 {
		if g.ID == sys2.ID && g.System {
			hasSys2 = true
		}
	}
	if len(granted2) != 1 || !hasSys2 {
		t.Errorf("imported owner2 grants = %+v, want only system", granted2)
	}

	// --- crafted archive: a regular member tries to hold / wear「站长」, and
	// the owner's explicit custom worn badge must be restored ---
	crafted := v0270CraftedArchive(t)
	app3, base3 := m2InstalledApp(t)
	owner3, csrf3 := m4OwnerClient(t, base3)
	owner3User, _ := store.GetUserByUsername(ctx, app3.DB(), "owner")
	resp, _ = v0260PostImport(t, owner3, base3, v0260Upload{filename: "crafted.zip", data: crafted, csrfBody: csrf3})
	if code := v0260ImportCode(resp); code != "imported" {
		t.Fatalf("import crafted archive = %q, want imported", code)
	}
	sys3 := v0270SystemBadge(t, app3)
	badges3, _ := store.ListBadges(ctx, app3.DB())
	if len(badges3) != 2 {
		t.Fatalf("crafted import badges = %+v, want 站长(system) + 机器人", badges3)
	}
	var robot3 store.Badge
	for _, b := range badges3 {
		if b.Name == "机器人" {
			robot3 = b
		}
	}
	if robot3.ID == 0 || robot3.System {
		t.Fatalf("crafted import 机器人 = %+v", robot3)
	}
	// Owner's explicit archive choice (机器人) overrides the default system badge.
	if got, _ := store.GetUserByID(ctx, app3.DB(), owner3User.ID); !got.BadgeID.Valid || got.BadgeID.Int64 != robot3.ID {
		t.Errorf("crafted import owner worn = %+v, want 机器人 #%d", got.BadgeID, robot3.ID)
	}
	granted3 := v0270OwnerGrants(t, app3, owner3User.ID)
	if len(granted3) != 2 {
		t.Fatalf("crafted import owner grants = %+v, want system + 机器人", granted3)
	}
	// Mallory (regular member) must NOT hold or wear the system badge.
	mallory, err := store.GetUserByUsername(ctx, app3.DB(), "mallory")
	if err != nil {
		t.Fatalf("mallory not imported: %v", err)
	}
	if mallory.Role != "user" || mallory.BadgeID.Valid {
		t.Errorf("mallory = role %q badge %+v, want regular user wearing nothing", mallory.Role, mallory.BadgeID)
	}
	if granted := v0270OwnerGrants(t, app3, mallory.ID); len(granted) != 0 {
		t.Errorf("mallory grants = %+v, want none (system grant stripped)", granted)
	}
	// Only the local owner holds the system grant.
	if n := m5Count(t, app3, `SELECT COUNT(*) FROM user_badges WHERE badge_id = ?`, sys3.ID); n != 1 {
		t.Errorf("system badge holders = %d, want 1 (owner only)", n)
	}
}

func v0270CraftedArchive(t *testing.T) []byte {
	t.Helper()
	manifest := exportManifest{
		Format: exportFormatV2, Version: "v0.27.0", GeneratedAt: "2026-12-19T00:00:00Z",
		IncludesPrivate: true, Counts: map[string]int{"notes": 0, "users": 2, "images": 0, "titles": 0, "badges": 2},
	}
	sysExp := exportBadge{ID: 1, Name: store.SystemBadgeName, Color: store.SystemBadgeColor, Icon: store.SystemBadgeIcon, System: true}
	robot := exportBadge{ID: 2, Name: "机器人", Color: "sky", Icon: "smart_toy"}
	badges := []exportBadge{sysExp, robot}
	users := []exportUser{
		{
			ID: 1, Username: "owner", DisplayName: "站长", Role: "owner", Status: "active",
			CurrentTitle: nil, GrantedTitles: []exportTitle{},
			CurrentBadge: &robot, GrantedBadges: []exportBadge{sysExp, robot},
		},
		{
			ID: 2, Username: "mallory", DisplayName: "马洛里", Role: "user", Status: "active",
			GrantedTitles: []exportTitle{},
			CurrentBadge:  &sysExp, GrantedBadges: []exportBadge{sysExp},
		},
	}
	return v0260RawZip(t, map[string][]byte{
		"manifest.json":     v0260JSON(t, manifest),
		"notes.json":        v0260JSON(t, []exportNote{}),
		"users_public.json": v0260JSON(t, users),
		"titles.json":       v0260JSON(t, []exportTitle{}),
		"badges.json":       v0260JSON(t, badges),
	})
}

func TestV0270StaticGuards(t *testing.T) {
	// No template keeps the old standalone owner-badge markup or owner-mark UI.
	for _, name := range []string{
		"partials/note_card.html", "partials/sidebar.html", "partials/member_card.html",
		"profile.html", "settings.html", "admin_members.html",
	} {
		body := readTemplate(t, name)
		m5NotWant(t, name, body,
			"owner-badge", "ShowOwnerBadge", "OwnerBadgeVisible",
			"data-owner-mark", "owner-mark-pref", "owner-mark-grant", "owner_badge_visible",
			"data-owner-badge-visible", "data-profile-owner-badge", "data-menu-owner-badge")
	}

	badgesPage := readTemplate(t, "admin_badges.html")
	m5Want(t, "admin_badges.html", badgesPage,
		`data-badge-system="{{if .System}}1{{else}}0{{end}}"`,
		"系统内置 · 不可删除 / 改名 / 授予他人",
		`field__hint muted-text" data-badge-name-hint hidden`, "系统徽标不可改名，仅可调整颜色与内置图标",
		"data-badge-system=\"{{if .System}}1{{else}}0{{end}}\" data-csrf",
		"系统徽标「站长」自动内置，仅站长持有、仅站长可佩戴")
	if strings.Count(badgesPage, "if not .System") < 2 {
		t.Error("admin_badges.html should hide grant-all and delete buttons for the system badge")
	}

	members := readTemplate(t, "admin_members.html")
	m5Want(t, "admin_members.html", members,
		`data-badge-system="{{if .System}}1{{else}}0{{end}}"`,
		"系统内置徽标", "系统徽标「站长」仅站长持有")
	m5NotWant(t, "admin_members.html", members, "owner-mark-grant", "data-owner-mark-row", "data-owner-mark-visible")

	settings := readTemplate(t, "settings.html")
	m5Want(t, "settings.html", settings,
		"我的徽标", "站长可佩戴全库任意徽标", "系统内置的「站长」徽标", "不显示徽标", `data-badge-id="0"`)
	m5NotWant(t, "settings.html", settings, "owner-mark-pref", "data-owner-mark-toggle", "站长身份标识")

	// JS: settings toggle removed; members dialog hides/locks the system row;
	// badge editor locks the system name.
	readRepo := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
		if err != nil {
			t.Fatalf("read repo file %v: %v", parts, err)
		}
		return string(b)
	}
	pagesJS := readRepo("web", "static", "js", "app-pages.js")
	m5Want(t, "app-pages.js", pagesJS,
		"br.dataset.badgeSystem !== '1'", "br.hidden = !isOwnerRow", "cb.checked = isOwnerRow", "cb.disabled = isOwnerRow", "openBtn.dataset.badgeSystem",
		"nameInput.readOnly = isSystem", "data-badge-name-hint", "编辑系统徽标")
	m5NotWant(t, "app-pages.js", pagesJS,
		"owner-badge", "ownerMark", "data-owner-mark", "owner_badge_visible", "applyOwnerMark", "/settings/owner-badge", "showOwnerBadge")
	editorJS := readRepo("web", "static", "js", "app-editor.js")
	m5NotWant(t, "app-editor.js", editorJS, "showOwnerBadge", "owner-badge")
	css := readRepo("web", "static", "css", "app.css")
	m5NotWant(t, "app.css", css, ".owner-badge", ".owner-mark")
	m5Want(t, "app.css", css, ".badge-chip--amber", ".badge-chip--violet")

	// Server: the dedicated owner-badge endpoint and helper are gone.
	appGo := readRepo("internal", "server", "app.go")
	m5NotWant(t, "app.go", appGo, "/settings/owner-badge", "handleSettingsOwnerBadge")
	if _, ok := store.DefaultSettings["owner_badge_hidden"]; ok {
		t.Error("store.DefaultSettings still defines owner_badge_hidden")
	}

	// Docs guards.
	readme := readRepo("README.md")
	m5Want(t, "README.md", readme, "v0.27.0", "系统徽标")
	notes := readRepo("RELEASE_NOTES.md")
	m5Want(t, "RELEASE_NOTES.md", notes, "v0.27.0", "系统徽标")
	spec := readRepo("SPEC.md")
	m5Want(t, "SPEC.md", spec, "v3.34", "系统徽标")
}
