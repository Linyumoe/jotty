package store

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/Linyumoe/jotty/internal/db"
)

// DefaultSettings holds fallback values for every settings key.
var DefaultSettings = map[string]string{
	"site_title":               "Jotty 小记",
	"site_subtitle":            "把零碎的念头，收进自己的小站",
	"footer_note":              "",
	"icp_number":               "",
	"police_number":            "",
	"registration_open":        "1",
	"allow_anon_reactions":     "1",
	"allow_indexing":           "0",
	"default_theme":            "system",
	"default_seed_color":       "#6750A4",
	"allow_theme_switch":       "1",
	"default_user_quota_bytes": "209715200",
	"media_rate_per_min":       "60",
	"media_rate_per_10min":     "600",
	"ai_enabled":               "0",
	"ai_api_base":              "https://api.deepseek.com",
	"ai_api_key":               "",
	"ai_model":                 "deepseek-chat",
	"ai_daily_calls":           "20",
	"ai_interval_min":          "30",
	"ai_interval_max":          "180",
	"ai_post_gap_min":          "240",
	"ai_post_gap_max":          "720",
	"ai_next_post_at":          "",
	"ai_reply_cooldown":        "2",
}

// SettingsOrder is the canonical key order for admin forms.
var SettingsOrder = []string{
	"site_title", "site_subtitle", "footer_note", "icp_number", "police_number",
	"registration_open", "allow_anon_reactions", "allow_indexing",
	"default_theme", "default_seed_color", "allow_theme_switch",
	"default_user_quota_bytes", "media_rate_per_min", "media_rate_per_10min",
}

// LoadSettings returns defaults merged with rows from the settings table.
func LoadSettings(ctx context.Context, sqlDB *sql.DB) (map[string]string, error) {
	out := make(map[string]string, len(DefaultSettings))
	for k, v := range DefaultSettings {
		out[k] = v
	}
	if sqlDB == nil {
		return out, nil
	}
	rows, err := sqlDB.QueryContext(ctx, `SELECT setting_key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if _, known := DefaultSettings[k]; known {
			out[k] = v
		}
	}
	return out, rows.Err()
}

// SaveSettings upserts the provided key/value pairs in one short transaction.
func SaveSettings(ctx context.Context, sqlDB *sql.DB, values map[string]string) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := db.Now()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO settings (setting_key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(setting_key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for k, v := range values {
		if _, ok := DefaultSettings[k]; !ok {
			continue
		}
		if _, err := stmt.ExecContext(ctx, k, v, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SettingBool parses a settings value as bool ("1"/"true").
func SettingBool(m map[string]string, key string) bool {
	v := m[key]
	return v == "1" || v == "true"
}

// SettingInt parses a settings value as int with fallback.
func SettingInt(m map[string]string, key string, fallback int) int {
	n, err := strconv.Atoi(m[key])
	if err != nil {
		return fallback
	}
	return n
}

// SettingInt64 parses a settings value as int64 with fallback.
func SettingInt64(m map[string]string, key string, fallback int64) int64 {
	n, err := strconv.ParseInt(m[key], 10, 64)
	if err != nil {
		return fallback
	}
	return n
}
