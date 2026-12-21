package server

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Linyumoe/jotty/internal/ai"
	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/demo"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// AdminAIPersonaView is one persona card on the AI roles admin page.
type AdminAIPersonaView struct {
	P            *store.AIPersona
	Name         string
	TempText     string
	FreeToday    int
	RepliesToday int
	Avatar       AvatarView
	HasAvatar    bool
}

// AdminAIRunView is one row of the recent AI call log.
type AdminAIRunView struct {
	ID          int64
	PersonaName string
	ActionLabel string
	CueLabel    string
	OK          bool
	Error       string
	Tokens      int
	TimeText    string
	TimeAbs     string
	MemoID      int64
}

// AdminAIPersonaCreateForm keeps the raw values typed into the "new persona"
// form so a validation error re-renders them instead of wiping the form.
type AdminAIPersonaCreateForm struct {
	Username    string
	DisplayName string
	Temperature string
	MaxTokens   string
	DailyLimit  string
	ReplyLimit  string
	Prompt      string
	Enabled     bool
}

// AdminAIPage is the AI roles management page model.
type AdminAIPage struct {
	PageBase
	Enabled       bool
	APIBase       string
	Model         string
	APIKeySet     bool
	DailyCalls    int
	IntervalMin   int
	IntervalMax   int
	PostGapMin    int
	PostGapMax    int
	ReplyCooldown int
	Errors        map[string]string
	Personas      []AdminAIPersonaView
	Cards         []*store.TopicCard
	Runs          []AdminAIRunView
	Presets       []ai.PersonaPreset
	Create        AdminAIPersonaCreateForm
	CreateOpen    bool
	EditID        int64
}

func aiActionLabel(action string) string {
	switch action {
	case "post":
		return "发笔记"
	case "comment":
		return "评论"
	case "reply":
		return "回复"
	}
	return action
}

func aiCueLabel(cue string) string {
	switch cue {
	case "card":
		return "话题卡"
	case "memo":
		return "刷到笔记"
	case "free":
		return "自由发挥"
	case "reply":
		return "真人回复"
	case "manual":
		return "手动触发"
	}
	return cue
}

func (a *App) buildAdminAIPage(r *http.Request, ok string, errs map[string]string) *AdminAIPage {
	st := a.Settings()
	b := a.newBase(r, "admin_ai", "AI 角色", "admin")
	b.setFlash(ok)
	b.AdminTab = "ai"
	if errs == nil {
		errs = map[string]string{}
	}
	page := &AdminAIPage{
		PageBase:      b,
		Enabled:       store.SettingBool(st, "ai_enabled"),
		APIBase:       st["ai_api_base"],
		Model:         st["ai_model"],
		APIKeySet:     strings.TrimSpace(st["ai_api_key"]) != "",
		DailyCalls:    store.SettingInt(st, "ai_daily_calls", 20),
		IntervalMin:   store.SettingInt(st, "ai_interval_min", 30),
		IntervalMax:   store.SettingInt(st, "ai_interval_max", 180),
		PostGapMin:    store.SettingInt(st, "ai_post_gap_min", 240),
		PostGapMax:    store.SettingInt(st, "ai_post_gap_max", 720),
		ReplyCooldown: store.SettingInt(st, "ai_reply_cooldown", 2),
		Errors:        errs,
		Presets:       ai.PersonaPresets,
		Create: AdminAIPersonaCreateForm{
			Temperature: "0.8",
			MaxTokens:   "300",
			DailyLimit:  "3",
			ReplyLimit:  "10",
			Enabled:     true,
		},
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		return page
	}
	ctx := r.Context()
	now := time.Now()
	dayStart := startOfAIDay(now, a.loc)
	if personas, err := store.ListPersonas(ctx, sqlDB); err == nil {
		for _, p := range personas {
			view := AdminAIPersonaView{P: p, Name: personaName(p), TempText: fmt.Sprintf("%.2f", float64(p.Temperature)/100)}
			view.FreeToday, _ = store.CountPersonaRunsSince(ctx, sqlDB, p.ID, []string{"post", "comment"}, dayStart)
			view.RepliesToday, _ = store.CountPersonaRunsSince(ctx, sqlDB, p.ID, []string{"reply"}, dayStart)
			view.HasAvatar = p.AvatarKey.Valid && strings.TrimSpace(p.AvatarKey.String) != ""
			view.Avatar = AvatarView{Initial: initialOf(view.Name), Color: demo.AvatarColor(p.Username), Name: view.Name, Size: "lg", URL: avatarURL(p.AvatarKey)}
			page.Personas = append(page.Personas, view)
		}
	}
	if cards, err := store.ListTopicCards(ctx, sqlDB); err == nil {
		page.Cards = cards
	}
	if runs, err := store.ListRecentAIRuns(ctx, sqlDB, 20); err == nil {
		for _, run := range runs {
			t := parseStoredTime(run.CreatedAt)
			page.Runs = append(page.Runs, AdminAIRunView{
				ID:          run.ID,
				PersonaName: run.PersonaName,
				ActionLabel: aiActionLabel(run.Action),
				CueLabel:    aiCueLabel(run.CueKind),
				OK:          run.OK,
				Error:       run.Error,
				Tokens:      run.PromptTokens + run.CompletionTokens,
				TimeText:    relTime(t, now, a.loc),
				TimeAbs:     formatAbs(t, a.loc),
				MemoID:      run.MemoID,
			})
		}
	}
	return page
}

func (a *App) handleAdminAI(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_ai", http.StatusOK, a.buildAdminAIPage(r, r.URL.Query().Get("ok"), nil))
}

func parseAITemp(raw string) (int, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || v < 0 || v > 1.5 {
		return 0, false
	}
	return int(math.Round(v * 100)), true
}

func parseAIInt(raw string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(raw))
}

func (a *App) handleAdminAISettingsPost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	page := a.buildAdminAIPage(r, "", map[string]string{})
	page.Enabled = r.PostFormValue("ai_enabled") == "1"
	page.APIBase = strings.TrimSpace(r.PostFormValue("ai_api_base"))
	page.Model = strings.TrimSpace(r.PostFormValue("ai_model"))
	if len([]rune(page.APIBase)) > 200 || len([]rune(page.Model)) > 80 {
		page.Errors["general"] = "接口地址或模型名称过长"
	}
	if u, err := url.Parse(page.APIBase); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		page.Errors["ai_api_base"] = "接口地址需为 http(s) URL，例如 https://api.deepseek.com/v1"
	}
	if strings.TrimSpace(page.Model) == "" {
		page.Errors["ai_model"] = "请填写模型名称"
	}
	if n, err := parseAIInt(r.PostFormValue("ai_daily_calls")); err != nil || n < 1 || n > 1000 {
		page.Errors["ai_daily_calls"] = "每日调用上限需为 1–1000 的整数"
	} else {
		page.DailyCalls = n
	}
	if n, err := parseAIInt(r.PostFormValue("ai_interval_min")); err != nil || n < 5 || n > 1440 {
		page.Errors["ai_interval_min"] = "轮班最短间隔需为 5–1440 分钟的整数"
	} else {
		page.IntervalMin = n
	}
	if n, err := parseAIInt(r.PostFormValue("ai_interval_max")); err != nil || n < 5 || n > 1440 {
		page.Errors["ai_interval_max"] = "轮班最长间隔需为 5–1440 分钟的整数"
	} else {
		page.IntervalMax = n
	}
	if _, bad := page.Errors["ai_interval_min"]; !bad {
		if _, badMax := page.Errors["ai_interval_max"]; !badMax && page.IntervalMax < page.IntervalMin {
			page.Errors["ai_interval_max"] = "轮班最长间隔不能小于最短间隔"
		}
	}
	if n, err := parseAIInt(r.PostFormValue("ai_post_gap_min")); err != nil || n < 0 || n > 10080 {
		page.Errors["ai_post_gap_min"] = "发帖最短间隔需为 0–10080 分钟的整数"
	} else {
		page.PostGapMin = n
	}
	if n, err := parseAIInt(r.PostFormValue("ai_post_gap_max")); err != nil || n < 0 || n > 10080 {
		page.Errors["ai_post_gap_max"] = "发帖最长间隔需为 0–10080 分钟的整数"
	} else {
		page.PostGapMax = n
	}
	if _, bad := page.Errors["ai_post_gap_min"]; !bad {
		if _, badMax := page.Errors["ai_post_gap_max"]; !badMax && page.PostGapMax < page.PostGapMin {
			page.Errors["ai_post_gap_max"] = "发帖最长间隔不能小于最短间隔"
		}
	}
	if n, err := parseAIInt(r.PostFormValue("ai_reply_cooldown")); err != nil || n < 0 || n > 1440 {
		page.Errors["ai_reply_cooldown"] = "回复冷却需为 0–1440 分钟的整数"
	} else {
		page.ReplyCooldown = n
	}
	if len(page.Errors) > 0 {
		a.render(w, r, "admin_ai", http.StatusBadRequest, page)
		return
	}
	st := a.Settings()
	newKey := strings.TrimSpace(r.PostFormValue("ai_api_key"))
	if r.PostFormValue("ai_api_key_clear") == "1" {
		newKey = ""
	} else if newKey == "" {
		newKey = st["ai_api_key"] // blank input keeps the stored key
	}
	if len(newKey) > 300 {
		page.Errors["ai_api_key"] = "API Key 过长"
		a.render(w, r, "admin_ai", http.StatusBadRequest, page)
		return
	}
	vals := map[string]string{
		"ai_enabled":        boolBit(page.Enabled),
		"ai_api_base":       page.APIBase,
		"ai_api_key":        newKey,
		"ai_model":          page.Model,
		"ai_daily_calls":    strconv.Itoa(page.DailyCalls),
		"ai_interval_min":   strconv.Itoa(page.IntervalMin),
		"ai_interval_max":   strconv.Itoa(page.IntervalMax),
		"ai_post_gap_min":   strconv.Itoa(page.PostGapMin),
		"ai_post_gap_max":   strconv.Itoa(page.PostGapMax),
		"ai_reply_cooldown": strconv.Itoa(page.ReplyCooldown),
	}
	if err := a.updateSettings(r.Context(), vals); err != nil {
		page.Errors["general"] = "保存失败，请稍后重试"
		a.render(w, r, "admin_ai", http.StatusInternalServerError, page)
		return
	}
	a.adminLog(r, "ai.settings", fmt.Sprintf("更新 AI 设置：开关=%s 模型=%s 每日上限=%d 轮班间隔=%d–%d 分钟 发帖间隔=%d–%d 分钟", boolBit(page.Enabled), page.Model, page.DailyCalls, page.IntervalMin, page.IntervalMax, page.PostGapMin, page.PostGapMax))
	http.Redirect(w, r, "/admin/ai?ok=ai_saved", http.StatusSeeOther)
}

// parsePersonaForm reads and validates the shared persona fields.
func parsePersonaForm(r *http.Request, page *AdminAIPage) (prompt string, enabled bool, temp, maxTokens, dailyLimit, replyLimit int, ok bool) {
	prompt = strings.TrimSpace(r.PostFormValue("prompt"))
	if n := len([]rune(prompt)); n < 1 || n > 2000 {
		page.Errors["prompt"] = "人设提示词需为 1–2000 个字符"
	}
	enabled = r.PostFormValue("enabled") == "1"
	var tempOK bool
	temp, tempOK = parseAITemp(r.PostFormValue("temperature"))
	if !tempOK {
		page.Errors["temperature"] = "温度需在 0–1.5 之间（例如 0.8）"
	}
	var err error
	if maxTokens, err = parseAIInt(r.PostFormValue("max_tokens")); err != nil || maxTokens < 64 || maxTokens > 2000 {
		page.Errors["max_tokens"] = "最大输出 token 需为 64–2000 的整数"
	}
	if dailyLimit, err = parseAIInt(r.PostFormValue("daily_limit")); err != nil || dailyLimit < 0 || dailyLimit > 100 {
		page.Errors["daily_limit"] = "每日主动发言上限需为 0–100 的整数"
	}
	if replyLimit, err = parseAIInt(r.PostFormValue("reply_limit")); err != nil || replyLimit < 0 || replyLimit > 100 {
		page.Errors["reply_limit"] = "每日回复真人的上限需为 0–100 的整数"
	}
	if len(page.Errors) > 0 {
		// Edit forms live in per-persona <details> blocks without per-field
		// error slots, so mirror the first error into the general banner:
		// an invalid persona save must never fail silently.
		if _, has := page.Errors["general"]; !has {
			for _, key := range []string{"prompt", "temperature", "max_tokens", "daily_limit", "reply_limit"} {
				if msg, ok := page.Errors[key]; ok {
					page.Errors["general"] = msg
					break
				}
			}
		}
	}
	return prompt, enabled, temp, maxTokens, dailyLimit, replyLimit, len(page.Errors) == 0
}

func (a *App) handleAdminAIPersonaCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	page := a.buildAdminAIPage(r, "", map[string]string{})
	// Keep what the owner typed so a validation error does not wipe the form.
	page.Create = AdminAIPersonaCreateForm{
		Username:    strings.TrimSpace(r.PostFormValue("username")),
		DisplayName: strings.TrimSpace(r.PostFormValue("display_name")),
		Temperature: strings.TrimSpace(r.PostFormValue("temperature")),
		MaxTokens:   strings.TrimSpace(r.PostFormValue("max_tokens")),
		DailyLimit:  strings.TrimSpace(r.PostFormValue("daily_limit")),
		ReplyLimit:  strings.TrimSpace(r.PostFormValue("reply_limit")),
		Prompt:      strings.TrimSpace(r.PostFormValue("prompt")),
		Enabled:     r.PostFormValue("enabled") == "1",
	}
	page.CreateOpen = true
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	username, uerr := auth.ValidateUsername(r.PostFormValue("username"))
	if uerr != nil {
		page.Errors["username"] = uerr.Error()
	}
	display, derr := auth.ValidateDisplayName(auth.NormalizeDisplayName(r.PostFormValue("display_name")))
	if derr != nil {
		page.Errors["display_name"] = derr.Error()
	}
	prompt, enabled, temp, maxTokens, dailyLimit, replyLimit, ok := parsePersonaForm(r, page)
	if !ok {
		a.render(w, r, "admin_ai", http.StatusBadRequest, page)
		return
	}
	pwd, err := auth.RandomToken(24)
	if err != nil {
		page.Errors["general"] = "创建账号失败，请稍后重试"
		a.render(w, r, "admin_ai", http.StatusInternalServerError, page)
		return
	}
	hash, err := auth.HashPassword(pwd)
	if err != nil {
		page.Errors["general"] = "创建账号失败，请稍后重试"
		a.render(w, r, "admin_ai", http.StatusInternalServerError, page)
		return
	}
	u, err := store.CreateUser(r.Context(), sqlDB, username, display, hash)
	if err != nil {
		if errors.Is(err, store.ErrUsernameTaken) {
			page.Errors["username"] = "该用户名已被占用"
			a.render(w, r, "admin_ai", http.StatusBadRequest, page)
			return
		}
		page.Errors["general"] = "创建账号失败，请稍后重试"
		a.render(w, r, "admin_ai", http.StatusInternalServerError, page)
		return
	}
	if _, err := store.CreatePersona(r.Context(), sqlDB, u.ID, prompt, enabled, temp, maxTokens, dailyLimit, replyLimit); err != nil {
		// Do not leave an orphaned account behind when the persona row failed.
		_, _, _, _ = store.DeleteUserCascade(r.Context(), sqlDB, u.ID)
		page.Errors["general"] = "创建 AI 角色失败，请稍后重试"
		a.render(w, r, "admin_ai", http.StatusInternalServerError, page)
		return
	}
	a.adminLog(r, "ai.persona.create", "创建 AI 角色 @"+username+"（"+display+"）")
	http.Redirect(w, r, "/admin/ai?ok=ai_persona_created", http.StatusSeeOther)
}

func personaIDFromPath(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "角色编号无效", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func (a *App) handleAdminAIPersonaUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := personaIDFromPath(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	page := a.buildAdminAIPage(r, "", map[string]string{})
	if a.DB() == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	if _, err := store.GetPersonaByID(r.Context(), a.DB(), id); err != nil {
		http.Error(w, "角色不存在", http.StatusNotFound)
		return
	}
	prompt, enabled, temp, maxTokens, dailyLimit, replyLimit, valid := parsePersonaForm(r, page)
	if !valid {
		// Re-open the failing persona's editor so the error is visible in place.
		page.EditID = id
		a.render(w, r, "admin_ai", http.StatusBadRequest, page)
		return
	}
	if err := store.UpdatePersona(r.Context(), a.DB(), id, prompt, enabled, temp, maxTokens, dailyLimit, replyLimit); err != nil {
		page.Errors["general"] = "保存失败，请稍后重试"
		a.render(w, r, "admin_ai", http.StatusInternalServerError, page)
		return
	}
	a.adminLog(r, "ai.persona.update", fmt.Sprintf("更新 AI 角色 #%d：启用=%s 温度=%.2f 上限=%d/%d", id, boolBit(enabled), float64(temp)/100, dailyLimit, replyLimit))
	http.Redirect(w, r, "/admin/ai?ok=ai_persona_saved", http.StatusSeeOther)
}

func (a *App) handleAdminAIPersonaDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := personaIDFromPath(w, r)
	if !ok {
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	p, err := store.GetPersonaByID(r.Context(), sqlDB, id)
	if err != nil {
		http.Error(w, "角色不存在", http.StatusNotFound)
		return
	}
	if err := store.DeletePersona(r.Context(), sqlDB, id); err != nil {
		http.Error(w, "解除绑定失败", http.StatusInternalServerError)
		return
	}
	a.adminLog(r, "ai.persona.delete", "解除 AI 角色绑定 @"+p.Username+"（账号与笔记保留）")
	http.Redirect(w, r, "/admin/ai?ok=ai_persona_deleted", http.StatusSeeOther)
}

func (a *App) aiManualRedirect(w http.ResponseWriter, r *http.Request, action, label, outcome, msg string, err error) {
	detail := msg
	if err != nil {
		detail = err.Error()
	}
	a.adminLog(r, action, label+"："+aiTruncate(detail, 200))
	dest := "/admin/ai?ok=ai_ran"
	if err != nil || outcome == "failed" {
		dest = "/admin/ai?err=ai_failed"
	} else {
		switch outcome {
		case "disabled", "nopersona":
			dest = "/admin/ai?err=ai_disabled"
		case "noconfig":
			dest = "/admin/ai?err=ai_noconfig"
		case "budget":
			dest = "/admin/ai?err=ai_budget"
		case "busy":
			dest = "/admin/ai?err=ai_busy"
		case "none":
			dest = "/admin/ai?err=ai_noone"
		case "cooldown":
			dest = "/admin/ai?err=ai_cooldown"
		}
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

func (a *App) handleAdminAIPersonaSpeak(w http.ResponseWriter, r *http.Request) {
	id, ok := personaIDFromPath(w, r)
	if !ok {
		return
	}
	outcome, msg, err := a.runAIRound(r.Context(), "speak", id)
	a.aiManualRedirect(w, r, "ai.speak", fmt.Sprintf("手动让角色 #%d 发言一次", id), outcome, msg, err)
}

func (a *App) handleAdminAIRunNow(w http.ResponseWriter, r *http.Request) {
	outcome, msg, err := a.runAIRound(r.Context(), "free", 0)
	a.aiManualRedirect(w, r, "ai.run", "手动运行一轮 AI 调度", outcome, msg, err)
}

func (a *App) handleAdminAITopicAdd(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	page := a.buildAdminAIPage(r, "", map[string]string{})
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	content := strings.TrimSpace(r.PostFormValue("content"))
	if n := len([]rune(content)); n < 1 || n > 100 {
		page.Errors["content"] = "话题卡内容需为 1–100 个字符"
		a.render(w, r, "admin_ai", http.StatusBadRequest, page)
		return
	}
	if _, err := store.AddTopicCard(r.Context(), sqlDB, content); err != nil {
		page.Errors["general"] = "添加话题卡失败，请稍后重试"
		a.render(w, r, "admin_ai", http.StatusInternalServerError, page)
		return
	}
	a.adminLog(r, "ai.card.add", "添加话题卡："+content)
	http.Redirect(w, r, "/admin/ai?ok=ai_card_added", http.StatusSeeOther)
}

func (a *App) handleAdminAITopicDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := personaIDFromPath(w, r)
	if !ok {
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	if err := store.DeleteTopicCard(r.Context(), sqlDB, id); err != nil {
		http.Error(w, "话题卡不存在", http.StatusNotFound)
		return
	}
	a.adminLog(r, "ai.card.delete", fmt.Sprintf("删除话题卡 #%d", id))
	http.Redirect(w, r, "/admin/ai?ok=ai_card_deleted", http.StatusSeeOther)
}

// handleAdminAIPersonaAvatar uploads and installs a custom avatar for the
// normal account bound to an AI persona. The owner supersedes the persona.
func (a *App) handleAdminAIPersonaAvatar(w http.ResponseWriter, r *http.Request) {
	id, ok := personaIDFromPath(w, r)
	if !ok {
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	p, err := store.GetPersonaByID(r.Context(), sqlDB, id)
	if err != nil {
		http.Error(w, "角色不存在", http.StatusNotFound)
		return
	}
	datas, err := parseImages(r, 1)
	if err != nil {
		http.Redirect(w, r, "/admin/ai?err=ai_avatar_bad", http.StatusSeeOther)
		return
	}
	files, err := media.ProcessAvatar(datas[0])
	if err != nil {
		http.Redirect(w, r, "/admin/ai?err=ai_avatar_bad", http.StatusSeeOther)
		return
	}
	onDisk := map[string][]byte{}
	for name, data := range files {
		onDisk[media.VariantFile(name)] = data
	}
	key, err := newMediaKey()
	if err != nil {
		http.Redirect(w, r, "/admin/ai?err=ai_avatar_failed", http.StatusSeeOther)
		return
	}
	if _, err := media.WriteFiles(a.DataDir(), "avatars", key, onDisk); err != nil {
		http.Redirect(w, r, "/admin/ai?err=ai_avatar_failed", http.StatusSeeOther)
		return
	}
	oldKey, err := store.SetAvatarKey(r.Context(), sqlDB, p.UserID, sql.NullString{String: key, Valid: true})
	if err != nil {
		_ = media.RemoveDir(a.DataDir(), "avatars", key)
		http.Redirect(w, r, "/admin/ai?err=ai_avatar_failed", http.StatusSeeOther)
		return
	}
	if oldKey != "" && oldKey != key {
		_ = media.RemoveDir(a.DataDir(), "avatars", oldKey)
	}
	a.adminLog(r, "ai.persona.avatar", "更换 AI 角色头像 @"+p.Username)
	http.Redirect(w, r, "/admin/ai?ok=ai_avatar_saved", http.StatusSeeOther)
}

// handleAdminAIPersonaAvatarReset clears the persona account's custom avatar.
func (a *App) handleAdminAIPersonaAvatarReset(w http.ResponseWriter, r *http.Request) {
	id, ok := personaIDFromPath(w, r)
	if !ok {
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		http.Error(w, "数据库尚未初始化", http.StatusInternalServerError)
		return
	}
	p, err := store.GetPersonaByID(r.Context(), sqlDB, id)
	if err != nil {
		http.Error(w, "角色不存在", http.StatusNotFound)
		return
	}
	oldKey, err := store.SetAvatarKey(r.Context(), sqlDB, p.UserID, sql.NullString{})
	if err != nil {
		http.Redirect(w, r, "/admin/ai?err=ai_avatar_failed", http.StatusSeeOther)
		return
	}
	if oldKey != "" {
		_ = media.RemoveDir(a.DataDir(), "avatars", oldKey)
	}
	a.adminLog(r, "ai.persona.avatar_reset", "恢复 AI 角色默认头像 @"+p.Username)
	http.Redirect(w, r, "/admin/ai?ok=ai_avatar_reset", http.StatusSeeOther)
}
