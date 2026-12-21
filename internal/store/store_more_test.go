package store

import (
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestReactionsToggleCountsAndHeatmap(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	alice := mustUser(t, ctx, sqlDB, "alice")
	memoID := mustMemo(t, ctx, sqlDB, alice.ID, "reaction target", "public", nil)

	if active, err := ToggleReaction(ctx, sqlDB, memoID, "👍", "actor-1"); err != nil || !active {
		t.Fatalf("first toggle = (%v, %v), want active", active, err)
	}
	if active, err := ToggleReaction(ctx, sqlDB, memoID, "👍", "actor-1"); err != nil || active {
		t.Fatalf("second toggle = (%v, %v), want inactive", active, err)
	}
	for _, r := range []struct{ emoji, actor string }{{"👍", "actor-1"}, {"👍", "actor-2"}, {"🎉", "actor-1"}} {
		if active, err := ToggleReaction(ctx, sqlDB, memoID, r.emoji, r.actor); err != nil || !active {
			t.Fatalf("ToggleReaction(%s, %s) = (%v, %v), want active", r.emoji, r.actor, active, err)
		}
	}

	counts, err := ReactionCounts(ctx, sqlDB, memoID)
	if err != nil {
		t.Fatalf("ReactionCounts: %v", err)
	}
	if len(counts) != 2 || counts[0].Emoji != "👍" || counts[0].Count != 2 || counts[1].Emoji != "🎉" || counts[1].Count != 1 {
		t.Errorf("ReactionCounts = %+v, want 👍x2 then 🎉x1", counts)
	}
	active1, err := ActiveReactions(ctx, sqlDB, memoID, "actor-1")
	if err != nil || !active1["👍"] || !active1["🎉"] {
		t.Errorf("ActiveReactions(actor-1) = (%v, %v), want 👍 and 🎉", active1, err)
	}
	active2, err := ActiveReactions(ctx, sqlDB, memoID, "actor-2")
	if err != nil || !active2["👍"] || active2["🎉"] {
		t.Errorf("ActiveReactions(actor-2) = (%v, %v), want only 👍", active2, err)
	}
	if kinds, err := DistinctReactionKinds(ctx, sqlDB, memoID); err != nil || kinds != 2 {
		t.Errorf("DistinctReactionKinds = (%d, %v), want 2", kinds, err)
	}
	all, err := ListAllReactionCounts(ctx, sqlDB)
	if err != nil || len(all[memoID]) != 2 {
		t.Errorf("ListAllReactionCounts = (%v, %v), want 2 rows for memo %d", all, err, memoID)
	}
	heat, err := HeatmapCounts(ctx, sqlDB, alice.ID, alice.ID)
	if err != nil {
		t.Fatalf("HeatmapCounts: %v", err)
	}
	total := 0
	for _, h := range heat {
		total += h.Count
	}
	if total != 1 {
		t.Errorf("HeatmapCounts total = %d, want 1 (one live memo)", total)
	}
	trashOne := mustMemo(t, ctx, sqlDB, alice.ID, "trashed", "public", nil)
	if err := SoftDeleteMemo(ctx, sqlDB, trashOne, alice.ID, false); err != nil {
		t.Fatalf("SoftDeleteMemo: %v", err)
	}
	heat, err = HeatmapCounts(ctx, sqlDB, alice.ID, alice.ID)
	if err != nil {
		t.Fatalf("HeatmapCounts after trash: %v", err)
	}
	total = 0
	for _, h := range heat {
		total += h.Count
	}
	if total != 1 {
		t.Errorf("HeatmapCounts counts trashed memos: total = %d, want 1", total)
	}
}

func TestAPITokenScopesAndLifecycle(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")

	if _, err := ValidateTokenScopes(nil, "user"); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("empty scopes = %v, want ErrInvalidScope", err)
	}
	if _, err := ValidateTokenScopes([]string{"admin:all"}, "owner"); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("unknown scope = %v, want ErrInvalidScope", err)
	}
	scopes, err := ValidateTokenScopes([]string{"memos:read", "memos:read"}, "user")
	if err != nil || len(scopes) != 1 || scopes[0] != "memos:read" {
		t.Errorf("ValidateTokenScopes(dedupe) = (%v, %v), want [memos:read]", scopes, err)
	}
	if got := AllowedTokenScopes("owner"); len(got) == 0 {
		t.Error("owner must have at least one allowed scope")
	}
	_ = owner

	id1, err := CreateAPIToken(ctx, sqlDB, alice.ID, "cli", "jotty_aaaa", "hash-token-1", []string{"memos:read"})
	if err != nil {
		t.Fatalf("CreateAPIToken #1: %v", err)
	}
	id2, err := CreateAPIToken(ctx, sqlDB, alice.ID, "ci", "jotty_bbbb", "hash-token-2", []string{"memos:read", "memos:write"})
	if err != nil {
		t.Fatalf("CreateAPIToken #2: %v", err)
	}
	if _, err := CreateAPIToken(ctx, sqlDB, alice.ID, "dup", "jotty_cccc", "hash-token-1", []string{"memos:read"}); err == nil {
		t.Error("duplicate token hash was accepted")
	}

	tokens, err := ListAPITokens(ctx, sqlDB, alice.ID)
	if err != nil || len(tokens) != 2 {
		t.Fatalf("ListAPITokens = (%d, %v), want 2", len(tokens), err)
	}
	if tokens[0].ID != id2 || tokens[1].ID != id1 {
		t.Errorf("ListAPITokens order = [%d %d], want newest first [%d %d]", tokens[0].ID, tokens[1].ID, id2, id1)
	}
	if !tokens[1].HasScope("memos:read") || tokens[1].HasScope("memos:write") || !tokens[0].HasScope("memos:write") {
		t.Errorf("token scopes not parsed from storage: %+v / %+v", tokens[0].Scopes, tokens[1].Scopes)
	}

	tok, user, err := ResolveAPIToken(ctx, sqlDB, "hash-token-2")
	if err != nil || tok.ID != id2 || user.ID != alice.ID {
		t.Fatalf("ResolveAPIToken = (%v, %v, %v), want token %d of alice", tok, user, err, id2)
	}
	if _, _, err := ResolveAPIToken(ctx, sqlDB, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ResolveAPIToken(missing) = %v, want ErrNotFound", err)
	}
	if err := TouchAPIToken(ctx, sqlDB, id2); err != nil {
		t.Errorf("TouchAPIToken: %v", err)
	}
	if tok, _, err := ResolveAPIToken(ctx, sqlDB, "hash-token-2"); err != nil || !tok.LastUsedAt.Valid {
		t.Errorf("LastUsedAt not set after TouchAPIToken: %+v (%v)", tok, err)
	}
	if err := RevokeAPIToken(ctx, sqlDB, id1, 999999); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoking someone else's token = %v, want ErrNotFound", err)
	}
	if err := RevokeAPIToken(ctx, sqlDB, id1, alice.ID); err != nil {
		t.Fatalf("RevokeAPIToken own: %v", err)
	}
	if _, _, err := ResolveAPIToken(ctx, sqlDB, "hash-token-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoked token resolves = %v, want ErrNotFound", err)
	}
	tokens, err = ListAPITokens(ctx, sqlDB, alice.ID)
	if err != nil || len(tokens) != 1 || tokens[0].ID != id2 {
		t.Errorf("ListAPITokens after revoke = (%d, %v), want only token %d", len(tokens), err, id2)
	}
	if err := RevokeAPIToken(ctx, sqlDB, id1, alice.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("double revoke = %v, want ErrNotFound", err)
	}
}

func TestImageQuotaAndPendingLifecycle(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")

	if q, err := EffectiveQuota(ctx, sqlDB, alice.ID); err != nil || q != 209715200 {
		t.Errorf("default EffectiveQuota = (%d, %v), want 209715200", q, err)
	}
	if q, err := EffectiveQuota(ctx, sqlDB, owner.ID); err != nil || q != -1 {
		t.Errorf("owner EffectiveQuota = (%d, %v), want -1 (unlimited)", q, err)
	}
	if err := SetUserQuotaOverride(ctx, sqlDB, alice.ID, sql.NullInt64{Int64: 1000, Valid: true}); err != nil {
		t.Fatalf("SetUserQuotaOverride: %v", err)
	}
	if q, err := EffectiveQuota(ctx, sqlDB, alice.ID); err != nil || q != 1000 {
		t.Errorf("overridden EffectiveQuota = (%d, %v), want 1000", q, err)
	}

	txErr := InsertImageQuotaChecked(ctx, sqlDB, alice.ID, 600, sql.NullInt64{}, "public", "key1", "image/png", 10, 10, "#000000", 400, 120, 80)
	if txErr != nil {
		t.Fatalf("InsertImageQuotaChecked within quota: %v", txErr)
	}
	if err := InsertImageQuotaChecked(ctx, sqlDB, alice.ID, 600, sql.NullInt64{}, "public", "key2", "image/png", 10, 10, "#000000", 400, 120, 80); err == nil {
		t.Error("InsertImageQuotaChecked over quota succeeded")
	}
	if err := InsertImage(ctx, sqlDB, alice.ID, sql.NullInt64{}, "bogus", "key3", "image/png", 1, 1, "#000000", 1, 1, 1); err == nil {
		t.Error("InsertImage accepted an invalid storage scope")
	}
	if used, err := UsedQuotaBytes(ctx, sqlDB, alice.ID); err != nil || used != 600 {
		t.Errorf("UsedQuotaBytes = (%d, %v), want 600", used, err)
	}

	// A malformed global default falls back to the built-in quota.
	if err := SaveSettings(ctx, sqlDB, map[string]string{"default_user_quota_bytes": "oops"}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if err := SetUserQuotaOverride(ctx, sqlDB, alice.ID, sql.NullInt64{}); err != nil {
		t.Fatalf("clear override: %v", err)
	}
	if q, err := EffectiveQuota(ctx, sqlDB, alice.ID); err != nil || q != 209715200 {
		t.Errorf("malformed default EffectiveQuota = (%d, %v), want 209715200", q, err)
	}

	// Pending image expiry, binding and deletion.
	pending, err := ExpiredPending(ctx, sqlDB, time.Now().Add(time.Hour))
	if err != nil || len(pending) != 1 || pending[0].BaseKey != "key1" {
		t.Fatalf("ExpiredPending = (%+v, %v), want key1", pending, err)
	}
	if future, err := ExpiredPending(ctx, sqlDB, time.Now().Add(-time.Hour)); err != nil || len(future) != 0 {
		t.Errorf("ExpiredPending with past cutoff = (%d, %v), want 0", len(future), err)
	}
	memoID := mustMemo(t, ctx, sqlDB, alice.ID, "with image", "public", nil)
	if err := BindPendingImages(ctx, sqlDB, memoID, alice.ID, []string{"key1"}, "public"); err != nil {
		t.Fatalf("BindPendingImages: %v", err)
	}
	if err := BindPendingImages(ctx, sqlDB, memoID, alice.ID, []string{"missing"}, "public"); err == nil {
		t.Error("BindPendingImages accepted an unknown key")
	}
	if err := BindPendingImages(ctx, sqlDB, memoID, alice.ID, []string{"a", "b", "c", "d", "e"}, "public"); err == nil {
		t.Error("BindPendingImages accepted more than 4 images")
	}
	imgs, err := ListImagesByMemo(ctx, sqlDB, memoID)
	if err != nil || len(imgs) != 1 || imgs[0].BaseKey != "key1" {
		t.Errorf("ListImagesByMemo = (%+v, %v), want key1", imgs, err)
	}
	keys, err := DeleteImagesForMemo(ctx, sqlDB, memoID, alice.ID)
	if err != nil || len(keys) != 1 || keys[0] != "key1" {
		t.Errorf("DeleteImagesForMemo = (%v, %v), want [key1]", keys, err)
	}
	if used, err := UsedQuotaBytes(ctx, sqlDB, alice.ID); err != nil || used != 0 {
		t.Errorf("UsedQuotaBytes after delete = (%d, %v), want 0", used, err)
	}
}

func TestAIPersonaRuntime(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	_ = mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")
	bot := mustUser(t, ctx, sqlDB, "bot")

	persona, err := CreatePersona(ctx, sqlDB, bot.ID, "be brief", true, 70, 600, 20, 2)
	if err != nil {
		t.Fatalf("CreatePersona: %v", err)
	}
	if _, err := CreatePersona(ctx, sqlDB, bot.ID, "dup", true, 70, 600, 20, 2); !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("duplicate persona = %v, want ErrAlreadyExists", err)
	}
	if ps, err := ListPersonas(ctx, sqlDB); err != nil || len(ps) != 1 || ps[0].ID != persona.ID {
		t.Fatalf("ListPersonas = (%v, %v), want one persona", ps, err)
	}
	if p, err := GetPersonaByID(ctx, sqlDB, persona.ID); err != nil || p.Prompt != "be brief" || !p.Enabled {
		t.Errorf("GetPersonaByID = (%+v, %v), want enabled prompt", p, err)
	}
	if ok, err := IsPersonaUser(ctx, sqlDB, bot.ID); err != nil || !ok {
		t.Errorf("IsPersonaUser(bot) = (%v, %v), want true", ok, err)
	}
	if ok, err := IsPersonaUser(ctx, sqlDB, alice.ID); err != nil || ok {
		t.Errorf("IsPersonaUser(alice) = (%v, %v), want false", ok, err)
	}
	if err := UpdatePersona(ctx, sqlDB, persona.ID, "be terse", false, 50, 300, 10, 1); err != nil {
		t.Fatalf("UpdatePersona: %v", err)
	}
	if err := UpdatePersona(ctx, sqlDB, 999999, "x", false, 50, 300, 10, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdatePersona missing = %v, want ErrNotFound", err)
	}

	// Topic cards: empty pool -> ErrNotFound, add -> picked, delete -> gone.
	if _, err := PickRandomTopicCard(ctx, sqlDB); !errors.Is(err, ErrNotFound) {
		t.Errorf("PickRandomTopicCard on empty pool = %v, want ErrNotFound", err)
	}
	cardID, err := AddTopicCard(ctx, sqlDB, "写一条关于雨的碎碎念")
	if err != nil {
		t.Fatalf("AddTopicCard: %v", err)
	}
	card, err := PickRandomTopicCard(ctx, sqlDB)
	if err != nil || card.ID != cardID {
		t.Errorf("PickRandomTopicCard = (%+v, %v), want card %d", card, err, cardID)
	}
	if err := DeleteTopicCard(ctx, sqlDB, cardID); err != nil {
		t.Errorf("DeleteTopicCard: %v", err)
	}

	// Turn the persona back on: a human comment on the persona's own memo
	// creates a pending trigger for it.
	if err := UpdatePersona(ctx, sqlDB, persona.ID, "be brief", true, 70, 600, 20, 2); err != nil {
		t.Fatalf("re-enable persona: %v", err)
	}
	botMemo := mustMemo(t, ctx, sqlDB, bot.ID, "bot note", "public", nil)
	if _, err := CreateComment(ctx, sqlDB, botMemo, alice.ID, 0, "hello bot", false); err != nil {
		t.Fatalf("CreateComment: %v", err)
	}
	triggers, err := ListPendingTriggers(ctx, sqlDB, 10)
	if err != nil || len(triggers) != 1 {
		t.Fatalf("ListPendingTriggers = (%d, %v), want 1", len(triggers), err)
	}
	if err := MarkTrigger(ctx, sqlDB, triggers[0].ID, "done"); err != nil {
		t.Fatalf("MarkTrigger: %v", err)
	}
	triggers, err = ListPendingTriggers(ctx, sqlDB, 10)
	if err != nil || len(triggers) != 0 {
		t.Errorf("ListPendingTriggers after done = (%d, %v), want 0", len(triggers), err)
	}
	if err := ExpireTriggers(ctx, sqlDB, "2999-01-01T00:00:00Z"); err != nil {
		t.Errorf("ExpireTriggers: %v", err)
	}

	if err := InsertAIRun(ctx, sqlDB, persona.ID, "comment", "reply", botMemo, 1, true, "", 120, 30); err != nil {
		t.Fatalf("InsertAIRun: %v", err)
	}
	if runs, err := ListRecentAIRuns(ctx, sqlDB, 10); err != nil || len(runs) != 1 || !runs[0].OK || runs[0].Action != "comment" {
		t.Errorf("ListRecentAIRuns = (%+v, %v), want one ok comment run", runs, err)
	}
	if n, err := CountAIRunsSince(ctx, sqlDB, "2000-01-01T00:00:00Z"); err != nil || n != 1 {
		t.Errorf("CountAIRunsSince = (%d, %v), want 1", n, err)
	}
	if n, err := CountPersonaRunsSince(ctx, sqlDB, persona.ID, []string{"comment"}, "2000-01-01T00:00:00Z"); err != nil || n != 1 {
		t.Errorf("CountPersonaRunsSince = (%d, %v), want 1", n, err)
	}
	if n, err := CountPersonaRunsSince(ctx, sqlDB, persona.ID, []string{"post"}, "2000-01-01T00:00:00Z"); err != nil || n != 0 {
		t.Errorf("CountPersonaRunsSince(post) = (%d, %v), want 0", n, err)
	}
	if _, err := LastPersonaReplyAt(ctx, sqlDB, persona.ID); err != nil {
		t.Errorf("LastPersonaReplyAt: %v", err)
	}

	// Random cue picking only considers live public notes of other authors.
	if _, err := PickRandomPublicMemo(ctx, sqlDB, alice.ID); err != nil {
		// botMemo is public and authored by bot != alice, so a cue exists.
		t.Errorf("PickRandomPublicMemo: %v", err)
	}
	if _, err := PickRandomPublicMemo(ctx, sqlDB, bot.ID); !errors.Is(err, ErrNotFound) {
		// alice has no public memo yet; only bot does, so excluding bot leaves none.
		t.Errorf("PickRandomPublicMemo(excluding only author) = %v, want ErrNotFound", err)
	}
	if texts, err := ListRecentOwnTexts(ctx, sqlDB, alice.ID, 10); err != nil || len(texts) != 1 || texts[0] != "hello bot" {
		t.Errorf("ListRecentOwnTexts = (%q, %v), want [hello bot]", texts, err)
	} else if _, err := ParseStoredTime("2026-12-21T10:00:00Z"); err != nil {
		t.Errorf("ParseStoredTime: %v", err)
	}

	if err := DeletePersona(ctx, sqlDB, persona.ID); err != nil {
		t.Fatalf("DeletePersona: %v", err)
	}
	if _, err := GetPersonaByID(ctx, sqlDB, persona.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetPersonaByID after delete = %v, want ErrNotFound", err)
	}
	if err := DeletePersona(ctx, sqlDB, persona.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeletePersona = %v, want ErrNotFound", err)
	}
}

func TestLoginAttemptsAdminLogsAndSessions(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	alice := mustUser(t, ctx, sqlDB, "alice")
	now := time.Now()

	for range 2 {
		if err := RecordLoginAttempt(ctx, sqlDB, "203.0.113.9", "alice", false); err != nil {
			t.Fatalf("RecordLoginAttempt: %v", err)
		}
	}
	if n, err := CountFailedLogins(ctx, sqlDB, "203.0.113.9", now.Add(-time.Hour)); err != nil || n != 2 {
		t.Errorf("CountFailedLogins = (%d, %v), want 2", n, err)
	}
	if err := ClearFailedLogins(ctx, sqlDB, "203.0.113.9"); err != nil {
		t.Fatalf("ClearFailedLogins: %v", err)
	}
	if n, err := CountFailedLogins(ctx, sqlDB, "203.0.113.9", now.Add(-time.Hour)); err != nil || n != 0 {
		t.Errorf("CountFailedLogins after clear = (%d, %v), want 0", n, err)
	}
	if err := RecordLoginAttempt(ctx, sqlDB, "203.0.113.9", "alice", true); err != nil {
		t.Fatalf("RecordLoginAttempt success: %v", err)
	}
	if n, err := CountSuccessfulLogins(ctx, sqlDB); err != nil || n != 1 {
		t.Errorf("CountSuccessfulLogins = (%d, %v), want 1", n, err)
	}

	if err := CreateSession(ctx, sqlDB, alice.ID, "session-active", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := CreateSession(ctx, sqlDB, alice.ID, "session-expired", now.Add(-time.Hour)); err != nil {
		t.Fatalf("CreateSession expired: %v", err)
	}
	if n, err := CountActiveSessions(ctx, sqlDB, now); err != nil || n != 1 {
		t.Errorf("CountActiveSessions = (%d, %v), want 1", n, err)
	}

	if err := InsertAdminLog(ctx, sqlDB, alice.ID, "user.test", "did something", "203.0.113.9"); err != nil {
		t.Fatalf("InsertAdminLog: %v", err)
	}
	if err := InsertAdminLog(ctx, sqlDB, 0, "system.test", "system entry", ""); err != nil {
		t.Fatalf("InsertAdminLog system: %v", err)
	}
	logs, err := ListAdminLogs(ctx, sqlDB, 1)
	if err != nil || len(logs) != 1 || logs[0].Action != "system.test" || logs[0].Username != "系统" {
		t.Errorf("ListAdminLogs(1) = (%+v, %v), want newest system entry", logs, err)
	}
	logs, err = ListAdminLogs(ctx, sqlDB, 10)
	if err != nil || len(logs) != 2 || logs[1].Username != "alice" || logs[1].Action != "user.test" {
		t.Errorf("ListAdminLogs(10) = (%+v, %v), want alice entry second", logs, err)
	}
}

func TestBadgeGrantsTitlesAndAvatar(t *testing.T) {
	t.Parallel()
	sqlDB, ctx := newTestStore(t)
	owner := mustOwner(t, ctx, sqlDB)
	alice := mustUser(t, ctx, sqlDB, "alice")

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
	badgeID, err := CreateBadge(ctx, sqlDB, "机器人", "sky", "smart_toy")
	if err != nil {
		t.Fatalf("CreateBadge: %v", err)
	}
	if _, err := GrantBadgeToAllUsers(ctx, sqlDB, sysID, owner.ID); !errors.Is(err, ErrBadgeSystem) {
		t.Errorf("grant-all system badge = %v, want ErrBadgeSystem", err)
	}
	granted, err := GrantBadgeToAllUsers(ctx, sqlDB, badgeID, owner.ID)
	if err != nil || granted != 2 {
		t.Errorf("GrantBadgeToAllUsers = (%d, %v), want 2 (owner + alice)", granted, err)
	}
	if again, err := GrantBadgeToAllUsers(ctx, sqlDB, badgeID, owner.ID); err != nil || again != 0 {
		t.Errorf("second GrantBadgeToAllUsers = (%d, %v), want 0 new grants", again, err)
	}
	if err := SetUserWornBadge(ctx, sqlDB, alice.ID, badgeID); err != nil {
		t.Fatalf("SetUserWornBadge: %v", err)
	}
	if u, err := GetUserByID(ctx, sqlDB, alice.ID); err != nil || !u.BadgeID.Valid || u.BadgeID.Int64 != badgeID {
		t.Errorf("worn badge = %+v (%v), want %d", u.BadgeID, err, badgeID)
	}
	if err := SetUserWornBadge(ctx, sqlDB, alice.ID, sysID); !errors.Is(err, ErrBadgeSystem) {
		t.Errorf("alice wearing system badge = %v, want ErrBadgeSystem", err)
	}
	if err := SetUserWornBadge(ctx, sqlDB, alice.ID, 0); err != nil {
		t.Errorf("clear worn badge: %v", err)
	}
	if err := SetUserWornBadge(ctx, sqlDB, 999999, badgeID); !errors.Is(err, ErrNotFound) {
		t.Errorf("worn badge for missing user = %v, want ErrNotFound", err)
	}
	if err := SaveUserBadges(ctx, sqlDB, alice.ID, []int64{badgeID}, 0, owner.ID); err != nil {
		t.Fatalf("SaveUserBadges: %v", err)
	}
	gb, err := ListGrantedBadges(ctx, sqlDB, alice.ID)
	if err != nil || len(gb) != 1 || gb[0].ID != badgeID {
		t.Errorf("ListGrantedBadges = (%+v, %v), want badge %d", gb, err, badgeID)
	}

	titleID, err := CreateTitle(ctx, sqlDB, "临时头衔", "primary", "star")
	if err != nil {
		t.Fatalf("CreateTitle: %v", err)
	}
	if name, err := DeleteTitle(ctx, sqlDB, titleID); err != nil || name != "临时头衔" {
		t.Errorf("DeleteTitle = (%q, %v), want 临时头衔", name, err)
	}
	if _, err := DeleteTitle(ctx, sqlDB, titleID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteTitle = %v, want ErrNotFound", err)
	}

	if old, err := SetAvatarKey(ctx, sqlDB, alice.ID, sql.NullString{String: "avatar-1", Valid: true}); err != nil || old != "" {
		t.Errorf("SetAvatarKey first = (%q, %v), want empty old key", old, err)
	}
	if old, err := SetAvatarKey(ctx, sqlDB, alice.ID, sql.NullString{}); err != nil || old != "avatar-1" {
		t.Errorf("SetAvatarKey clear = (%q, %v), want old key avatar-1", old, err)
	}
	if _, err := SetAvatarKey(ctx, sqlDB, 999999, sql.NullString{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetAvatarKey missing user = %v, want ErrNotFound", err)
	}
}
