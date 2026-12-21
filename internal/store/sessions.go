package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
)

// CreateSession stores a new session row.
func CreateSession(ctx context.Context, sqlDB *sql.DB, userID int64, tokenHash string, expiresAt time.Time) error {
	now := db.Now()
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO sessions (user_id, token_hash, created_at, last_seen_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`, userID, tokenHash, now, now, db.FormatTime(expiresAt))
	return err
}

// GetSessionUser returns the active user for a session token hash, enforcing expiry,
// revocation and account status.
func GetSessionUser(ctx context.Context, sqlDB *sql.DB, tokenHash string, now time.Time) (*User, error) {
	u, err := scanUser(sqlDB.QueryRowContext(ctx, `SELECT u.id, u.username, u.display_name, u.password_hash, u.role, u.status,
		u.must_change_password, u.storage_quota_bytes, u.avatar_key, u.avatar_updated_at, u.title_id, u.badge_id,
		u.created_at, u.updated_at, u.last_login_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.revoked_at IS NULL AND s.expires_at > ? AND u.status = 'active'`, tokenHash, db.FormatTime(now)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// RevokeSession marks one session as revoked.
func RevokeSession(ctx context.Context, sqlDB *sql.DB, tokenHash string) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL`, db.Now(), tokenHash)
	return err
}

// RevokeAllSessions revokes every active session of a user.
func RevokeAllSessions(ctx context.Context, sqlDB *sql.DB, userID int64) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, db.Now(), userID)
	return err
}

// TouchSession updates last_seen_at (best effort, throttled by caller).
func TouchSession(ctx context.Context, sqlDB *sql.DB, tokenHash string) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, db.Now(), tokenHash)
	return err
}

// --- Rate limits ---

// HitRateLimit atomically increments the counter for key in a fixed window.
// It returns allowed=false with retryAfter when the limit is exceeded.
func HitRateLimit(ctx context.Context, sqlDB *sql.DB, key string, window time.Duration, limit int, now time.Time) (allowed bool, count int, retryAfter time.Duration, err error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	nowStr := db.FormatTime(now)
	threshold := db.FormatTime(now.Add(-window))
	var windowStart string
	var cur int
	err = tx.QueryRowContext(ctx, `SELECT window_start, count FROM rate_limits WHERE rate_key = ?`, key).Scan(&windowStart, &cur)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		windowStart = nowStr
		cur = 1
		if _, err := tx.ExecContext(ctx, `INSERT INTO rate_limits (rate_key, window_start, count) VALUES (?, ?, 1)`, key, nowStr); err != nil {
			return false, 0, 0, err
		}
	case err != nil:
		return false, 0, 0, err
	default:
		if windowStart <= threshold {
			windowStart = nowStr
			cur = 1
			if _, err := tx.ExecContext(ctx, `UPDATE rate_limits SET window_start = ?, count = 1 WHERE rate_key = ?`, nowStr, key); err != nil {
				return false, 0, 0, err
			}
		} else if cur >= limit {
			retryAfter = window
			if t, perr := time.Parse(db.TimeLayout, windowStart); perr == nil {
				retryAfter = time.Until(t.Add(window))
				if retryAfter < time.Second {
					retryAfter = time.Second
				}
			}
			_ = tx.Rollback()
			return false, cur, retryAfter, nil
		} else {
			cur++
			if _, err := tx.ExecContext(ctx, `UPDATE rate_limits SET count = ? WHERE rate_key = ?`, cur, key); err != nil {
				return false, 0, 0, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return false, 0, 0, err
	}
	return true, cur, 0, nil
}

// --- Login attempts ---

// CountFailedLogins counts failed attempts for ip since the given time.
func CountFailedLogins(ctx context.Context, sqlDB *sql.DB, ip string, since time.Time) (int, error) {
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM login_attempts WHERE ip = ? AND success = 0 AND created_at >= ?`, ip, db.FormatTime(since)).Scan(&n)
	return n, err
}

// RecordLoginAttempt inserts a login attempt row.
func RecordLoginAttempt(ctx context.Context, sqlDB *sql.DB, ip, username string, success bool) error {
	s := 0
	if success {
		s = 1
	}
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO login_attempts (ip, username, success, created_at) VALUES (?, ?, ?, ?)`, ip, username, s, db.Now())
	return err
}

// ClearFailedLogins resets the consecutive-failure counter for an IP after a successful login.
func ClearFailedLogins(ctx context.Context, sqlDB *sql.DB, ip string) error {
	_, err := sqlDB.ExecContext(ctx, `DELETE FROM login_attempts WHERE ip = ? AND success = 0`, ip)
	return err
}
