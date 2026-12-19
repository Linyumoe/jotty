package server

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// v0.26.0 acceptance (SPEC §3.20):
//   1. The owner can take off their own worn title / badge from settings and
//      from the admin members page (the owner row is no longer disabled).
//   2. The owner-only full-site export ZIP (v1 and v2) can be imported back
//      from /admin/export to restore data after a reinstall, safely and
//      idempotently.

// --- helpers ---

func v0260ExportZip(t *testing.T, app *App) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := app.writeExportZip(context.Background(), &buf); err != nil {
		t.Fatalf("writeExportZip: %v", err)
	}
	return buf.Bytes()
}

func v0260ZipFiles(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("export is not a valid zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("zip open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("zip read %s: %v", f.Name, err)
		}
		files[f.Name] = b
	}
	return files
}

func v0260RawZip(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func v0260JSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

type v0260Upload struct {
	filename string
	data     []byte
	csrfBody string
	csrfHdr  string
	noFile   bool
}

func v0260PostImport(t *testing.T, c *http.Client, base string, up v0260Upload) (*http.Response, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if up.csrfBody != "" {
		if err := mw.WriteField("_csrf", up.csrfBody); err != nil {
			t.Fatal(err)
		}
	}
	if !up.noFile {
		h := make(textproto.MIMEHeader)
		name := up.filename
		if name == "" {
			name = "export.zip"
		}
		h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
		h.Set("Content-Type", "application/zip")
		part, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(up.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, base+"/admin/import", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if up.csrfHdr != "" {
		req.Header.Set("X-CSRF-Token", up.csrfHdr)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("POST /admin/import: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, string(raw)
}

func v0260ImportCode(resp *http.Response) string {
	if resp.StatusCode != http.StatusSeeOther {
		return "status=" + http.StatusText(resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	const prefix = "/admin/export?ok="
	if !strings.HasPrefix(loc, prefix) {
		return "location=" + loc
	}
	return strings.TrimPrefix(loc, prefix)
}

// --- 1. owner can take off their own badge / title ---

func TestV0260OwnerBadgeRemovable(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, csrf := m4OwnerClient(t, base)
	ownerUser, err := store.GetUserByUsername(ctx, app.DB(), "owner")
	if err != nil {
		t.Fatalf("owner lookup: %v", err)
	}
	b1 := v0250Badge(t, app, "机器人", "sky", "smart_toy")
	t1 := v0250Title(t, app, "站长头衔", "rose", "star")

	wearBadge := func(id int64) (int, string) {
		resp, body := postForm(t, owner, base+"/settings/badge", url.Values{
			"_csrf": {csrf}, "badge_id": {int64Str(id)},
		})
		return resp.StatusCode, body
	}
	wearTitle := func(id int64) (int, string) {
		resp, body := postForm(t, owner, base+"/settings/title", url.Values{
			"_csrf": {csrf}, "title_id": {int64Str(id)},
		})
		return resp.StatusCode, body
	}

	// Owner wears a badge chosen from the full library.
	if code, body := wearBadge(b1); code != http.StatusOK || !strings.Contains(body, `"ok":true`) || !strings.Contains(body, `"badgeId":`+int64Str(b1)) {
		t.Fatalf("owner wear badge via settings = %d %s", code, body)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); !got.BadgeID.Valid || got.BadgeID.Int64 != b1 {
		t.Fatalf("owner badge after wear = %+v, want %d", got.BadgeID, b1)
	}

	// Settings page still offers the explicit "不显示徽标" option for the owner.
	_, page := getPage(t, owner, base+"/settings")
	if !strings.Contains(page, `data-badge-id="0"`) || !strings.Contains(page, "不显示徽标") {
		t.Error("owner settings page lost the remove-badge option")
	}

	// Owner takes it off from settings (badge_id=0) -> users.badge_id becomes NULL.
	if code, body := wearBadge(0); code != http.StatusOK || !strings.Contains(body, `"ok":true`) || !strings.Contains(body, `"badgeId":0`) {
		t.Fatalf("owner remove badge via settings = %d %s", code, body)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); got.BadgeID.Valid {
		t.Fatalf("owner badge after remove = %+v, want NULL", got.BadgeID)
	}
	logs, _ := store.ListAdminLogs(ctx, app.DB(), 50)
	foundCleared := false
	for _, l := range logs {
		if l.Action == "badge.wear" && strings.Contains(l.Detail, "取消佩戴徽标") {
			foundCleared = true
		}
	}
	if !foundCleared {
		t.Error("admin_logs missing badge.wear 取消佩戴徽标 entry for owner")
	}

	// Same for titles via settings.
	if code, body := wearTitle(t1); code != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("owner wear title via settings = %d %s", code, body)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); !got.TitleID.Valid || got.TitleID.Int64 != t1 {
		t.Fatalf("owner title after wear = %+v, want %d", got.TitleID, t1)
	}
	if code, body := wearTitle(0); code != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("owner remove title via settings = %d %s", code, body)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); got.TitleID.Valid {
		t.Fatalf("owner title after remove = %+v, want NULL", got.TitleID)
	}

	// Admin members page: the owner's own row is no longer disabled and can
	// grant / wear and then take off the badge.
	_, members := getPage(t, owner, base+"/admin/members")
	m5NotWant(t, "admin members owner row", members, "不可修改站长自身", `data-member-action="badges" aria-label="管理徽标" data-tooltip="管理徽标" disabled`)
	m5Want(t, "admin members owner row", members, "管理徽标", "管理头衔", `data-badge-system="1"`, "系统内置徽标")

	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {int64Str(b1)}, "badge_id": {int64Str(b1)},
	}, "/admin/members"); code != "badges_granted" {
		t.Fatalf("owner self badges grant = %q", code)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); !got.BadgeID.Valid || got.BadgeID.Int64 != b1 {
		t.Fatalf("owner badge after admin wear = %+v, want %d", got.BadgeID, b1)
	}
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"badges"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {int64Str(b1)}, "badge_id": {"0"},
	}, "/admin/members"); code != "badges_granted" {
		t.Fatalf("owner self badges remove = %q", code)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); got.BadgeID.Valid {
		t.Fatalf("owner badge after admin remove = %+v, want NULL", got.BadgeID)
	}
	if granted, _ := store.ListGrantedBadges(ctx, app.DB(), ownerUser.ID); len(granted) != 2 {
		t.Errorf("owner grants after admin remove = %+v, want b1 + system badge kept", granted)
	} else {
		hasB1, hasSys := false, false
		for _, g := range granted {
			if g.ID == b1 {
				hasB1 = true
			}
			if g.System {
				hasSys = true
			}
		}
		if !hasB1 || !hasSys {
			t.Errorf("owner grants after admin remove = %+v, want b1 + system badge kept", granted)
		}
	}
	logs, _ = store.ListAdminLogs(ctx, app.DB(), 50)
	foundMemberLog := false
	for _, l := range logs {
		if l.Action == "member.badges" && strings.Contains(l.Detail, "不佩戴") && strings.Contains(l.Detail, "@owner") {
			foundMemberLog = true
		}
	}
	if !foundMemberLog {
		t.Error("admin_logs missing member.badges 不佩戴 entry for owner")
	}

	// Titles can also be taken off from admin members for the owner.
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"titles"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {int64Str(t1)}, "title_id": {int64Str(t1)},
	}, "/admin/members"); code != "granted" {
		t.Fatalf("owner self titles grant = %q", code)
	}
	if code := m5PostCode(t, owner, base+"/admin/members/action", url.Values{
		"_csrf": {csrf}, "action": {"titles"}, "user_id": {int64Str(ownerUser.ID)},
		"granted": {int64Str(t1)}, "title_id": {"0"},
	}, "/admin/members"); code != "granted" {
		t.Fatalf("owner self titles remove = %q", code)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), ownerUser.ID); got.TitleID.Valid {
		t.Fatalf("owner title after admin remove = %+v, want NULL", got.TitleID)
	}
}

// --- 2. export v2 -> fresh site import round trip ---

func TestV0260ExportImportRoundTrip(t *testing.T) {
	app1, base1 := m2InstalledApp(t)
	ctx := context.Background()
	_, _ = m4OwnerClient(t, base1)
	alice := m4CreateUser(t, app1, "alice", "爱丽丝", "AlicePass123")
	ownerUser, _ := store.GetUserByUsername(ctx, app1.DB(), "owner")

	titleID := v0250Title(t, app1, "早鸟", "rose", "star")
	badgeID := v0250Badge(t, app1, "机器人", "sky", "smart_toy")
	unusedBadge := v0250Badge(t, app1, "冷门徽标", "auto", "")
	if err := store.SaveUserTitles(ctx, app1.DB(), alice.ID, []int64{titleID}, titleID, ownerUser.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveUserBadges(ctx, app1.DB(), alice.ID, []int64{badgeID}, badgeID, ownerUser.ID); err != nil {
		t.Fatal(err)
	}
	// The owner also wears a badge and a title without needing a grant.
	if err := store.SaveUserBadges(ctx, app1.DB(), ownerUser.ID, []int64{badgeID}, badgeID, ownerUser.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveUserTitles(ctx, app1.DB(), ownerUser.ID, []int64{titleID}, titleID, ownerUser.ID); err != nil {
		t.Fatal(err)
	}

	pubID, err := store.CreateMemo(ctx, app1.DB(), alice.ID, "公开笔记 import-public", "public", []string{"山野"})
	if err != nil {
		t.Fatal(err)
	}
	privID, err := store.CreateMemo(ctx, app1.DB(), alice.ID, "私密笔记 import-private", "private", []string{"私密"})
	if err != nil {
		t.Fatal(err)
	}
	ownerNoteID, err := store.CreateMemo(ctx, app1.DB(), ownerUser.ID, "站长笔记 import-owner", "login", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPinned(ctx, app1.DB(), pubID, alice.ID, true); err != nil {
		t.Fatal(err)
	}
	const privCreated = "2025-01-02T03:04:05Z"
	const privUpdated = "2025-02-03T04:05:06Z"
	if _, err := app1.DB().ExecContext(ctx, `UPDATE memos SET created_at = ?, updated_at = ? WHERE id = ?`,
		privCreated, privUpdated, privID); err != nil {
		t.Fatal(err)
	}
	_ = ownerNoteID

	// Reactions: two 👍 and one ❤️ on the public note.
	for _, rx := range []struct{ emoji, actor string }{{"👍", "a1"}, {"👍", "a2"}, {"❤️", "a3"}} {
		if _, err := store.ToggleReaction(ctx, app1.DB(), pubID, rx.emoji, rx.actor); err != nil {
			t.Fatalf("ToggleReaction: %v", err)
		}
	}

	// Media: one private image, one public image, one custom avatar.
	privKey := strings.Repeat("c", 32)
	pubKey := strings.Repeat("d", 32)
	avKey := strings.Repeat("e", 32)
	if _, err := media.WriteFiles(app1.DataDir(), "private_uploads", privKey, map[string][]byte{
		"thumb.webp": []byte("T"), "medium.webp": []byte("MM"), "full.webp": []byte("FFF"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := media.WriteFiles(app1.DataDir(), "uploads", pubKey, map[string][]byte{
		"thumb.webp": []byte("t"), "medium.webp": []byte("mm"), "full.webp": []byte("fff"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := media.WriteFiles(app1.DataDir(), "avatars", avKey, map[string][]byte{
		"thumb.webp": []byte("AT"), "medium.webp": []byte("AM"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertImage(ctx, app1.DB(), alice.ID, sql.NullInt64{Int64: privID, Valid: true},
		"private", privKey, "image/webp", 120, 90, "#123", 3, 2, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertImage(ctx, app1.DB(), alice.ID, sql.NullInt64{Int64: pubID, Valid: true},
		"public", pubKey, "image/webp", 64, 48, "#456", 3, 2, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAvatarKey(ctx, app1.DB(), alice.ID, sql.NullString{String: avKey, Valid: true}); err != nil {
		t.Fatal(err)
	}

	// Export v2 archive.
	raw := v0260ExportZip(t, app1)
	files := v0260ZipFiles(t, raw)
	for _, want := range []string{"manifest.json", "notes.json", "users_public.json", "titles.json", "badges.json",
		"images/" + privKey + "/full.webp", "images/" + pubKey + "/full.webp",
		"avatars/" + avKey + "/thumb.webp", "avatars/" + avKey + "/medium.webp"} {
		if _, ok := files[want]; !ok {
			t.Errorf("v2 export missing %s", want)
		}
	}
	var man exportManifest
	if err := json.Unmarshal(files["manifest.json"], &man); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if man.Format != exportFormatV2 {
		t.Errorf("manifest format = %q, want %q", man.Format, exportFormatV2)
	}
	var expUsers []map[string]any
	if err := json.Unmarshal(files["users_public.json"], &expUsers); err != nil {
		t.Fatalf("users_public.json: %v", err)
	}
	aliceExported := false
	for _, u := range expUsers {
		if u["username"] == "alice" {
			aliceExported = true
			if u["avatar_key"] != avKey {
				t.Errorf("alice avatar_key = %v, want %s", u["avatar_key"], avKey)
			}
		}
	}
	if !aliceExported {
		t.Error("users_public.json missing alice")
	}
	var expBadges []exportBadge
	if err := json.Unmarshal(files["badges.json"], &expBadges); err != nil {
		t.Fatalf("badges.json: %v", err)
	}
	// v0.27.0: the export includes the built-in system badge「站长」flagged as system.
	sysExported := 0
	for _, b := range expBadges {
		if b.System {
			sysExported++
			if b.Name != store.SystemBadgeName {
				t.Errorf("system badge exported as %q", b.Name)
			}
		}
	}
	if len(expBadges) != 3 || sysExported != 1 {
		t.Errorf("badges.json = %d entries (system=%d), want 3 incl. system + unused #%d", len(expBadges), sysExported, unusedBadge)
	}
	// Secrets still never exported in v2.
	for _, name := range []string{"notes.json", "users_public.json", "titles.json", "badges.json", "manifest.json"} {
		body := string(files[name])
		for _, forbidden := range []string{"password_hash", "$argon2", "token_hash", "session_secret"} {
			if strings.Contains(body, forbidden) {
				t.Errorf("%s leaks %q", name, forbidden)
			}
		}
	}

	// Fresh site: owner exists (same username), nothing else.
	app2, base2 := m2InstalledApp(t)
	owner2, csrf2 := m4OwnerClient(t, base2)
	// A regular member on the target site must still be rejected.
	m4CreateUser(t, app2, "bob", "鲍勃", "BobPass123")
	_, bobCSRF := m5MemberClient(t, base2, "bob", "BobPass123")

	// Permission / CSRF guards.
	if resp, _ := v0260PostImport(t, owner2, base2, v0260Upload{data: raw}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("import without CSRF = %d, want 403", resp.StatusCode)
	}
	bob := newClient(t, false)
	m2Login(t, bob, base2, "bob", "BobPass123")
	if resp, _ := v0260PostImport(t, bob, base2, v0260Upload{data: raw, csrfHdr: bobCSRF}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("member POST /admin/import = %d, want 403", resp.StatusCode)
	}
	if resp, _ := v0260PostImport(t, owner2, base2, v0260Upload{csrfBody: csrf2, noFile: true}); v0260ImportCode(resp) != "import_missing" {
		t.Errorf("import without file = %q, want import_missing", v0260ImportCode(resp))
	}

	// Real import through the page (hidden _csrf field in the multipart body).
	resp, _ := v0260PostImport(t, owner2, base2, v0260Upload{filename: "backup.zip", data: raw, csrfBody: csrf2})
	if code := v0260ImportCode(resp); code != "imported" {
		t.Fatalf("import code = %q, want imported", code)
	}
	_, resultPage := getPage(t, owner2, base2+"/admin/export?ok=imported")
	m5Want(t, "import result page", resultPage, "导入结果",
		"导入完成", "导入 <strong>3</strong> 条", "新建普通成员 <strong>1</strong> 位",
		"导入图片 <strong>2</strong> 张", "恢复头像 <strong>1</strong> 个",
		"新建头衔 <strong>1</strong> 个", "徽标 <strong>2</strong> 个",
		"@alice", "新建成员需重置密码后才能登录")
	// Summary is one-time: a refresh no longer shows the result block.
	_, again := getPage(t, owner2, base2+"/admin/export")
	if strings.Contains(again, `id="import-result"`) {
		t.Error("import summary should only be shown once")
	}

	// --- verify restored state on app2 ---
	owner2User, _ := store.GetUserByUsername(ctx, app2.DB(), "owner")
	alice2, uerr := store.GetUserByUsername(ctx, app2.DB(), "alice")
	if uerr != nil {
		t.Fatalf("alice not restored: %v", uerr)
	}
	if alice2.Role != "user" || !alice2.MustChangePassword || alice2.DisplayName != "爱丽丝" {
		t.Errorf("restored alice = role=%q mustChange=%v display=%q", alice2.Role, alice2.MustChangePassword, alice2.DisplayName)
	}
	if !alice2.AvatarKey.Valid || alice2.AvatarKey.String != avKey {
		t.Errorf("restored alice avatar = %+v, want %s", alice2.AvatarKey, avKey)
	}
	// Imported archive has no password material: the old password cannot log in.
	if c, status := m4LoginAttempt(t, base2, "alice", "AlicePass123"); status == http.StatusSeeOther {
		t.Errorf("imported member logged in with the old password (status %d)", status)
		_ = c
	}
	// Owner keeps their original password and role.
	_, ownerPage := getPage(t, owner2, base2+"/admin/export")
	if !strings.Contains(ownerPage, "导出包内容") {
		t.Error("owner login broke after import")
	}

	// Avatar files restored.
	for name, want := range map[string]string{"thumb.webp": "AT", "medium.webp": "AM"} {
		got, rerr := os.ReadFile(filepath.Join(app2.DataDir(), "avatars", avKey, name))
		if rerr != nil || string(got) != want {
			t.Errorf("avatar file %s = %q err=%v, want %q", name, got, rerr, want)
		}
	}

	// Notes restored with author mapping, visibility, pin, tags and timestamps.
	memos, err := store.ListAllMemosForExport(ctx, app2.DB())
	if err != nil {
		t.Fatalf("ListAllMemosForExport app2: %v", err)
	}
	if len(memos) != 3 {
		t.Fatalf("restored notes = %d, want 3", len(memos))
	}
	byContent := map[string]*store.Memo{}
	for i := range memos {
		byContent[memos[i].Content] = &memos[i]
	}
	pub2 := byContent["公开笔记 import-public"]
	priv2 := byContent["私密笔记 import-private"]
	ownerNote2 := byContent["站长笔记 import-owner"]
	if pub2 == nil || priv2 == nil || ownerNote2 == nil {
		t.Fatalf("restored notes missing: %+v", byContent)
	}
	if pub2.Username != "alice" || !pub2.Pinned || pub2.Visibility != "public" || len(pub2.Tags) != 1 || pub2.Tags[0] != "山野" {
		t.Errorf("restored public note = %+v", pub2)
	}
	if priv2.Username != "alice" || priv2.Visibility != "private" || priv2.CreatedAt != privCreated || priv2.UpdatedAt != privUpdated {
		t.Errorf("restored private note = %+v, want timestamps %s/%s", priv2, privCreated, privUpdated)
	}
	if ownerNote2.Username != "owner" || ownerNote2.Visibility != "login" {
		t.Errorf("restored owner note = %+v", ownerNote2)
	}

	// Images restored with scope directory, sizes and memo linkage.
	imgs, err := store.ListAllImages(ctx, app2.DB())
	if err != nil {
		t.Fatalf("ListAllImages app2: %v", err)
	}
	if len(imgs) != 2 {
		t.Fatalf("restored images = %d, want 2", len(imgs))
	}
	imgByKey := map[string]store.ImageRow{}
	for _, im := range imgs {
		imgByKey[im.BaseKey] = im
	}
	privImg, ok := imgByKey[privKey]
	if !ok || privImg.StorageScope != "private" || privImg.MemoID.Int64 != priv2.ID || privImg.UserID != alice2.ID ||
		privImg.Width != 120 || privImg.Height != 90 || privImg.SizeBytes != 3 || privImg.MediumSizeBytes != 2 || privImg.ThumbSizeBytes != 1 {
		t.Errorf("restored private image = %+v ok=%v", privImg, ok)
	}
	pubImg, ok := imgByKey[pubKey]
	if !ok || pubImg.StorageScope != "public" || pubImg.MemoID.Int64 != pub2.ID {
		t.Errorf("restored public image = %+v ok=%v", pubImg, ok)
	}
	for path, want := range map[string]string{
		filepath.Join("private_uploads", privKey, "thumb.webp"):  "T",
		filepath.Join("private_uploads", privKey, "medium.webp"): "MM",
		filepath.Join("private_uploads", privKey, "full.webp"):   "FFF",
		filepath.Join("uploads", pubKey, "full.webp"):            "fff",
	} {
		got, rerr := os.ReadFile(filepath.Join(app2.DataDir(), path))
		if rerr != nil || string(got) != want {
			t.Errorf("restored media %s = %q err=%v, want %q", path, got, rerr, want)
		}
	}

	// Reactions restored as counts.
	rxs, err := store.ReactionCounts(ctx, app2.DB(), pub2.ID)
	if err != nil {
		t.Fatalf("ReactionCounts: %v", err)
	}
	counts := map[string]int{}
	for _, r := range rxs {
		counts[r.Emoji] = r.Count
	}
	if counts["👍"] != 2 || counts["❤️"] != 1 || len(counts) != 2 {
		t.Errorf("restored reactions = %v, want 👍:2 ❤️:1", counts)
	}

	// Identity catalogs, grants and worn state.
	titles2, _ := store.ListTitles(ctx, app2.DB())
	var restoredTitle *store.Title
	for i := range titles2 {
		if titles2[i].Name == "早鸟" {
			restoredTitle = &titles2[i]
		}
	}
	if restoredTitle == nil || restoredTitle.Color != "rose" || restoredTitle.Icon != "star" {
		t.Fatalf("restored titles = %+v", titles2)
	}
	badges2, _ := store.ListBadges(ctx, app2.DB())
	badgeByName := map[string]store.Badge{}
	for _, b := range badges2 {
		badgeByName[b.Name] = b
	}
	if len(badges2) != 3 || !badgeByName[store.SystemBadgeName].System {
		t.Fatalf("restored badges = %+v, want 3 incl. system + unused catalog entry", badges2)
	}
	rb := badgeByName["机器人"]
	if rb.Color != "sky" || rb.Icon != "smart_toy" {
		t.Errorf("restored badge 机器人 = %+v", rb)
	}
	if _, ok := badgeByName["冷门徽标"]; !ok {
		t.Errorf("restored badges missing unused 冷门徽标: %+v", badges2)
	}
	if got, _ := store.GetUserByID(ctx, app2.DB(), alice2.ID); !got.TitleID.Valid || got.TitleID.Int64 != restoredTitle.ID ||
		!got.BadgeID.Valid || got.BadgeID.Int64 != rb.ID {
		t.Errorf("restored alice worn = title %+v badge %+v", got.TitleID, got.BadgeID)
	}
	if got := v0250WornBadge(t, app2, owner2User.ID); got != rb.ID {
		t.Errorf("restored owner worn badge = %d, want %d", got, rb.ID)
	}
	if granted, _ := store.ListGrantedTitles(ctx, app2.DB(), alice2.ID); len(granted) != 1 || granted[0].ID != restoredTitle.ID {
		t.Errorf("restored alice granted titles = %+v", granted)
	}
	if granted, _ := store.ListGrantedBadges(ctx, app2.DB(), alice2.ID); len(granted) != 1 || granted[0].ID != rb.ID {
		t.Errorf("restored alice granted badges = %+v", granted)
	}

	// Audit log recorded the import.
	logs2, _ := store.ListAdminLogs(ctx, app2.DB(), 50)
	foundImportLog := false
	for _, l := range logs2 {
		if l.Action == "export.import" && strings.Contains(l.Detail, "恢复 3 条笔记") {
			foundImportLog = true
		}
	}
	if !foundImportLog {
		t.Error("admin_logs missing export.import entry")
	}

	// Re-importing the same archive is idempotent: no duplicate notes/images/grants.
	zipPath := filepath.Join(t.TempDir(), "again.zip")
	if err := os.WriteFile(zipPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	summary, ierr := app2.importExportZip(ctx, zipPath, owner2User)
	if ierr != nil {
		t.Fatalf("re-import: %v", ierr)
	}
	if summary.NotesImported != 0 || summary.NotesSkipped != 3 || summary.ImagesImported != 0 ||
		summary.UsersCreated != 0 || summary.UsersMatched != 2 || summary.TitlesCreated != 0 ||
		summary.BadgesCreated != 0 || summary.AvatarsImported != 0 || summary.GrantsAdded != 0 {
		t.Errorf("re-import summary = %+v, want idempotent skip", summary)
	}
	memosAgain, _ := store.ListAllMemosForExport(ctx, app2.DB())
	imgsAgain, _ := store.ListAllImages(ctx, app2.DB())
	if len(memosAgain) != 3 || len(imgsAgain) != 2 {
		t.Errorf("after re-import notes=%d images=%d, want 3/2", len(memosAgain), len(imgsAgain))
	}
}

// --- 3. v1 (v0.25.0) archive compatibility ---

func TestV0260ImportV1Archive(t *testing.T) {
	imgKey := strings.Repeat("f", 32)
	manifest := exportManifest{
		Format: exportFormatV1, Version: "v0.25.0", GeneratedAt: "2025-12-19T08:00:00Z", IncludesPrivate: true,
		Counts: map[string]int{"notes": 1, "users": 2, "images": 1},
	}
	users := []exportUser{
		{
			ID: 1, Username: "owner", DisplayName: "站长", Role: "owner", Status: "active",
			GrantedTitles: []exportTitle{}, GrantedBadges: []exportBadge{},
		},
		{
			ID: 2, Username: "alice", DisplayName: "爱丽丝", Role: "user", Status: "active",
			CurrentTitle:  &exportTitle{ID: 1, Name: "元老", Color: "amber", Icon: "star"},
			GrantedTitles: []exportTitle{{ID: 1, Name: "元老", Color: "amber", Icon: "star"}},
			CurrentBadge:  &exportBadge{ID: 1, Name: "老用户", Color: "violet"},
			GrantedBadges: []exportBadge{{ID: 1, Name: "老用户", Color: "violet"}},
		},
	}
	notes := []exportNote{{
		ID: 10, Author: exportAuthor{ID: 2, Username: "alice", DisplayName: "爱丽丝"},
		Content: "v1 导出笔记", Visibility: "public", Pinned: false,
		CreatedAt: "2025-12-01T01:02:03Z", UpdatedAt: "2025-12-01T01:02:03Z",
		Tags:      []string{"旧版"},
		Reactions: []exportReaction{{Emoji: "🎉", Count: 2}},
		Images: []exportNoteImage{{
			BaseKey: imgKey, Mime: "image/webp", Width: 80, Height: 60, StorageScope: "public",
			Files: []string{"thumb.webp", "medium.webp", "full.webp"},
		}},
	}}
	raw := v0260RawZip(t, map[string][]byte{
		"manifest.json":                     v0260JSON(t, manifest),
		"users_public.json":                 v0260JSON(t, users),
		"notes.json":                        v0260JSON(t, notes),
		"images/" + imgKey + "/thumb.webp":  []byte("t"),
		"images/" + imgKey + "/medium.webp": []byte("mm"),
		"images/" + imgKey + "/full.webp":   []byte("fff"),
	})

	app, base := m2InstalledApp(t)
	owner, csrf := m4OwnerClient(t, base)
	// Header CSRF path (no _csrf in the multipart body).
	resp, _ := v0260PostImport(t, owner, base, v0260Upload{filename: "old-v1.zip", data: raw, csrfHdr: csrf})
	if code := v0260ImportCode(resp); code != "imported" {
		t.Fatalf("v1 import code = %q, want imported", code)
	}
	ctx := context.Background()
	alice, err := store.GetUserByUsername(ctx, app.DB(), "alice")
	if err != nil {
		t.Fatalf("v1 alice not created: %v", err)
	}
	if alice.Role != "user" || !alice.MustChangePassword {
		t.Errorf("v1 alice = %+v", alice)
	}
	if alice.AvatarKey.Valid {
		t.Errorf("v1 alice should have no avatar key, got %q", alice.AvatarKey.String)
	}
	titles, _ := store.ListTitles(ctx, app.DB())
	if len(titles) != 1 || titles[0].Name != "元老" || titles[0].Color != "amber" || titles[0].Icon != "star" {
		t.Fatalf("v1 derived titles = %+v", titles)
	}
	badges, _ := store.ListBadges(ctx, app.DB())
	var sysBadge *store.Badge
	var derivedBadges []store.Badge
	for i := range badges {
		if badges[i].System {
			sysBadge = &badges[i]
		} else {
			derivedBadges = append(derivedBadges, badges[i])
		}
	}
	if sysBadge == nil || sysBadge.Name != "站长" {
		t.Fatalf("v1 system badge missing = %+v", badges)
	}
	if len(derivedBadges) != 1 || derivedBadges[0].Name != "老用户" || derivedBadges[0].Color != "violet" || derivedBadges[0].Icon != "" {
		t.Fatalf("v1 derived badges = %+v", badges)
	}
	if got, _ := store.GetUserByID(ctx, app.DB(), alice.ID); !got.TitleID.Valid || got.TitleID.Int64 != titles[0].ID ||
		!got.BadgeID.Valid || got.BadgeID.Int64 != derivedBadges[0].ID {
		t.Errorf("v1 alice worn title/badge = %+v/%+v", got.TitleID, got.BadgeID)
	}
	memos, _ := store.ListAllMemosForExport(ctx, app.DB())
	if len(memos) != 1 || memos[0].Username != "alice" || memos[0].Content != "v1 导出笔记" || len(memos[0].Tags) != 1 || memos[0].Tags[0] != "旧版" {
		t.Fatalf("v1 restored notes = %+v", memos)
	}
	rxs, _ := store.ReactionCounts(ctx, app.DB(), memos[0].ID)
	if len(rxs) != 1 || rxs[0].Emoji != "🎉" || rxs[0].Count != 2 {
		t.Errorf("v1 restored reactions = %+v", rxs)
	}
	imgs, _ := store.ListAllImages(ctx, app.DB())
	if len(imgs) != 1 || imgs[0].BaseKey != imgKey || imgs[0].StorageScope != "public" {
		t.Fatalf("v1 restored images = %+v", imgs)
	}
	got, rerr := os.ReadFile(filepath.Join(app.DataDir(), "uploads", imgKey, "full.webp"))
	if rerr != nil || string(got) != "fff" {
		t.Errorf("v1 restored image file = %q err=%v", got, rerr)
	}
}

// --- 4. invalid archives rejected without side effects + skipped-entry summary ---

func TestV0260ImportRejectsBadArchivesAndWarns(t *testing.T) {
	app, base := m2InstalledApp(t)
	ctx := context.Background()
	owner, csrf := m4OwnerClient(t, base)

	validManifest := exportManifest{Format: exportFormatV2, Version: "test"}
	validNotes := []exportNote{}
	validUsers := []exportUser{}

	cases := []struct {
		name string
		raw  []byte
		want string
	}{
		{"not a zip", []byte("this is not a zip archive"), "import_invalid"},
		{"empty archive entries", v0260RawZip(t, map[string][]byte{}), "import_invalid"},
		{"missing manifest", v0260RawZip(t, map[string][]byte{
			"notes.json": v0260JSON(t, validNotes), "users_public.json": v0260JSON(t, validUsers),
		}), "import_invalid"},
		{"unsupported format", v0260RawZip(t, map[string][]byte{
			"manifest.json":     v0260JSON(t, exportManifest{Format: "jotty-export-v9"}),
			"notes.json":        v0260JSON(t, validNotes),
			"users_public.json": v0260JSON(t, validUsers),
		}), "import_invalid"},
		{"bad json", v0260RawZip(t, map[string][]byte{
			"manifest.json":     v0260JSON(t, validManifest),
			"notes.json":        []byte("{not json"),
			"users_public.json": v0260JSON(t, validUsers),
		}), "import_invalid"},
		{"path traversal", v0260RawZip(t, map[string][]byte{
			"manifest.json":     v0260JSON(t, validManifest),
			"notes.json":        v0260JSON(t, validNotes),
			"users_public.json": v0260JSON(t, validUsers),
			"../evil.txt":       []byte("evil"),
			"images/" + strings.Repeat("a", 32) + "/x.webp": []byte("x"),
		}), "import_invalid"},
		{"absolute path", v0260RawZip(t, map[string][]byte{
			"manifest.json":     v0260JSON(t, validManifest),
			"notes.json":        v0260JSON(t, validNotes),
			"users_public.json": v0260JSON(t, validUsers),
			"/etc/passwd":       []byte("evil"),
		}), "import_invalid"},
		{"backslash path", v0260RawZip(t, map[string][]byte{
			"manifest.json":     v0260JSON(t, validManifest),
			"notes.json":        v0260JSON(t, validNotes),
			"users_public.json": v0260JSON(t, validUsers),
			`images\..\evil`:    []byte("evil"),
		}), "import_invalid"},
		{"invalid media key", v0260RawZip(t, map[string][]byte{
			"manifest.json":              v0260JSON(t, validManifest),
			"notes.json":                 v0260JSON(t, validNotes),
			"users_public.json":          v0260JSON(t, validUsers),
			"images/not-a-key/full.webp": []byte("x"),
		}), "import_invalid"},
	}
	for _, tc := range cases {
		resp, _ := v0260PostImport(t, owner, base, v0260Upload{filename: tc.name + ".zip", data: tc.raw, csrfBody: csrf})
		if code := v0260ImportCode(resp); code != tc.want {
			t.Errorf("%s: code = %q, want %q", tc.name, code, tc.want)
		}
	}
	if memos, _ := store.ListAllMemosForExport(ctx, app.DB()); len(memos) != 0 {
		t.Fatalf("rejected archives created %d notes", len(memos))
	}
	if users, _ := store.ListUsers(ctx, app.DB()); len(users) != 1 {
		t.Fatalf("rejected archives created users: %d", len(users))
	}
	// No stray files written outside the data dirs.
	if _, err := os.Stat(filepath.Join(filepath.Dir(app.DataDir()), "evil.txt")); err == nil {
		t.Error("traversal entry wrote ../evil.txt")
	}

	// Valid archive with skipped entries produces warnings and still imports good notes.
	goodUser := []exportUser{{Username: "alice", DisplayName: "爱丽丝"}}
	goodNotes := []exportNote{
		{
			Author: exportAuthor{Username: "alice"}, Content: "保留的笔记", Visibility: "public",
			CreatedAt: "2025-05-01T00:00:00Z", UpdatedAt: "2025-05-01T00:00:00Z",
			Reactions: []exportReaction{{Emoji: "🚀", Count: 1}, {Emoji: "unknown", Count: 5}, {Emoji: "🔥", Count: 0}},
			Images:    []exportNoteImage{{BaseKey: strings.Repeat("9", 32), Mime: "image/webp", Width: 1, Height: 1}},
		},
		{Author: exportAuthor{Username: "alice"}, Content: "   ", Visibility: "public"},
		{Author: exportAuthor{Username: "ghost"}, Content: "无人认领", Visibility: "public"},
		{Author: exportAuthor{Username: "alice"}, Content: "非法可见性", Visibility: "secret"},
	}
	warnZip := v0260RawZip(t, map[string][]byte{
		"manifest.json":     v0260JSON(t, validManifest),
		"notes.json":        v0260JSON(t, goodNotes),
		"users_public.json": v0260JSON(t, goodUser),
	})
	resp, _ := v0260PostImport(t, owner, base, v0260Upload{filename: "warn.zip", data: warnZip, csrfBody: csrf})
	if code := v0260ImportCode(resp); code != "imported" {
		t.Fatalf("warn archive code = %q, want imported", code)
	}
	_, page := getPage(t, owner, base+"/admin/export?ok=imported")
	m5Want(t, "warning summary", page,
		"导入 <strong>1</strong> 条，跳过重复或无效 <strong>3</strong> 条",
		"以下条目被跳过或忽略",
		"第 2 条笔记内容为空",
		"第 3 条笔记的作者 @ghost 不在导出包成员中",
		"第 4 条笔记的可见范围无效",
		"图片文件不完整",
		"恢复表情反应 <strong>1</strong> 条")
	memos, _ := store.ListAllMemosForExport(ctx, app.DB())
	if len(memos) != 1 || memos[0].Content != "保留的笔记" {
		t.Fatalf("warn archive notes = %+v", memos)
	}
	rxs, _ := store.ReactionCounts(ctx, app.DB(), memos[0].ID)
	if len(rxs) != 1 || rxs[0].Emoji != "🚀" || rxs[0].Count != 1 {
		t.Errorf("warn archive reactions = %+v, want only whitelisted 🚀:1", rxs)
	}
}

// --- 5. static guards for page copy ---

func TestV0260StaticGuards(t *testing.T) {
	exp := readTemplate(t, "admin_export.html")
	m5Want(t, "admin_export.html", exp,
		`data-import-form`, `enctype="multipart/form-data"`, `action="/admin/import"`,
		`data-import-file`, `data-import-ack`, `data-import-open`, `id="import-confirm-dialog"`,
		"导入恢复", "jotty-export-v2", "titles.json", "badges.json", `data-export-form`)
	m5NotWant(t, "admin_export.html", exp, "M1 里程碑")

	members := readTemplate(t, "admin_members.html")
	m5NotWant(t, "admin_members.html", members, "不可修改站长自身")
	m5Want(t, "admin_members.html", members, "管理徽标", "管理头衔", `data-badge-system="{{if .System}}1{{else}}0{{end}}"`)
	card := readTemplate(t, "partials/member_card.html")
	m5NotWant(t, "member_card.html", card, "不可修改站长自身")
	m5Want(t, "member_card.html", card, "管理徽标", "管理头衔")

	settings := readTemplate(t, "settings.html")
	m5Want(t, "settings.html", settings, "不显示徽标", `data-badge-id="0"`, "系统内置的「站长」徽标")
	m5NotWant(t, "settings.html", settings, "data-owner-mark-toggle", "owner-mark-pref")
}
