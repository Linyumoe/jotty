// Package db opens the SQLite database (pure Go modernc.org/sqlite, WAL) and ensures the schema.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// TimeLayout is the single canonical timestamp format stored in SQLite (UTC, second precision).
const TimeLayout = "2006-01-02T15:04:05Z"

// Now returns the current UTC time formatted for storage.
func Now() string { return time.Now().UTC().Format(TimeLayout) }

// FormatTime formats t for storage.
func FormatTime(t time.Time) string { return t.UTC().Format(TimeLayout) }

// FilePath returns the database path inside a data directory.
func FilePath(dataDir string) string { return filepath.Join(dataDir, "app.db") }

// Open opens (creating if needed) data/app.db, enables WAL/foreign_keys/busy_timeout
// and ensures the schema exists.
func Open(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	_ = os.Chmod(dataDir, 0o700)
	abs, err := filepath.Abs(FilePath(dataDir))
	if err != nil {
		return nil, err
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // Windows drive letter -> file:///C:/...
	}
	dsn := "file://" + p + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(4)
	sqlDB.SetMaxIdleConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	if err := ensureSchema(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return sqlDB, nil
}

// ensureSchema creates the complete current schema on a fresh database.
//
// The project is deliberately migration-free: there is no migration history or
// compatibility layer. Schema changes rewrite schemaDDL directly; an existing
// database is assumed to match the current schema and is left untouched (early
// stage — delete data/app.db and re-init rather than upgrading old layouts).
func ensureSchema(ctx context.Context, sqlDB *sql.DB) error {
	hasTables, err := schemaExists(ctx, sqlDB)
	if err != nil {
		return err
	}
	if hasTables {
		return nil
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Re-check inside the write transaction (BEGIN IMMEDIATE) for concurrent starts.
	if hasTables, err = schemaExists(ctx, tx); err != nil {
		return err
	}
	if hasTables {
		return nil
	}
	for i, stmt := range schemaDDL {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("初始化数据库结构失败（第 %d 条）: %w", i+1, err)
		}
	}
	return tx.Commit()
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func schemaExists(ctx context.Context, q queryRower) (bool, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'titles'`).Scan(&n); err != nil {
		return false, fmt.Errorf("检查数据库结构失败: %w", err)
	}
	return n > 0, nil
}

// schemaDDL is the single source of truth for the database layout. Every table,
// column and index lives here in its final form — no ALTER TABLE history.
var schemaDDL = []string{
	`CREATE TABLE titles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE COLLATE NOCASE,
		color TEXT NOT NULL DEFAULT 'auto' CHECK (color IN ('auto','primary','secondary','tertiary','rose','amber','emerald','sky','violet')),
		icon TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE badges (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE COLLATE NOCASE,
		color TEXT NOT NULL DEFAULT 'auto' CHECK (color IN ('auto','primary','secondary','tertiary','rose','amber','emerald','sky','violet')),
		icon TEXT NOT NULL DEFAULT '',
		system INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE COLLATE NOCASE,
		display_name TEXT NOT NULL DEFAULT '',
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('owner','user')),
		status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
		must_change_password INTEGER NOT NULL DEFAULT 0,
		storage_quota_bytes INTEGER NULL,
		avatar_key TEXT NULL,
		avatar_updated_at TEXT NULL,
		title_id INTEGER NULL REFERENCES titles(id) ON DELETE SET NULL,
		badge_id INTEGER NULL REFERENCES badges(id) ON DELETE SET NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		last_login_at TEXT NULL
	)`,
	`CREATE TABLE user_titles (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		title_id INTEGER NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
		granted_at TEXT NOT NULL,
		granted_by INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
		PRIMARY KEY (user_id, title_id)
	)`,
	`CREATE INDEX idx_user_titles_title ON user_titles(title_id)`,
	`CREATE TABLE user_badges (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		badge_id INTEGER NOT NULL REFERENCES badges(id) ON DELETE CASCADE,
		granted_at TEXT NOT NULL,
		granted_by INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
		PRIMARY KEY (user_id, badge_id)
	)`,
	`CREATE INDEX idx_user_badges_badge ON user_badges(badge_id)`,
	`CREATE TABLE sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		token_hash TEXT NOT NULL UNIQUE,
		created_at TEXT NOT NULL,
		last_seen_at TEXT NOT NULL,
		expires_at TEXT NOT NULL,
		revoked_at TEXT NULL
	)`,
	`CREATE INDEX idx_sessions_user ON sessions(user_id)`,
	`CREATE INDEX idx_sessions_expires ON sessions(expires_at)`,
	`CREATE TABLE memos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		content TEXT NOT NULL,
		tags TEXT NOT NULL DEFAULT '[]',
		visibility TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public','login','private')),
		pinned INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		deleted_at TEXT NULL
	)`,
	`CREATE INDEX idx_memos_created ON memos(created_at)`,
	`CREATE INDEX idx_memos_pinned_created ON memos(pinned, created_at)`,
	`CREATE INDEX idx_memos_user_created ON memos(user_id, created_at)`,
	`CREATE INDEX idx_memos_visibility_created ON memos(visibility, created_at)`,
	`CREATE TABLE memo_images (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		memo_id INTEGER NULL REFERENCES memos(id) ON DELETE CASCADE,
		storage_scope TEXT NOT NULL DEFAULT 'public' CHECK (storage_scope IN ('public','private')),
		base_key TEXT NOT NULL UNIQUE,
		mime TEXT NOT NULL,
		width INTEGER NOT NULL DEFAULT 0,
		height INTEGER NOT NULL DEFAULT 0,
		dominant_color TEXT NOT NULL DEFAULT '',
		size_bytes INTEGER NOT NULL DEFAULT 0,
		medium_size_bytes INTEGER NOT NULL DEFAULT 0,
		thumb_size_bytes INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_memo_images_memo ON memo_images(memo_id)`,
	`CREATE INDEX idx_memo_images_user_created ON memo_images(user_id, created_at)`,
	`CREATE INDEX idx_memo_images_scope ON memo_images(storage_scope)`,
	`CREATE TABLE reactions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		memo_id INTEGER NOT NULL REFERENCES memos(id) ON DELETE CASCADE,
		emoji TEXT NOT NULL,
		actor_key TEXT NOT NULL,
		created_at TEXT NOT NULL,
		UNIQUE (memo_id, emoji, actor_key)
	)`,
	`CREATE INDEX idx_reactions_memo ON reactions(memo_id)`,
	`CREATE TABLE settings (
		setting_key TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE login_attempts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ip TEXT NOT NULL,
		username TEXT NULL,
		success INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_login_attempts_ip ON login_attempts(ip, created_at)`,
	`CREATE TABLE rate_limits (
		rate_key TEXT PRIMARY KEY,
		window_start TEXT NOT NULL,
		count INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE admin_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
		action TEXT NOT NULL,
		detail TEXT NOT NULL DEFAULT '',
		ip TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_admin_logs_created ON admin_logs(created_at)`,
	`CREATE TABLE api_tokens (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		token_prefix TEXT NOT NULL,
		token_hash TEXT NOT NULL UNIQUE,
		scopes TEXT NOT NULL,
		last_used_at TEXT NULL,
		revoked_at TEXT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE stats_daily (
		date TEXT PRIMARY KEY,
		pv INTEGER NOT NULL DEFAULT 0,
		uv INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE stats_uv_hashes (
		date TEXT NOT NULL,
		hash TEXT NOT NULL,
		UNIQUE (date, hash)
	)`,
	// v3.42: comments (login-only, max 1 reply level, optional sticker code) and
	// AI personas (bound 1:1 to a normal user account) with their scheduler
	// triggers, topic cards and call log.
	`CREATE TABLE comments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		memo_id INTEGER NOT NULL REFERENCES memos(id) ON DELETE CASCADE,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		parent_id INTEGER NULL REFERENCES comments(id) ON DELETE CASCADE,
		content TEXT NOT NULL,
		sticker TEXT NOT NULL DEFAULT '',
		is_ai INTEGER NOT NULL DEFAULT 0 CHECK (is_ai IN (0,1)),
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_comments_memo ON comments(memo_id, created_at)`,
	`CREATE INDEX idx_comments_parent ON comments(parent_id)`,
	`CREATE TABLE ai_personas (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
		prompt TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		temperature INTEGER NOT NULL DEFAULT 80,
		max_tokens INTEGER NOT NULL DEFAULT 300,
		daily_limit INTEGER NOT NULL DEFAULT 3,
		reply_limit INTEGER NOT NULL DEFAULT 10,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE ai_topic_cards (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		content TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`,
	`CREATE TABLE ai_triggers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		persona_id INTEGER NOT NULL REFERENCES ai_personas(id) ON DELETE CASCADE,
		memo_id INTEGER NOT NULL REFERENCES memos(id) ON DELETE CASCADE,
		comment_id INTEGER NOT NULL REFERENCES comments(id) ON DELETE CASCADE,
		status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','done','expired')),
		created_at TEXT NOT NULL,
		handled_at TEXT NULL,
		UNIQUE (persona_id, comment_id)
	)`,
	`CREATE INDEX idx_ai_triggers_pending ON ai_triggers(status, created_at)`,
	`CREATE TABLE ai_runs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		persona_id INTEGER NOT NULL REFERENCES ai_personas(id) ON DELETE CASCADE,
		action TEXT NOT NULL,
		cue_kind TEXT NOT NULL DEFAULT '',
		memo_id INTEGER NOT NULL DEFAULT 0,
		comment_id INTEGER NOT NULL DEFAULT 0,
		ok INTEGER NOT NULL DEFAULT 0,
		error TEXT NOT NULL DEFAULT '',
		prompt_tokens INTEGER NOT NULL DEFAULT 0,
		completion_tokens INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX idx_ai_runs_persona ON ai_runs(persona_id, created_at)`,
	`CREATE INDEX idx_ai_runs_created ON ai_runs(created_at)`,
}
