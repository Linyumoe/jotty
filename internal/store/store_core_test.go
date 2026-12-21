package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestUserProfileAndPasswordOperations(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bob := mustUser(t, ctx, sqlDB, "bob")

	if !owner.IsOwner() || alice.IsOwner() {
		t.Errorf("IsOwner: owner=%v alice=%v, want true/false", owner.IsOwner(), alice.IsOwner())
	}
	if got := alice.EffectiveDisplayName(); got != "ALICE" {
		t.Errorf("EffectiveDisplayName = %q, want ALICE", got)
	}
	if err := UpdateDisplayName(ctx, sqlDB, alice.ID, "Alice W"); err != nil {
		t.Fatalf("UpdateDisplayName: %v", err)
	}
	if u, err := GetUserByUsername(ctx, sqlDB, "ALICE"); err != nil || u.DisplayName != "Alice W" {
		t.Errorf("GetUserByUsername(ALICE) = (%+v, %v), want Alice W", u, err)
	}
	if _, err := GetUserByUsername(ctx, sqlDB, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetUserByUsername(ghost) = %v, want ErrNotFound", err)
	}
	if err := UpdateDisplayName(ctx, sqlDB, alice.ID, "  "); err != nil {
		t.Fatalf("clear display name: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.EffectiveDisplayName() != "alice" {
		t.Errorf("EffectiveDisplayName fallback = (%q, %v), want alice", u.EffectiveDisplayName(), err)
	}
	if got, err := GetOwner(ctx, sqlDB); err != nil || got.ID != owner.ID {
		t.Errorf("GetOwner = (%+v, %v), want owner %d", got, err, owner.ID)
	}
	if err := UpdateUsername(ctx, sqlDB, alice.ID, "alice2"); err != nil {
		t.Fatalf("UpdateUsername: %v", err)
	}
	if err := UpdateUsername(ctx, sqlDB, bob.ID, "ALICE2"); !errors.Is(err, ErrUsernameTaken) {
		t.Errorf("UpdateUsername duplicate = %v, want ErrUsernameTaken", err)
	}

	// Password helpers inside a transaction.
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if err := UpdatePassword(ctx, tx, alice.ID, "hash-tmp", false); err != nil {
		_ = tx.Rollback()
		t.Fatalf("UpdatePassword(flag): %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.PasswordHash != "hash-tmp" || !u.MustChangePassword {
		t.Errorf("after UpdatePassword(flag): hash=%q mustChange=%v err=%v", u.PasswordHash, u.MustChangePassword, err)
	}
	tx, err = sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if err := UpdatePassword(ctx, tx, alice.ID, "hash-clear", true); err != nil {
		_ = tx.Rollback()
		t.Fatalf("UpdatePassword(clear): %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.PasswordHash != "hash-clear" || u.MustChangePassword {
		t.Errorf("after UpdatePassword(clear): hash=%q mustChange=%v err=%v", u.PasswordHash, u.MustChangePassword, err)
	}

	// SetPasswordAndRevoke keeps only the listed token hash when given.
	now := time.Now()
	for _, h := range []string{"alice-keep", "alice-drop"} {
		if err := CreateSession(ctx, sqlDB, alice.ID, h, now.Add(time.Hour)); err != nil {
			t.Fatalf("CreateSession(%s): %v", h, err)
		}
	}
	if err := CreateSession(ctx, sqlDB, bob.ID, "bob-sess", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession(bob): %v", err)
	}
	if err := SetPasswordAndRevoke(ctx, sqlDB, alice.ID, "hash-2", true, "alice-keep"); err != nil {
		t.Fatalf("SetPasswordAndRevoke(keep): %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "alice-keep", now); err != nil {
		t.Errorf("kept session rejected: %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "alice-drop", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("dropped session still valid: %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "bob-sess", now); err != nil {
		t.Errorf("bob session affected: %v", err)
	}
	if err := SetPasswordAndRevoke(ctx, sqlDB, alice.ID, "hash-3", false, ""); err != nil {
		t.Fatalf("SetPasswordAndRevoke(all): %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "alice-keep", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("session survived revoke-all: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || !u.MustChangePassword {
		t.Errorf("must_change_password = %v (%v), want true", u.MustChangePassword, err)
	}
	if err := UpdatePasswordHashDirect(ctx, sqlDB, alice.ID, "hash-direct"); err != nil {
		t.Errorf("UpdatePasswordHashDirect: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.PasswordHash != "hash-direct" {
		t.Errorf("hash after direct update = %q (%v), want hash-direct", u.PasswordHash, err)
	}
	if err := TouchLogin(ctx, sqlDB, alice.ID); err != nil {
		t.Errorf("TouchLogin: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || !u.LastLoginAt.Valid {
		t.Errorf("LastLoginAt not recorded: %+v (%v)", u.LastLoginAt, err)
	}

	// RevokeAllSessions only touches the target user.
	if err := CreateSession(ctx, sqlDB, alice.ID, "alice-4", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession(alice-4): %v", err)
	}
	if err := RevokeAllSessions(ctx, sqlDB, alice.ID); err != nil {
		t.Fatalf("RevokeAllSessions: %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "alice-4", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("alice-4 survived RevokeAllSessions: %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "bob-sess", now); err != nil {
		t.Errorf("bob session affected by RevokeAllSessions: %v", err)
	}

	// AdminResetPassword: flags must-change, revokes sessions, protects owner.
	if err := CreateSession(ctx, sqlDB, alice.ID, "alice-5", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession(alice-5): %v", err)
	}
	if name, err := AdminResetPassword(ctx, sqlDB, alice.ID, "hash-reset"); err != nil || name != "alice2" {
		t.Fatalf("AdminResetPassword = (%q, %v), want alice2", name, err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "alice-5", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("session survived AdminResetPassword: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.PasswordHash != "hash-reset" || !u.MustChangePassword {
		t.Errorf("after AdminResetPassword: hash=%q mustChange=%v err=%v", u.PasswordHash, u.MustChangePassword, err)
	}
	if _, err := AdminResetPassword(ctx, sqlDB, owner.ID, "x"); !errors.Is(err, ErrProtectedTarget) {
		t.Errorf("AdminResetPassword(owner) = %v, want ErrProtectedTarget", err)
	}
	if _, err := AdminResetPassword(ctx, sqlDB, 999999, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("AdminResetPassword(missing) = %v, want ErrNotFound", err)
	}

	if err := FormatErr("op", nil); err != nil {
		t.Errorf("FormatErr(nil) = %v, want nil", err)
	}
	sentinel := errors.New("boom")
	if err := FormatErr("op", sentinel); !errors.Is(err, sentinel) || !strings.HasPrefix(err.Error(), "op: ") {
		t.Errorf("FormatErr = %v, want wrapped boom with op prefix", err)
	}
}

func TestGetOwnerWithoutOwner(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	if _, err := GetOwner(ctx, sqlDB); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetOwner on fresh db = %v, want ErrNotFound", err)
	}
}

func TestMemoUpdateDeleteAndLists(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bob := mustUser(t, ctx, sqlDB, "bob")

	alicePublic := mustMemo(t, ctx, sqlDB, alice.ID, "alice public", "public", nil)
	alicePrivate := mustMemo(t, ctx, sqlDB, alice.ID, "alice private", "private", nil)
	bobPublic := mustMemo(t, ctx, sqlDB, bob.ID, "bob public", "public", nil)
	bobPrivate := mustMemo(t, ctx, sqlDB, bob.ID, "bob private", "private", nil)
	trashed := mustMemo(t, ctx, sqlDB, alice.ID, "trashed", "public", nil)
	if err := SoftDeleteMemo(ctx, sqlDB, trashed, alice.ID, false); err != nil {
		t.Fatalf("SoftDeleteMemo: %v", err)
	}

	if err := UpdateMemo(ctx, sqlDB, alicePublic, alice.ID, "x", "bogus", nil); err == nil {
		t.Error("UpdateMemo accepted invalid visibility")
	}
	if err := UpdateMemo(ctx, sqlDB, alicePublic, bob.ID, "hijack", "public", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateMemo by non-author = %v, want ErrNotFound", err)
	}
	if err := UpdateMemo(ctx, sqlDB, alicePublic, alice.ID, "alice edited #Go", "login", []string{"Go"}); err != nil {
		t.Fatalf("UpdateMemo: %v", err)
	}
	if m, err := GetMemoByID(ctx, sqlDB, alicePublic); err != nil || m.Content != "alice edited" || m.Visibility != "login" || len(m.Tags) != 1 || m.Tags[0] != "Go" {
		t.Errorf("memo after UpdateMemo = (%+v, %v), want cleaned content, login visibility, tag Go", m, err)
	}
	if err := DeleteMemo(ctx, sqlDB, alicePublic, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteMemo by non-author = %v, want ErrNotFound", err)
	}
	if err := DeleteMemo(ctx, sqlDB, alicePublic, alice.ID); err != nil {
		t.Fatalf("DeleteMemo: %v", err)
	}
	if err := DeleteMemo(ctx, sqlDB, alicePublic, alice.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteMemo = %v, want ErrNotFound", err)
	}

	if err := DeleteMemoAsOwner(ctx, sqlDB, bobPrivate, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteMemoAsOwner(bob private) = %v, want ErrNotFound", err)
	}
	if err := DeleteMemoAsOwner(ctx, sqlDB, bobPublic, owner.ID); err != nil {
		t.Errorf("DeleteMemoAsOwner(bob public): %v", err)
	}
	if err := DeleteMemoAsOwner(ctx, sqlDB, 999999, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteMemoAsOwner(missing) = %v, want ErrNotFound", err)
	}

	if author, err := MemoAuthorByID(ctx, sqlDB, alicePrivate); err != nil || author != "alice" {
		t.Errorf("MemoAuthorByID = (%q, %v), want alice", author, err)
	}
	if _, err := MemoAuthorByID(ctx, sqlDB, 999999); !errors.Is(err, ErrNotFound) {
		t.Errorf("MemoAuthorByID(missing) = %v, want ErrNotFound", err)
	}

	// Only the two private notes remain; the owner cannot see other users' private notes.
	if none, err := ListAllMemos(ctx, sqlDB, MemoFilter{ViewerID: owner.ID}); err != nil || len(none) != 0 {
		t.Errorf("ListAllMemos(owner) = (%d, %v), want 0", len(none), err)
	}
	own, err := ListAllMemos(ctx, sqlDB, MemoFilter{ViewerID: alice.ID})
	if err != nil || len(own) != 1 || own[0].ID != alicePrivate {
		t.Errorf("ListAllMemos(alice) = (%+v, %v), want only memo %d", own, err, alicePrivate)
	}
	allPrivate, err := ListAllMemos(ctx, sqlDB, MemoFilter{ViewerID: bob.ID, Visibility: "private"})
	if err != nil || len(allPrivate) != 1 || allPrivate[0].ID != bobPrivate {
		t.Errorf("ListAllMemos(bob, private) = (%+v, %v), want only memo %d", allPrivate, err, bobPrivate)
	}

	exported, err := ListAllMemosForExport(ctx, sqlDB)
	if err != nil {
		t.Fatalf("ListAllMemosForExport: %v", err)
	}
	ids := memoIDSet(exported)
	if len(exported) != 2 || !ids[alicePrivate] || !ids[bobPrivate] || ids[bobPublic] || ids[trashed] {
		t.Errorf("ListAllMemosForExport = %v, want live memos [%d %d] without deleted %d or trashed %d", ids, alicePrivate, bobPrivate, bobPublic, trashed)
	}
}

func TestImageScopeAndQuotaHelpers(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bob := mustUser(t, ctx, sqlDB, "bob")
	memoID := mustMemo(t, ctx, sqlDB, alice.ID, "with image", "public", nil)
	bound := sql.NullInt64{Int64: memoID, Valid: true}

	if err := InsertImage(ctx, sqlDB, alice.ID, bound, "public", "k1", "image/png", 10, 10, "#000000", 10, 20, 30); err != nil {
		t.Fatalf("InsertImage(k1): %v", err)
	}
	if err := InsertImage(ctx, sqlDB, alice.ID, sql.NullInt64{}, "public", "p1", "image/png", 1, 1, "#000000", 1, 1, 1); err != nil {
		t.Fatalf("InsertImage(p1): %v", err)
	}
	im, err := GetImageByKey(ctx, sqlDB, "k1")
	if err != nil || im.QuotaBytes() != 60 || im.MemoID.Int64 != memoID {
		t.Fatalf("GetImageByKey(k1) = (%+v, %v), want 60 quota bytes", im, err)
	}
	if _, err := GetImageByKey(ctx, sqlDB, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetImageByKey(missing) = %v, want ErrNotFound", err)
	}
	allImages, err := ListAllImages(ctx, sqlDB)
	if err != nil || len(allImages) != 2 {
		t.Errorf("ListAllImages = (%d, %v), want 2", len(allImages), err)
	}

	if err := UpdateImageScope(ctx, sqlDB, memoID, true); err != nil {
		t.Fatalf("UpdateImageScope: %v", err)
	}
	if im, err := GetImageByKey(ctx, sqlDB, "k1"); err != nil || im.StorageScope != "private" {
		t.Errorf("scope after UpdateImageScope = (%q, %v), want private", im.StorageScope, err)
	}

	if err := UpdateMemoWithScope(ctx, sqlDB, memoID, alice.ID, "x", "bogus", nil, true); err == nil {
		t.Error("UpdateMemoWithScope accepted invalid visibility")
	}
	if err := UpdateMemoWithScope(ctx, sqlDB, memoID, bob.ID, "x", "public", nil, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateMemoWithScope by non-author = %v, want ErrNotFound", err)
	}
	if err := UpdateMemoWithScope(ctx, sqlDB, memoID, alice.ID, "moved", "public", nil, false); err != nil {
		t.Fatalf("UpdateMemoWithScope: %v", err)
	}
	if im, err := GetImageByKey(ctx, sqlDB, "k1"); err != nil || im.StorageScope != "public" {
		t.Errorf("scope after UpdateMemoWithScope = (%q, %v), want public", im.StorageScope, err)
	}

	if err := DeleteImage(ctx, sqlDB, "k1", bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteImage by non-owner = %v, want ErrNotFound", err)
	}
	if err := DeleteImage(ctx, sqlDB, "k1", alice.ID); err != nil {
		t.Fatalf("DeleteImage: %v", err)
	}
	if _, err := GetImageByKey(ctx, sqlDB, "k1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("image survived DeleteImage: %v", err)
	}
	if err := DeleteImageByKey(ctx, sqlDB, "p1"); err != nil {
		t.Errorf("DeleteImageByKey: %v", err)
	}
	if _, err := GetImageByKey(ctx, sqlDB, "p1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("pending image survived DeleteImageByKey: %v", err)
	}
}

func TestCatalogStatsGrantsAndUsers(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bob := mustUser(t, ctx, sqlDB, "bob")

	titleA, err := CreateTitle(ctx, sqlDB, "作者", "primary", "star")
	if err != nil {
		t.Fatalf("CreateTitle(作者): %v", err)
	}
	titleB, err := CreateTitle(ctx, sqlDB, "编辑", "sky", "")
	if err != nil {
		t.Fatalf("CreateTitle(编辑): %v", err)
	}
	if _, err := GrantTitleToAllUsers(ctx, sqlDB, 999999, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GrantTitleToAllUsers(missing) = %v, want ErrNotFound", err)
	}
	if n, err := GrantTitleToAllUsers(ctx, sqlDB, titleA, owner.ID); err != nil || n != 3 {
		t.Errorf("GrantTitleToAllUsers = (%d, %v), want 3", n, err)
	}
	if n, err := GrantTitleToAllUsers(ctx, sqlDB, titleA, 0); err != nil || n != 0 {
		t.Errorf("second GrantTitleToAllUsers = (%d, %v), want 0", n, err)
	}
	if err := SetUserWornTitle(ctx, sqlDB, alice.ID, titleA); err != nil {
		t.Fatalf("SetUserWornTitle: %v", err)
	}
	stats, err := ListTitlesWithStats(ctx, sqlDB)
	if err != nil || len(stats) != 2 {
		t.Fatalf("ListTitlesWithStats = (%d, %v), want 2", len(stats), err)
	}
	if stats[0].ID != titleA || stats[0].Holders != 3 || stats[0].Wearing != 1 {
		t.Errorf("title stats[0] = %+v, want holders 3 wearing 1", stats[0])
	}
	if stats[1].Holders != 0 || stats[1].Wearing != 0 {
		t.Errorf("title stats[1] = %+v, want zero counters", stats[1])
	}
	if err := SetUserWornTitle(ctx, sqlDB, alice.ID, 0); err != nil {
		t.Errorf("clear worn title: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.TitleID.Valid {
		t.Errorf("worn title not cleared: %+v (%v)", u.TitleID, err)
	}
	if err := SetUserWornTitle(ctx, sqlDB, 999999, titleA); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetUserWornTitle(missing user) = %v, want ErrNotFound", err)
	}

	if err := SaveUserTitles(ctx, sqlDB, 999999, []int64{titleA}, 0, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("SaveUserTitles(missing user) = %v, want ErrNotFound", err)
	}
	if err := SaveUserTitles(ctx, sqlDB, alice.ID, []int64{titleA, 999999}, 0, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("SaveUserTitles(missing title) = %v, want ErrNotFound", err)
	}
	if err := SaveUserTitles(ctx, sqlDB, alice.ID, []int64{titleA, titleB, titleA, 0, -1}, titleA, owner.ID); err != nil {
		t.Fatalf("SaveUserTitles: %v", err)
	}
	granted, err := ListGrantedTitles(ctx, sqlDB, alice.ID)
	if err != nil || len(granted) != 2 || granted[0].ID != titleA || granted[1].ID != titleB {
		t.Errorf("ListGrantedTitles = (%+v, %v), want 作者 + 编辑", granted, err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || !u.TitleID.Valid || u.TitleID.Int64 != titleA {
		t.Errorf("worn title = %+v (%v), want %d", u.TitleID, err, titleA)
	}
	// Wearing a title outside the granted set is cleared automatically.
	if err := SaveUserTitles(ctx, sqlDB, alice.ID, []int64{titleB}, titleA, owner.ID); err != nil {
		t.Fatalf("SaveUserTitles(wear ungranted): %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.TitleID.Valid {
		t.Errorf("worn title outside granted set not cleared: %+v (%v)", u.TitleID, err)
	}

	if _, err := GetTitleByID(ctx, sqlDB, 999999); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetTitleByID(missing) = %v, want ErrNotFound", err)
	}
	if _, err := GetBadgeByID(ctx, sqlDB, 999999); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetBadgeByID(missing) = %v, want ErrNotFound", err)
	}
	badges, err := ListBadges(ctx, sqlDB)
	if err != nil {
		t.Fatalf("ListBadges: %v", err)
	}
	var sysID int64
	for _, b := range badges {
		if b.System {
			sysID = b.ID
		}
	}
	if sysID == 0 {
		t.Fatal("system badge not seeded")
	}
	if b, err := GetBadgeByID(ctx, sqlDB, sysID); err != nil || !b.System {
		t.Errorf("GetBadgeByID(system) = (%+v, %v), want System=true", b, err)
	}
	badgeID, err := CreateBadge(ctx, sqlDB, "机器人", "sky", "smart_toy")
	if err != nil {
		t.Fatalf("CreateBadge: %v", err)
	}
	if n, err := GrantBadgeToAllUsers(ctx, sqlDB, badgeID, owner.ID); err != nil || n != 3 {
		t.Errorf("GrantBadgeToAllUsers = (%d, %v), want 3", n, err)
	}
	if err := SetUserWornBadge(ctx, sqlDB, bob.ID, badgeID); err != nil {
		t.Fatalf("SetUserWornBadge: %v", err)
	}
	bstats, err := ListBadgesWithStats(ctx, sqlDB)
	if err != nil {
		t.Fatalf("ListBadgesWithStats: %v", err)
	}
	found := false
	for _, bs := range bstats {
		if bs.ID == badgeID {
			found = true
			if bs.Holders != 3 || bs.Wearing != 1 {
				t.Errorf("badge stats = holders %d wearing %d, want 3/1", bs.Holders, bs.Wearing)
			}
		}
	}
	if !found {
		t.Error("created badge missing from ListBadgesWithStats")
	}

	users, err := ListUsers(ctx, sqlDB)
	if err != nil || len(users) != 3 {
		t.Fatalf("ListUsers = (%d, %v), want 3", len(users), err)
	}
	if users[0].ID != owner.ID || users[1].ID != alice.ID || users[2].ID != bob.ID {
		t.Errorf("ListUsers order = [%d %d %d], want creation order", users[0].ID, users[1].ID, users[2].ID)
	}

	cards, err := ListTopicCards(ctx, sqlDB)
	if err != nil || cards == nil || len(cards) != 0 {
		t.Errorf("ListTopicCards(empty) = (%v, %v), want empty non-nil slice", cards, err)
	}
	c1, err := AddTopicCard(ctx, sqlDB, "第一张")
	if err != nil {
		t.Fatalf("AddTopicCard #1: %v", err)
	}
	c2, err := AddTopicCard(ctx, sqlDB, "第二张")
	if err != nil {
		t.Fatalf("AddTopicCard #2: %v", err)
	}
	cards, err = ListTopicCards(ctx, sqlDB)
	if err != nil || len(cards) != 2 || cards[0].ID != c1 || cards[1].ID != c2 || cards[0].Content != "第一张" {
		t.Errorf("ListTopicCards = (%+v, %v), want cards %d then %d", cards, err, c1, c2)
	}
}

func TestApplyImportRoundTrip(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")

	if _, err := ApplyImport(ctx, sqlDB, owner.ID, nil, ImportHooks{}); err == nil {
		t.Error("ApplyImport(nil plan) succeeded")
	}
	if _, err := ApplyImport(ctx, sqlDB, owner.ID, &ImportPlan{}, ImportHooks{}); err == nil {
		t.Error("ApplyImport without password hash succeeded")
	}

	existingTitle, err := CreateTitle(ctx, sqlDB, "作者", "primary", "star")
	if err != nil {
		t.Fatalf("CreateTitle: %v", err)
	}
	existingBadge, err := CreateBadge(ctx, sqlDB, "机器人", "sky", "smart_toy")
	if err != nil {
		t.Fatalf("CreateBadge: %v", err)
	}

	var avatarCalls []string
	var imageCalls []string
	hooks := ImportHooks{
		CopyAvatar: func(key string) error {
			avatarCalls = append(avatarCalls, key)
			return nil
		},
		CopyImage: func(scope, baseKey, mime string) (int64, int64, int64, error) {
			imageCalls = append(imageCalls, scope+":"+baseKey+":"+mime)
			return 100, 50, 20, nil
		},
	}
	plan := &ImportPlan{
		PasswordHash: "hash-import",
		Titles: []ImportCatalog{
			{Name: "作者", Color: "rose", Icon: "star"},
			{Name: "新人", Color: "not-a-color", Icon: "edit"},
		},
		Badges: []ImportCatalog{
			{Name: SystemBadgeName, Color: storeColorForTest(), Icon: "star", System: true},
			{Name: "机器人", Color: "sky", Icon: "smart_toy"},
			{Name: "新徽标", Color: "bogus", Icon: "star"},
		},
		Users: []ImportUser{
			{
				Username: "alice", DisplayName: "Alice",
				GrantedTitles: []string{"作者", "新人"}, WornTitle: "作者",
				GrantedBadges: []string{"机器人", "新徽标", SystemBadgeName}, WornBadge: "机器人",
				AvatarKey: "av1",
			},
			{
				Username: "carol", DisplayName: "Carol", Status: "disabled", CreatedAt: "2026-01-01T00:00:00Z",
				GrantedTitles: []string{"新人"}, WornTitle: "新人",
				GrantedBadges: []string{SystemBadgeName}, WornBadge: SystemBadgeName,
				AvatarKey: "av1",
			},
			{Username: "ALICE", DisplayName: "Duplicate"},
		},
		Notes: []ImportNote{
			{
				Author: "alice", Content: "hello", Visibility: "public", Tags: []string{"Go"}, Pinned: true,
				CreatedAt: "2026-02-01T00:00:00Z", UpdatedAt: "2026-02-01T00:00:00Z",
				Reactions: []ImportReaction{{Emoji: "👍", Count: 2}, {Emoji: "", Count: 5}, {Emoji: "🎉", Count: 0}},
				Images:    []ImportImage{{BaseKey: "img1", Mime: "image/png", Width: 100, Height: 50}},
			},
			{Author: "alice", Content: "hello", Visibility: "public", CreatedAt: "2026-02-01T00:00:00Z"},
			{Author: "nobody", Content: "orphan", Visibility: "public"},
			{Author: "alice", Content: "bad visibility", Visibility: "secret"},
			{
				Author: "alice", Content: "with img", Visibility: "private", CreatedAt: "2026-02-02T00:00:00Z",
				Images: []ImportImage{
					{BaseKey: "img1", Mime: "image/png"},
					{BaseKey: "img2", Mime: "image/gif", Width: -5, Height: 200000},
				},
			},
		},
	}
	res, err := ApplyImport(ctx, sqlDB, owner.ID, plan, hooks)
	if err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	if res.UsersMatched != 1 || len(res.UsersCreated) != 1 || res.UsersCreated[0] != "carol" {
		t.Errorf("users = matched %d created %v, want 1 matched + carol", res.UsersMatched, res.UsersCreated)
	}
	if res.TitlesCreated != 1 || res.BadgesCreated != 1 {
		t.Errorf("catalogs = titles %d badges %d, want 1/1", res.TitlesCreated, res.BadgesCreated)
	}
	if res.GrantsAdded != 5 {
		t.Errorf("GrantsAdded = %d, want 5", res.GrantsAdded)
	}
	// Dedupe is against notes already in the database, so same-batch duplicates still import.
	if res.NotesImported != 3 || res.NotesSkipped != 2 {
		t.Errorf("notes = imported %d skipped %d, want 3/2", res.NotesImported, res.NotesSkipped)
	}
	if res.ReactionsImported != 2 || res.ImagesImported != 2 || res.ImagesSkipped != 1 {
		t.Errorf("reactions %d images %d/%d, want 2 imported, 2 imported + 1 skipped", res.ReactionsImported, res.ImagesImported, res.ImagesSkipped)
	}
	if res.AvatarsImported != 2 {
		t.Errorf("AvatarsImported = %d, want 2", res.AvatarsImported)
	}
	if len(avatarCalls) != 1 || avatarCalls[0] != "av1" {
		t.Errorf("CopyAvatar calls = %v, want one av1 copy", avatarCalls)
	}
	if len(imageCalls) != 2 || imageCalls[0] != "public:img1:image/png" || imageCalls[1] != "private:img2:image/gif" {
		t.Errorf("CopyImage calls = %v, want public img1 then private img2", imageCalls)
	}
	if len(res.Warnings) != 3 {
		t.Errorf("Warnings = %d (%v), want 3", len(res.Warnings), res.Warnings)
	}

	// Existing member matched: avatar attached, titles/badges granted, worn restored.
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || u.AvatarKey.String != "av1" || !u.TitleID.Valid || u.TitleID.Int64 != existingTitle {
		t.Errorf("alice after import = avatar %+v title %+v (%v)", u.AvatarKey, u.TitleID, err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || !u.BadgeID.Valid || u.BadgeID.Int64 != existingBadge {
		t.Errorf("alice worn badge = %+v (%v), want %d", u.BadgeID, err, existingBadge)
	}
	if titles, err := ListGrantedTitles(ctx, sqlDB, alice.ID); err != nil || len(titles) != 2 {
		t.Errorf("alice granted titles = (%+v, %v), want 2", titles, err)
	}
	// New member created disabled with must_change_password and no system badge.
	carol, err := GetUserByUsername(ctx, sqlDB, "carol")
	if err != nil {
		t.Fatalf("GetUserByUsername(carol): %v", err)
	}
	if carol.Status != "disabled" || !carol.MustChangePassword || carol.PasswordHash != "hash-import" {
		t.Errorf("carol = status %q mustChange %v, want disabled/must-change", carol.Status, carol.MustChangePassword)
	}
	if carol.CreatedAt != "2026-01-01T00:00:00Z" {
		t.Errorf("carol CreatedAt = %q, want preserved timestamp", carol.CreatedAt)
	}
	if carol.BadgeID.Valid || carol.TitleID.Int64 != titleIDByName(t, ctx, sqlDB, "新人") {
		t.Errorf("carol worn = title %+v badge %+v, want 新人 and no system badge", carol.TitleID, carol.BadgeID)
	}
	// System badge is never granted to non-owners.
	if badges, err := ListGrantedBadges(ctx, sqlDB, carol.ID); err != nil || len(badges) != 0 {
		t.Errorf("carol granted badges = (%+v, %v), want none", badges, err)
	}
	// Imported notes keep their pinned flag and image rows as planned.
	var pinned int
	var dims struct {
		w, h int
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT pinned FROM memos WHERE content = ?`, "hello").Scan(&pinned); err != nil || pinned != 1 {
		t.Errorf("imported note pinned = %d (%v), want 1", pinned, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT width, height FROM memo_images WHERE base_key = ?`, "img2").Scan(&dims.w, &dims.h); err != nil || dims.w != -5 || dims.h != 200000 {
		t.Errorf("img2 dims = (%d, %d, %v), want plan values -5/200000 (clamping belongs to the server plan)", dims.w, dims.h, err)
	}
	// Guest filter counts only the two public copies of "hello"; "with img" is private.
	if n, err := CountMemos(ctx, sqlDB, MemoFilter{}); err != nil || n != 2 {
		t.Errorf("CountMemos(guest) after import = (%d, %v), want 2", n, err)
	}

	// Second import of the same notes is idempotent (all skipped as duplicates).
	plan2 := &ImportPlan{
		PasswordHash: "hash-import",
		Users:        []ImportUser{{Username: "alice"}},
		Notes: []ImportNote{
			{Author: "alice", Content: "hello", Visibility: "public", CreatedAt: "2026-02-01T00:00:00Z"},
			{Author: "alice", Content: "with img", Visibility: "private", CreatedAt: "2026-02-02T00:00:00Z"},
		},
	}
	res2, err := ApplyImport(ctx, sqlDB, owner.ID, plan2, ImportHooks{})
	if err != nil {
		t.Fatalf("ApplyImport second run: %v", err)
	}
	if res2.NotesImported != 0 || res2.NotesSkipped != 2 {
		t.Errorf("second import notes = imported %d skipped %d, want 0/2", res2.NotesImported, res2.NotesSkipped)
	}

	// Without hooks, images are skipped instead of failing.
	plan3 := &ImportPlan{
		PasswordHash: "hash-import",
		Users:        []ImportUser{{Username: "alice"}},
		Notes: []ImportNote{{
			Author: "alice", Content: "no hooks", Visibility: "public",
			Images: []ImportImage{{BaseKey: "img3", Mime: "image/png"}},
		}},
	}
	res3, err := ApplyImport(ctx, sqlDB, owner.ID, plan3, ImportHooks{})
	if err != nil || res3.NotesImported != 1 || res3.ImagesSkipped != 1 {
		t.Errorf("no-hook import = (%+v, %v), want 1 note and 1 skipped image", res3, err)
	}
}

// storeColorForTest returns the canonical system badge color for import plans.
func storeColorForTest() string { return SystemBadgeColor }

func titleIDByName(t *testing.T, ctx context.Context, sqlDB *sql.DB, name string) int64 {
	t.Helper()
	titles, err := ListTitles(ctx, sqlDB)
	if err != nil {
		t.Fatalf("ListTitles: %v", err)
	}
	for _, title := range titles {
		if title.Name == name {
			return title.ID
		}
	}
	t.Fatalf("title %q not found", name)
	return 0
}
