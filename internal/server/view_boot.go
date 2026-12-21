package server

import (
	"encoding/json"
	"html/template"
)

// BootConfig is serialized into <script id="jotty-boot" type="application/json">.
type BootConfig struct {
	CSRF               string      `json:"csrf"`
	Page               string      `json:"page"`
	Demo               bool        `json:"demo"`
	RegistrationOpen   bool        `json:"registrationOpen"`
	AllowAnonReactions bool        `json:"allowAnonReactions"`
	AllowThemeSwitch   bool        `json:"allowThemeSwitch"`
	DefaultTheme       string      `json:"defaultTheme"`
	DefaultSeed        string      `json:"defaultSeed"`
	Presets            []Preset    `json:"presets"`
	Flash              string      `json:"flash,omitempty"`
	Viewer             *BootViewer `json:"viewer,omitempty"`
	Tags               []string    `json:"tags"`
	Emojis             []string    `json:"emojis"`
	PreviewURL         string      `json:"previewUrl"`
	Path               string      `json:"path"`
	AppURL             string      `json:"appUrl,omitempty"`
	// v0.17.0-m1: shell-level site chrome. Always emitted (no omitempty) so a
	// cleared value arrives as "" instead of being dropped by Object.assign.
	SiteTitle    string `json:"siteTitle"`
	SiteSubtitle string `json:"siteSubtitle"`
	FooterNote   string `json:"footerNote"`
	ICP          string `json:"icp"`
	Police       string `json:"police"`
}

// BootViewer is the minimal viewer info exposed to JS.
type BootViewer struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Initial     string `json:"initial"`
	Color       string `json:"color"`
	IsOwner     bool   `json:"isOwner"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
	TitleName   string `json:"titleName,omitempty"`
	TitleColor  string `json:"titleColor,omitempty"`
	TitleIcon   string `json:"titleIcon,omitempty"`
	BadgeName   string `json:"badgeName,omitempty"`
	BadgeColor  string `json:"badgeColor,omitempty"`
	BadgeIcon   string `json:"badgeIcon,omitempty"`
}

// setFlash sets the flash message and its kind from a query code.
func (b *PageBase) setFlash(code string) {
	b.Flash = flashFor(code)
	b.FlashKind = flashKindFor(code)
}

// flashKindFor classifies a flash query code as "error" or "success".
func flashKindFor(code string) string {
	switch code {
	case "title_taken", "title_limit", "title_invalid", "title_missing", "title_error", "titles_invalid",
		"badge_taken", "badge_limit", "badge_invalid", "badge_missing", "badge_error", "badge_system", "badges_invalid",
		"member_quota_invalid", "member_protected", "member_missing", "member_error",
		"note_missing", "note_trash_missing",
		"token_name_invalid", "token_scope_invalid", "token_limit", "token_missing", "token_error",
		"export_failed", "import_missing", "import_too_large", "import_invalid", "import_failed",
		"ai_failed", "ai_disabled", "ai_noconfig", "ai_budget", "ai_busy", "ai_noone", "ai_cooldown",
		"ai_avatar_bad", "ai_avatar_failed":
		return "error"
	}
	return "success"
}

// flashFor maps query codes to user-facing messages.
func flashFor(code string) string {
	switch code {
	case "site_saved":
		return "站点设置已保存并立即生效"
	case "appearance_saved":
		return "外观设置已保存"
	case "storage_saved":
		return "存储设置已保存"
	case "ai_saved":
		return "AI 设置已保存"
	case "update_checked":
		return "已检查更新"
	case "update_done":
		return "更新完成，服务已重启并运行新版本"
	case "update_latest":
		return "当前已是最新版本，无需更新"
	case "ai_persona_created":
		return "AI 角色已创建（已自动生成不可登录的随机密码，可在成员管理中重置）"
	case "ai_persona_saved":
		return "AI 角色已保存"
	case "ai_persona_deleted":
		return "已解除 AI 角色绑定，账号与历史笔记保留"
	case "ai_card_added":
		return "话题卡已添加"
	case "ai_card_deleted":
		return "话题卡已删除"
	case "ai_ran":
		return "AI 已执行一次，详见下方调用记录"
	case "ai_failed":
		return "AI 调用失败，请查看下方调用记录中的错误"
	case "ai_disabled":
		return "AI 总开关未开启，或角色未启用"
	case "ai_noconfig":
		return "模型接口未配置完整，请先填写接口地址、API Key 与模型名称"
	case "ai_budget":
		return "今日 AI 调用已达上限"
	case "ai_busy":
		return "AI 正在生成中，请稍后再试"
	case "ai_noone":
		return "没有可发言的角色（未启用或已达今日配额）"
	case "ai_cooldown":
		return "自动发帖间隔冷却中（随机等待未结束）且暂无可评论的公开笔记，本轮跳过"
	case "ai_avatar_saved":
		return "角色头像已更新"
	case "ai_avatar_reset":
		return "已恢复默认头像"
	case "ai_avatar_bad":
		return "头像读取失败：请选择 5MB 以内的图片"
	case "ai_avatar_failed":
		return "头像保存失败，请稍后重试"
	case "display_name":
		return "显示名已更新"
	case "username":
		return "用户名已更新"
	case "password":
		return "密码已修改，其他设备已退出登录"
	case "port":
		return "监听地址已更新并立即生效"
	case "titles_saved":
		return "头衔已保存"
	case "titles_updated":
		return "头衔已更新"
	case "titles_deleted":
		return "头衔已删除，相关授予与佩戴状态已清理"
	case "title_taken":
		return "该头衔名称已存在（不区分大小写）"
	case "title_limit":
		return "头衔库已达 50 个上限"
	case "title_invalid":
		return "头衔名称或颜色不合法"
	case "title_missing":
		return "头衔不存在或已被删除"
	case "title_error":
		return "头衔操作失败，请稍后重试"
	case "title_granted":
		return "已授予全体现有用户（不改变当前佩戴）"
	case "titles_invalid":
		return "头衔参数无效"
	case "badges_saved":
		return "徽标已保存"
	case "badges_updated":
		return "徽标已更新"
	case "badges_deleted":
		return "徽标已删除，相关授予与佩戴状态已清理"
	case "badge_taken":
		return "该徽标名称已存在（不区分大小写）"
	case "badge_limit":
		return "徽标库已达 50 个上限"
	case "badge_invalid":
		return "徽标名称、颜色或内置图标不合法"
	case "badge_missing":
		return "徽标不存在或已被删除"
	case "badge_error":
		return "徽标操作失败，请稍后重试"
	case "badge_granted":
		return "已将徽标授予全体现有用户（不改变当前佩戴）"
	case "badge_system":
		return "系统徽标「站长」仅站长可佩戴，不可改名、删除或授予他人（可调整颜色与图标）"
	case "badges_invalid":
		return "徽标参数无效"
	case "badges_granted":
		return "徽标授予与佩戴状态已保存"
	case "granted":
		return "头衔授予与佩戴状态已保存"
	case "member_updated":
		return "成员信息已更新"
	case "member_enabled":
		return "成员已启用"
	case "member_disabled":
		return "成员已禁用，其全部会话已吊销"
	case "member_reset":
		return "已生成临时密码，请转交成员"
	case "member_deleted":
		return "成员及其全部数据已删除"
	case "member_quota":
		return "成员配额已更新"
	case "member_quota_reset":
		return "已恢复为默认配额"
	case "member_quota_invalid":
		return "配额需为 1–102400 MB 的整数"
	case "member_protected":
		return "不可对站长账号执行此操作"
	case "member_missing":
		return "成员不存在或已被删除"
	case "member_error":
		return "操作失败，请稍后重试"
	case "note_deleted":
		return "笔记已移入回收站，7 天内可恢复或彻底删除"
	case "note_missing":
		return "笔记不存在或无权删除"
	case "note_restored":
		return "笔记已从回收站恢复"
	case "note_purged":
		return "笔记已彻底删除，图片文件已清理"
	case "note_trash_missing":
		return "回收站中没有这条笔记"
	case "token_created":
		return "API 令牌已创建，请立即复制保存——它只显示这一次"
	case "member_token_created":
		return "已为成员签发 API 令牌，请立即复制保存——明文只显示这一次"
	case "token_revoked":
		return "API 令牌已吊销"
	case "token_name_invalid":
		return "令牌名称需为 1–40 个可见字符"
	case "token_scope_invalid":
		return "令牌作用域无效：至少选择一项，且不能超出当前账号的权限范围"
	case "token_limit":
		return "每个账号最多保留 10 个有效令牌"
	case "token_missing":
		return "令牌不存在或无权操作"
	case "token_error":
		return "令牌操作失败，请稍后重试"
	case "title_worn":
		return "头衔已更新"
	case "export_ready":
		return "导出文件已生成"
	case "export_failed":
		return "导出失败，请检查数据目录权限后重试"
	case "imported":
		return "导入完成：导出包中的数据已恢复到当前站点"
	case "import_missing":
		return "请选择要导入的导出 ZIP 文件"
	case "import_too_large":
		return "导入失败：文件超过 512 MB 或解压后体积过大"
	case "import_invalid":
		return "导入失败：不是有效的 Jotty 导出包，或 ZIP 内容损坏、格式不受支持"
	case "import_failed":
		return "导入失败：写入数据库或文件时出错，未做任何更改"
	case "demo":
		return "演示模式：该操作在 M1 仅作界面预览，不会写入数据库"
	}
	return ""
}

// marshalBoot serializes boot config safely for embedding in a script tag.
func marshalBoot(b BootConfig) template.JS {
	data, err := json.Marshal(b)
	if err != nil {
		return template.JS("{}")
	}
	// json.Marshal already escapes <, > and & to \u00xx, making "</script>" impossible.
	return template.JS(data)
}
