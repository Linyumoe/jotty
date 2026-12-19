package db

import (
	"context"
	"database/sql"
	"testing"
)

// v0.27.0 — migration v5 adds badges.system and turns the built-in「站长」
// identity into a system badge inside the badge library.

func legacyV4Site(t *testing.T, seed func(ctx context.Context, legacy *sql.DB)) string {
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()
	legacy, err := sql.Open("sqlite", legacyDSN(FilePath(dir)))
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	for _, m := range migrations[:4] {
		for _, stmt := range m.statements {
			if _, err := legacy.ExecContext(ctx, stmt); err != nil {
				t.Fatalf("legacy v%d schema: %v", m.version, err)
			}
		}
	}
	if _, err := legacy.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("schema_migrations: %v", err)
	}
	for _, v := range []int{1, 2, 3, 4} {
		if _, err := legacy.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, v, Now()); err != nil {
			t.Fatalf("seed v%d: %v", v, err)
		}
	}
	seed(ctx, legacy)
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}
	return dir
}

func v5Exec(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("seed %q: %v", query, err)
	}
}

func TestMigrationV5CreatesSystemBadgeForOwner(t *testing.T) {
	const stamp = "2026-12-18T00:00:00Z"
	dir := legacyV4Site(t, func(ctx context.Context, legacy *sql.DB) {
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES ('owner', 'x', 'owner', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES ('alice', 'x', 'user', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO badges (name, color, icon, created_at, updated_at) VALUES ('旧徽标', 'sky', 'star', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (2, 1, ?, 1)`, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO settings (setting_key, value, updated_at) VALUES ('owner_badge_hidden', '0', ?)`, stamp)
	})
	ctx := context.Background()
	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("Open with pending v5: %v", err)
	}
	defer sqlDB.Close()

	var v5 int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 5`).Scan(&v5); err != nil || v5 != 1 {
		t.Fatalf("schema_migrations v5 count = %d err=%v", v5, err)
	}
	var sysID int64
	var name, color, icon string
	var system int
	if err := sqlDB.QueryRowContext(ctx, `SELECT id, name, color, icon, system FROM badges WHERE system = 1`).Scan(&sysID, &name, &color, &icon, &system); err != nil {
		t.Fatalf("system badge missing: %v", err)
	}
	if name != "站长" || color != "amber" || icon != "admin_panel_settings" || system != 1 {
		t.Errorf("system badge = %q/%q/%q system=%d", name, color, icon, system)
	}
	// Legacy custom badge stays a regular badge.
	if err := sqlDB.QueryRowContext(ctx, `SELECT system FROM badges WHERE name = '旧徽标'`).Scan(&system); err != nil || system != 0 {
		t.Errorf("legacy badge system = %d err=%v, want 0", system, err)
	}
	// System badge is granted to the owner only.
	var ownerGrant, aliceGrant int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_badges WHERE user_id = 1 AND badge_id = ?`, sysID).Scan(&ownerGrant); err != nil || ownerGrant != 1 {
		t.Errorf("owner system grant = %d err=%v, want 1", ownerGrant, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_badges WHERE user_id = 2 AND badge_id = ?`, sysID).Scan(&aliceGrant); err != nil || aliceGrant != 0 {
		t.Errorf("alice system grant = %d err=%v, want 0", aliceGrant, err)
	}
	// Visible owner identity (hidden=0) -> owner wears the system badge.
	var ownerBadge sql.NullInt64
	if err := sqlDB.QueryRowContext(ctx, `SELECT badge_id FROM users WHERE id = 1`).Scan(&ownerBadge); err != nil || !ownerBadge.Valid || ownerBadge.Int64 != sysID {
		t.Errorf("owner worn badge = %+v err=%v, want system #%d", ownerBadge, err, sysID)
	}
	// Alice's own grant is untouched.
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_badges WHERE user_id = 2`).Scan(&aliceGrant); err != nil || aliceGrant != 1 {
		t.Errorf("alice grants = %d err=%v, want 1", aliceGrant, err)
	}
	// The legacy setting row is removed, and LoadSettings still works.
	var legacySettings int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE setting_key = 'owner_badge_hidden'`).Scan(&legacySettings); err != nil || legacySettings != 0 {
		t.Errorf("legacy setting rows = %d err=%v, want 0", legacySettings, err)
	}

	// Re-opening an already migrated site is a no-op.
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer again.Close()
	var badgeCount int
	if err := again.QueryRowContext(ctx, `SELECT COUNT(*) FROM badges`).Scan(&badgeCount); err != nil || badgeCount != 2 {
		t.Errorf("reopened badges = %d err=%v, want 2", badgeCount, err)
	}
}

func TestMigrationV5HonoursLegacyHiddenPreference(t *testing.T) {
	const stamp = "2026-12-18T00:00:00Z"
	// Owner had taken off the identity chip and wore nothing: after migration
	// the system badge is granted but NOT worn.
	dir := legacyV4Site(t, func(ctx context.Context, legacy *sql.DB) {
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES ('owner', 'x', 'owner', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO settings (setting_key, value, updated_at) VALUES ('owner_badge_hidden', '1', ?)`, stamp)
	})
	ctx := context.Background()
	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer sqlDB.Close()
	var sysID int64
	if err := sqlDB.QueryRowContext(ctx, `SELECT id FROM badges WHERE system = 1 AND name = '站长'`).Scan(&sysID); err != nil {
		t.Fatalf("system badge: %v", err)
	}
	var ownerBadge sql.NullInt64
	if err := sqlDB.QueryRowContext(ctx, `SELECT badge_id FROM users WHERE id = 1`).Scan(&ownerBadge); err != nil || ownerBadge.Valid {
		t.Errorf("owner worn badge = %+v err=%v, want NULL when hidden=1", ownerBadge, err)
	}
	var granted int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_badges WHERE user_id = 1 AND badge_id = ?`, sysID).Scan(&granted); err != nil || granted != 1 {
		t.Errorf("owner system grant = %d err=%v, want 1 even when not worn", granted, err)
	}
	var legacySettings int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE setting_key = 'owner_badge_hidden'`).Scan(&legacySettings); err != nil || legacySettings != 0 {
		t.Errorf("legacy setting rows = %d err=%v, want 0", legacySettings, err)
	}
}

func TestMigrationV5KeepsCustomWornBadge(t *testing.T) {
	const stamp = "2026-12-18T00:00:00Z"
	// Owner already wears a custom badge: strict one-badge rule means the
	// system badge is granted but the custom badge stays worn.
	dir := legacyV4Site(t, func(ctx context.Context, legacy *sql.DB) {
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES ('owner', 'x', 'owner', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO badges (name, color, icon, created_at, updated_at) VALUES ('自定义', 'violet', 'crown', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, badge_id, created_at, updated_at) VALUES ('bob', 'x', 'user', 1, ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `UPDATE users SET badge_id = 1 WHERE username = 'owner'`)
	})
	ctx := context.Background()
	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer sqlDB.Close()
	var customID, ownerBadge, sysID int64
	if err := sqlDB.QueryRowContext(ctx, `SELECT id FROM badges WHERE name = '自定义'`).Scan(&customID); err != nil {
		t.Fatalf("custom badge: %v", err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT id FROM badges WHERE system = 1`).Scan(&sysID); err != nil {
		t.Fatalf("system badge: %v", err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT badge_id FROM users WHERE username = 'owner'`).Scan(&ownerBadge); err != nil || ownerBadge != customID {
		t.Errorf("owner worn badge = %d err=%v, want custom #%d (system #%d)", ownerBadge, err, customID, sysID)
	}
	var sysGrant int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_badges WHERE user_id = (SELECT id FROM users WHERE username='owner') AND badge_id = ?`, sysID).Scan(&sysGrant); err != nil || sysGrant != 1 {
		t.Errorf("owner system grant = %d err=%v, want 1", sysGrant, err)
	}
}

func TestMigrationV5PromotesExistingOwnerNamedBadge(t *testing.T) {
	const stamp = "2026-12-18T00:00:00Z"
	// A pre-v0.27 site may already have a user-created badge named「站长」with
	// grants to other members: it is promoted to the single system badge and
	// non-owner grants are revoked.
	dir := legacyV4Site(t, func(ctx context.Context, legacy *sql.DB) {
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES ('owner', 'x', 'owner', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES ('alice', 'x', 'user', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO badges (name, color, icon, created_at, updated_at) VALUES ('站长', 'rose', 'crown', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (1, 1, ?, 1)`, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (2, 1, ?, 1)`, stamp)
	})
	ctx := context.Background()
	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer sqlDB.Close()
	var count int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM badges WHERE name = '站长' COLLATE NOCASE`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("站长 badge count = %d err=%v, want 1", count, err)
	}
	var sysID int64
	var color, icon string
	var system int
	if err := sqlDB.QueryRowContext(ctx, `SELECT id, color, icon, system FROM badges WHERE name = '站长'`).Scan(&sysID, &color, &icon, &system); err != nil || system != 1 {
		t.Fatalf("promoted system badge: id=%d system=%d err=%v", sysID, system, err)
	}
	// Existing colour / icon are preserved on promotion.
	if color != "rose" || icon != "crown" {
		t.Errorf("promoted badge colour/icon = %q/%q, want rose/crown", color, icon)
	}
	var aliceSys int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_badges WHERE user_id = 2 AND badge_id = ?`, sysID).Scan(&aliceSys); err != nil || aliceSys != 0 {
		t.Errorf("alice system grant = %d err=%v, want revoked", aliceSys, err)
	}
	var ownerBadge int64
	if err := sqlDB.QueryRowContext(ctx, `SELECT badge_id FROM users WHERE id = 1`).Scan(&ownerBadge); err != nil || ownerBadge != sysID {
		t.Errorf("owner worn badge = %d err=%v, want system #%d", ownerBadge, err, sysID)
	}
}

func TestMigrationV5NoOwnerNoSystemBadgeYet(t *testing.T) {
	const stamp = "2026-12-18T00:00:00Z"
	// Fresh database before install: no owner exists yet, so the system badge
	// is not created here (CreateOwnerTx creates and wears it on install).
	dir := legacyV4Site(t, func(ctx context.Context, legacy *sql.DB) {
		v5Exec(t, ctx, legacy, `INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES ('alice', 'x', 'user', ?, ?)`, stamp, stamp)
		v5Exec(t, ctx, legacy, `INSERT INTO settings (setting_key, value, updated_at) VALUES ('owner_badge_hidden', '1', ?)`, stamp)
	})
	ctx := context.Background()
	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer sqlDB.Close()
	var badges, legacySettings int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM badges`).Scan(&badges); err != nil || badges != 0 {
		t.Errorf("badges = %d err=%v, want 0 without an owner", badges, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE setting_key = 'owner_badge_hidden'`).Scan(&legacySettings); err != nil || legacySettings != 0 {
		t.Errorf("legacy setting rows = %d err=%v, want 0", legacySettings, err)
	}
	// The new column exists with the default value.
	v5Exec(t, ctx, sqlDB, `INSERT INTO badges (name, color, icon, created_at, updated_at) VALUES ('普通', 'auto', '', ?, ?)`, stamp, stamp)
	var system int
	if err := sqlDB.QueryRowContext(ctx, `SELECT system FROM badges WHERE name = '普通'`).Scan(&system); err != nil || system != 0 {
		t.Errorf("new badge system = %d err=%v, want 0", system, err)
	}
}
