package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Linyumoe/jotty/internal/db"
)

// BadgeStat is a badge plus its grant / wearing counters.
type BadgeStat struct {
	Badge
	Holders int
	Wearing int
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

// CreateBadge inserts a badge after enforcing the 50-badge cap and unique name.
func CreateBadge(ctx context.Context, sqlDB *sql.DB, name, color, icon string) (int64, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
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

// UpdateBadge renames / recolors a badge and updates its optional icon.
// The system badge cannot be renamed (ErrBadgeSystem); its color and icon
// stay editable.
func UpdateBadge(ctx context.Context, sqlDB *sql.DB, id int64, name, color, icon string) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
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
	defer func() { _ = tx.Rollback() }()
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
	defer func() { _ = tx.Rollback() }()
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
	defer func() { _ = tx.Rollback() }()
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
// badge is rejected here for non-owner accounts as a defense in depth.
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
