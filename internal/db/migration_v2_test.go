package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func legacyDSN(p string) string {
	abs, _ := filepath.Abs(p)
	s := filepath.ToSlash(abs)
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return "file://" + s
}

// v0.22.0 — migration v2 adds memos.tags and moves legacy "#tag" tokens out
// of memos.content inside the same transaction.
func TestMigrationV2MovesLegacyTags(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()

	legacy, err := sql.Open("sqlite", legacyDSN(FilePath(dir)))
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	for _, stmt := range migrationV1 {
		if _, err := legacy.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("legacy schema: %v", err)
		}
	}
	if _, err := legacy.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("legacy schema_migrations: %v", err)
	}
	if _, err := legacy.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (1, ?)`, Now()); err != nil {
		t.Fatalf("seed v1: %v", err)
	}
	if _, err := legacy.ExecContext(ctx, `INSERT INTO users (username, password_hash, created_at, updated_at)
		VALUES ('owner', 'x', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	seed := []struct{ content string }{
		{"旧笔记 #生活 #工作"},
		{"```\n#code\n```\n正文 #real\n`行内 #inline`"},
		{"普通文本"},
	}
	for _, s := range seed {
		if _, err := legacy.ExecContext(ctx, `INSERT INTO memos (user_id, content, visibility, created_at, updated_at)
			VALUES (1, ?, 'public', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, s.content); err != nil {
			t.Fatalf("seed memo: %v", err)
		}
	}
	if err := legacy.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	sqlDB, err := Open(dir)
	if err != nil {
		t.Fatalf("Open with pending v2: %v", err)
	}
	defer sqlDB.Close()

	rows, err := sqlDB.QueryContext(ctx, `SELECT id, content, tags FROM memos ORDER BY id`)
	if err != nil {
		t.Fatalf("query memos: %v", err)
	}
	defer rows.Close()
	type row struct {
		id      int64
		content string
		tags    []string
	}
	var got []row
	for rows.Next() {
		var r row
		var tagsRaw string
		if err := rows.Scan(&r.id, &r.content, &tagsRaw); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if err := json.Unmarshal([]byte(tagsRaw), &r.tags); err != nil {
			t.Fatalf("tags JSON %q: %v", tagsRaw, err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d memos, want 3", len(got))
	}
	if got[0].content != "旧笔记" || !reflect.DeepEqual(got[0].tags, []string{"生活", "工作"}) {
		t.Errorf("memo 1 = %+v", got[0])
	}
	if strings.Contains(got[1].content, "#real") || !strings.Contains(got[1].content, "#code") ||
		!strings.Contains(got[1].content, "`行内 #inline`") || !reflect.DeepEqual(got[1].tags, []string{"real"}) {
		t.Errorf("memo 2 = %+v", got[1])
	}
	if got[2].content != "普通文本" || len(got[2].tags) != 0 {
		t.Errorf("memo 3 = %+v", got[2])
	}

	var v2 int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 2`).Scan(&v2); err != nil || v2 != 1 {
		t.Errorf("schema_migrations v2 count = %d err=%v", v2, err)
	}

	// Re-opening must be a no-op (migration recorded, tags untouched).
	sqlDB.Close()
	again, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer again.Close()
	var tagsRaw string
	if err := again.QueryRowContext(ctx, `SELECT tags FROM memos WHERE id = 1`).Scan(&tagsRaw); err != nil {
		t.Fatalf("re-read tags: %v", err)
	}
	var tags []string
	if err := json.Unmarshal([]byte(tagsRaw), &tags); err != nil || !reflect.DeepEqual(tags, []string{"生活", "工作"}) {
		t.Errorf("reopened tags = %v (%q), err=%v", tags, tagsRaw, err)
	}
}
