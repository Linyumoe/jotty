// Package ai contains the OpenAI-compatible chat client and the built-in
// sticker whitelist used by AI personas.
package ai

import "strings"

// Sticker is one built-in sticker an AI persona (or a commenter) may attach.
type Sticker struct {
	Code  string
	Label string
	File  string // file name under static/stickers/
}

// Stickers is the canonical built-in sticker set (original simple SVGs).
var Stickers = []Sticker{
	{"fish_cry", "大哭", "fish_cry.svg"},
	{"fish_happy", "开心", "fish_happy.svg"},
	{"ke_think", "沉思", "ke_think.svg"},
	{"ke_shrug", "摊手", "ke_shrug.svg"},
	{"dragon_happy", "龙娘兴奋", "dragon_happy.svg"},
	{"dragon_sleep", "困了", "dragon_sleep.svg"},
	{"thumbs", "点赞", "thumbs.svg"},
	{"sweat", "流汗", "sweat.svg"},
}

// StickerByCode returns the sticker for code, if it is whitelisted.
func StickerByCode(code string) (Sticker, bool) {
	code = strings.TrimSpace(code)
	for _, s := range Stickers {
		if s.Code == code {
			return s, true
		}
	}
	return Sticker{}, false
}

// ValidSticker reports whether code is in the built-in whitelist.
func ValidSticker(code string) bool {
	_, ok := StickerByCode(code)
	return ok
}

// StickerPromptList renders the whitelist for a model prompt.
func StickerPromptList() string {
	parts := make([]string, 0, len(Stickers))
	for _, s := range Stickers {
		parts = append(parts, s.Code+"="+s.Label)
	}
	return strings.Join(parts, "；")
}
