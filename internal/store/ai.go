package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
)

// AIPersona is a row of ai_personas joined with its bound user account.
type AIPersona struct {
	ID          int64
	UserID      int64
	Prompt      string
	Enabled     bool
	Temperature int // 0..150, divided by 100 for the API call
	MaxTokens   int
	DailyLimit  int // free actions (post/comment) per day
	ReplyLimit  int // human-reply replies per day
	CreatedAt   string
	UpdatedAt   string
	Username    string
	DisplayName string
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

const personaCols = `p.id, p.user_id, p.prompt, p.enabled, p.temperature, p.max_tokens, p.daily_limit, p.reply_limit,
	p.created_at, p.updated_at, u.username, u.display_name, u.avatar_key,
	u.title_id, t.name, t.color, t.icon, u.badge_id, b.name, b.color, b.icon`

const personaFrom = ` FROM ai_personas p
	JOIN users u ON u.id = p.user_id
	LEFT JOIN titles t ON t.id = u.title_id
	LEFT JOIN badges b ON b.id = u.badge_id`

func scanPersona(s rowScanner) (*AIPersona, error) {
	p := &AIPersona{}
	var enabled int
	err := s.Scan(&p.ID, &p.UserID, &p.Prompt, &enabled, &p.Temperature, &p.MaxTokens, &p.DailyLimit, &p.ReplyLimit,
		&p.CreatedAt, &p.UpdatedAt, &p.Username, &p.DisplayName, &p.AvatarKey,
		&p.TitleID, &p.TitleName, &p.TitleColor, &p.TitleIcon, &p.BadgeID, &p.BadgeName, &p.BadgeColor, &p.BadgeIcon)
	if err != nil {
		return nil, err
	}
	p.Enabled = enabled == 1
	return p, nil
}

// ListPersonas returns every AI persona ordered by creation.
func ListPersonas(ctx context.Context, sqlDB *sql.DB) ([]*AIPersona, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT `+personaCols+personaFrom+` ORDER BY p.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AIPersona{}
	for rows.Next() {
		p, err := scanPersona(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPersonaByID returns one persona.
func GetPersonaByID(ctx context.Context, sqlDB *sql.DB, id int64) (*AIPersona, error) {
	p, err := scanPersona(sqlDB.QueryRowContext(ctx, `SELECT `+personaCols+personaFrom+` WHERE p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

// GetPersonaByUserID returns the persona bound to a user account, if any.
func GetPersonaByUserID(ctx context.Context, sqlDB *sql.DB, userID int64) (*AIPersona, error) {
	p, err := scanPersona(sqlDB.QueryRowContext(ctx, `SELECT `+personaCols+personaFrom+` WHERE p.user_id = ?`, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

// IsPersonaUser reports whether userID is bound to an AI persona.
func IsPersonaUser(ctx context.Context, sqlDB *sql.DB, userID int64) (bool, error) {
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_personas WHERE user_id = ?`, userID).Scan(&n)
	return n > 0, err
}

// CreatePersona binds an existing user account as an AI persona.
func CreatePersona(ctx context.Context, sqlDB *sql.DB, userID int64, prompt string, enabled bool, temperature, maxTokens, dailyLimit, replyLimit int) (*AIPersona, error) {
	now := db.Now()
	en := 0
	if enabled {
		en = 1
	}
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO ai_personas (user_id, prompt, enabled, temperature, max_tokens, daily_limit, reply_limit, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, userID, prompt, en, temperature, maxTokens, dailyLimit, replyLimit, now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrAlreadyExists
		}
		return nil, err
	}
	return GetPersonaByUserID(ctx, sqlDB, userID)
}

// UpdatePersona persists persona settings.
func UpdatePersona(ctx context.Context, sqlDB *sql.DB, id int64, prompt string, enabled bool, temperature, maxTokens, dailyLimit, replyLimit int) error {
	en := 0
	if enabled {
		en = 1
	}
	res, err := sqlDB.ExecContext(ctx, `UPDATE ai_personas SET prompt = ?, enabled = ?, temperature = ?, max_tokens = ?, daily_limit = ?, reply_limit = ?, updated_at = ? WHERE id = ?`,
		prompt, en, temperature, maxTokens, dailyLimit, replyLimit, db.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePersona unbinds the persona row (the user account and its notes stay).
func DeletePersona(ctx context.Context, sqlDB *sql.DB, id int64) error {
	res, err := sqlDB.ExecContext(ctx, `DELETE FROM ai_personas WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrAlreadyExists is returned when a persona is already bound to the user.
var ErrAlreadyExists = errors.New("already exists")

// TopicCard is one prompt card from the topic pool.
type TopicCard struct {
	ID        int64
	Content   string
	CreatedAt string
}

// ListTopicCards returns all topic cards, oldest first.
func ListTopicCards(ctx context.Context, sqlDB *sql.DB) ([]*TopicCard, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT id, content, created_at FROM ai_topic_cards ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*TopicCard{}
	for rows.Next() {
		c := &TopicCard{}
		if err := rows.Scan(&c.ID, &c.Content, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddTopicCard inserts a topic card.
func AddTopicCard(ctx context.Context, sqlDB *sql.DB, content string) (int64, error) {
	res, err := sqlDB.ExecContext(ctx, `INSERT INTO ai_topic_cards (content, created_at) VALUES (?, ?)`, content, db.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteTopicCard removes a topic card.
func DeleteTopicCard(ctx context.Context, sqlDB *sql.DB, id int64) error {
	res, err := sqlDB.ExecContext(ctx, `DELETE FROM ai_topic_cards WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PickRandomTopicCard returns a random topic card (or ErrNotFound).
func PickRandomTopicCard(ctx context.Context, sqlDB *sql.DB) (*TopicCard, error) {
	c := &TopicCard{}
	err := sqlDB.QueryRowContext(ctx, `SELECT id, content, created_at FROM ai_topic_cards ORDER BY RANDOM() LIMIT 1`).Scan(&c.ID, &c.Content, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// AITrigger is a pending human interaction waiting for a persona reply.
type AITrigger struct {
	ID        int64
	PersonaID int64
	MemoID    int64
	CommentID int64
	CreatedAt string
}

// ListPendingTriggers returns pending triggers for enabled personas, oldest first.
func ListPendingTriggers(ctx context.Context, sqlDB *sql.DB, limit int) ([]*AITrigger, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT t.id, t.persona_id, t.memo_id, t.comment_id, t.created_at
		FROM ai_triggers t JOIN ai_personas p ON p.id = t.persona_id
		WHERE t.status = 'pending' AND p.enabled = 1 ORDER BY t.created_at ASC, t.id ASC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AITrigger{}
	for rows.Next() {
		t := &AITrigger{}
		if err := rows.Scan(&t.ID, &t.PersonaID, &t.MemoID, &t.CommentID, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MarkTrigger sets a trigger status (done / expired).
func MarkTrigger(ctx context.Context, sqlDB *sql.DB, id int64, status string) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE ai_triggers SET status = ?, handled_at = ? WHERE id = ?`, status, db.Now(), id)
	return err
}

// ExpireTriggers expires pending triggers older than before (YYYY-MM-DDTHH:MM:SSZ).
func ExpireTriggers(ctx context.Context, sqlDB *sql.DB, before string) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE ai_triggers SET status = 'expired', handled_at = ? WHERE status = 'pending' AND created_at < ?`, db.Now(), before)
	return err
}

// AIRun is one row of the AI call log joined with the persona name.
type AIRun struct {
	ID               int64
	PersonaID        int64
	PersonaName      string
	PersonaUsername  string
	Action           string
	CueKind          string
	MemoID           int64
	CommentID        int64
	OK               bool
	Error            string
	PromptTokens     int
	CompletionTokens int
	CreatedAt        string
}

// InsertAIRun records one API attempt (also counted toward the daily budget).
func InsertAIRun(ctx context.Context, sqlDB *sql.DB, personaID int64, action, cueKind string, memoID, commentID int64, ok bool, errMsg string, promptTokens, completionTokens int) error {
	okBit := 0
	if ok {
		okBit = 1
	}
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO ai_runs (persona_id, action, cue_kind, memo_id, comment_id, ok, error, prompt_tokens, completion_tokens, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, personaID, action, cueKind, memoID, commentID, okBit, errMsg, promptTokens, completionTokens, db.Now())
	return err
}

// ListRecentAIRuns returns the newest runs first.
func ListRecentAIRuns(ctx context.Context, sqlDB *sql.DB, limit int) ([]*AIRun, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT r.id, r.persona_id, COALESCE(u.display_name, u.username), u.username, r.action, r.cue_kind,
		r.memo_id, r.comment_id, r.ok, r.error, r.prompt_tokens, r.completion_tokens, r.created_at
		FROM ai_runs r JOIN ai_personas p ON p.id = r.persona_id JOIN users u ON u.id = p.user_id
		ORDER BY r.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AIRun{}
	for rows.Next() {
		r := &AIRun{}
		var okBit int
		if err := rows.Scan(&r.ID, &r.PersonaID, &r.PersonaName, &r.PersonaUsername, &r.Action, &r.CueKind,
			&r.MemoID, &r.CommentID, &okBit, &r.Error, &r.PromptTokens, &r.CompletionTokens, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.OK = okBit == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountAIRunsSince counts every API attempt since the given timestamp.
func CountAIRunsSince(ctx context.Context, sqlDB *sql.DB, since string) (int, error) {
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_runs WHERE created_at >= ?`, since).Scan(&n)
	return n, err
}

// CountPersonaRunsSince counts non-manual successful runs of the given actions
// for a persona since the given timestamp (used for daily quotas).
func CountPersonaRunsSince(ctx context.Context, sqlDB *sql.DB, personaID int64, actions []string, since string) (int, error) {
	if len(actions) == 0 {
		return 0, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(actions)), ",")
	args := []any{personaID, since}
	for _, a := range actions {
		args = append(args, a)
	}
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_runs WHERE persona_id = ? AND created_at >= ? AND ok = 1 AND cue_kind != 'manual' AND action IN (`+ph+`)`, args...).Scan(&n)
	return n, err
}

// LastPersonaReplyAt returns the latest reply attempt time for a persona ("" if none).
func LastPersonaReplyAt(ctx context.Context, sqlDB *sql.DB, personaID int64) (string, error) {
	var at sql.NullString
	err := sqlDB.QueryRowContext(ctx, `SELECT MAX(created_at) FROM ai_runs WHERE persona_id = ? AND action = 'reply'`, personaID).Scan(&at)
	if err != nil {
		return "", err
	}
	return at.String, nil
}

// MemoCue is a small public-memo excerpt used as a topic cue.
type MemoCue struct {
	ID         int64
	UserID     int64
	Content    string
	AuthorName string
	Username   string
}

// PickRandomPublicMemo picks a random live public memo not authored by excludeUserID.
func PickRandomPublicMemo(ctx context.Context, sqlDB *sql.DB, excludeUserID int64) (*MemoCue, error) {
	m := &MemoCue{}
	err := sqlDB.QueryRowContext(ctx, `SELECT m.id, m.user_id, m.content, COALESCE(NULLIF(u.display_name, ''), u.username), u.username
		FROM memos m JOIN users u ON u.id = m.user_id
		WHERE m.visibility = 'public' AND m.deleted_at IS NULL AND m.user_id != ?
		ORDER BY RANDOM() LIMIT 1`, excludeUserID).Scan(&m.ID, &m.UserID, &m.Content, &m.AuthorName, &m.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

// ListRecentOwnTexts returns up to limit recent notes/comments authored by userID.
func ListRecentOwnTexts(ctx context.Context, sqlDB *sql.DB, userID int64, limit int) ([]string, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT content FROM (
		SELECT content, created_at FROM memos WHERE user_id = ? AND deleted_at IS NULL
		UNION ALL
		SELECT content, created_at FROM comments WHERE user_id = ?
	) ORDER BY created_at DESC LIMIT ?`, userID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ParseStoredTime is re-exported for callers that compare stored timestamps.
func ParseStoredTime(s string) (time.Time, error) {
	return time.Parse(db.TimeLayout, s)
}
