package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
)

// newTestStore opens a fresh SQLite database in a temp dir and closes it on cleanup.
func newTestStore(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	sqlDB, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return sqlDB, context.Background()
}

func mustOwner(t *testing.T, ctx context.Context, sqlDB *sql.DB) *User {
	t.Helper()
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin owner tx: %v", err)
	}
	u, err := CreateOwnerTx(ctx, tx, "owner", "站长", "hash-owner")
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("CreateOwnerTx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit owner tx: %v", err)
	}
	return u
}

func mustUser(t *testing.T, ctx context.Context, sqlDB *sql.DB, username string) *User {
	t.Helper()
	u, err := CreateUser(ctx, sqlDB, username, strings.ToUpper(username), "hash-"+username)
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", username, err)
	}
	return u
}

func mustMemo(t *testing.T, ctx context.Context, sqlDB *sql.DB, userID int64, content, visibility string, tags []string) int64 {
	t.Helper()
	id, err := CreateMemo(ctx, sqlDB, userID, content, visibility, tags)
	if err != nil {
		t.Fatalf("CreateMemo(%q): %v", content, err)
	}
	return id
}

func memoIDSet(memos []Memo) map[int64]bool {
	out := make(map[int64]bool, len(memos))
	for _, m := range memos {
		out[m.ID] = true
	}
	return out
}

func TestCanSeeVisibilityMatrix(t *testing.T) {
	t.Parallel()
	const aliceID int64 = 10
	memos := map[string]*Memo{
		"public":  {ID: 1, UserID: aliceID, Visibility: "public"},
		"login":   {ID: 2, UserID: aliceID, Visibility: "login"},
		"private": {ID: 3, UserID: aliceID, Visibility: "private"},
		"unknown": {ID: 4, UserID: aliceID, Visibility: "draft"},
	}
	cases := []struct {
		name     string
		memo     string
		viewerID int64
		want     bool
	}{
		{"guest sees public", "public", 0, true},
		{"guest cannot see login", "login", 0, false},
		{"guest cannot see private", "private", 0, false},
		{"member sees login", "login", 20, true},
		{"author sees own private", "private", aliceID, true},
		{"other member cannot see private", "private", 20, false},
		{"unknown visibility is hidden", "unknown", aliceID, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := CanSee(memos[tc.memo], tc.viewerID); got != tc.want {
				t.Errorf("CanSee(%s, viewer=%d) = %v, want %v", tc.memo, tc.viewerID, got, tc.want)
			}
		})
	}
}

func TestVisibleMemoScopes(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bob := mustUser(t, ctx, sqlDB, "bob")

	alicePublic := mustMemo(t, ctx, sqlDB, alice.ID, "alice public", "public", nil)
	aliceLogin := mustMemo(t, ctx, sqlDB, alice.ID, "alice login", "login", nil)
	alicePrivate := mustMemo(t, ctx, sqlDB, alice.ID, "alice private", "private", nil)
	ownerPublic := mustMemo(t, ctx, sqlDB, owner.ID, "owner public", "public", nil)
	ownerPrivate := mustMemo(t, ctx, sqlDB, owner.ID, "owner private", "private", nil)

	cases := []struct {
		name     string
		viewerID int64
		want     []int64
	}{
		{"guest", 0, []int64{alicePublic, ownerPublic}},
		{"bob", bob.ID, []int64{alicePublic, aliceLogin, ownerPublic}},
		{"alice", alice.ID, []int64{alicePublic, aliceLogin, alicePrivate, ownerPublic}},
		// The owner is not special-cased: another user's private note stays hidden.
		{"owner", owner.ID, []int64{alicePublic, aliceLogin, ownerPublic, ownerPrivate}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			memos, err := ListMemos(ctx, sqlDB, MemoFilter{ViewerID: tc.viewerID, Limit: 50})
			if err != nil {
				t.Fatalf("ListMemos: %v", err)
			}
			got := memoIDSet(memos)
			for _, id := range tc.want {
				if !got[id] {
					t.Errorf("ListMemos(viewer=%d) missing memo %d; got %v", tc.viewerID, id, got)
				}
			}
			if len(got) != len(tc.want) {
				t.Errorf("ListMemos(viewer=%d) returned %d memos, want %d (%v)", tc.viewerID, len(got), len(tc.want), got)
			}
			n, err := CountMemos(ctx, sqlDB, MemoFilter{ViewerID: tc.viewerID})
			if err != nil {
				t.Fatalf("CountMemos: %v", err)
			}
			if n != len(tc.want) {
				t.Errorf("CountMemos(viewer=%d) = %d, want %d", tc.viewerID, n, len(tc.want))
			}
		})
	}

	// GetVisibleMemo enforces the same rule and never leaks existence.
	if _, err := GetVisibleMemo(ctx, sqlDB, alicePrivate, owner.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("owner reading alice private = %v, want ErrNotFound", err)
	}
	if _, err := GetVisibleMemo(ctx, sqlDB, aliceLogin, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("guest reading login memo = %v, want ErrNotFound", err)
	}
	if m, err := GetVisibleMemo(ctx, sqlDB, alicePrivate, alice.ID); err != nil || m.ID != alicePrivate {
		t.Errorf("author reading own private = (%v, %v), want memo %d", m, err, alicePrivate)
	}
	if m, err := GetVisibleMemo(ctx, sqlDB, aliceLogin, bob.ID); err != nil || m.ID != aliceLogin {
		t.Errorf("member reading login memo = (%v, %v), want memo %d", m, err, aliceLogin)
	}
	if _, err := CreateMemo(ctx, sqlDB, alice.ID, "bad", "friends", nil); err == nil {
		t.Error("CreateMemo accepted unknown visibility")
	}
	if _, err := GetVisibleMemo(ctx, sqlDB, 999999, alice.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing memo = %v, want ErrNotFound", err)
	}
}

func TestMemoFiltersOrderAndPaging(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bob := mustUser(t, ctx, sqlDB, "bob")

	go1 := mustMemo(t, ctx, sqlDB, alice.ID, "alpha note", "public", []string{"go"})
	go2 := mustMemo(t, ctx, sqlDB, alice.ID, "beta note", "public", []string{"go"})
	rust := mustMemo(t, ctx, sqlDB, alice.ID, "gamma note", "login", []string{"rust"})
	discount := mustMemo(t, ctx, sqlDB, alice.ID, "100% 折扣说明", "public", nil)
	bobNote := mustMemo(t, ctx, sqlDB, bob.ID, "bob alpha note", "public", []string{"go"})

	count := func(name string, f MemoFilter, want int) {
		t.Helper()
		n, err := CountMemos(ctx, sqlDB, f)
		if err != nil {
			t.Fatalf("%s: CountMemos: %v", name, err)
		}
		if n != want {
			t.Errorf("%s: CountMemos = %d, want %d", name, n, want)
		}
	}
	count("tag go as alice", MemoFilter{ViewerID: alice.ID, Tag: "go"}, 3)
	count("tag go as guest", MemoFilter{ViewerID: 0, Tag: "go"}, 3)
	count("author bob", MemoFilter{ViewerID: alice.ID, AuthorID: bob.ID}, 1)
	count("visibility login", MemoFilter{ViewerID: alice.ID, Visibility: "login"}, 1)
	count("query alpha visible to guest", MemoFilter{ViewerID: 0, Query: "alpha"}, 2)
	count("query alpha by bob only", MemoFilter{ViewerID: 0, Query: "alpha", AuthorID: bob.ID}, 1)
	// LIKE wildcards in user input must match literally, not widen the result set.
	count("query percent literal", MemoFilter{ViewerID: 0, Query: "100%"}, 1)
	count("query lone percent", MemoFilter{ViewerID: 0, Query: "%"}, 1)
	count("query underscore literal", MemoFilter{ViewerID: 0, Query: "_"}, 0)

	// Newest first, and pinning moves a note to the front.
	all, err := ListMemos(ctx, sqlDB, MemoFilter{ViewerID: alice.ID, Limit: 50})
	if err != nil {
		t.Fatalf("ListMemos: %v", err)
	}
	if len(all) == 0 {
		t.Fatal("ListMemos returned no memos")
	}
	if all[0].ID != bobNote && all[0].ID != discount {
		t.Errorf("newest memo = %d, want %d or %d", all[0].ID, bobNote, discount)
	}
	if err := SetPinned(ctx, sqlDB, rust, alice.ID, true); err != nil {
		t.Fatalf("SetPinned: %v", err)
	}
	pinned, err := ListMemos(ctx, sqlDB, MemoFilter{ViewerID: alice.ID, Limit: 50})
	if err != nil {
		t.Fatalf("ListMemos pinned: %v", err)
	}
	if len(pinned) != len(all) || pinned[0].ID != rust || !pinned[0].Pinned {
		t.Errorf("pinned memo not first: got first=%+v (len %d, want len %d)", pinned[0], len(pinned), len(all))
	}

	// Paging concatenates to the full list without duplicates.
	var paged []int64
	for offset := 0; offset < len(pinned); offset += 2 {
		page, err := ListMemos(ctx, sqlDB, MemoFilter{ViewerID: alice.ID, Limit: 2, Offset: offset})
		if err != nil {
			t.Fatalf("ListMemos page offset %d: %v", offset, err)
		}
		for _, m := range page {
			paged = append(paged, m.ID)
		}
	}
	if len(paged) != len(pinned) {
		t.Fatalf("paged ids = %v, want %d items", paged, len(pinned))
	}
	for i, m := range pinned {
		if paged[i] != m.ID {
			t.Errorf("paged[%d] = %d, want %d", i, paged[i], m.ID)
		}
	}
	if got := EscapeLike(`50%_a\b`); got != `50\%\_a\\b` {
		t.Errorf(`EscapeLike = %q, want %q`, got, `50\%\_a\\b`)
	}
	if _, err := ListMemos(ctx, sqlDB, MemoFilter{ViewerID: 0, Limit: 500}); err != nil {
		t.Errorf("oversized limit should be clamped, got error: %v", err)
	}
	_ = owner
	_ = go1
	_ = go2
}

func TestCommentsThreadingAndConstraints(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	_ = owner

	memo1 := mustMemo(t, ctx, sqlDB, alice.ID, "note one", "public", nil)
	memo2 := mustMemo(t, ctx, sqlDB, alice.ID, "note two", "public", nil)

	topID, err := CreateComment(ctx, sqlDB, memo1, alice.ID, 0, "top comment", false)
	if err != nil {
		t.Fatalf("CreateComment top: %v", err)
	}
	replyID, err := CreateComment(ctx, sqlDB, memo1, alice.ID, topID, "reply", false)
	if err != nil {
		t.Fatalf("CreateComment reply: %v", err)
	}
	if _, err := CreateComment(ctx, sqlDB, memo1, alice.ID, replyID, "nested reply", false); !errors.Is(err, ErrBadParent) {
		t.Errorf("reply to reply = %v, want ErrBadParent", err)
	}
	if _, err := CreateComment(ctx, sqlDB, memo1, alice.ID, 999999, "missing parent", false); !errors.Is(err, ErrBadParent) {
		t.Errorf("reply to missing parent = %v, want ErrBadParent", err)
	}
	if _, err := CreateComment(ctx, sqlDB, memo2, alice.ID, topID, "cross-memo reply", false); !errors.Is(err, ErrBadParent) {
		t.Errorf("reply on another memo = %v, want ErrBadParent", err)
	}
	if _, err := CreateComment(ctx, sqlDB, 999999, alice.ID, 0, "missing memo", false); !errors.Is(err, ErrNotFound) {
		t.Errorf("comment on missing memo = %v, want ErrNotFound", err)
	}

	aiID, err := CreateComment(ctx, sqlDB, memo1, alice.ID, 0, "ai comment", true)
	if err != nil {
		t.Fatalf("CreateComment ai: %v", err)
	}

	list, err := ListComments(ctx, sqlDB, memo1)
	if err != nil {
		t.Fatalf("ListComments: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("ListComments returned %d comments, want 3", len(list))
	}
	if list[0].ID != topID || list[1].ID != replyID || list[2].ID != aiID {
		t.Errorf("comment order = [%d %d %d], want [%d %d %d]", list[0].ID, list[1].ID, list[2].ID, topID, replyID, aiID)
	}
	if !list[1].ParentID.Valid || list[1].ParentID.Int64 != topID {
		t.Errorf("reply parent_id = %+v, want %d", list[1].ParentID, topID)
	}
	if !list[2].IsAI {
		t.Error("AI comment not flagged as IsAI")
	}
	if list[0].Username != "alice" || list[0].DisplayName != "ALICE" {
		t.Errorf("author join = %q/%q, want alice/ALICE", list[0].Username, list[0].DisplayName)
	}

	counts, err := CommentCounts(ctx, sqlDB, []int64{memo1, memo2})
	if err != nil {
		t.Fatalf("CommentCounts: %v", err)
	}
	if counts[memo1] != 3 || counts[memo2] != 0 {
		t.Errorf("CommentCounts = %v, want memo1=3 memo2=0", counts)
	}

	// Deleting a top-level comment removes its replies through the cascade.
	if err := DeleteComment(ctx, sqlDB, topID); err != nil {
		t.Fatalf("DeleteComment: %v", err)
	}
	if _, err := GetComment(ctx, sqlDB, replyID); !errors.Is(err, ErrNotFound) {
		t.Errorf("reply after parent delete = %v, want ErrNotFound", err)
	}
	if err := DeleteComment(ctx, sqlDB, topID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteComment = %v, want ErrNotFound", err)
	}
}

func TestRecycleBinPermissionsAndPurge(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bob := mustUser(t, ctx, sqlDB, "bob")

	alicePublic := mustMemo(t, ctx, sqlDB, alice.ID, "alice public", "public", nil)
	aliceLogin := mustMemo(t, ctx, sqlDB, alice.ID, "alice login", "login", nil)
	alicePrivate := mustMemo(t, ctx, sqlDB, alice.ID, "alice private", "private", nil)
	bobPrivate := mustMemo(t, ctx, sqlDB, bob.ID, "bob private", "private", nil)

	if err := SoftDeleteMemo(ctx, sqlDB, alicePublic, bob.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob deleting alice note = %v, want ErrNotFound", err)
	}
	if err := SoftDeleteMemo(ctx, sqlDB, alicePrivate, bob.ID, true); err == nil {
		t.Error("non-owner cannot trash someone else's private note")
	}
	if err := SoftDeleteMemo(ctx, sqlDB, alicePublic, alice.ID, false); err != nil {
		t.Fatalf("SoftDeleteMemo own: %v", err)
	}
	if err := SoftDeleteMemo(ctx, sqlDB, alicePublic, alice.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("double trash = %v, want ErrNotFound", err)
	}
	if _, err := GetVisibleMemo(ctx, sqlDB, alicePublic, alice.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("trashed note still visible = %v, want ErrNotFound", err)
	}

	// The owner may trash other users' non-private notes, never their private ones.
	if err := SoftDeleteMemo(ctx, sqlDB, aliceLogin, owner.ID, true); err != nil {
		t.Fatalf("owner trashing login note: %v", err)
	}
	if err := SoftDeleteMemo(ctx, sqlDB, alicePrivate, owner.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("owner trashing private note = %v, want ErrNotFound", err)
	}
	if err := SoftDeleteMemo(ctx, sqlDB, bobPrivate, bob.ID, false); err != nil {
		t.Fatalf("bob trashing own private: %v", err)
	}

	bobTrash, err := ListTrash(ctx, sqlDB, bob.ID, false, 0)
	if err != nil {
		t.Fatalf("ListTrash bob: %v", err)
	}
	if len(bobTrash) != 1 || bobTrash[0].ID != bobPrivate {
		t.Errorf("bob trash = %d items, want only %d", len(bobTrash), bobPrivate)
	}
	ownerTrash, err := ListTrash(ctx, sqlDB, owner.ID, true, 0)
	if err != nil {
		t.Fatalf("ListTrash owner: %v", err)
	}
	ownerIDs := map[int64]bool{}
	for _, it := range ownerTrash {
		ownerIDs[it.ID] = true
	}
	if !ownerIDs[alicePublic] || !ownerIDs[aliceLogin] {
		t.Errorf("owner trash missing non-private notes: %v", ownerIDs)
	}
	if ownerIDs[alicePrivate] || ownerIDs[bobPrivate] {
		t.Errorf("owner trash leaked private notes: %v", ownerIDs)
	}
	if n, err := CountTrash(ctx, sqlDB, alice.ID, false); err != nil || n != 2 {
		t.Errorf("CountTrash alice = (%d, %v), want 2", n, err)
	}

	// Restore: only the actor's own or the owner's visible notes.
	if err := RestoreTrashedMemo(ctx, sqlDB, aliceLogin, bob.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob restoring alice note = %v, want ErrNotFound", err)
	}
	if err := RestoreTrashedMemo(ctx, sqlDB, aliceLogin, owner.ID, true); err != nil {
		t.Fatalf("owner restoring login note: %v", err)
	}
	if _, err := GetVisibleMemo(ctx, sqlDB, aliceLogin, bob.ID); err != nil {
		t.Errorf("restored login note not visible: %v", err)
	}
	if err := RestoreTrashedMemo(ctx, sqlDB, aliceLogin, owner.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("restoring a live note = %v, want ErrNotFound", err)
	}

	// Permanent purge removes rows and returns no image refs for a text-only note.
	refs, err := PurgeTrashedMemo(ctx, sqlDB, bobPrivate, bob.ID, false)
	if err != nil {
		t.Fatalf("PurgeTrashedMemo: %v", err)
	}
	if len(refs) != 0 {
		t.Errorf("purge refs = %v, want none", refs)
	}
	if err := SoftDeleteMemo(ctx, sqlDB, bobPrivate, bob.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("soft delete after purge = %v, want ErrNotFound", err)
	}

	// PurgeExpiredTrash removes notes whose deleted_at is at or before cutoff.
	if err := RestoreTrashedMemo(ctx, sqlDB, alicePublic, alice.ID, false); err != nil {
		t.Fatalf("restore alice public: %v", err)
	}
	if err := SoftDeleteMemo(ctx, sqlDB, alicePublic, alice.ID, false); err != nil {
		t.Fatalf("re-trash alice public: %v", err)
	}
	n, _, err := PurgeExpiredTrash(ctx, sqlDB, time.Now().Add(48*time.Hour))
	if err != nil {
		t.Fatalf("PurgeExpiredTrash: %v", err)
	}
	if n != 1 {
		t.Errorf("PurgeExpiredTrash removed %d, want 1", n)
	}
}

func TestSettingsDefaultsAndParsers(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)

	settings, err := LoadSettings(ctx, sqlDB)
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if settings["site_title"] != DefaultSettings["site_title"] {
		t.Errorf("default site_title = %q, want %q", settings["site_title"], DefaultSettings["site_title"])
	}

	if err := SaveSettings(ctx, sqlDB, map[string]string{
		"site_title":     "新标题",
		"ai_daily_calls": "42",
		"unknown_key":    "ignored",
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	settings, err = LoadSettings(ctx, sqlDB)
	if err != nil {
		t.Fatalf("LoadSettings after save: %v", err)
	}
	if settings["site_title"] != "新标题" || settings["ai_daily_calls"] != "42" {
		t.Errorf("saved settings not loaded: title=%q calls=%q", settings["site_title"], settings["ai_daily_calls"])
	}
	if _, ok := settings["unknown_key"]; ok {
		t.Error("unknown setting key leaked into LoadSettings")
	}
	if settings["default_theme"] != DefaultSettings["default_theme"] {
		t.Errorf("untouched key changed: %q", settings["default_theme"])
	}

	m := map[string]string{"t": "true", "one": "1", "zero": "0", "n": "17", "big": "9007199254740993", "bad": "abc"}
	if !SettingBool(m, "t") || !SettingBool(m, "one") || SettingBool(m, "zero") || SettingBool(m, "missing") {
		t.Error("SettingBool parsed values incorrectly")
	}
	if SettingInt(m, "n", 5) != 17 || SettingInt(m, "bad", 5) != 5 || SettingInt(m, "missing", 5) != 5 {
		t.Error("SettingInt parsed values incorrectly")
	}
	if SettingInt64(m, "big", 0) != 9007199254740993 || SettingInt64(m, "bad", 7) != 7 {
		t.Error("SettingInt64 parsed values incorrectly")
	}
}

func TestRateLimitWindows(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	for i := 1; i <= 2; i++ {
		allowed, count, retry, err := HitRateLimit(ctx, sqlDB, "login:ip", time.Hour, 2, now)
		if err != nil {
			t.Fatalf("HitRateLimit #%d: %v", i, err)
		}
		if !allowed || count != i || retry != 0 {
			t.Errorf("HitRateLimit #%d = (%v, %d, %v), want allowed count=%d", i, allowed, count, retry, i)
		}
	}
	allowed, count, retry, err := HitRateLimit(ctx, sqlDB, "login:ip", time.Hour, 2, now)
	if err != nil {
		t.Fatalf("HitRateLimit #3: %v", err)
	}
	if allowed || count != 2 || retry <= 0 {
		t.Errorf("HitRateLimit over limit = (%v, %d, %v), want denied with retryAfter > 0", allowed, count, retry)
	}
	// A different key has its own bucket.
	if allowed, count, _, err := HitRateLimit(ctx, sqlDB, "other:key", time.Hour, 2, now); err != nil || !allowed || count != 1 {
		t.Errorf("HitRateLimit other key = (%v, %d, %v), want allowed count=1", allowed, count, err)
	}
	// Advancing past the window resets the counter.
	later := now.Add(time.Hour + time.Minute)
	if allowed, count, _, err := HitRateLimit(ctx, sqlDB, "login:ip", time.Hour, 2, later); err != nil || !allowed || count != 1 {
		t.Errorf("HitRateLimit after window = (%v, %d, %v), want allowed count=1", allowed, count, err)
	}
}

func TestPageViewStatsAndPruning(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)

	cases := []struct {
		date, hash string
		wantNewUV  bool
	}{
		{"2026-12-20", "h1", true},
		{"2026-12-20", "h1", false},
		{"2026-12-20", "h2", true},
		{"2026-12-21", "h1", true},
		{"2026-12-21", "h3", true},
	}
	for i, tc := range cases {
		newUV, err := RecordPageView(ctx, sqlDB, tc.date, tc.hash)
		if err != nil {
			t.Fatalf("RecordPageView #%d: %v", i, err)
		}
		if newUV != tc.wantNewUV {
			t.Errorf("RecordPageView(%s, %s) newUV = %v, want %v", tc.date, tc.hash, newUV, tc.wantNewUV)
		}
	}
	days, err := ListDailyStats(ctx, sqlDB, "2026-12-20", "2026-12-21")
	if err != nil {
		t.Fatalf("ListDailyStats: %v", err)
	}
	want := []DailyStats{{Date: "2026-12-20", PV: 3, UV: 2}, {Date: "2026-12-21", PV: 2, UV: 2}}
	if len(days) != len(want) || days[0] != want[0] || days[1] != want[1] {
		t.Errorf("ListDailyStats = %+v, want %+v", days, want)
	}
	pv, uv, err := StatsTotals(ctx, sqlDB, "2026-12-21")
	if err != nil || pv != 2 || uv != 2 {
		t.Errorf("StatsTotals since 12-21 = (%d, %d, %v), want (2, 2, nil)", pv, uv, err)
	}
	if err := PruneStats(ctx, sqlDB, "not-a-date", 90); err == nil {
		t.Error("PruneStats accepted an invalid date")
	}
	if err := PruneStats(ctx, sqlDB, "2026-12-21", 2); err != nil {
		t.Fatalf("PruneStats keep 2: %v", err)
	}
	// UV hash of yesterday is pruned immediately; daily totals survive keepDays.
	var oldHashes int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM stats_uv_hashes WHERE date < '2026-12-21'`).Scan(&oldHashes); err != nil {
		t.Fatalf("count uv hashes: %v", err)
	}
	if oldHashes != 0 {
		t.Errorf("old UV hash rows = %d, want 0", oldHashes)
	}
	if err := PruneStats(ctx, sqlDB, "2026-12-22", 2); err != nil {
		t.Fatalf("PruneStats keep 2 later: %v", err)
	}
	days, err = ListDailyStats(ctx, sqlDB, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatalf("ListDailyStats after prune: %v", err)
	}
	if len(days) != 1 || days[0].Date != "2026-12-21" {
		t.Errorf("stats after prune = %+v, want only 2026-12-21", days)
	}
}

func TestSessionLifecycle(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	alice := mustUser(t, ctx, sqlDB, "alice")
	now := time.Now()

	if err := CreateSession(ctx, sqlDB, alice.ID, "hash-active", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	u, err := GetSessionUser(ctx, sqlDB, "hash-active", now)
	if err != nil || u.ID != alice.ID {
		t.Fatalf("GetSessionUser = (%v, %v), want user %d", u, err, alice.ID)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "hash-active", now.Add(2*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session = %v, want ErrNotFound", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "missing", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown session = %v, want ErrNotFound", err)
	}
	if err := TouchSession(ctx, sqlDB, "hash-active"); err != nil {
		t.Errorf("TouchSession: %v", err)
	}
	if err := RevokeSession(ctx, sqlDB, "hash-active"); err != nil {
		t.Errorf("RevokeSession: %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "hash-active", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoked session = %v, want ErrNotFound", err)
	}

	// Disabling a user revokes every session and blocks new lookups.
	if err := CreateSession(ctx, sqlDB, alice.ID, "hash-2", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession 2: %v", err)
	}
	if _, err := SetUserStatus(ctx, sqlDB, alice.ID, "disabled"); err != nil {
		t.Fatalf("SetUserStatus: %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "hash-2", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("session of disabled user = %v, want ErrNotFound", err)
	}
	if err := CreateSession(ctx, sqlDB, alice.ID, "hash-3", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession 3: %v", err)
	}
	if _, err := GetSessionUser(ctx, sqlDB, "hash-3", now); !errors.Is(err, ErrNotFound) {
		t.Errorf("new session of disabled user = %v, want ErrNotFound", err)
	}
	if _, err := SetUserStatus(ctx, sqlDB, alice.ID, "bogus"); err == nil {
		t.Error("SetUserStatus accepted an unknown status")
	}
}

func TestUserCatalogAndBadgeConstraints(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")

	if _, err := CreateUser(ctx, sqlDB, "ALICE", "dup", "hash"); !errors.Is(err, ErrUsernameTaken) {
		t.Errorf("duplicate username = %v, want ErrUsernameTaken", err)
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := CreateOwnerTx(ctx, tx, "owner2", "第二个站长", "hash"); !errors.Is(err, ErrAlreadyInstalled) {
		t.Errorf("second owner = %v, want ErrAlreadyInstalled", err)
	}
	_ = tx.Rollback()
	if _, _, _, err := DeleteUserCascade(ctx, sqlDB, owner.ID); !errors.Is(err, ErrProtectedTarget) {
		t.Errorf("deleting owner = %v, want ErrProtectedTarget", err)
	}
	name, _, _, err := DeleteUserCascade(ctx, sqlDB, alice.ID)
	if err != nil || name != "alice" {
		t.Errorf("DeleteUserCascade(alice) = (%q, %v), want alice", name, err)
	}

	titleID, err := CreateTitle(ctx, sqlDB, "站长头衔", "primary", "star")
	if err != nil {
		t.Fatalf("CreateTitle: %v", err)
	}
	if _, err := CreateTitle(ctx, sqlDB, "站长头衔", "primary", "star"); !errors.Is(err, ErrTitleTaken) {
		t.Errorf("duplicate title = %v, want ErrTitleTaken", err)
	}
	if err := UpdateTitle(ctx, sqlDB, titleID, "新头衔", "tertiary", "bolt"); err != nil {
		t.Fatalf("UpdateTitle: %v", err)
	}
	if err := UpdateTitle(ctx, sqlDB, 999999, "x", "primary", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateTitle missing = %v, want ErrNotFound", err)
	}
	titles, err := ListTitles(ctx, sqlDB)
	if err != nil || len(titles) != 1 || titles[0].Name != "新头衔" {
		t.Errorf("ListTitles = (%+v, %v), want one renamed title", titles, err)
	}

	badges, err := ListBadges(ctx, sqlDB)
	if err != nil {
		t.Fatalf("ListBadges: %v", err)
	}
	var sysBadge *Badge
	for _, b := range badges {
		if b.System {
			bb := b
			sysBadge = &bb
		}
	}
	if sysBadge == nil {
		t.Fatal("owner creation did not seed the system badge")
	}
	if err := UpdateBadge(ctx, sqlDB, sysBadge.ID, "改名", "primary", ""); !errors.Is(err, ErrBadgeSystem) {
		t.Errorf("renaming system badge = %v, want ErrBadgeSystem", err)
	}
	if err := UpdateBadge(ctx, sqlDB, sysBadge.ID, sysBadge.Name, "tertiary", "star"); err != nil {
		t.Errorf("recoloring system badge should be allowed: %v", err)
	}
	if _, err := DeleteBadge(ctx, sqlDB, sysBadge.ID); !errors.Is(err, ErrBadgeSystem) {
		t.Errorf("deleting system badge = %v, want ErrBadgeSystem", err)
	}
	badgeID, err := CreateBadge(ctx, sqlDB, "机器人", "sky", "smart_toy")
	if err != nil {
		t.Fatalf("CreateBadge: %v", err)
	}
	if _, err := CreateBadge(ctx, sqlDB, "机器人", "sky", "smart_toy"); !errors.Is(err, ErrBadgeTaken) {
		t.Errorf("duplicate badge = %v, want ErrBadgeTaken", err)
	}
	if name, err := DeleteBadge(ctx, sqlDB, badgeID); err != nil || name != "机器人" {
		t.Errorf("DeleteBadge = (%q, %v), want 机器人", name, err)
	}
	if _, err := DeleteBadge(ctx, sqlDB, badgeID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteBadge = %v, want ErrNotFound", err)
	}
}
