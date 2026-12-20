package store

import (
	"context"
	"database/sql"
)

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
