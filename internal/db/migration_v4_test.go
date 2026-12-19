package db

import (
	"context"
	"database/sql"
	"testing"
)

// v0.25.0 — migration v4 adds an optional title icon and the badge library.
// Upgrading a real v3 site must preserve titles, worn titles and API tokens,
// while every new column/table starts in its "nothing worn / no icon" state.
func TestMigrationV4PreservesExistingSite(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()

	legacy, err := sql.Open("sqlite", legacyDSN(FilePath(dir)))
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	for _, stmt := range migrationV1 {
		if _, err := legacy.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("legacy v1 schema: %v", err)
		}
	}
	for _, stmt := range migrationV2Statements {
		if _, err := legacy.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("legacy v2 schema: %v", err)
		}
	}
	for _, stmt := range migrationV3Statements {
		if _, err := legacy.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("legacy v3 schema: %v", err)
		}
	}
	if _, err := legacy.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("schema_migrations: %v", err)
	}
	for _, v := range []int{1, 2, 3} {
		if _, err := legacy.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, v, Now()); err != nil {
			t.Fatalf("seed v%d: %v", v, err)
		}
	}
	stamp := "2026-12-18T00:00:00Z"
	if _, err := legacy.ExecContext(ctx, `INSERT INTO titles (name, color, created_at, updated_at) VALUES ('早鸟', 'sky', ?, ?)`, stamp, stamp); err != nil {
		t.Fatalf("seed title: %v", err)
	}
	if _, err := legacy.ExecContext(ctx, `INSERT INTO users (username, password_hash, role, title_id, created_at, updated_at)
		VALUES ('alice', 'x', 'user', 1, ?, ?)`, stamp, stamp); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := legacy.ExecContext(ctx, `INSERT INTO api_tokens (user_id, name, token_prefix, token_hash, created_at)
		VALUES (1, '旧令牌', 'jotty_pat_abcd', 'hash', ?)`, stamp); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("Open with pending v4: %v", err)
	}
	defer sqlDB.Close()

	var icon string
	if err := sqlDB.QueryRowContext(ctx, `SELECT icon FROM titles WHERE id = 1`).Scan(&icon); err != nil || icon != "" {
		t.Errorf("upgraded title icon = %q err=%v, want empty", icon, err)
	}
	var titleID, badgeNull int
	var scopes, role string
	if err := sqlDB.QueryRowContext(ctx, `SELECT title_id, badge_id IS NULL, role FROM users WHERE id = 1`).Scan(&titleID, &badgeNull, &role); err != nil {
		t.Fatalf("upgraded user: %v", err)
	}
	if titleID != 1 || badgeNull != 1 || role != "user" {
		t.Errorf("upgraded user = title %d, badgeNull %d, role %q", titleID, badgeNull, role)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT scopes FROM api_tokens WHERE id = 1`).Scan(&scopes); err != nil || scopes != "memos:write" {
		t.Errorf("upgraded token scopes = %q err=%v", scopes, err)
	}
	var v4, badges, grants int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 4`).Scan(&v4); err != nil || v4 != 1 {
		t.Errorf("schema_migrations v4 count = %d err=%v", v4, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM badges`).Scan(&badges); err != nil || badges != 0 {
		t.Errorf("badges count = %d err=%v, want 0", badges, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_badges`).Scan(&grants); err != nil || grants != 0 {
		t.Errorf("user_badges count = %d err=%v, want 0", grants, err)
	}

	// Re-opening an already migrated site is a no-op and keeps the data.
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer again.Close()
	if err := again.QueryRowContext(ctx, `SELECT name FROM titles WHERE id = 1`).Scan(&icon); err != nil || icon != "早鸟" {
		t.Errorf("reopened title = %q err=%v", icon, err)
	}
}
