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

// marshalBoot serializes boot config safely for embedding in a script tag.
func marshalBoot(b BootConfig) template.JS {
	data, err := json.Marshal(b)
	if err != nil {
		return template.JS("{}")
	}
	// json.Marshal already escapes <, > and & to \u00xx, making "</script>" impossible.
	return template.JS(data)
}
