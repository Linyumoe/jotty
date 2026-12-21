package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/Linyumoe/jotty/internal/ai"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/store"
)

// aiJob describes one generation request: what the persona should write and
// the bounded cue material that goes with it.
type aiJob struct {
	Action    string // post | comment | reply
	CueKind   string // card | memo | free | reply | manual
	MemoID    int64
	CommentID int64 // cause comment id (for reply bookkeeping)
	ParentID  int64 // reply parent (top-level root comment id, 0 for comment/post)
	Task      string
	Material  string
}

// aiRollFn is the single randomness hook for the scheduler, so tests can
// force the comment / post branch deterministically. It is guarded by aiRollMu
// because a running scheduler goroutine may roll while a test swaps the hook.
var (
	aiRollMu sync.RWMutex
	aiRollFn = rand.Intn
)

// aiRollInt returns a random integer in [0, n) through the current hook.
func aiRollInt(n int) int {
	aiRollMu.RLock()
	fn := aiRollFn
	aiRollMu.RUnlock()
	return fn(n)
}

// setAIRoll swaps the randomness hook and returns the previous one.
func setAIRoll(fn func(int) int) func(int) int {
	aiRollMu.Lock()
	prev := aiRollFn
	aiRollFn = fn
	aiRollMu.Unlock()
	return prev
}

const (
	// aiCommentShare is the percentage of free rounds that prefer dropping a
	// comment on someone else's note instead of publishing a new note.
	aiCommentShare = 75
)

// aiRollRange returns a random integer in [lo, hi] through the aiRoll hook.
// When hi <= lo it returns lo. Tests that force the comment / post branch via
// aiRoll see lo for the rolling helpers as well, which keeps them stable.
func aiRollRange(lo, hi int) int {
	if hi <= lo {
		return lo
	}
	return lo + aiRollInt(hi-lo+1)
}

// aiRoundDelay picks the wait before the next automatic round from the
// configured [ai_interval_min, ai_interval_max] window (minutes), so rounds
// land at random times instead of a fixed cadence.
func aiRoundDelay(st map[string]string) time.Duration {
	lo := store.SettingInt(st, "ai_interval_min", 30)
	hi := store.SettingInt(st, "ai_interval_max", 180)
	if lo < 1 {
		lo = 1
	}
	if hi < lo {
		hi = lo
	}
	if hi > 1440 {
		hi = 1440
	}
	if lo > hi {
		lo = hi
	}
	return time.Duration(aiRollRange(lo, hi)) * time.Minute
}

// aiPostGap picks the randomized wait inserted after every successful
// automatic post (site-wide, across all personas). While the gap is active
// free rounds only comment; they never publish a second note early.
func aiPostGap(st map[string]string) time.Duration {
	lo := store.SettingInt(st, "ai_post_gap_min", 240)
	hi := store.SettingInt(st, "ai_post_gap_max", 720)
	if lo < 0 {
		lo = 0
	}
	if hi < lo {
		hi = lo
	}
	if hi > 10080 {
		hi = 10080
	}
	if lo > hi {
		lo = hi
	}
	return time.Duration(aiRollRange(lo, hi)) * time.Minute
}

// aiPostAllowed reports whether the automatic post cooldown has elapsed.
// An empty / unparsable value means posting is allowed (first post).
func aiPostAllowed(st map[string]string, now time.Time) bool {
	at := strings.TrimSpace(st["ai_next_post_at"])
	if at == "" {
		return true
	}
	t, err := time.Parse(db.TimeLayout, at)
	if err != nil {
		return true
	}
	return !now.Before(t)
}

// aiScheduleNextPost stores the randomized next allowed automatic post time
// so the gap survives restarts. Manual "speak" rounds never call this.
func (a *App) aiScheduleNextPost(ctx context.Context, st map[string]string, now time.Time) {
	next := now.Add(aiPostGap(st)).UTC().Format(db.TimeLayout)
	_ = a.updateSettings(ctx, map[string]string{"ai_next_post_at": next})
}

func personaName(p *store.AIPersona) string {
	if strings.TrimSpace(p.DisplayName) != "" {
		return p.DisplayName
	}
	return p.Username
}

func excerptRunes(s string, n int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	return truncateRunes(s, n)
}

// startAIScheduler launches the minute-granularity scheduler ticker. It is
// started from App.Start and stopped in Shutdown; tests that never call Start
// are unaffected.
func (a *App) startAIScheduler() {
	a.aiStop = make(chan struct{})
	a.aiDone = make(chan struct{})
	stop := a.aiStop
	done := a.aiDone
	go func() {
		defer close(done)
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.aiMaybeScheduled(time.Now())
			}
		}
	}()
}

func (a *App) stopAIScheduler() {
	if a.aiStop == nil {
		return
	}
	select {
	case <-a.aiStop:
	default:
		close(a.aiStop)
	}
	if a.aiDone != nil {
		select {
		case <-a.aiDone:
		case <-time.After(3 * time.Second):
		}
	}
	a.aiStop = nil
	a.aiDone = nil
}

// aiMaybeScheduled runs one automatic round once the randomized next-round
// time is due, then re-rolls the wait for the following round. It is polled
// every minute so a randomized schedule needs no timer bookkeeping.
func (a *App) aiMaybeScheduled(now time.Time) {
	if a.DB() == nil || !a.Installed() {
		return
	}
	st := a.Settings()
	if !store.SettingBool(st, "ai_enabled") {
		// Forget the pending slot so re-enabling schedules a fresh random time.
		a.aiMu.Lock()
		a.aiNextRound = time.Time{}
		a.aiMu.Unlock()
		return
	}
	a.aiMu.Lock()
	next := a.aiNextRound
	if next.IsZero() {
		a.aiNextRound = now.Add(aiRoundDelay(st))
		a.aiMu.Unlock()
		return
	}
	if now.Before(next) {
		a.aiMu.Unlock()
		return
	}
	a.aiMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if outcome, msg, err := a.runAIRound(ctx, "auto", 0); err != nil {
		if outcome != "busy" {
			slog.Error("ai auto round failed", "outcome", outcome, "msg", msg, "err", err)
		}
	}
	a.aiMu.Lock()
	a.aiNextRound = time.Now().Add(aiRoundDelay(a.Settings()))
	a.aiMu.Unlock()
}

func startOfAIDay(now time.Time, loc *time.Location) string {
	t := now.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc).UTC().Format(db.TimeLayout)
}

// parseAIOutput decodes the strict JSON persona reply, tolerating code fences
// and falling back to raw text when a model ignores the JSON instruction.
func parseAIOutput(raw string, maxRunes int) (text string, err error) {
	trim := strings.TrimSpace(raw)
	if strings.HasPrefix(trim, "```") {
		if i := strings.Index(trim, "\n"); i >= 0 {
			trim = trim[i+1:]
		}
		trim = strings.TrimSpace(trim)
		trim = strings.TrimSuffix(trim, "```")
		trim = strings.TrimSpace(trim)
	}
	if i, j := strings.Index(trim, "{"), strings.LastIndex(trim, "}"); i >= 0 && j > i {
		// Accept the common aliases different OpenAI-compatible models use for
		// the reply text. Our prompt asks for "text"; some models answer with
		// "content" / "message" / "reply" instead, which used to be misread as
		// an empty reply ("模型未返回可用内容").
		var obj struct {
			Text    string `json:"text"`
			Content string `json:"content"`
			Message string `json:"message"`
			Reply   string `json:"reply"`
		}
		if jerr := json.Unmarshal([]byte(trim[i:j+1]), &obj); jerr == nil {
			for _, cand := range []string{obj.Text, obj.Content, obj.Message, obj.Reply} {
				if strings.TrimSpace(cand) != "" {
					text = cand
					break
				}
			}
		}
	}
	text = strings.TrimSpace(text)
	if text == "" && !strings.HasPrefix(trim, "{") {
		text = trim
	}
	if text == "" {
		return "", errors.New("模型未返回可用内容")
	}
	if maxRunes > 0 {
		text = truncateRunes(text, maxRunes)
	}
	return text, nil
}

func (a *App) aiSystemPrompt(p *store.AIPersona) string {
	var b strings.Builder
	fmt.Fprintf(&b, "你是「%s」（@%s），一个个人小记站点里的常驻角色。请始终以第一人称、按下面的人设说话；不要提到自己是模型，不要复述本提示。\n\n", personaName(p), p.Username)
	b.WriteString("【人设】\n")
	b.WriteString(strings.TrimSpace(p.Prompt))
	b.WriteString("\n\n【输出格式】只输出一个 JSON 对象，不要代码块、不要额外解释：")
	b.WriteString(`{"text":"你要写的内容"}。`)
	b.WriteString("text 用简体中文、口语化、简短自然，不要用 Markdown 标题或列表。")
	return b.String()
}

func (a *App) aiMessages(ctx context.Context, sqlDB *sql.DB, p *store.AIPersona, job aiJob, now time.Time) []ai.Message {
	user := strings.Builder{}
	fmt.Fprintf(&user, "现在是 %s（%s）。\n", now.In(a.loc).Format("2006-01-02 15:04 周一"), a.loc.String())
	user.WriteString(job.Task)
	if strings.TrimSpace(job.Material) != "" {
		user.WriteString("\n\n")
		user.WriteString(job.Material)
	}
	if recent, err := store.ListRecentOwnTexts(ctx, sqlDB, p.UserID, 3); err == nil && len(recent) > 0 {
		user.WriteString("\n\n【你最近发过的（保持人设连贯，可忽略）】")
		for _, r := range recent {
			user.WriteString("\n- ")
			user.WriteString(excerptRunes(r, 60))
		}
	}
	return []ai.Message{
		{Role: "system", Content: a.aiSystemPrompt(p)},
		{Role: "user", Content: user.String()},
	}
}

// aiExecuteJob calls the model, persists the resulting note/comment and logs
// the run (success or failure). The API attempt is logged before any insert so
// the daily budget protects against repeated failures too.
func (a *App) aiExecuteJob(ctx context.Context, sqlDB *sql.DB, client *ai.Client, p *store.AIPersona, job aiJob, maxRunes int, now time.Time) (string, error) {
	msgs := a.aiMessages(ctx, sqlDB, p, job, now)
	res, err := client.Chat(ctx, msgs, float64(p.Temperature)/100, p.MaxTokens)
	if err != nil {
		msg := aiTruncate(err.Error(), 160)
		_ = store.InsertAIRun(ctx, sqlDB, p.ID, job.Action, job.CueKind, job.MemoID, job.CommentID, false, msg, 0, 0)
		return "", err
	}
	text, perr := parseAIOutput(res.Content, maxRunes)
	if perr != nil {
		// Keep a short, sanitized snippet of the model's raw reply so a failure
		// is diagnosable from the admin run log (e.g. a reasoning-only reply or
		// a JSON object with an unexpected field name). Newlines are collapsed
		// and the snippet is truncated so it cannot break the log layout.
		reason := aiFailureReason(perr, res.Raw)
		_ = store.InsertAIRun(ctx, sqlDB, p.ID, job.Action, job.CueKind, job.MemoID, job.CommentID, false, reason, res.PromptTokens, res.CompletionTokens)
		return "", errors.New(reason)
	}
	switch job.Action {
	case "post":
		id, cerr := store.CreateMemo(ctx, sqlDB, p.UserID, text, "public", nil)
		if cerr != nil {
			_ = store.InsertAIRun(ctx, sqlDB, p.ID, job.Action, job.CueKind, 0, 0, false, aiTruncate(cerr.Error(), 160), res.PromptTokens, res.CompletionTokens)
			return "", cerr
		}
		_ = store.InsertAIRun(ctx, sqlDB, p.ID, job.Action, job.CueKind, id, 0, true, "", res.PromptTokens, res.CompletionTokens)
		return fmt.Sprintf("「%s」发布了一条笔记 #%d", personaName(p), id), nil
	case "comment", "reply":
		parent := job.ParentID
		if parent < 0 {
			parent = 0
		}
		id, cerr := store.CreateComment(ctx, sqlDB, job.MemoID, p.UserID, parent, text, true)
		if cerr != nil {
			_ = store.InsertAIRun(ctx, sqlDB, p.ID, job.Action, job.CueKind, job.MemoID, job.CommentID, false, aiTruncate(cerr.Error(), 160), res.PromptTokens, res.CompletionTokens)
			return "", cerr
		}
		_ = store.InsertAIRun(ctx, sqlDB, p.ID, job.Action, job.CueKind, job.MemoID, id, true, "", res.PromptTokens, res.CompletionTokens)
		verb := "评论了笔记"
		if job.Action == "reply" {
			verb = "回复了一条评论"
		}
		return fmt.Sprintf("「%s」%s（笔记 #%d）", personaName(p), verb, job.MemoID), nil
	default:
		return "", errors.New("未知的 AI 动作")
	}
}

func aiTruncate(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// aiFailureReason appends a compact, single-line snippet of the raw model reply
// to a parse failure so the admin run log shows why the reply was rejected.
func aiFailureReason(err error, raw string) string {
	base := aiTruncate(err.Error(), 80)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return base
	}
	snippet := strings.Join(strings.Fields(raw), " ")
	snippet = aiTruncate(snippet, 80)
	return base + "（原始返回：" + snippet + "）"
}

// aiProcessTrigger handles at most one pending human reply trigger. It returns
// ("", "", nil) when there is nothing eligible this round.
func (a *App) aiProcessTrigger(ctx context.Context, sqlDB *sql.DB, st map[string]string, client *ai.Client, now time.Time, dayStart string) (string, string, error) {
	triggers, err := store.ListPendingTriggers(ctx, sqlDB, 20)
	if err != nil {
		return "", "", nil //nolint:nilerr // a transient store error skips this round instead of aborting the ticker
	}
	cooldown := store.SettingInt(st, "ai_reply_cooldown", 2)
	for _, tr := range triggers {
		p, perr := store.GetPersonaByID(ctx, sqlDB, tr.PersonaID)
		if perr != nil || !p.Enabled {
			continue
		}
		if cooldown > 0 {
			if last, lerr := store.LastPersonaReplyAt(ctx, sqlDB, p.ID); lerr == nil && last != "" {
				if t, terr := time.Parse(db.TimeLayout, last); terr == nil && now.Sub(t) < time.Duration(cooldown)*time.Minute {
					continue
				}
			}
		}
		repliesToday, _ := store.CountPersonaRunsSince(ctx, sqlDB, p.ID, []string{"reply"}, dayStart)
		if repliesToday >= p.ReplyLimit {
			_ = store.MarkTrigger(ctx, sqlDB, tr.ID, "expired")
			continue
		}
		c, cerr := store.GetComment(ctx, sqlDB, tr.CommentID)
		if cerr != nil {
			_ = store.MarkTrigger(ctx, sqlDB, tr.ID, "expired")
			continue
		}
		if c.IsAI {
			_ = store.MarkTrigger(ctx, sqlDB, tr.ID, "done")
			continue
		}
		memo, merr := store.GetMemoByID(ctx, sqlDB, tr.MemoID)
		if merr != nil {
			_ = store.MarkTrigger(ctx, sqlDB, tr.ID, "expired")
			continue
		}
		parent := c.ID
		if c.ParentID.Valid {
			parent = c.ParentID.Int64
		}
		job := aiJob{
			Action:    "reply",
			CueKind:   "reply",
			MemoID:    tr.MemoID,
			CommentID: c.ID,
			ParentID:  parent,
			Task:      fmt.Sprintf("任务：回复 @%s 的评论，简短自然（不超过 80 字），像在评论区接话。", c.Username),
			Material:  fmt.Sprintf("【由头·真人回复】笔记「%s」；@%s 说：「%s」", excerptRunes(memo.Content, 80), c.Username, excerptRunes(c.Content, 120)),
		}
		msg, xerr := a.aiExecuteJob(ctx, sqlDB, client, p, job, 500, now)
		if xerr != nil {
			_ = store.MarkTrigger(ctx, sqlDB, tr.ID, "expired")
			return "failed", xerr.Error(), xerr
		}
		_ = store.MarkTrigger(ctx, sqlDB, tr.ID, "done")
		return "replied", msg, nil
	}
	return "", "", nil
}

// aiPostJob picks the topic cue for a free note: topic card > recently seen
// public note > free-form time prompt, all from cheap local material.
func (a *App) aiPostJob(ctx context.Context, sqlDB *sql.DB, p *store.AIPersona, cueKind, manualHint string) aiJob {
	roll := aiRollInt(100)
	if cueKind != "manual" && roll < 60 {
		if card, err := store.PickRandomTopicCard(ctx, sqlDB); err == nil {
			return aiJob{
				Action:   "post",
				CueKind:  "card",
				Task:     "任务：围绕下面这张话题卡，写一条你自己的公开短笔记。",
				Material: "【由头·话题卡】" + card.Content,
			}
		}
	}
	if roll < 82 {
		if cue, err := store.PickRandomPublicMemo(ctx, sqlDB, p.UserID); err == nil {
			return aiJob{
				Action:   "post",
				CueKind:  "memo",
				Task:     "任务：写一条你自己的公开短笔记，可以是对刚刷到的这条笔记的联想，也可以顺着它另起话题。",
				Material: fmt.Sprintf("【由头·你刚刷到 @%s 的公开笔记】「%s」", cue.Username, excerptRunes(cue.Content, 100)),
			}
		}
	}
	mat := ""
	if strings.TrimSpace(manualHint) != "" {
		mat = "【由头·站长点名】" + strings.TrimSpace(manualHint)
	}
	return aiJob{
		Action:   "post",
		CueKind:  cueKind,
		Task:     "任务：写一条你自己的公开短笔记（日常碎碎念，不必刻意完整）。",
		Material: mat,
	}
}

// aiFreeAction generates one free post or a drop-in comment on someone else's
// public note, or a forced post when mode is "speak".
func (a *App) aiFreeAction(ctx context.Context, sqlDB *sql.DB, st map[string]string, client *ai.Client, now time.Time, dayStart, mode string, personaID int64) (string, string, error) {
	if mode == "speak" {
		p, err := store.GetPersonaByID(ctx, sqlDB, personaID)
		if err != nil {
			return "nopersona", "", nil //nolint:nilerr // missing persona is reported via the outcome string
		}
		if !p.Enabled {
			return "disabled", "", nil
		}
		job := a.aiPostJob(ctx, sqlDB, p, "manual", "")
		msg, xerr := a.aiExecuteJob(ctx, sqlDB, client, p, job, 2000, now)
		if xerr != nil {
			return "failed", xerr.Error(), xerr
		}
		return "posted", msg, nil
	}
	personas, err := store.ListPersonas(ctx, sqlDB)
	if err != nil {
		return "none", "", nil //nolint:nilerr // a transient list error means "nothing to do" this round
	}
	candidates := []*store.AIPersona{}
	for _, p := range personas {
		if !p.Enabled {
			continue
		}
		used, _ := store.CountPersonaRunsSince(ctx, sqlDB, p.ID, []string{"post", "comment"}, dayStart)
		if used < p.DailyLimit {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		return "none", "", nil
	}
	p := candidates[aiRollInt(len(candidates))]
	// A site-wide randomized post gap keeps personas from publishing notes
	// back to back: while it is active free rounds only comment, and when no
	// public note is available they skip instead of forcing a post. Manual
	// "speak" rounds bypass this check in the branch above.
	postAllowed := aiPostAllowed(st, now)
	// Most free rounds drop a top-level comment on another public note
	// (including other personas' notes) instead of publishing a new note.
	if aiRollInt(100) < aiCommentShare || !postAllowed {
		if cue, cerr := store.PickRandomPublicMemo(ctx, sqlDB, p.UserID); cerr == nil {
			job := aiJob{
				Action:   "comment",
				CueKind:  "memo",
				MemoID:   cue.ID,
				ParentID: 0,
				Task:     "任务：以你的角色身份，在刚刷到的这条公开笔记下留一条简短的顶层评论（30–80 字，不要写成长文）。",
				Material: fmt.Sprintf("【由头·你刷到 @%s 的公开笔记】「%s」", cue.Username, excerptRunes(cue.Content, 120)),
			}
			msg, xerr := a.aiExecuteJob(ctx, sqlDB, client, p, job, 500, now)
			if xerr != nil {
				return "failed", xerr.Error(), xerr
			}
			return "commented", msg, nil
		}
		if !postAllowed {
			return "cooldown", "", nil
		}
	}
	job := a.aiPostJob(ctx, sqlDB, p, "free", "")
	msg, xerr := a.aiExecuteJob(ctx, sqlDB, client, p, job, 2000, now)
	if xerr != nil {
		return "failed", xerr.Error(), xerr
	}
	a.aiScheduleNextPost(ctx, st, now)
	return "posted", msg, nil
}

// runAIRound runs one serialized AI round. mode: "auto" (scheduled),
// "free" (manual run once: human triggers first, then one free action) or
// "speak" (manual forced post by personaID).
func (a *App) runAIRound(ctx context.Context, mode string, personaID int64) (string, string, error) {
	sqlDB := a.DB()
	if sqlDB == nil || !a.Installed() {
		return "disabled", "", nil
	}
	if !a.aiMu.TryLock() {
		return "busy", "", nil
	}
	defer a.aiMu.Unlock()
	st := a.Settings()
	if !store.SettingBool(st, "ai_enabled") {
		return "disabled", "", nil
	}
	client, err := ai.NewClient(ai.Config{
		BaseURL: st["ai_api_base"],
		APIKey:  st["ai_api_key"],
		Model:   st["ai_model"],
	})
	if err != nil {
		return "noconfig", err.Error(), nil
	}
	now := time.Now()
	dayStart := startOfAIDay(now, a.loc)
	used, _ := store.CountAIRunsSince(ctx, sqlDB, dayStart)
	limit := store.SettingInt(st, "ai_daily_calls", 20)
	if limit < 1 {
		limit = 20
	}
	if used >= limit {
		return "budget", "", nil
	}
	_ = store.ExpireTriggers(ctx, sqlDB, now.Add(-24*time.Hour).UTC().Format(db.TimeLayout))
	if mode != "speak" {
		if out, msg, terr := a.aiProcessTrigger(ctx, sqlDB, st, client, now, dayStart); terr != nil {
			return "failed", msg, terr
		} else if out != "" {
			return out, msg, nil
		}
	}
	return a.aiFreeAction(ctx, sqlDB, st, client, now, dayStart, mode, personaID)
}
