package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Linyumoe/jotty/internal/db"
)

// Comment is a row of comments joined with its author display fields.
type Comment struct {
	ID          int64
	MemoID      int64
	UserID      int64
	ParentID    sql.NullInt64
	Content     string
	Sticker     string
	IsAI        bool
	CreatedAt   string
	Username    string
	DisplayName string
	Role        string
	AvatarKey   sql.NullString
	TitleID     sql.NullInt64
	TitleName   sql.NullString
	TitleColor  sql.NullString
	TitleIcon   sql.NullString
	BadgeID     sql.NullInt64
	BadgeName   sql.NullString
	BadgeColor  sql.NullString
	BadgeIcon   sql.NullString
}

const commentJoinCols = `c.id, c.memo_id, c.user_id, c.parent_id, c.content, c.sticker, c.is_ai, c.created_at,
	u.username, u.display_name, u.role, u.avatar_key, u.title_id, t.name, t.color, t.icon,
	u.badge_id, b.name, b.color, b.icon`

const commentJoinFrom = ` FROM comments c
	JOIN users u ON u.id = c.user_id
	LEFT JOIN titles t ON t.id = u.title_id
	LEFT JOIN badges b ON b.id = u.badge_id`

func scanComment(s rowScanner) (*Comment, error) {
	c := &Comment{}
	var isAI int
	err := s.Scan(&c.ID, &c.MemoID, &c.UserID, &c.ParentID, &c.Content, &c.Sticker, &isAI, &c.CreatedAt,
		&c.Username, &c.DisplayName, &c.Role, &c.AvatarKey, &c.TitleID, &c.TitleName, &c.TitleColor, &c.TitleIcon,
		&c.BadgeID, &c.BadgeName, &c.BadgeColor, &c.BadgeIcon)
	if err != nil {
		return nil, err
	}
	c.IsAI = isAI == 1
	return c, nil
}

// ErrBadParent is returned when a reply targets a non-existent comment, a
// comment on another memo, or another reply (only one reply level is allowed).
var ErrBadParent = errors.New("invalid parent comment")

// ListComments returns all comments of a memo, oldest first (threads stay flat;
// the view groups replies under their top-level parent).
func ListComments(ctx context.Context, sqlDB *sql.DB, memoID int64) ([]*Comment, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT `+commentJoinCols+commentJoinFrom+` WHERE c.memo_id = ? ORDER BY c.created_at ASC, c.id ASC`, memoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetComment fetches one comment by id.
func GetComment(ctx context.Context, sqlDB *sql.DB, id int64) (*Comment, error) {
	c, err := scanComment(sqlDB.QueryRowContext(ctx, `SELECT `+commentJoinCols+commentJoinFrom+` WHERE c.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// CreateComment inserts a comment. parentID == 0 creates a top-level comment;
// otherwise the parent must be a top-level comment on the same memo (max one
// reply level). Human comments (isAI=false) fan out AI triggers to the memo's
// persona owner and to a persona whose top-level comment was replied to;
// AI comments never create triggers (no bot-to-bot reply loops).
func CreateComment(ctx context.Context, sqlDB *sql.DB, memoID, userID, parentID int64, content, sticker string, isAI bool) (int64, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if parentID > 0 {
		var pmemo int64
		var pparent sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT memo_id, parent_id FROM comments WHERE id = ?`, parentID).Scan(&pmemo, &pparent)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrBadParent
		}
		if err != nil {
			return 0, err
		}
		if pmemo != memoID || pparent.Valid {
			return 0, ErrBadParent
		}
	}
	var memoAuthor int64
	if err := tx.QueryRowContext(ctx, `SELECT user_id FROM memos WHERE id = ?`, memoID).Scan(&memoAuthor); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	now := db.Now()
	aiBit := 0
	if isAI {
		aiBit = 1
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO comments (memo_id, user_id, parent_id, content, sticker, is_ai, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, memoID, userID, nullInt64(parentID), content, sticker, aiBit, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if !isAI {
		// Trigger the memo owner's persona (if any and enabled).
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO ai_triggers (persona_id, memo_id, comment_id, status, created_at)
			SELECT p.id, ?, ?, 'pending', ? FROM ai_personas p WHERE p.user_id = ? AND p.enabled = 1`,
			memoID, id, now, memoAuthor); err != nil {
			return 0, err
		}
		// Trigger the replied-to comment's persona (if it was an AI top-level comment).
		if parentID > 0 {
			var parentAI int
			var parentUser int64
			if err := tx.QueryRowContext(ctx, `SELECT is_ai, user_id FROM comments WHERE id = ?`, parentID).Scan(&parentAI, &parentUser); err != nil {
				return 0, err
			}
			if parentAI == 1 {
				if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO ai_triggers (persona_id, memo_id, comment_id, status, created_at)
					SELECT p.id, ?, ?, 'pending', ? FROM ai_personas p WHERE p.user_id = ? AND p.enabled = 1`,
					memoID, id, now, parentUser); err != nil {
					return 0, err
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func nullInt64(v int64) any {
	if v <= 0 {
		return nil
	}
	return v
}

// DeleteComment removes a comment; replies cascade via the foreign key.
func DeleteComment(ctx context.Context, sqlDB *sql.DB, id int64) error {
	res, err := sqlDB.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CommentCounts returns the number of comments per memo for the given ids.
func CommentCounts(ctx context.Context, sqlDB *sql.DB, memoIDs []int64) (map[int64]int, error) {
	out := map[int64]int{}
	if len(memoIDs) == 0 {
		return out, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(memoIDs)), ",")
	args := make([]any, len(memoIDs))
	for i, id := range memoIDs {
		args[i] = id
	}
	rows, err := sqlDB.QueryContext(ctx, `SELECT memo_id, COUNT(*) FROM comments WHERE memo_id IN (`+ph+`) GROUP BY memo_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}
