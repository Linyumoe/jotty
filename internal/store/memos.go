// Package store: memo persistence and visibility-scoped queries (SPEC §3.4, §4.1, M2).
//
// Every read that can expose a memo goes through visibleScope so that invisible
// notes return no rows (404 at the HTTP layer) and never leak counts or tags.
// The single hard rule: owner can see others' public/login notes but NEVER
// another user's "private" note.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/markdown"
)

// Memo is one row of the memos table joined with its author display fields.
type Memo struct {
	ID          int64
	UserID      int64
	Content     string
	Tags        []string
	Visibility  string
	Pinned      bool
	CreatedAt   string
	UpdatedAt   string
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

const memoJoinCols = `m.id, m.user_id, m.content, m.tags, m.visibility, m.pinned, m.created_at, m.updated_at,
	u.username, u.display_name, u.role, u.avatar_key, u.title_id, t.name, t.color, t.icon,
	u.badge_id, b.name, b.color, b.icon`

const memoJoinFrom = ` FROM memos m
	JOIN users u ON u.id = m.user_id
	LEFT JOIN titles t ON t.id = u.title_id
	LEFT JOIN badges b ON b.id = u.badge_id`

type memoScanner interface{ Scan(dest ...any) error }

// encodeTags serialises tags as a JSON array for memos.tags.
func encodeTags(tags []string) string {
	if len(tags) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(tags)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// decodeTags parses memos.tags; legacy rows without a stored array fall back
// to extracting #tags from their content (covers raw-SQL fixtures too).
func decodeTags(raw, content string) []string {
	var tags []string
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &tags); err != nil {
			tags = nil
		}
	}
	if len(tags) == 0 {
		tags = markdown.ExtractTags(content)
	}
	if tags == nil {
		tags = []string{}
	}
	return tags
}

func scanMemo(s memoScanner) (*Memo, error) {
	m := &Memo{}
	var pinned int
	var tagsRaw string
	err := s.Scan(&m.ID, &m.UserID, &m.Content, &tagsRaw, &m.Visibility, &pinned, &m.CreatedAt, &m.UpdatedAt,
		&m.Username, &m.DisplayName, &m.Role, &m.AvatarKey, &m.TitleID, &m.TitleName, &m.TitleColor, &m.TitleIcon,
		&m.BadgeID, &m.BadgeName, &m.BadgeColor, &m.BadgeIcon)
	if err != nil {
		return nil, err
	}
	m.Tags = decodeTags(tagsRaw, m.Content)
	m.Pinned = pinned == 1
	return m, nil
}

// CreateMemo inserts a memo and returns its id. Legacy "#tag" tokens are
// moved out of content into the independent tags column.
func CreateMemo(ctx context.Context, sqlDB *sql.DB, userID int64, content, visibility string, tags []string) (int64, error) {
	if visibility != "public" && visibility != "login" && visibility != "private" {
		return 0, errors.New("invalid visibility")
	}
	clean, merged := markdown.CleanContentAndMergeTags(content, tags)
	now := db.Now()
	res, err := sqlDB.ExecContext(ctx, `INSERT INTO memos (user_id, content, tags, visibility, pinned, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, userID, clean, encodeTags(merged), visibility, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetMemoByID returns a live memo row by primary key (no visibility check —
// callers must apply visibleTo before exposing it). Soft-deleted memos (in the
// recycle bin) are not returned; use MemoAuthorByID for audit/ownership lookups.
func GetMemoByID(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (*Memo, error) {
	m, err := scanMemo(q.QueryRowContext(ctx, `SELECT `+memoJoinCols+memoJoinFrom+` WHERE m.id = ? AND m.deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

// MemoAuthorByID returns the author username of any memo row (including notes
// in the recycle bin), for audit details; ErrNotFound when the row is gone.
func MemoAuthorByID(ctx context.Context, sqlDB *sql.DB, id int64) (string, error) {
	var username string
	err := sqlDB.QueryRowContext(ctx, `SELECT u.username FROM memos m JOIN users u ON u.id = m.user_id WHERE m.id = ?`, id).Scan(&username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return username, err
}

// CanSee implements the unified visibleTo(viewer) rule (SPEC §3.4).
// viewerID==0 means guest; owner status does not grant access to others' private notes.
func CanSee(m *Memo, viewerID int64) bool {
	switch m.Visibility {
	case "public":
		return true
	case "login":
		return viewerID > 0
	case "private":
		return viewerID > 0 && viewerID == m.UserID
	default:
		return false
	}
}

// visibleScope returns the SQL predicate plus its bind arguments for the viewer.
// Owner is intentionally NOT special-cased: private notes are author-only.
func visibleScope(viewerID int64) (string, []any) {
	if viewerID <= 0 {
		return `m.deleted_at IS NULL AND m.visibility = 'public'`, nil
	}
	return `m.deleted_at IS NULL AND (
		m.visibility = 'public'
		OR m.visibility = 'login'
		OR (m.visibility = 'private' AND m.user_id = ?)
	)`, []any{viewerID}
}

// EscapeLike escapes LIKE wildcards per SPEC §3.8 (ESCAPE '\').
func EscapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// MemoFilter groups the optional filters for list queries.
type MemoFilter struct {
	ViewerID   int64
	Query      string // keyword: content / username / display name (LIKE, escaped)
	Tag        string // exact tag token parsed from content
	Date       string // YYYY-MM-DD in Asia/Shanghai natural day
	From       string // inclusive YYYY-MM-DD (Asia/Shanghai) — API list (v0.24.0)
	To         string // inclusive YYYY-MM-DD (Asia/Shanghai) — API list (v0.24.0)
	Visibility string // exact visibility filter (public/login/private) — API list
	AuthorID   int64  // 0 = any author
	Limit      int
	Offset     int
}

func (f MemoFilter) clauses() (string, []any) {
	scope, args := visibleScope(f.ViewerID)
	var b strings.Builder
	b.WriteString(scope)
	if f.AuthorID > 0 {
		b.WriteString(` AND m.user_id = ?`)
		args = append(args, f.AuthorID)
	}
	if f.Query != "" {
		like := "%" + EscapeLike(f.Query) + "%"
		b.WriteString(` AND (m.content LIKE ? ESCAPE '\' COLLATE NOCASE
			OR m.tags LIKE ? ESCAPE '\' COLLATE NOCASE
			OR u.username LIKE ? ESCAPE '\' COLLATE NOCASE
			OR u.display_name LIKE ? ESCAPE '\' COLLATE NOCASE)`)
		args = append(args, like, like, like, like)
	}
	if f.Tag != "" {
		// Independent tags are stored as a JSON array; also keep matching the
		// legacy "#tag" token in content for rows written before migration.
		tagLike := "%\"" + EscapeLike(f.Tag) + "\"%"
		legacyLike := "%#" + EscapeLike(f.Tag) + "%"
		b.WriteString(` AND (m.tags LIKE ? ESCAPE '\' COLLATE NOCASE OR m.content LIKE ? ESCAPE '\' COLLATE NOCASE)`)
		args = append(args, tagLike, legacyLike)
	}
	if f.Date != "" {
		b.WriteString(` AND date(m.created_at, '+8 hours') = ?`)
		args = append(args, f.Date)
	}
	if f.From != "" {
		b.WriteString(` AND date(m.created_at, '+8 hours') >= ?`)
		args = append(args, f.From)
	}
	if f.To != "" {
		b.WriteString(` AND date(m.created_at, '+8 hours') <= ?`)
		args = append(args, f.To)
	}
	if f.Visibility != "" {
		b.WriteString(` AND m.visibility = ?`)
		args = append(args, f.Visibility)
	}
	return b.String(), args
}

// ListMemos returns visible memos, pinned-first then newest, with pagination.
func ListMemos(ctx context.Context, sqlDB *sql.DB, f MemoFilter) ([]Memo, error) {
	where, args := f.clauses()
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	q := `SELECT ` + memoJoinCols + memoJoinFrom + ` WHERE ` + where +
		` ORDER BY m.pinned DESC, m.created_at DESC, m.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, f.Offset)
	rows, err := sqlDB.QueryContext(ctx, q, args...)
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

// CountMemos returns the number of visible memos matching the filter (no limit/offset).
func CountMemos(ctx context.Context, sqlDB *sql.DB, f MemoFilter) (int, error) {
	where, args := f.clauses()
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*)`+memoJoinFrom+` WHERE `+where, args...).Scan(&n)
	return n, err
}

// GetVisibleMemo returns a memo only if the viewer may see it, otherwise ErrNotFound.
func GetVisibleMemo(ctx context.Context, sqlDB *sql.DB, id, viewerID int64) (*Memo, error) {
	m, err := GetMemoByID(ctx, sqlDB, id)
	if err != nil {
		return nil, err
	}
	if !CanSee(m, viewerID) {
		return nil, ErrNotFound
	}
	return m, nil
}

// UpdateMemo changes content, tags and visibility of the author's own memo.
func UpdateMemo(ctx context.Context, sqlDB *sql.DB, id, userID int64, content, visibility string, tags []string) error {
	if visibility != "public" && visibility != "login" && visibility != "private" {
		return errors.New("invalid visibility")
	}
	clean, merged := markdown.CleanContentAndMergeTags(content, tags)
	res, err := sqlDB.ExecContext(ctx, `UPDATE memos SET content = ?, tags = ?, visibility = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`, clean, encodeTags(merged), visibility, db.Now(), id, userID)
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

// DeleteMemo removes the author's own memo (v1: immediate hard delete per §9 #4).
func DeleteMemo(ctx context.Context, sqlDB *sql.DB, id, userID int64) error {
	res, err := sqlDB.ExecContext(ctx, `DELETE FROM memos WHERE id = ? AND user_id = ?`, id, userID)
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

// DeleteMemoAsOwner removes any visible memo that is not another user's private note.
func DeleteMemoAsOwner(ctx context.Context, sqlDB *sql.DB, id, ownerID int64) error {
	res, err := sqlDB.ExecContext(ctx, `DELETE FROM memos WHERE id = ?
		AND (user_id = ? OR visibility <> 'private')`, id, ownerID)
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

// SetPinned toggles the pinned flag for the author's own memo.
func SetPinned(ctx context.Context, sqlDB *sql.DB, id, userID int64, pinned bool) error {
	v := 0
	if pinned {
		v = 1
	}
	res, err := sqlDB.ExecContext(ctx, `UPDATE memos SET pinned = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		v, db.Now(), id, userID)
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

// ReactionRow is one aggregated reaction pill for a memo.
type ReactionRow struct {
	Emoji string
	Count int
}

// ReactionCounts returns emoji counts for one memo, ordered by count desc then emoji.
func ReactionCounts(ctx context.Context, sqlDB *sql.DB, memoID int64) ([]ReactionRow, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT emoji, COUNT(*) FROM reactions WHERE memo_id = ?
		GROUP BY emoji ORDER BY COUNT(*) DESC, emoji`, memoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReactionRow
	for rows.Next() {
		var r ReactionRow
		if err := rows.Scan(&r.Emoji, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ActiveReactions returns the set of emojis the actor already reacted with.
func ActiveReactions(ctx context.Context, sqlDB *sql.DB, memoID int64, actorKey string) (map[string]bool, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT emoji FROM reactions WHERE memo_id = ? AND actor_key = ?`, memoID, actorKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out[e] = true
	}
	return out, rows.Err()
}

// ToggleReaction adds or removes one reaction. It returns the resulting active state.
// The caller validates the emoji against the whitelist and the actor's visibility.
func ToggleReaction(ctx context.Context, sqlDB *sql.DB, memoID int64, emoji, actorKey string) (bool, error) {
	var exists int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reactions WHERE memo_id = ? AND emoji = ? AND actor_key = ?`,
		memoID, emoji, actorKey).Scan(&exists)
	if err != nil {
		return false, err
	}
	if exists > 0 {
		if _, err := sqlDB.ExecContext(ctx, `DELETE FROM reactions WHERE memo_id = ? AND emoji = ? AND actor_key = ?`,
			memoID, emoji, actorKey); err != nil {
			return false, err
		}
		return false, nil
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO reactions (memo_id, emoji, actor_key, created_at) VALUES (?, ?, ?, ?)`,
		memoID, emoji, actorKey, db.Now()); err != nil {
		return false, err
	}
	return true, nil
}

// DistinctReactionKinds returns how many different emojis a memo already has (limit 20).
func DistinctReactionKinds(ctx context.Context, sqlDB *sql.DB, memoID int64) (int, error) {
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT emoji) FROM reactions WHERE memo_id = ?`, memoID).Scan(&n)
	return n, err
}

// HeatmapCount is one natural-day bucket (Asia/Shanghai) for a user's visible notes.
type HeatmapCount struct {
	Day   string
	Count int
}

// HeatmapCounts aggregates a user's visible notes by local day for the last 370 days.
// The same visibleScope is used, so a guest never learns how many login/private
// notes a user has, and an owner never sees another user's private counts.
func HeatmapCounts(ctx context.Context, sqlDB *sql.DB, authorID, viewerID int64) ([]HeatmapCount, error) {
	scope, args := visibleScope(viewerID)
	q := `SELECT date(m.created_at, '+8 hours') AS d, COUNT(*)` + memoJoinFrom +
		` WHERE ` + scope + ` AND m.user_id = ? AND m.deleted_at IS NULL
		GROUP BY d ORDER BY d`
	args = append(args, authorID)
	rows, err := sqlDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HeatmapCount
	for rows.Next() {
		var h HeatmapCount
		if err := rows.Scan(&h.Day, &h.Count); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ListAllMemos returns every visible memo in timeline order (pinned first,
// then created_at DESC, id DESC) without the per-page cap of ListMemos.
// The home timeline filters and cursor-paginates the returned rows in memory,
// then builds card views only for the requested batch.
func ListAllMemos(ctx context.Context, sqlDB *sql.DB, f MemoFilter) ([]Memo, error) {
	where, args := f.clauses()
	q := `SELECT ` + memoJoinCols + memoJoinFrom + ` WHERE ` + where +
		` ORDER BY m.pinned DESC, m.created_at DESC, m.id DESC`
	rows, err := sqlDB.QueryContext(ctx, q, args...)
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
