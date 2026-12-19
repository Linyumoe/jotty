package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Linyumoe/jotty/internal/db"
)

// Admin-side mutations for members, titles and site export (SPEC M4 §3.9/§3.10).
// Every function runs in a short immediate transaction (the DSN sets
// _txlock=immediate) and returns store sentinel errors for the HTTP layer.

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

// TitleStat is a title plus its grant / wearing counters.
type TitleStat struct {
	Title
	Holders int // granted users
	Wearing int // users currently wearing it
}

// BadgeStat is a badge plus its grant / wearing counters.
type BadgeStat struct {
	Badge
	Holders int
	Wearing int
}

// ListTitlesWithStats returns the full title library ordered by id.
func ListTitlesWithStats(ctx context.Context, sqlDB *sql.DB) ([]TitleStat, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT t.id, t.name, t.color, t.icon, t.created_at, t.updated_at,
		(SELECT COUNT(*) FROM user_titles ut WHERE ut.title_id = t.id),
		(SELECT COUNT(*) FROM users u WHERE u.title_id = t.id)
		FROM titles t ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TitleStat
	for rows.Next() {
		var s TitleStat
		if err := rows.Scan(&s.ID, &s.Name, &s.Color, &s.Icon, &s.CreatedAt, &s.UpdatedAt, &s.Holders, &s.Wearing); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ListBadgesWithStats returns the full badge library ordered by id.
func ListBadgesWithStats(ctx context.Context, sqlDB *sql.DB) ([]BadgeStat, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT b.id, b.name, b.color, b.icon, b.system, b.created_at, b.updated_at,
		(SELECT COUNT(*) FROM user_badges ub WHERE ub.badge_id = b.id),
		(SELECT COUNT(*) FROM users u WHERE u.badge_id = b.id)
		FROM badges b ORDER BY b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BadgeStat
	for rows.Next() {
		var s BadgeStat
		var system int
		if err := rows.Scan(&s.ID, &s.Name, &s.Color, &s.Icon, &system, &s.CreatedAt, &s.UpdatedAt, &s.Holders, &s.Wearing); err != nil {
			return nil, err
		}
		s.System = system == 1
		out = append(out, s)
	}
	return out, rows.Err()
}

func titleNameTaken(ctx context.Context, tx *sql.Tx, name string, excludeID int64) (bool, error) {
	var n int
	var err error
	if excludeID > 0 {
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles WHERE name = ? COLLATE NOCASE AND id <> ?`, name, excludeID).Scan(&n)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles WHERE name = ? COLLATE NOCASE`, name).Scan(&n)
	}
	return n > 0, err
}

func badgeNameTaken(ctx context.Context, tx *sql.Tx, name string, excludeID int64) (bool, error) {
	var n int
	var err error
	if excludeID > 0 {
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM badges WHERE name = ? COLLATE NOCASE AND id <> ?`, name, excludeID).Scan(&n)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM badges WHERE name = ? COLLATE NOCASE`, name).Scan(&n)
	}
	return n > 0, err
}

// CreateTitle inserts a title after enforcing the 50-title cap and unique name.
// icon is an optional, server-validated built-in sprite key ("" = none).
func CreateTitle(ctx context.Context, sqlDB *sql.DB, name, color, icon string) (int64, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles`).Scan(&count); err != nil {
		return 0, err
	}
	if count >= MaxTitles {
		return 0, ErrTitleLimit
	}
	taken, err := titleNameTaken(ctx, tx, name, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, ErrTitleTaken
	}
	now := db.Now()
	res, err := tx.ExecContext(ctx, `INSERT INTO titles (name, color, icon, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		name, color, icon, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateTitle renames / recolours a title and updates its optional icon.
// Name collisions (other rows) fail.
func UpdateTitle(ctx context.Context, sqlDB *sql.DB, id int64, name, color, icon string) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles WHERE id = ?`, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	taken, err := titleNameTaken(ctx, tx, name, id)
	if err != nil {
		return err
	}
	if taken {
		return ErrTitleTaken
	}
	if _, err := tx.ExecContext(ctx, `UPDATE titles SET name = ?, color = ?, icon = ?, updated_at = ? WHERE id = ?`,
		name, color, icon, db.Now(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteTitle removes a title and, in the same transaction, clears every grant
// and every wearer's title_id. Returns the deleted title's name.
func DeleteTitle(ctx context.Context, sqlDB *sql.DB, id int64) (string, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var name string
	err = tx.QueryRowContext(ctx, `SELECT name FROM titles WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	now := db.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET title_id = NULL, updated_at = ? WHERE title_id = ?`, now, id); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_titles WHERE title_id = ?`, id); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM titles WHERE id = ?`, id); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return name, nil
}

// GrantTitleToAllUsers grants one title to every existing user without
// touching anyone's currently worn title. Returns the number of new grants.
func GrantTitleToAllUsers(ctx context.Context, sqlDB *sql.DB, titleID, grantedBy int64) (int, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles WHERE id = ?`, titleID).Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, ErrNotFound
	}
	var by any
	if grantedBy > 0 {
		by = grantedBy
	}
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_titles (user_id, title_id, granted_at, granted_by)
		SELECT id, ?, ?, ? FROM users`, titleID, db.Now(), by)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(n), nil
}

// SaveUserTitles replaces a user's granted titles and worn title atomically.
// wearTitleID == 0 clears the worn title; a worn title that is not part of the
// granted set is cleared automatically (revoking the worn title blanks it).
func SaveUserTitles(ctx context.Context, sqlDB *sql.DB, userID int64, titleIDs []int64, wearTitleID, grantedBy int64) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ?`, userID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	seen := map[int64]bool{}
	clean := make([]int64, 0, len(titleIDs))
	for _, id := range titleIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		var one int
		terr := tx.QueryRowContext(ctx, `SELECT 1 FROM titles WHERE id = ?`, id).Scan(&one)
		if errors.Is(terr, sql.ErrNoRows) {
			return ErrNotFound
		}
		if terr != nil {
			return terr
		}
		clean = append(clean, id)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_titles WHERE user_id = ?`, userID); err != nil {
		return err
	}
	var by any
	if grantedBy > 0 {
		by = grantedBy
	}
	now := db.Now()
	for _, id := range clean {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_titles (user_id, title_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
			userID, id, now, by); err != nil {
			return err
		}
	}
	var wear sql.NullInt64
	if wearTitleID > 0 && seen[wearTitleID] {
		wear = sql.NullInt64{Int64: wearTitleID, Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET title_id = ?, updated_at = ? WHERE id = ?`, wear, now, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetUserWornTitle sets (or clears, when titleID == 0) the title a user wears.
// Permission checks (granted / owner) belong to the HTTP layer.
func SetUserWornTitle(ctx context.Context, sqlDB *sql.DB, userID, titleID int64) error {
	var wear sql.NullInt64
	if titleID > 0 {
		wear = sql.NullInt64{Int64: titleID, Valid: true}
	}
	res, err := sqlDB.ExecContext(ctx, `UPDATE users SET title_id = ?, updated_at = ? WHERE id = ?`, wear, db.Now(), userID)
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

// CreateBadge inserts a badge after enforcing the 50-badge cap and unique name.
func CreateBadge(ctx context.Context, sqlDB *sql.DB, name, color, icon string) (int64, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM badges`).Scan(&count); err != nil {
		return 0, err
	}
	if count >= MaxBadges {
		return 0, ErrBadgeLimit
	}
	taken, err := badgeNameTaken(ctx, tx, name, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, ErrBadgeTaken
	}
	now := db.Now()
	res, err := tx.ExecContext(ctx, `INSERT INTO badges (name, color, icon, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		name, color, icon, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateBadge renames / recolours a badge and updates its optional icon.
// The system badge cannot be renamed (ErrBadgeSystem); its colour and icon
// stay editable.
func UpdateBadge(ctx context.Context, sqlDB *sql.DB, id int64, name, color, icon string) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var currentName string
	var system int
	err = tx.QueryRowContext(ctx, `SELECT name, system FROM badges WHERE id = ?`, id).Scan(&currentName, &system)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if system == 1 {
		if !strings.EqualFold(strings.TrimSpace(name), SystemBadgeName) {
			return ErrBadgeSystem
		}
		name = SystemBadgeName
	}
	taken, err := badgeNameTaken(ctx, tx, name, id)
	if err != nil {
		return err
	}
	if taken {
		return ErrBadgeTaken
	}
	if _, err := tx.ExecContext(ctx, `UPDATE badges SET name = ?, color = ?, icon = ?, updated_at = ? WHERE id = ?`,
		name, color, icon, db.Now(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteBadge removes a badge and, in the same transaction, clears every grant
// and every wearer's badge_id. Returns the deleted badge name.
// The system badge cannot be deleted (ErrBadgeSystem).
func DeleteBadge(ctx context.Context, sqlDB *sql.DB, id int64) (string, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var name string
	var system int
	err = tx.QueryRowContext(ctx, `SELECT name, system FROM badges WHERE id = ?`, id).Scan(&name, &system)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if system == 1 {
		return "", ErrBadgeSystem
	}
	now := db.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET badge_id = NULL, updated_at = ? WHERE badge_id = ?`, now, id); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_badges WHERE badge_id = ?`, id); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM badges WHERE id = ?`, id); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return name, nil
}

// GrantBadgeToAllUsers grants one badge to every existing user without
// touching anyone's currently worn badge. Returns the number of new grants.
// The system badge is owner-only and cannot be granted to all users.
func GrantBadgeToAllUsers(ctx context.Context, sqlDB *sql.DB, badgeID, grantedBy int64) (int, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var system int
	err = tx.QueryRowContext(ctx, `SELECT system FROM badges WHERE id = ?`, badgeID).Scan(&system)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if system == 1 {
		return 0, ErrBadgeSystem
	}
	var by any
	if grantedBy > 0 {
		by = grantedBy
	}
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_badges (user_id, badge_id, granted_at, granted_by)
		SELECT id, ?, ?, ? FROM users`, badgeID, db.Now(), by)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(n), nil
}

// SaveUserBadges replaces a user's granted badges and worn badge atomically.
// A worn badge outside the granted set is cleared automatically.
// System badge rules (v0.27.0): only the owner may hold/wear it, the owner
// always keeps its grant (cannot be revoked), and only one badge is worn.
func SaveUserBadges(ctx context.Context, sqlDB *sql.DB, userID int64, badgeIDs []int64, wearBadgeID, grantedBy int64) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role string
	err = tx.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	targetIsOwner := role == "owner"
	sysID, err := systemBadgeIDTx(ctx, tx)
	if err != nil {
		return err
	}
	if wearBadgeID > 0 && wearBadgeID == sysID && !targetIsOwner {
		return ErrBadgeSystem
	}
	seen := map[int64]bool{}
	clean := make([]int64, 0, len(badgeIDs)+1)
	for _, id := range badgeIDs {
		if id <= 0 || seen[id] {
			continue
		}
		var system int
		terr := tx.QueryRowContext(ctx, `SELECT system FROM badges WHERE id = ?`, id).Scan(&system)
		if errors.Is(terr, sql.ErrNoRows) {
			return ErrNotFound
		}
		if terr != nil {
			return terr
		}
		if system == 1 {
			if !targetIsOwner {
				return ErrBadgeSystem
			}
			continue // added below so the owner always keeps the system grant
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if targetIsOwner && sysID > 0 && !seen[sysID] {
		seen[sysID] = true
		clean = append(clean, sysID)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_badges WHERE user_id = ?`, userID); err != nil {
		return err
	}
	var by any
	if grantedBy > 0 {
		by = grantedBy
	}
	now := db.Now()
	for _, id := range clean {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
			userID, id, now, by); err != nil {
			return err
		}
	}
	var wear sql.NullInt64
	if wearBadgeID > 0 && seen[wearBadgeID] {
		wear = sql.NullInt64{Int64: wearBadgeID, Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET badge_id = ?, updated_at = ? WHERE id = ?`, wear, now, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetUserWornBadge sets (or clears, when badgeID == 0) the badge a user wears.
// Permission checks (granted / owner) belong to the HTTP layer, but the system
// badge is rejected here for non-owner accounts as a defence in depth.
func SetUserWornBadge(ctx context.Context, sqlDB *sql.DB, userID, badgeID int64) error {
	if badgeID > 0 {
		var role string
		if err := sqlDB.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, userID).Scan(&role); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		var system int
		if err := sqlDB.QueryRowContext(ctx, `SELECT system FROM badges WHERE id = ?`, badgeID).Scan(&system); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if system == 1 && role != "owner" {
			return ErrBadgeSystem
		}
	}
	var wear sql.NullInt64
	if badgeID > 0 {
		wear = sql.NullInt64{Int64: badgeID, Valid: true}
	}
	res, err := sqlDB.ExecContext(ctx, `UPDATE users SET badge_id = ?, updated_at = ? WHERE id = ?`, wear, db.Now(), userID)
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
	defer tx.Rollback()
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
	defer tx.Rollback()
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
	defer tx.Rollback()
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
	rows, qerr := tx.QueryContext(ctx, `SELECT base_key, storage_scope FROM memo_images WHERE user_id = ? ORDER BY id`, targetID)
	if qerr != nil {
		return "", "", nil, qerr
	}
	for rows.Next() {
		var key, scope string
		if serr := rows.Scan(&key, &scope); serr != nil {
			rows.Close()
			return "", "", nil, serr
		}
		ref := ImageFileRef{Key: key, Scope: "uploads"}
		if scope == "private" {
			ref.Scope = "private_uploads"
		}
		images = append(images, ref)
	}
	if rerr := rows.Err(); rerr != nil {
		rows.Close()
		return "", "", nil, rerr
	}
	rows.Close()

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

// ListAllMemosForExport returns every memo (all visibilities, all authors,
// excluding soft-deleted rows) for the owner-only full-site export.
func ListAllMemosForExport(ctx context.Context, sqlDB *sql.DB) ([]Memo, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT `+memoJoinCols+memoJoinFrom+` WHERE m.deleted_at IS NULL ORDER BY m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Memo
	for rows.Next() {
		m, err := scanMemo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// ListAllImages returns every image row (pending included) ordered by id.
func ListAllImages(ctx context.Context, sqlDB *sql.DB) ([]ImageRow, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT `+imageCols+` FROM memo_images ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ImageRow
	for rows.Next() {
		im, err := scanImage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *im)
	}
	return out, rows.Err()
}

// ListAllReactionCounts returns per-memo reaction counts grouped by memo id.
func ListAllReactionCounts(ctx context.Context, sqlDB *sql.DB) (map[int64][]ReactionRow, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT memo_id, emoji, COUNT(*) FROM reactions GROUP BY memo_id, emoji ORDER BY memo_id, COUNT(*) DESC, emoji`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]ReactionRow{}
	for rows.Next() {
		var memoID int64
		var r ReactionRow
		if err := rows.Scan(&memoID, &r.Emoji, &r.Count); err != nil {
			return nil, err
		}
		out[memoID] = append(out[memoID], r)
	}
	return out, rows.Err()
}
