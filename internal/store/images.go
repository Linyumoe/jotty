package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/markdown"
)

// ImageRow mirrors the memo_images table. SizeBytes covers the full variant,
// MediumSizeBytes and ThumbSizeBytes the smaller ones; the sum is quota usage.
type ImageRow struct {
	ID              int64
	UserID          int64
	MemoID          sql.NullInt64
	StorageScope    string
	BaseKey         string
	Mime            string
	Width, Height   int
	DominantColor   string
	SizeBytes       int64
	MediumSizeBytes int64
	ThumbSizeBytes  int64
	CreatedAt       string
}

func (im *ImageRow) QuotaBytes() int64 {
	return im.SizeBytes + im.MediumSizeBytes + im.ThumbSizeBytes
}

const imageCols = `id, user_id, memo_id, storage_scope, base_key, mime, width, height,
	dominant_color, size_bytes, medium_size_bytes, thumb_size_bytes, created_at`

func scanImage(s rowScanner) (*ImageRow, error) {
	im := &ImageRow{}
	err := s.Scan(&im.ID, &im.UserID, &im.MemoID, &im.StorageScope, &im.BaseKey, &im.Mime,
		&im.Width, &im.Height, &im.DominantColor, &im.SizeBytes, &im.MediumSizeBytes,
		&im.ThumbSizeBytes, &im.CreatedAt)
	if err != nil {
		return nil, err
	}
	return im, nil
}

// GetImageByKey returns an image row by its public base key.
func GetImageByKey(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, key string,
) (*ImageRow, error) {
	im, err := scanImage(q.QueryRowContext(ctx, `SELECT `+imageCols+` FROM memo_images WHERE base_key = ?`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return im, err
}

// ListImagesByMemo returns all images bound to one memo in insertion order.
func ListImagesByMemo(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, memoID int64,
) ([]ImageRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+imageCols+` FROM memo_images WHERE memo_id = ? ORDER BY id`, memoID)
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

// UsedQuotaBytes sums every variant byte for a user's images (pending included,
// avatars excluded).
func UsedQuotaBytes(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID int64,
) (int64, error) {
	var n sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT SUM(size_bytes + medium_size_bytes + thumb_size_bytes)
		FROM memo_images WHERE user_id = ?`, userID).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n.Int64, nil
}

type sqlExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// EffectiveQuota returns -1 for owner (unlimited), otherwise per-user override
// or the site default.
func EffectiveQuota(ctx context.Context, sqlDB *sql.DB, userID int64) (int64, error) {
	var role string
	var override sql.NullInt64
	if err := sqlDB.QueryRowContext(ctx, `SELECT role, storage_quota_bytes FROM users WHERE id = ?`, userID).Scan(&role, &override); err != nil {
		return 0, err
	}
	if role == "owner" {
		return -1, nil
	}
	if override.Valid {
		return override.Int64, nil
	}
	var raw string
	if err := sqlDB.QueryRowContext(ctx, `SELECT value FROM settings WHERE setting_key = 'default_user_quota_bytes'`).Scan(&raw); err != nil {
		return 209715200, nil //nolint:nilerr // missing setting falls back to the default quota
	}
	var n int64
	if _, err := fmt.Sscan(raw, &n); err != nil || n <= 0 {
		return 209715200, nil //nolint:nilerr // malformed setting falls back to the default quota
	}
	return n, nil
}

// InsertImage records one uploaded image. memoID may be nil (pending).
func InsertImage(ctx context.Context, sqlDB sqlExecer, userID int64, memoID sql.NullInt64, scope, key, mime string,
	w, h int, color string, fullBytes, mediumBytes, thumbBytes int64,
) error {
	if scope != "public" && scope != "private" {
		return errors.New("invalid storage scope")
	}
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO memo_images
		(user_id, memo_id, storage_scope, base_key, mime, width, height, dominant_color,
		 size_bytes, medium_size_bytes, thumb_size_bytes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, memoID, scope, key, mime, w, h, color, fullBytes, mediumBytes, thumbBytes, db.Now())
	return err
}

// InsertImageQuotaChecked re-checks the quota inside a BEGIN IMMEDIATE
// transaction before inserting, and rolls back if the user is over quota.
func InsertImageQuotaChecked(ctx context.Context, sqlDB *sql.DB, userID, addBytes int64,
	memoID sql.NullInt64, scope, key, mime string, w, h int, color string, fullBytes, mediumBytes, thumbBytes int64,
) error {
	tx, err := sqlDB.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	quota, err := EffectiveQuota(ctx, sqlDB, userID)
	if err != nil {
		return err
	}
	if quota >= 0 {
		used, err := UsedQuotaBytes(ctx, tx, userID)
		if err != nil {
			return err
		}
		if used+addBytes > quota {
			return errors.New("quota exceeded")
		}
	}
	if err := InsertImage(ctx, tx, userID, memoID, scope, key, mime, w, h, color, fullBytes, mediumBytes, thumbBytes); err != nil {
		return err
	}
	return tx.Commit()
}

// BindPendingImages binds the viewer's pending images (memo_id NULL) to a memo.
// Only the owner may bind, and count is capped at 4 per memo.
func BindPendingImages(ctx context.Context, sqlDB *sql.DB, memoID, userID int64, keys []string, scope string) error {
	if len(keys) == 0 {
		return nil
	}
	if len(keys) > 4 {
		return errors.New("too many images")
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, key := range keys {
		res, err := tx.ExecContext(ctx, `UPDATE memo_images SET memo_id = ?, storage_scope = ?
			WHERE base_key = ? AND user_id = ? AND memo_id IS NULL`, memoID, scope, key, userID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("image %s not found or not pending", key)
		}
	}
	return tx.Commit()
}

// UpdateMemoWithScope changes content/tags/visibility and all bound image
// scopes in one short transaction, so a partial migration never persists.
func UpdateMemoWithScope(ctx context.Context, sqlDB *sql.DB, memoID, userID int64, content, visibility string, tags []string, private bool) error {
	if visibility != "public" && visibility != "login" && visibility != "private" {
		return errors.New("invalid visibility")
	}
	clean, merged := markdown.CleanContentAndMergeTags(content, tags)
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE memos SET content = ?, tags = ?, visibility = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`, clean, encodeTags(merged), visibility, db.Now(), memoID, userID)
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
	scope := "public"
	if private {
		scope = "private"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE memo_images SET storage_scope = ? WHERE memo_id = ? AND user_id = ?`,
		scope, memoID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateImageScope sets storage_scope for every image bound to a memo.
func UpdateImageScope(ctx context.Context, sqlDB *sql.DB, memoID int64, private bool) error {
	scope := "public"
	if private {
		scope = "private"
	}
	_, err := sqlDB.ExecContext(ctx, `UPDATE memo_images SET storage_scope = ? WHERE memo_id = ?`, scope, memoID)
	return err
}

// DeleteImage removes one image row. Callers delete the files after success.
func DeleteImage(ctx context.Context, sqlDB *sql.DB, key string, userID int64) error {
	res, err := sqlDB.ExecContext(ctx, `DELETE FROM memo_images WHERE base_key = ? AND user_id = ?`, key, userID)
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

// DeleteImagesForMemo removes all image rows for a memo. Callers delete files.
func DeleteImagesForMemo(ctx context.Context, sqlDB *sql.DB, memoID, userID int64) ([]string, error) {
	rows, err := ListImagesByMemo(ctx, sqlDB, memoID)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, im := range rows {
		keys = append(keys, im.BaseKey)
	}
	if len(keys) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(keys))
	args := make([]any, 0, len(keys)+2)
	for i, k := range keys {
		placeholders[i] = "?"
		args = append(args, k)
	}
	args = append(args, userID, memoID)
	_, err = sqlDB.ExecContext(ctx, `DELETE FROM memo_images WHERE base_key IN (`+strings.Join(placeholders, ",")+`)
		AND user_id = ? AND memo_id = ?`, args...)
	if err != nil {
		return nil, err
	}
	return keys, nil
}

// SetMemoVisibility updates a memo and migrates all its images' storage_scope
// atomically. Files are moved by the caller around this transaction; on any DB
// error the caller moves them back (best-effort rollback).
func SetMemoVisibility(ctx context.Context, sqlDB *sql.DB, memoID, userID int64, visibility string) (from, to string, err error) {
	if visibility != "public" && visibility != "login" && visibility != "private" {
		return "", "", errors.New("invalid visibility")
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = tx.Rollback() }()
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT visibility FROM memos WHERE id = ? AND user_id = ?`, memoID, userID).Scan(&current); err != nil {
		return "", "", err
	}
	from = scopeOf(current)
	to = scopeOf(visibility)
	if _, err := tx.ExecContext(ctx, `UPDATE memos SET visibility = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		visibility, db.Now(), memoID, userID); err != nil {
		return "", "", err
	}
	if from != to {
		if _, err := tx.ExecContext(ctx, `UPDATE memo_images SET storage_scope = ? WHERE memo_id = ? AND user_id = ?`, to, memoID, userID); err != nil {
			return "", "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	return from, to, nil
}

func scopeOf(visibility string) string {
	if visibility == "public" {
		return "uploads"
	}
	return "private_uploads"
}

// ExpiredPending returns pending image keys older than the cutoff.
func ExpiredPending(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, cutoff time.Time,
) ([]ImageRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+imageCols+` FROM memo_images
		WHERE memo_id IS NULL AND created_at < ?`, cutoff.UTC().Format("2006-01-02T15:04:05Z"))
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

// DeleteImageByKey deletes a pending image row regardless of owner (cleanup job).
func DeleteImageByKey(ctx context.Context, sqlDB *sql.DB, key string) error {
	_, err := sqlDB.ExecContext(ctx, `DELETE FROM memo_images WHERE base_key = ? AND memo_id IS NULL`, key)
	return err
}

// SetAvatarKey writes a new avatar key (or clears it) in one short transaction.
// It returns the previous key so the caller can delete the old directory.
func SetAvatarKey(ctx context.Context, sqlDB *sql.DB, userID int64, key sql.NullString) (oldKey string, err error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var current sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT avatar_key FROM users WHERE id = ?`, userID).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if current.Valid {
		oldKey = current.String
	}
	now := db.Now()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET avatar_key = ?, avatar_updated_at = ?, updated_at = ? WHERE id = ?`,
		key, now, now, userID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return oldKey, nil
}
