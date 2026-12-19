// Package store: recycle bin (soft delete, SPEC §3.16 / §9 #26, M5).
//
// Deleting a memo sets memos.deleted_at instead of removing the row: the note
// disappears from every visible scope (visibleScope filters deleted_at IS NULL)
// but keeps its images and reactions so the author (or the owner, never for
// another user's private note) can restore it within TrashRetentionDays days.
// Permanent removal deletes rows in one transaction and returns the image
// directories for the HTTP layer to remove from disk.
package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
)

// TrashRetentionDays is how long a deleted memo stays restorable.
const TrashRetentionDays = 7

// TrashItem is a soft-deleted memo plus its deletion timestamp.
type TrashItem struct {
	Memo
	DeletedAt string
}

// SoftDeleteMemo moves a memo to the recycle bin. The author may always trash
// their own note; the owner may trash any visible note (never another user's
// private note, matching visibleTo).
func SoftDeleteMemo(ctx context.Context, sqlDB *sql.DB, id, actorID int64, isOwner bool) error {
	now := db.Now()
	ownerFlag := 0
	if isOwner {
		ownerFlag = 1
	}
	res, err := sqlDB.ExecContext(ctx, `UPDATE memos SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
		AND (user_id = ? OR (? = 1 AND visibility <> 'private'))`, now, now, id, actorID, ownerFlag)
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

// RestoreTrashedMemo brings a memo back from the recycle bin.
func RestoreTrashedMemo(ctx context.Context, sqlDB *sql.DB, id, actorID int64, isOwner bool) error {
	ownerFlag := 0
	if isOwner {
		ownerFlag = 1
	}
	res, err := sqlDB.ExecContext(ctx, `UPDATE memos SET deleted_at = NULL, updated_at = ?
		WHERE id = ? AND deleted_at IS NOT NULL
		AND (user_id = ? OR (? = 1 AND visibility <> 'private'))`, db.Now(), id, actorID, ownerFlag)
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

// trashScope builds the WHERE predicate for trash listings. all=true is the
// owner view: their own notes plus every non-private note of other users.
func trashScope(viewerID int64, all bool) (string, []any) {
	if all {
		return `m.deleted_at IS NOT NULL AND (m.user_id = ? OR m.visibility <> 'private')`, []any{viewerID}
	}
	return `m.deleted_at IS NOT NULL AND m.user_id = ?`, []any{viewerID}
}

// ListTrash returns soft-deleted memos, newest deletion first.
func ListTrash(ctx context.Context, sqlDB *sql.DB, viewerID int64, all bool, limit int) ([]TrashItem, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	where, args := trashScope(viewerID, all)
	q := `SELECT ` + memoJoinCols + `, m.deleted_at` + memoJoinFrom + ` WHERE ` + where +
		` ORDER BY m.deleted_at DESC, m.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := sqlDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrashItem
	for rows.Next() {
		var it TrashItem
		var pinned int
		var tagsRaw string
		err := rows.Scan(&it.ID, &it.UserID, &it.Content, &tagsRaw, &it.Visibility, &pinned, &it.CreatedAt, &it.UpdatedAt,
			&it.Username, &it.DisplayName, &it.Role, &it.AvatarKey, &it.TitleID, &it.TitleName, &it.TitleColor, &it.TitleIcon,
			&it.BadgeID, &it.BadgeName, &it.BadgeColor, &it.BadgeIcon, &it.DeletedAt)
		if err != nil {
			return nil, err
		}
		it.Tags = decodeTags(tagsRaw, it.Content)
		it.Pinned = pinned == 1
		out = append(out, it)
	}
	return out, rows.Err()
}

// CountTrash counts trash entries visible in the given scope.
func CountTrash(ctx context.Context, sqlDB *sql.DB, viewerID int64, all bool) (int, error) {
	where, args := trashScope(viewerID, all)
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*)`+memoJoinFrom+` WHERE `+where, args...).Scan(&n)
	return n, err
}

func trashImageRefs(ctx context.Context, tx *sql.Tx, memoID int64) ([]ImageFileRef, error) {
	rows, err := tx.QueryContext(ctx, `SELECT base_key, storage_scope FROM memo_images WHERE memo_id = ? ORDER BY id`, memoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ImageFileRef
	for rows.Next() {
		var key, scope string
		if err := rows.Scan(&key, &scope); err != nil {
			return nil, err
		}
		ref := ImageFileRef{Key: key, Scope: "uploads"}
		if scope == "private" {
			ref.Scope = "private_uploads"
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

func purgeTrashTx(ctx context.Context, tx *sql.Tx, id int64) ([]ImageFileRef, error) {
	refs, err := trashImageRefs(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	stmts := []string{
		`DELETE FROM reactions WHERE memo_id = ?`,
		`DELETE FROM memo_images WHERE memo_id = ?`,
		`DELETE FROM memos WHERE id = ?`,
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s, id); err != nil {
			return nil, err
		}
	}
	return refs, nil
}

// PurgeTrashedMemo permanently removes one trashed memo (and its reaction and
// image rows). It returns the image directories the caller must delete on disk.
func PurgeTrashedMemo(ctx context.Context, sqlDB *sql.DB, id, actorID int64, isOwner bool) ([]ImageFileRef, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var userID int64
	var visibility string
	err = tx.QueryRowContext(ctx, `SELECT user_id, visibility FROM memos WHERE id = ? AND deleted_at IS NOT NULL`, id).
		Scan(&userID, &visibility)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if userID != actorID && !(isOwner && visibility != "private") {
		return nil, ErrNotFound
	}
	refs, err := purgeTrashTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return refs, nil
}

// PurgeExpiredTrash permanently removes every trashed memo whose deleted_at is
// at or before cutoff. It returns how many memos were purged and the image
// directories to delete. Used by the daily maintenance goroutine.
func PurgeExpiredTrash(ctx context.Context, sqlDB *sql.DB, cutoff time.Time) (int, []ImageFileRef, error) {
	cut := db.FormatTime(cutoff)
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM memos WHERE deleted_at IS NOT NULL AND deleted_at <= ? ORDER BY id`, cut)
	if err != nil {
		return 0, nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, nil, err
	}
	rows.Close()
	var refs []ImageFileRef
	for _, id := range ids {
		r, err := purgeTrashTx(ctx, tx, id)
		if err != nil {
			return 0, nil, err
		}
		refs = append(refs, r...)
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return len(ids), refs, nil
}
