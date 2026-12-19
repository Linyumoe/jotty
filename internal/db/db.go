// Package db opens the SQLite database (pure Go modernc.org/sqlite, WAL) and runs migrations.
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/markdown"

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
// and applies pending migrations.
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
	if err := Migrate(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return sqlDB, nil
}

type migration struct {
	version    int
	statements []string
	// run optionally performs Go-level data migration after statements within
	// the same transaction (v2+: seed memos.tags from legacy #tags).
	run func(ctx context.Context, tx *sql.Tx) error
}

// migrations are forward-only; never edit an applied migration, append a new version instead.
var migrations = []migration{
	{version: 1, statements: migrationV1},
	{version: 2, statements: migrationV2Statements, run: migrationV2Run},
	{version: 3, statements: migrationV3Statements},
	{version: 4, statements: migrationV4Statements},
	{version: 5, statements: migrationV5Statements, run: migrationV5Run},
}

// Migrate applies all pending migrations in ascending order, each inside its own transaction.
func Migrate(ctx context.Context, sqlDB *sql.DB) error {
	if _, err := sqlDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("初始化迁移表失败: %w", err)
	}
	for _, m := range migrations {
		var exists int
		if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, m.version).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		tx, err := sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		// Re-check inside the write transaction (BEGIN IMMEDIATE) for concurrent starts.
		var again int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, m.version).Scan(&again); err != nil {
			_ = tx.Rollback()
			return err
		}
		if again > 0 {
			_ = tx.Rollback()
			continue
		}
		for _, stmt := range m.statements {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("执行迁移 v%d 失败: %w", m.version, err)
			}
		}
		if m.run != nil {
			if err := m.run(ctx, tx); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("执行迁移 v%d 数据迁移失败: %w", m.version, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, m.version, Now()); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// migrationV1 creates the complete schema (all tables, including reserved ones).
var migrationV1 = []string{
	`CREATE TABLE titles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE COLLATE NOCASE,
		color TEXT NOT NULL DEFAULT 'auto' CHECK (color IN ('auto','primary','secondary','tertiary','rose','amber','emerald','sky','violet')),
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
	// Reserved for M5 (created now so models are stable).
	`CREATE TABLE api_tokens (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		token_prefix TEXT NOT NULL,
		token_hash TEXT NOT NULL UNIQUE,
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
}

// migrationV2 adds an independent tags column (JSON array) and moves legacy
// "#tag" tokens out of memos.content into it in one transaction.
var migrationV2Statements = []string{
	`ALTER TABLE memos ADD COLUMN tags TEXT NOT NULL DEFAULT '[]'`,
}

// migrationV3 adds per-token scopes (v0.24.0, SPEC §3.18). Existing tokens keep
// their pre-v0.24.0 capability only (create memos) via the column default;
// newly created tokens get the scopes selected at creation.
var migrationV3Statements = []string{
	`ALTER TABLE api_tokens ADD COLUMN scopes TEXT NOT NULL DEFAULT 'memos:write'`,
}

// migrationV4 adds an optional built-in icon to titles and introduces the
// badge library (v0.25.0, SPEC §3.19). badges and user_badges mirror the
// existing title grant model; users.badge_id is the single worn badge.
var migrationV4Statements = []string{
	`ALTER TABLE titles ADD COLUMN icon TEXT NOT NULL DEFAULT ''`,
	`CREATE TABLE badges (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE COLLATE NOCASE,
		color TEXT NOT NULL DEFAULT 'auto' CHECK (color IN ('auto','primary','secondary','tertiary','rose','amber','emerald','sky','violet')),
		icon TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE user_badges (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		badge_id INTEGER NOT NULL REFERENCES badges(id) ON DELETE CASCADE,
		granted_at TEXT NOT NULL,
		granted_by INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
		PRIMARY KEY (user_id, badge_id)
	)`,
	`CREATE INDEX idx_user_badges_badge ON user_badges(badge_id)`,
	`ALTER TABLE users ADD COLUMN badge_id INTEGER NULL REFERENCES badges(id) ON DELETE SET NULL`,
}

type memoTagFix struct {
	id      int64
	content string
	tags    string
}

// migrationV5 turns the built-in「站长」identity into a system badge inside
// the badge library (v0.27.0, SPEC §3.19). The badges.system flag marks the
// single built-in row: it cannot be deleted, renamed or granted to anyone
// except the owner. Existing sites get the「站长」badge created (or an existing
// same-named badge promoted) and granted to the owner; whether the owner wears
// it follows the legacy owner_badge_hidden preference (hidden => not worn,
// unless the owner was already wearing a custom badge, since only one badge
// may be worn). The legacy settings row is removed afterwards.
var migrationV5Statements = []string{
	`ALTER TABLE badges ADD COLUMN system INTEGER NOT NULL DEFAULT 0`,
}

func migrationV5Run(ctx context.Context, tx *sql.Tx) error {
	const sysName, sysColor, sysIcon = "站长", "amber", "admin_panel_settings"
	now := Now()
	var ownerID int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE role = 'owner' ORDER BY id LIMIT 1`).Scan(&ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		_, derr := tx.ExecContext(ctx, `DELETE FROM settings WHERE setting_key = 'owner_badge_hidden'`)
		return derr
	}
	if err != nil {
		return err
	}
	var sysID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM badges WHERE name = ? COLLATE NOCASE ORDER BY id LIMIT 1`, sysName).Scan(&sysID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, ierr := tx.ExecContext(ctx, `INSERT INTO badges (name, color, icon, system, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?)`,
			sysName, sysColor, sysIcon, now, now)
		if ierr != nil {
			return ierr
		}
		if sysID, err = res.LastInsertId(); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if _, uerr := tx.ExecContext(ctx, `UPDATE badges SET system = 1, updated_at = ? WHERE id = ?`, now, sysID); uerr != nil {
			return uerr
		}
	}
	// Only the owner may hold the system badge.
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_badges WHERE badge_id = ? AND user_id <> ?`, sysID, ownerID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
		ownerID, sysID, now, ownerID); err != nil {
		return err
	}
	var hidden string
	if herr := tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE setting_key = 'owner_badge_hidden'`).Scan(&hidden); herr != nil && !errors.Is(herr, sql.ErrNoRows) {
		return herr
	}
	hidden = strings.TrimSpace(strings.ToLower(hidden))
	if hidden == "1" || hidden == "true" {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET badge_id = NULL, updated_at = ? WHERE id = ? AND badge_id = ?`, now, ownerID, sysID); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET badge_id = ?, updated_at = ? WHERE id = ? AND badge_id IS NULL`, sysID, now, ownerID); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM settings WHERE setting_key = 'owner_badge_hidden'`)
	return err
}

func migrationV2Run(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, content FROM memos WHERE content LIKE '%#%' ORDER BY id`)
	if err != nil {
		return err
	}
	var fixes []memoTagFix
	for rows.Next() {
		var id int64
		var content string
		if err := rows.Scan(&id, &content); err != nil {
			rows.Close()
			return err
		}
		clean, tags := markdown.ScanTagsAndClean(content)
		if len(tags) == 0 {
			continue
		}
		raw, err := json.Marshal(tags)
		if err != nil {
			rows.Close()
			return err
		}
		fixes = append(fixes, memoTagFix{id: id, content: clean, tags: string(raw)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, f := range fixes {
		if _, err := tx.ExecContext(ctx, `UPDATE memos SET content = ?, tags = ? WHERE id = ?`, f.content, f.tags, f.id); err != nil {
			return err
		}
	}
	return nil
}
