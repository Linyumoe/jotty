package db

import (
	"context"
	"testing"
)

func tableColumns(t *testing.T, dataDir, table string) map[string]bool {
	t.Helper()
	sqlDB, err := Open(dataDir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer sqlDB.Close()
	rows, err := sqlDB.QueryContext(context.Background(), `PRAGMA table_info(`+table+`)`)
	if err != nil {
		t.Fatalf("table_info %s: %v", table, err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan table_info %s: %v", table, err)
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("table_info %s rows: %v", table, err)
	}
	return cols
}

// The schema is a single baseline DDL (no migration history). A fresh database
// must contain every table and every column the code queries.
func TestEnsureSchemaCreatesFinalSchema(t *testing.T) {
	dir := t.TempDir()
	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	tables := []string{
		"titles", "badges", "users", "user_titles", "user_badges", "sessions",
		"memos", "memo_images", "reactions", "settings", "login_attempts",
		"rate_limits", "admin_logs", "api_tokens", "stats_daily", "stats_uv_hashes",
		"comments", "ai_personas", "ai_topic_cards", "ai_triggers", "ai_runs",
	}
	for _, tbl := range tables {
		var n int
		if err := sqlDB.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, tbl).Scan(&n); err != nil || n != 1 {
			t.Errorf("table %s missing after ensureSchema (n=%d err=%v)", tbl, n, err)
		}
	}
	var ghost int
	if err := sqlDB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&ghost); err != nil || ghost != 0 {
		t.Errorf("schema_migrations table should not be created anymore (n=%d err=%v)", ghost, err)
	}
	sqlDB.Close()

	cols := map[string][]string{
		"titles":      {"icon"},
		"badges":      {"system"},
		"users":       {"badge_id"},
		"memos":       {"tags"},
		"api_tokens":  {"scopes"},
		"comments":    {"memo_id", "parent_id", "sticker", "is_ai"},
		"ai_personas": {"user_id", "prompt", "temperature", "max_tokens", "daily_limit", "reply_limit"},
		"ai_triggers": {"persona_id", "comment_id", "status"},
		"ai_runs":     {"persona_id", "action", "cue_kind", "ok", "prompt_tokens"},
	}
	for tbl, want := range cols {
		got := tableColumns(t, dir, tbl)
		for _, col := range want {
			if !got[col] {
				t.Errorf("column %s.%s missing after ensureSchema", tbl, col)
			}
		}
	}
}

// An existing database must never be wiped or re-initialised by a restart.
func TestEnsureSchemaLeavesExistingDBUntouched(t *testing.T) {
	dir := t.TempDir()
	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := sqlDB.ExecContext(context.Background(),
		`INSERT INTO settings (setting_key, value, updated_at) VALUES ('site_title', '保留我', ?)`, Now()); err != nil {
		t.Fatalf("insert setting: %v", err)
	}
	sqlDB.Close()

	sqlDB, err = Open(dir)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer sqlDB.Close()
	var title string
	if err := sqlDB.QueryRowContext(context.Background(),
		`SELECT value FROM settings WHERE setting_key = 'site_title'`).Scan(&title); err != nil || title != "保留我" {
		t.Errorf("existing row lost after reopen: title=%q err=%v", title, err)
	}
}
