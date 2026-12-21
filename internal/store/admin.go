package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Linyumoe/jotty/internal/db"
)

var (
	// ErrTitleLimit is returned when the site already holds MaxTitles titles.
	ErrTitleLimit = errors.New("title limit reached")
	// ErrTitleTaken is returned when a title name collides (case-insensitive).
	ErrTitleTaken = errors.New("title name taken")
	// ErrBadgeLimit is returned when the badge library reaches its hard cap.
	ErrBadgeLimit = errors.New("badge limit reached")
	// ErrBadgeTaken is returned when a badge name collides (case-insensitive).
	ErrBadgeTaken = errors.New("badge name taken")
	// ErrProtectedTarget is returned when an action targets the owner account.
	ErrProtectedTarget = errors.New("protected target")
	// ErrBadgeSystem is returned when a caller tries to rename, delete,
	// grant-all or assign the built-in system badge in a forbidden way (v0.27.0).
	ErrBadgeSystem = errors.New("system badge")
)

// MaxTitles is the hard cap on the site title library (SPEC §3.9).
// MaxBadges is the matching cap for the badge library (SPEC §3.19).
const (
	MaxTitles = 50
	MaxBadges = 50
)

// The built-in system badge「站长」(v0.27.0, SPEC §3.19). It lives in the
// badge library like any other badge, is always granted to the owner, can be
// worn only by the owner (at most one worn badge in total) and cannot be
// deleted, renamed or granted to other members. Color and icon remain editable.
const (
	SystemBadgeName  = "站长"
	SystemBadgeColor = "amber"
	SystemBadgeIcon  = "admin_panel_settings"
)

// ensureSystemBadgeTx returns the id of the system badge, creating it (or
// promoting an existing same-named badge) when missing. Callers run inside a
// write transaction.
func ensureSystemBadgeTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	now := db.Now()
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM badges WHERE system = 1 ORDER BY id LIMIT 1`).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, `SELECT id FROM badges WHERE name = ? COLLATE NOCASE ORDER BY id LIMIT 1`, SystemBadgeName).Scan(&id)
	if err == nil {
		if _, uerr := tx.ExecContext(ctx, `UPDATE badges SET system = 1, updated_at = ? WHERE id = ?`, now, id); uerr != nil {
			return 0, uerr
		}
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO badges (name, color, icon, system, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?)`,
		SystemBadgeName, SystemBadgeColor, SystemBadgeIcon, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// systemBadgeIDTx returns the system badge id, or 0 when none exists yet.
func systemBadgeIDTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM badges WHERE system = 1 ORDER BY id LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// SetUserStatus enables or disables a non-owner user; disabling revokes every
// session in the same transaction. Returns the target username.
func SetUserStatus(ctx context.Context, sqlDB *sql.DB, targetID int64, status string) (string, error) {
	if status != "active" && status != "disabled" {
		return "", errors.New("invalid status")
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var username, role string
	err = tx.QueryRowContext(ctx, `SELECT username, role FROM users WHERE id = ?`, targetID).Scan(&username, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if role == "owner" {
		return "", ErrProtectedTarget
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET status = ?, updated_at = ? WHERE id = ?`, status, db.Now(), targetID); err != nil {
		return "", err
	}
	if status == "disabled" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, targetID); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return username, nil
}

// AdminResetPassword sets a temporary password (must_change_password = 1) and
// revokes all sessions of a non-owner user. Returns the target username.
func AdminResetPassword(ctx context.Context, sqlDB *sql.DB, targetID int64, passwordHash string) (string, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var username, role string
	err = tx.QueryRowContext(ctx, `SELECT username, role FROM users WHERE id = ?`, targetID).Scan(&username, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if role == "owner" {
		return "", ErrProtectedTarget
	}
	now := db.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 1, updated_at = ? WHERE id = ?`,
		passwordHash, now, targetID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, targetID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return username, nil
}

// SetUserQuotaOverride sets (or clears, with Valid=false) a per-user storage
// quota override in bytes.
func SetUserQuotaOverride(ctx context.Context, sqlDB *sql.DB, targetID int64, quota sql.NullInt64) error {
	res, err := sqlDB.ExecContext(ctx, `UPDATE users SET storage_quota_bytes = ?, updated_at = ? WHERE id = ?`,
		quota, db.Now(), targetID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ImageFileRef identifies an on-disk image directory (scope = uploads dir).
type ImageFileRef struct {
	Key   string
	Scope string // "uploads" or "private_uploads"
}

// DeleteUserCascade permanently removes a non-owner user and every row that
// belongs to them (memos, images, reactions, grants, sessions, API tokens).
// It returns the file references the caller must delete from disk.
func DeleteUserCascade(ctx context.Context, sqlDB *sql.DB, targetID int64) (username, avatarKey string, images []ImageFileRef, err error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", "", nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var role string
	var avatar sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT username, role, avatar_key FROM users WHERE id = ?`, targetID).
		Scan(&username, &role, &avatar)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	if role == "owner" {
		return "", "", nil, ErrProtectedTarget
	}
	if err := func() error {
		rows, qerr := tx.QueryContext(ctx, `SELECT base_key, storage_scope FROM memo_images WHERE user_id = ? ORDER BY id`, targetID)
		if qerr != nil {
			return qerr
		}
		defer rows.Close()
		for rows.Next() {
			var key, scope string
			if serr := rows.Scan(&key, &scope); serr != nil {
				return serr
			}
			ref := ImageFileRef{Key: key, Scope: "uploads"}
			if scope == "private" {
				ref.Scope = "private_uploads"
			}
			images = append(images, ref)
		}
		return rows.Err()
	}(); err != nil {
		return "", "", nil, err
	}

	stmts := []string{
		`DELETE FROM reactions WHERE memo_id IN (SELECT id FROM memos WHERE user_id = ?)`,
		`DELETE FROM memo_images WHERE user_id = ?`,
		`DELETE FROM memos WHERE user_id = ?`,
		`DELETE FROM user_titles WHERE user_id = ?`,
		`DELETE FROM user_badges WHERE user_id = ?`,
		`DELETE FROM sessions WHERE user_id = ?`,
		`DELETE FROM api_tokens WHERE user_id = ?`,
		`DELETE FROM users WHERE id = ?`,
	}
	for _, s := range stmts {
		if _, derr := tx.ExecContext(ctx, s, targetID); derr != nil {
			return "", "", nil, derr
		}
	}
	if cerr := tx.Commit(); cerr != nil {
		return "", "", nil, cerr
	}
	if avatar.Valid {
		avatarKey = avatar.String
	}
	return username, avatarKey, images, nil
}
