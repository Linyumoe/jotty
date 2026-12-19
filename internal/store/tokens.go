// Package store: personal API tokens (SPEC §3.16 / §4.1 / §9 #26, M5).
//
// Only the SHA-256 hash of a token is persisted (api_tokens.token_hash), plus a
// short display prefix. The plaintext token is shown exactly once at creation.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Linyumoe/jotty/internal/db"
)

// MaxActiveAPITokens caps active (non-revoked) tokens per user.
const MaxActiveAPITokens = 10

// ErrTokenLimit is returned when the user already holds the maximum number of
// active API tokens.
var ErrTokenLimit = errors.New("api token limit reached")

// ErrInvalidScope is returned when a requested scope is unknown or outside the
// account's allowed scope set (v0.24.0, SPEC §3.18).
var ErrInvalidScope = errors.New("invalid api token scope")

// API token scopes (v0.24.0, SPEC §3.18). Every account role is limited to the
// basic set: admin/settings endpoints are never reachable with a token.
const (
	TokenScopeMemosRead  = "memos:read"
	TokenScopeMemosWrite = "memos:write"
	TokenScopeTagsRead   = "tags:read"
)

// AllTokenScopes is the canonical display/validation order.
var AllTokenScopes = []string{TokenScopeMemosRead, TokenScopeMemosWrite, TokenScopeTagsRead}

// AllowedTokenScopes returns the maximum scopes an account with the given role
// may hold. Both owner and ordinary users are capped at the basic set; the
// per-account data boundary (visibleTo) still applies on top of scopes.
func AllowedTokenScopes(role string) []string {
	_ = role
	return append([]string(nil), AllTokenScopes...)
}

func tokenScopeKnown(scope string) bool {
	for _, s := range AllTokenScopes {
		if s == scope {
			return true
		}
	}
	return false
}

// ValidateTokenScopes normalizes a requested scope list against the role cap.
// Unknown scopes or anything outside the cap return ErrInvalidScope.
func ValidateTokenScopes(requested []string, role string) ([]string, error) {
	if len(requested) == 0 {
		return nil, ErrInvalidScope
	}
	allowed := map[string]bool{}
	for _, s := range AllowedTokenScopes(role) {
		allowed[s] = true
	}
	picked := map[string]bool{}
	for _, raw := range requested {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if !tokenScopeKnown(s) || !allowed[s] {
			return nil, ErrInvalidScope
		}
		picked[s] = true
	}
	if len(picked) == 0 {
		return nil, ErrInvalidScope
	}
	out := make([]string, 0, len(picked))
	for _, s := range AllTokenScopes {
		if picked[s] {
			out = append(out, s)
		}
	}
	return out, nil
}

func encodeTokenScopes(scopes []string) string {
	return strings.Join(scopes, ",")
}

func parseTokenScopes(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		s := strings.TrimSpace(part)
		if s == "" || seen[s] || !tokenScopeKnown(s) {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// APIToken is one row of api_tokens.
type APIToken struct {
	ID          int64
	UserID      int64
	Name        string
	TokenPrefix string
	Scopes      []string
	LastUsedAt  sql.NullString
	RevokedAt   sql.NullString
	CreatedAt   string
}

// HasScope reports whether the token was granted the given scope.
func (t *APIToken) HasScope(scope string) bool {
	for _, s := range t.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// CreateAPIToken stores a new token row for the user.
func CreateAPIToken(ctx context.Context, sqlDB *sql.DB, userID int64, name, prefix, tokenHash string, scopes []string) (int64, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL`, userID).Scan(&active); err != nil {
		return 0, err
	}
	if active >= MaxActiveAPITokens {
		return 0, ErrTokenLimit
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO api_tokens (user_id, name, token_prefix, token_hash, scopes, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, userID, name, prefix, tokenHash, encodeTokenScopes(scopes), db.Now())
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return 0, errors.New("token hash collision")
		}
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

// ListAPITokens returns a user's active (non-revoked) tokens, newest first.
// Revoked tokens are hidden from the settings list (they can no longer be
// used and would otherwise pile up forever with no delete action).
func ListAPITokens(ctx context.Context, sqlDB *sql.DB, userID int64) ([]APIToken, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT id, user_id, name, token_prefix, scopes, last_used_at, revoked_at, created_at
		FROM api_tokens WHERE user_id = ? AND revoked_at IS NULL ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIToken
	for rows.Next() {
		var t APIToken
		var scopes string
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &scopes, &t.LastUsedAt, &t.RevokedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.Scopes = parseTokenScopes(scopes)
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeAPIToken marks one of the user's tokens revoked. Tokens of other users
// return ErrNotFound (ownership is enforced in the WHERE clause).
func RevokeAPIToken(ctx context.Context, sqlDB *sql.DB, id, userID int64) error {
	res, err := sqlDB.ExecContext(ctx, `UPDATE api_tokens SET revoked_at = ?
		WHERE id = ? AND user_id = ? AND revoked_at IS NULL`, db.Now(), id, userID)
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

// ResolveAPIToken returns the token row and its owning user for a token hash.
// Revoked tokens or tokens of disabled/deleted users resolve to ErrNotFound.
func ResolveAPIToken(ctx context.Context, sqlDB *sql.DB, tokenHash string) (*APIToken, *User, error) {
	var t APIToken
	var u User
	var mustChange int
	var scopes string
	err := sqlDB.QueryRowContext(ctx, `SELECT t.id, t.user_id, t.name, t.token_prefix, t.scopes, t.last_used_at, t.revoked_at, t.created_at,
			u.id, u.username, u.display_name, u.password_hash, u.role, u.status, u.must_change_password,
			u.storage_quota_bytes, u.avatar_key, u.avatar_updated_at, u.title_id, u.badge_id, u.created_at, u.updated_at, u.last_login_at
		FROM api_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = ? AND t.revoked_at IS NULL AND u.status = 'active'`, tokenHash).
		Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &scopes, &t.LastUsedAt, &t.RevokedAt, &t.CreatedAt,
			&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &u.Status, &mustChange,
			&u.StorageQuotaBytes, &u.AvatarKey, &u.AvatarUpdatedAt, &u.TitleID, &u.BadgeID, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	t.Scopes = parseTokenScopes(scopes)
	u.MustChangePassword = mustChange == 1
	return &t, &u, nil
}

// TouchAPIToken records the last time a token was used.
func TouchAPIToken(ctx context.Context, sqlDB *sql.DB, id int64) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, db.Now(), id)
	return err
}
