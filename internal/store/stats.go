// Package store: lightweight, cookie-less visit statistics (SPEC §3.16 / §9 #26, M5).
//
// stats_daily holds per-day page views and unique visitors; stats_uv_hashes
// holds one salted hash per (day, visitor) so UV can be deduplicated without
// storing IP addresses or user agents. Daily totals are kept 90 days; the UV
// hash rows are pruned the next day.
package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Linyumoe/jotty/internal/db"
)

// DailyStats is one day of visit counters.
type DailyStats struct {
	Date string
	PV   int
	UV   int
}

// RecordPageView counts one page view and, when the (date, hash) pair is new,
// one unique visitor. The whole update runs in one transaction.
func RecordPageView(ctx context.Context, sqlDB *sql.DB, date, hash string) (bool, error) {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO stats_uv_hashes (date, hash) VALUES (?, ?) ON CONFLICT(date, hash) DO NOTHING`, date, hash)
	if err != nil {
		return false, err
	}
	added, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	uvInc := 0
	if added > 0 {
		uvInc = 1
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO stats_daily (date, pv, uv) VALUES (?, 1, ?)
		ON CONFLICT(date) DO UPDATE SET pv = pv + 1, uv = uv + excluded.uv`, date, uvInc); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return uvInc == 1, nil
}

// ListDailyStats returns stats between fromDate and toDate (inclusive, YYYY-MM-DD ascending).
func ListDailyStats(ctx context.Context, sqlDB *sql.DB, fromDate, toDate string) ([]DailyStats, error) {
	rows, err := sqlDB.QueryContext(ctx, `SELECT date, pv, uv FROM stats_daily
		WHERE date >= ? AND date <= ? ORDER BY date`, fromDate, toDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DailyStats
	for rows.Next() {
		var s DailyStats
		if err := rows.Scan(&s.Date, &s.PV, &s.UV); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// StatsTotals sums PV and UV for dates on or after sinceDate.
func StatsTotals(ctx context.Context, sqlDB *sql.DB, sinceDate string) (pv, uv int, err error) {
	err = sqlDB.QueryRowContext(ctx, `SELECT COALESCE(SUM(pv), 0), COALESCE(SUM(uv), 0) FROM stats_daily WHERE date >= ?`, sinceDate).Scan(&pv, &uv)
	return pv, uv, err
}

// PruneStats enforces the retention policy: daily totals are kept for keepDays
// days (including today), and UV hash rows from earlier days are removed.
func PruneStats(ctx context.Context, sqlDB *sql.DB, today string, keepDays int) error {
	if keepDays < 1 {
		keepDays = 90
	}
	t, err := time.ParseInLocation("2006-01-02", today, time.UTC)
	if err != nil {
		return err
	}
	cutoff := t.AddDate(0, 0, -(keepDays - 1)).Format("2006-01-02")
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM stats_daily WHERE date < ?`, cutoff); err != nil {
		return err
	}
	_, err = sqlDB.ExecContext(ctx, `DELETE FROM stats_uv_hashes WHERE date < ?`, today)
	return err
}

// CountSuccessfulLogins counts every successful login recorded so far.
func CountSuccessfulLogins(ctx context.Context, sqlDB *sql.DB) (int, error) {
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM login_attempts WHERE success = 1`).Scan(&n)
	return n, err
}

// CountActiveSessions counts non-revoked, unexpired sessions at now.
func CountActiveSessions(ctx context.Context, sqlDB *sql.DB, now time.Time) (int, error) {
	var n int
	err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE revoked_at IS NULL AND expires_at > ?`, db.FormatTime(now)).Scan(&n)
	return n, err
}
