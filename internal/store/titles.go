package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Linyumoe/jotty/internal/db"
)

// TitleStat is a title plus its grant / wearing counters.
type TitleStat struct {
	Title
	Holders int // granted users
	Wearing int // users currently wearing it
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

// CreateTitle inserts a title after enforcing the 50-title cap and unique name.
// icon is an optional, server-validated built-in sprite key ("" = none).
func CreateTitle(ctx context.Context, sqlDB *sql.DB, name, color, icon string) (int64, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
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

// UpdateTitle renames / recolors a title and updates its optional icon.
// Name collisions (other rows) fail.
func UpdateTitle(ctx context.Context, sqlDB *sql.DB, id int64, name, color, icon string) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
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
	defer func() { _ = tx.Rollback() }()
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
	defer func() { _ = tx.Rollback() }()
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
	defer func() { _ = tx.Rollback() }()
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
