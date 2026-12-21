package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/store"
)

// aiFrequencyApp wires one persona, one fake model and one owner memo that the
// persona can comment on. withMemo=false removes the only available comment
// target so the cooldown fallback can be exercised.
func aiFrequencyApp(t *testing.T, withMemo bool) (*App, int64, *store.AIPersona) {
	t.Helper()
	app, _, ownerID := aiTestApp(t)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": `{"text":"刚好看到这条，顺手留一句"}`}}},
			"usage":   map[string]any{"prompt_tokens": 2, "completion_tokens": 3},
		})
	}))
	t.Cleanup(fake.Close)
	ctx := context.Background()
	if err := app.updateSettings(ctx, map[string]string{
		"ai_enabled": "1", "ai_api_base": fake.URL + "/v1", "ai_api_key": "sk-test", "ai_model": "fake",
		"ai_daily_calls": "20", "ai_interval_min": "30", "ai_interval_max": "180",
		"ai_post_gap_min": "240", "ai_post_gap_max": "720", "ai_next_post_at": "", "ai_reply_cooldown": "0",
	}); err != nil {
		t.Fatal(err)
	}
	uid := m4CreateUser(t, app, "freqfish", "FreqFish", "PersonaPass123")
	persona, err := store.CreatePersona(ctx, app.DB(), uid.ID, "you are a quiet fish", true, 80, 300, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if withMemo {
		m5Memo(t, app, ownerID, "a public note worth replying to", "public")
	}
	return app, ownerID, persona
}

// aiSetNextPost stores the site-wide automatic post cooldown timestamp.
func aiSetNextPost(t *testing.T, app *App, at time.Time) {
	t.Helper()
	if err := app.updateSettings(context.Background(), map[string]string{
		"ai_next_post_at": at.UTC().Format(db.TimeLayout),
	}); err != nil {
		t.Fatal(err)
	}
}

func aiNextPostAt(t *testing.T, app *App) time.Time {
	t.Helper()
	raw := strings.TrimSpace(app.Settings()["ai_next_post_at"])
	if raw == "" {
		t.Fatal("ai_next_post_at was not scheduled")
	}
	at, err := time.Parse(db.TimeLayout, raw)
	if err != nil {
		t.Fatalf("ai_next_post_at %q: %v", raw, err)
	}
	return at
}

func aiCountRuns(t *testing.T, app *App, personaID int64, action string) int {
	t.Helper()
	var n int
	if err := app.DB().QueryRow(`SELECT COUNT(*) FROM ai_runs WHERE persona_id = ? AND action = ?`, personaID, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func aiWithRoll(t *testing.T, value int) {
	t.Helper()
	old := aiRoll
	aiRoll = func(n int) int {
		if n <= 1 {
			return 0
		}
		if value >= n {
			return n - 1
		}
		return value
	}
	t.Cleanup(func() { aiRoll = old })
}

// aiWithRollFunc swaps the randomness hook for the duration of one test.
func aiWithRollFunc(t *testing.T, fn func(n int) int) {
	t.Helper()
	old := aiRoll
	aiRoll = fn
	t.Cleanup(func() { aiRoll = old })
}

// TestAIFreeActionPrefersComments pins the comment branch: free rounds should
// usually reply to an existing note rather than publishing a new one.
func TestAIFreeActionPrefersComments(t *testing.T) {
	app, ownerID, _ := aiFrequencyApp(t, true)
	aiWithRoll(t, 0)
	outcome, _, err := app.runAIRound(context.Background(), "auto", 0)
	if err != nil || outcome != "commented" {
		t.Fatalf("comment-first round = %q %v", outcome, err)
	}
	runs, err := store.ListRecentAIRuns(context.Background(), app.DB(), 5)
	if err != nil || len(runs) != 1 || runs[0].Action != "comment" || runs[0].CueKind != "memo" {
		t.Fatalf("expected one memo-cued comment run, got %+v err=%v", runs, err)
	}
	memo, err := store.PickRandomPublicMemo(context.Background(), app.DB(), 0)
	if err != nil {
		t.Fatal("owner memo missing:", err)
	}
	comments, err := store.ListComments(context.Background(), app.DB(), memo.ID)
	if err != nil || len(comments) != 1 || !comments[0].IsAI {
		t.Fatalf("AI comment = %+v err=%v", comments, err)
	}
	if ownerID == 0 {
		t.Fatal("owner id missing")
	}
}

// TestAIFreeActionPostCooldownRedirectsToComment proves an active post gap
// prevents another automatic post even when the dice would pick one.
func TestAIFreeActionPostCooldownRedirectsToComment(t *testing.T) {
	app, _, persona := aiFrequencyApp(t, true)
	aiSetNextPost(t, app, time.Now().Add(10*time.Minute))
	aiWithRoll(t, 99)
	outcome, _, err := app.runAIRound(context.Background(), "auto", 0)
	if err != nil || outcome != "commented" {
		t.Fatalf("cooldown round = %q %v", outcome, err)
	}
	if got := aiCountRuns(t, app, persona.ID, "post"); got != 0 {
		t.Fatalf("cooldown published a post, post runs = %d", got)
	}
	if got := aiCountRuns(t, app, persona.ID, "comment"); got != 1 {
		t.Fatalf("cooldown did not redirect to a comment, comment runs = %d", got)
	}
}

// TestAIFreeActionPostsAfterCooldown checks the gap actually expires and that
// a successful post re-rolls a new randomized next-post time.
func TestAIFreeActionPostsAfterCooldown(t *testing.T) {
	app, _, persona := aiFrequencyApp(t, true)
	aiSetNextPost(t, app, time.Now().Add(-time.Minute))
	aiWithRoll(t, 99)
	before := time.Now()
	outcome, _, err := app.runAIRound(context.Background(), "auto", 0)
	if err != nil || outcome != "posted" {
		t.Fatalf("expired cooldown round = %q %v", outcome, err)
	}
	if got := aiCountRuns(t, app, persona.ID, "post"); got != 1 {
		t.Fatalf("expected a new post after cooldown, post runs = %d", got)
	}
	// aiRoll(481) is forced to 99 → gap = 240 + 99 = 339 minutes.
	next := aiNextPostAt(t, app)
	want := before.Add(339 * time.Minute)
	if diff := next.Sub(want); diff < -time.Minute || diff > time.Minute {
		t.Fatalf("next post = %v, want about %v", next, want)
	}
}

// TestAIFreeActionCooldownWithoutMemoSkips ensures no post slips through when
// the post gap is active and there is no other public note to comment on.
func TestAIFreeActionCooldownWithoutMemoSkips(t *testing.T) {
	app, _, persona := aiFrequencyApp(t, false)
	aiSetNextPost(t, app, time.Now().Add(10*time.Minute))
	aiWithRoll(t, 99)
	outcome, _, err := app.runAIRound(context.Background(), "auto", 0)
	if err != nil || outcome != "cooldown" {
		t.Fatalf("cooldown with no memo = %q %v", outcome, err)
	}
	if got := aiCountRuns(t, app, persona.ID, "post"); got != 0 {
		t.Fatalf("cooldown published a post, post runs = %d", got)
	}
}

// TestAICooldownFlash explains the skipped round instead of claiming success.
func TestAICooldownFlash(t *testing.T) {
	app, _, _ := aiFrequencyApp(t, false)
	if got := flashKindFor("ai_cooldown"); got != "error" {
		t.Errorf("ai_cooldown flash type = %q, want error", got)
	}
	if msg := flashFor("ai_cooldown"); !strings.Contains(msg, "冷却") {
		t.Errorf("ai_cooldown flash message = %q", msg)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/ai/run", nil)
	app.aiManualRedirect(rec, req, "ai.run", "手动运行一轮 AI 调度", "cooldown", "", nil)
	if got := rec.Header().Get("Location"); got != "/admin/ai?err=ai_cooldown" {
		t.Errorf("cooldown redirect = %q", got)
	}
}

// TestAIRoundDelayRandomWindow proves the next round is drawn from the
// configured [min, max] window instead of a fixed cadence.
func TestAIRoundDelayRandomWindow(t *testing.T) {
	st := map[string]string{"ai_interval_min": "30", "ai_interval_max": "180"}
	aiWithRollFunc(t, func(int) int { return 0 })
	if got := aiRoundDelay(st); got != 30*time.Minute {
		t.Fatalf("min delay = %v, want 30m", got)
	}
	aiWithRollFunc(t, func(n int) int { return n - 1 })
	if got := aiRoundDelay(st); got != 180*time.Minute {
		t.Fatalf("max delay = %v, want 180m", got)
	}
	// Defaults apply when the keys are absent; reversed bounds clamp safely.
	if got := aiRoundDelay(map[string]string{}); got < 30*time.Minute || got > 180*time.Minute {
		t.Fatalf("default delay = %v, want within 30–180m", got)
	}
	if got := aiRoundDelay(map[string]string{"ai_interval_min": "90", "ai_interval_max": "30"}); got != 90*time.Minute {
		t.Fatalf("reversed bounds delay = %v, want 90m", got)
	}
}

// TestAIPostGapRandomWindow covers the post gap helper: bounds, defaults,
// reversed values and the explicit "0 = no limit" case.
func TestAIPostGapRandomWindow(t *testing.T) {
	st := map[string]string{"ai_post_gap_min": "240", "ai_post_gap_max": "720"}
	aiWithRollFunc(t, func(int) int { return 0 })
	if got := aiPostGap(st); got != 240*time.Minute {
		t.Fatalf("min gap = %v, want 240m", got)
	}
	aiWithRollFunc(t, func(n int) int { return n - 1 })
	if got := aiPostGap(st); got != 720*time.Minute {
		t.Fatalf("max gap = %v, want 720m", got)
	}
	if got := aiPostGap(map[string]string{"ai_post_gap_min": "0", "ai_post_gap_max": "0"}); got != 0 {
		t.Fatalf("zero gap = %v, want 0", got)
	}
	if got := aiPostGap(map[string]string{}); got < 240*time.Minute || got > 720*time.Minute {
		t.Fatalf("default gap = %v, want within 240–720m", got)
	}
	if got := aiPostGap(map[string]string{"ai_post_gap_min": "900", "ai_post_gap_max": "60"}); got != 900*time.Minute {
		t.Fatalf("reversed gap = %v, want 900m", got)
	}
}

// TestAISchedulerSchedulesNextRoundRandomly drives aiMaybeScheduled with a
// controlled clock: the first tick only schedules, an early tick does nothing,
// a due tick runs one round and re-rolls a fresh random next-round time.
func TestAISchedulerSchedulesNextRoundRandomly(t *testing.T) {
	app, _, persona := aiFrequencyApp(t, true)
	// phase 0 → aiRoll returns the low bound (min delay, comment branch);
	// phase 1 → aiRoll returns the high bound (max delay, post branch).
	phase := 0
	aiWithRollFunc(t, func(n int) int {
		if n <= 1 {
			return 0
		}
		if phase == 0 {
			return 0
		}
		return n - 1
	})
	base := time.Now()

	app.aiMaybeScheduled(base)
	if got := app.aiNextRound.Sub(base); got != 30*time.Minute {
		t.Fatalf("first scheduled delay = %v, want 30m", got)
	}
	if n := aiCountRuns(t, app, persona.ID, "comment"); n != 0 {
		t.Fatalf("first tick ran a round, comment runs = %d", n)
	}

	app.aiMaybeScheduled(base.Add(29 * time.Minute))
	if n := aiCountRuns(t, app, persona.ID, "comment"); n != 0 {
		t.Fatalf("early tick ran a round, comment runs = %d", n)
	}

	// The due round runs with the dice on the comment branch; with the dice
	// still at the low bound the next round is re-rolled to base + 30m again.
	app.aiMaybeScheduled(base.Add(30*time.Minute + time.Second))
	if n := aiCountRuns(t, app, persona.ID, "comment"); n != 1 {
		t.Fatalf("due tick comment runs = %d, want 1", n)
	}
	if got := app.aiNextRound.Sub(base); got < 29*time.Minute || got > 35*time.Minute {
		t.Fatalf("re-rolled min delay = %v, want about 30m", got)
	}
	// Flip the dice to the upper bound and tick past the re-rolled slot: this
	// round takes the post branch and the next wait becomes the max (180m).
	phase = 1
	app.aiMaybeScheduled(base.Add(65 * time.Minute))
	if n := aiCountRuns(t, app, persona.ID, "post"); n != 1 {
		t.Fatalf("upper-bound round post runs = %d, want 1", n)
	}
	if got := app.aiNextRound.Sub(base); got < 179*time.Minute || got > 185*time.Minute {
		t.Fatalf("next round was not re-rolled to the upper bound: next=%v base=%v delta=%v", app.aiNextRound, base, got)
	}

	// Turning the master switch off clears the pending slot.
	if err := app.updateSettings(context.Background(), map[string]string{"ai_enabled": "0"}); err != nil {
		t.Fatal(err)
	}
	app.aiMaybeScheduled(base.Add(2 * time.Hour))
	if !app.aiNextRound.IsZero() {
		t.Fatalf("next round not cleared while disabled: %v", app.aiNextRound)
	}
}

// TestAIPostAllowedParsesStoredTime covers blank / malformed / past / future
// values of the persisted post cooldown timestamp.
func TestAIPostAllowedParsesStoredTime(t *testing.T) {
	now := time.Now().UTC()
	if !aiPostAllowed(map[string]string{}, now) {
		t.Error("empty ai_next_post_at should allow posting")
	}
	if !aiPostAllowed(map[string]string{"ai_next_post_at": "not-a-time"}, now) {
		t.Error("malformed ai_next_post_at should allow posting")
	}
	if aiPostAllowed(map[string]string{"ai_next_post_at": now.Add(time.Minute).Format(db.TimeLayout)}, now) {
		t.Error("future ai_next_post_at should block posting")
	}
	if !aiPostAllowed(map[string]string{"ai_next_post_at": now.Add(-time.Minute).Format(db.TimeLayout)}, now) {
		t.Error("past ai_next_post_at should allow posting")
	}
}
