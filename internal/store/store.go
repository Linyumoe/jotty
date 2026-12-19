// Package store contains SQL access helpers for users, sessions, settings,
// rate limits, login attempts and admin logs.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
)

var (
	// ErrNotFound is returned when a row does not exist.
	ErrNotFound = errors.New("not found")
	// ErrAlreadyInstalled is returned when an owner already exists.
	ErrAlreadyInstalled = errors.New("already installed")
	// ErrUsernameTaken is returned when a username collides (case-insensitive).
	ErrUsernameTaken = errors.New("username taken")
)

// User is a row of the users table.
type User struct {
	ID                 int64
	Username           string
	DisplayName        string
	PasswordHash       string
	Role               string
	Status             string
	MustChangePassword bool
	StorageQuotaBytes  sql.NullInt64
	AvatarKey          sql.NullString
	AvatarUpdatedAt    sql.NullString
	TitleID            sql.NullInt64
	BadgeID            sql.NullInt64
	CreatedAt          string
	UpdatedAt          string
	LastLoginAt        sql.NullString
}

// IsOwner reports whether the user has the owner role.
func (u *User) IsOwner() bool { return u.Role == "owner" }

// EffectiveDisplayName returns display name or falls back to username.
func (u *User) EffectiveDisplayName() string {
	if strings.TrimSpace(u.DisplayName) != "" {
		return u.DisplayName
	}
	return u.Username
}

const userCols = `id, username, display_name, password_hash, role, status, must_change_password,
	storage_quota_bytes, avatar_key, avatar_updated_at, title_id, badge_id, created_at, updated_at, last_login_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(s rowScanner) (*User, error) {
	u := &User{}
	var mustChange int
	err := s.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &u.Status, &mustChange,
		&u.StorageQuotaBytes, &u.AvatarKey, &u.AvatarUpdatedAt, &u.TitleID, &u.BadgeID, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	if err != nil {
		return nil, err
	}
	u.MustChangePassword = mustChange == 1
	return u, nil
}

// GetUserByUsername fetches a user case-insensitively.
func GetUserByUsername(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, username string) (*User, error) {
	u, err := scanUser(q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE username = ? COLLATE NOCASE`, strings.TrimSpace(username)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// GetUserByID fetches a user by primary key.
func GetUserByID(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (*User, error) {
	u, err := scanUser(q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// CountOwners counts owner accounts.
func CountOwners(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'owner'`).Scan(&n)
	return n, err
}

// CreateOwnerTx creates the single owner inside an immediate transaction.
// It re-checks inside the transaction and returns ErrAlreadyInstalled if one exists.
// The built-in system badge「站长」is ensured, granted and worn by the new owner.
func CreateOwnerTx(ctx context.Context, tx *sql.Tx, username, displayName, passwordHash string) (*User, error) {
	n, err := CountOwners(ctx, tx)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrAlreadyInstalled
	}
	u, err := insertUser(ctx, tx, username, displayName, passwordHash, "owner")
	if err != nil {
		return nil, err
	}
	sysID, err := ensureSystemBadgeTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := db.Now()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_badges (user_id, badge_id, granted_at, granted_by) VALUES (?, ?, ?, ?)`,
		u.ID, sysID, now, u.ID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET badge_id = ?, updated_at = ? WHERE id = ? AND badge_id IS NULL`, sysID, now, u.ID); err != nil {
		return nil, err
	}
	return GetUserByID(ctx, tx, u.ID)
}

// CreateUser inserts a regular user (registration).
func CreateUser(ctx context.Context, sqlDB *sql.DB, username, displayName, passwordHash string) (*User, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	u, err := insertUser(ctx, tx, username, displayName, passwordHash, "user")
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return u, nil
}

func insertUser(ctx context.Context, tx *sql.Tx, username, displayName, passwordHash, role string) (*User, error) {
	now := db.Now()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ? COLLATE NOCASE`, username).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, ErrUsernameTaken
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO users (username, display_name, password_hash, role, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?)`, username, displayName, passwordHash, role, now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return GetUserByID(ctx, tx, id)
}

// UpdateDisplayName updates display_name.
func UpdateDisplayName(ctx context.Context, sqlDB *sql.DB, id int64, displayName string) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE users SET display_name = ?, updated_at = ? WHERE id = ?`, displayName, db.Now(), id)
	return err
}

// UpdateUsername changes the username (uniqueness enforced by DB, case-insensitive).
func UpdateUsername(ctx context.Context, sqlDB *sql.DB, id int64, username string) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE users SET username = ?, updated_at = ? WHERE id = ?`, username, db.Now(), id)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrUsernameTaken
	}
	return err
}

// UpdatePassword updates the hash. When clearMustChange is false the user is
// flagged to change the password on next login (admin/CLI resets).
func UpdatePassword(ctx context.Context, tx *sql.Tx, id int64, hash string, clearMustChange bool) error {
	if clearMustChange {
		_, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 0, updated_at = ? WHERE id = ?`, hash, db.Now(), id)
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 1, updated_at = ? WHERE id = ?`, hash, db.Now(), id)
	return err
}

// SetPasswordAndRevoke updates the password and revokes all sessions for the user in a transaction.
// If keepTokenHash is non-empty, that session is kept (password change while logged in).
func SetPasswordAndRevoke(ctx context.Context, sqlDB *sql.DB, id int64, hash string, clearMustChange bool, keepTokenHash string) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := UpdatePassword(ctx, tx, id, hash, clearMustChange); err != nil {
		return err
	}
	now := db.Now()
	if keepTokenHash != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL AND token_hash <> ?`, now, id, keepTokenHash); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TouchLogin records a successful login timestamp.
func TouchLogin(ctx context.Context, sqlDB *sql.DB, id int64) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE users SET last_login_at = ?, updated_at = ? WHERE id = ?`, db.Now(), db.Now(), id)
	return err
}

// --- Sessions ---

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
	defer tx.Rollback()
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

// UpdatePasswordHashDirect updates only the password hash (used for transparent argon2 rehash).
func UpdatePasswordHashDirect(ctx context.Context, sqlDB *sql.DB, id int64, hash string) error {
	_, err := sqlDB.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`, hash, db.Now(), id)
	return err
}

// GetOwner returns the single owner account.
func GetOwner(ctx context.Context, sqlDB *sql.DB) (*User, error) {
	u, err := scanUser(sqlDB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE role = 'owner' ORDER BY id LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// --- Admin logs ---

// AdminLog is one row of admin_logs.
type AdminLog struct {
	ID        int64
	UserID    sql.NullInt64
	Action    string
	Detail    string
	IP        string
	CreatedAt string
}

// InsertAdminLog appends an audit record (never fails the caller's operation silently; error returned).
func InsertAdminLog(ctx context.Context, sqlDB *sql.DB, userID int64, action, detail, ip string) error {
	var uid any
	if userID > 0 {
		uid = userID
	}
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO admin_logs (user_id, action, detail, ip, created_at) VALUES (?, ?, ?, ?, ?)`,
		uid, action, detail, ip, db.Now())
	return err
}

// ListAdminLogs returns the most recent logs with the actor username.
type AdminLogRow struct {
	ID        int64
	Username  string
	Action    string
	Detail    string
	IP        string
	CreatedAt string
}

// ListAdminLogs fetches recent logs (newest first).
func ListAdminLogs(ctx context.Context, sqlDB *sql.DB, limit int) ([]AdminLogRow, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := sqlDB.QueryContext(ctx, `SELECT l.id, COALESCE(u.username, '系统'), l.action, l.detail, l.ip, l.created_at
		FROM admin_logs l LEFT JOIN users u ON u.id = l.user_id ORDER BY l.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminLogRow
	for rows.Next() {
		var r AdminLogRow
		if err := rows.Scan(&r.ID, &r.Username, &r.Action, &r.Detail, &r.IP, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- Titles ---

// Title is a row of the titles table. Icon is an optional built-in sprite key.
type Title struct {
	ID        int64
	Name      string
	Color     string
	Icon      string
	CreatedAt string
	UpdatedAt string
}

// Badge is a row of the badges table (v0.25.0, SPEC §3.19).
// System marks the built-in「站长」badge (v0.27.0): it lives in the library
// like any other badge but cannot be deleted, renamed or granted to members.
type Badge struct {
	ID        int64
	Name      string
	Color     string
	Icon      string
	System    bool
	CreatedAt string
	UpdatedAt string
}

// ListTitles returns all titles ordered by id.
func ListTitles(ctx context.Context, sqlDB *sql.DB) ([]Title, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT id, name, color, icon, created_at, updated_at FROM titles ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Title
	for rows.Next() {
		var t Title
		if err := rows.Scan(&t.ID, &t.Name, &t.Color, &t.Icon, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTitleByID returns a title or ErrNotFound.
func GetTitleByID(ctx context.Context, sqlDB *sql.DB, id int64) (*Title, error) {
	var t Title
	err := sqlDB.QueryRowContext(ctx, `SELECT id, name, color, icon, created_at, updated_at FROM titles WHERE id = ?`, id).
		Scan(&t.ID, &t.Name, &t.Color, &t.Icon, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListGrantedTitles returns titles granted to a user.
func ListGrantedTitles(ctx context.Context, sqlDB *sql.DB, userID int64) ([]Title, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT t.id, t.name, t.color, t.icon, t.created_at, t.updated_at
		FROM user_titles ut JOIN titles t ON t.id = ut.title_id WHERE ut.user_id = ? ORDER BY t.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Title
	for rows.Next() {
		var t Title
		if err := rows.Scan(&t.ID, &t.Name, &t.Color, &t.Icon, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListBadges returns every badge ordered by id.
func ListBadges(ctx context.Context, sqlDB *sql.DB) ([]Badge, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT id, name, color, icon, system, created_at, updated_at FROM badges ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Badge
	for rows.Next() {
		var b Badge
		var system int
		if err := rows.Scan(&b.ID, &b.Name, &b.Color, &b.Icon, &system, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.System = system == 1
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBadgeByID returns a badge or ErrNotFound.
func GetBadgeByID(ctx context.Context, sqlDB *sql.DB, id int64) (*Badge, error) {
	var b Badge
	var system int
	err := sqlDB.QueryRowContext(ctx, `SELECT id, name, color, icon, system, created_at, updated_at FROM badges WHERE id = ?`, id).
		Scan(&b.ID, &b.Name, &b.Color, &b.Icon, &system, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	b.System = system == 1
	return &b, nil
}

// ListGrantedBadges returns badges granted to a user.
func ListGrantedBadges(ctx context.Context, sqlDB *sql.DB, userID int64) ([]Badge, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT b.id, b.name, b.color, b.icon, b.system, b.created_at, b.updated_at
		FROM user_badges ub JOIN badges b ON b.id = ub.badge_id WHERE ub.user_id = ? ORDER BY b.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Badge
	for rows.Next() {
		var b Badge
		var system int
		if err := rows.Scan(&b.ID, &b.Name, &b.Color, &b.Icon, &system, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.System = system == 1
		out = append(out, b)
	}
	return out, rows.Err()
}

// ListUsers returns all real users ordered by id.
func ListUsers(ctx context.Context, sqlDB *sql.DB) ([]*User, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// FormatErr wraps an internal error without exposing SQL details to users.
func FormatErr(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", op, err)
}
