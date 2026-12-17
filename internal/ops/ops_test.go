package ops

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/store"
)

func TestInitCreatesOwnerAndIsIdempotentGuard(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	u, err := Init(dir, "0.0.0.0:23456", "http://203.0.113.10:23456", "owner1", "OwnerPass123", "站长")
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if u.Username != "owner1" || u.Role != "owner" || !u.IsOwner() || u.DisplayName != "站长" {
		t.Fatalf("unexpected owner: %+v", u)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.ListenAddr != "0.0.0.0:23456" || cfg.AppURL != "http://203.0.113.10:23456" || len(cfg.SessionSecret) < 64 {
		t.Errorf("unexpected config: %+v", cfg)
	}
	if ok, _ := auth.VerifyPassword("OwnerPass123", u.PasswordHash); !ok {
		t.Error("stored password hash does not verify")
	}
	if _, err := Init(dir, "0.0.0.0:23456", "http://203.0.113.10:23456", "owner2", "OwnerPass123", ""); err == nil {
		t.Fatal("second Init should fail")
	}
	// Weak inputs are rejected before touching the directory.
	dir2 := filepath.Join(t.TempDir(), "data2")
	if _, err := Init(dir2, "0.0.0.0:23456", "http://example.com", "o", "OwnerPass123", ""); err == nil {
		t.Error("invalid username accepted")
	}
	if _, err := Init(dir2, "bad-addr", "http://example.com", "owner", "OwnerPass123", ""); err == nil {
		t.Error("invalid listen address accepted")
	}
}

func TestPasswdResetsPasswordAndRevokesSessions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if _, err := Init(dir, "127.0.0.1:28080", "http://127.0.0.1:28080", "owner", "OldPassw0rd!", ""); err != nil {
		t.Fatalf("Init: %v", err)
	}
	sqlDB, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	ctx := context.Background()
	u, err := store.GetUserByUsername(ctx, sqlDB, "owner")
	if err != nil {
		t.Fatal(err)
	}
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	_ = token
	if err := store.CreateSession(ctx, sqlDB, u.ID, hash, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetSessionUser(ctx, sqlDB, hash, time.Now()); err != nil {
		t.Fatalf("session should be valid before passwd: %v", err)
	}

	if err := Passwd(dir, "nobody", "NewPassw0rd!"); err == nil {
		t.Error("Passwd accepted unknown user")
	}
	if err := Passwd(dir, "owner", "short"); err == nil {
		t.Error("Passwd accepted short password")
	}
	if err := Passwd(dir, "owner", "NewPassw0rd!"); err != nil {
		t.Fatalf("Passwd: %v", err)
	}
	if _, err := store.GetSessionUser(ctx, sqlDB, hash, time.Now()); err == nil {
		t.Error("session should be revoked after Passwd")
	}
	u2, err := store.GetUserByUsername(ctx, sqlDB, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if !u2.MustChangePassword {
		t.Error("must_change_password should be set after passwd")
	}
	if ok, _ := auth.VerifyPassword("NewPassw0rd!", u2.PasswordHash); !ok {
		t.Error("new password does not verify")
	}
	if ok, _ := auth.VerifyPassword("OldPassw0rd!", u2.PasswordHash); ok {
		t.Error("old password still verifies")
	}
}

func TestBackupAndRestore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if _, err := Init(dir, "127.0.0.1:28080", "http://127.0.0.1:28080", "owner", "OwnerPass123", "站长"); err != nil {
		t.Fatalf("Init: %v", err)
	}
	// Add upload files so they are included in the backup.
	for _, p := range []string{"uploads/2026/a.txt", "private_uploads/b.txt", "avatars/abc/thumb.webp"} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("payload-"+p), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	outDir := t.TempDir()
	out := filepath.Join(outDir, "backup.zip")
	got, err := Backup(dir, out)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if got == "" {
		t.Fatal("Backup returned empty path")
	}
	// Output inside the data directory must be rejected.
	if _, err := Backup(dir, filepath.Join(dir, "inside.zip")); err == nil {
		t.Error("Backup allowed output inside data dir")
	}

	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	zr.Close()
	for _, want := range []string{"config.json", "app.db", "uploads/2026/a.txt", "private_uploads/b.txt", "avatars/abc/thumb.webp"} {
		if !names[want] {
			t.Errorf("backup missing entry %q (have %v)", want, names)
		}
	}

	// Mutate current data: change config + add a stray file; restore should revert both.
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AppURL = "http://changed.example"
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(dir, "uploads", "stray.txt")
	if err := os.WriteFile(stray, []byte("stray"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Restore(dir, out); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	restored, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config after restore: %v", err)
	}
	if restored.AppURL != "http://127.0.0.1:28080" {
		t.Errorf("restored AppURL = %q", restored.AppURL)
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Errorf("stray file survived restore: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "uploads", "2026", "a.txt")); err != nil || string(b) != "payload-uploads/2026/a.txt" {
		t.Errorf("restored upload content = %q, %v", string(b), err)
	}
	// Restored database must open and still contain the owner.
	sqlDB, err := db.Open(dir)
	if err != nil {
		t.Fatalf("open restored db: %v", err)
	}
	defer sqlDB.Close()
	if n, err := store.CountOwners(context.Background(), sqlDB); err != nil || n != 1 {
		t.Errorf("owners after restore = %d, %v", n, err)
	}

	// Invalid archives are rejected without destroying existing data.
	bad := filepath.Join(outDir, "bad.zip")
	if err := os.WriteFile(bad, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Restore(dir, bad); err == nil {
		t.Error("Restore accepted a non-zip file")
	}
	// Zip with path traversal entry must be rejected.
	evil := filepath.Join(outDir, "evil.zip")
	ef, _ := os.Create(evil)
	zw := zip.NewWriter(ef)
	w, _ := zw.Create("../escape.txt")
	_, _ = w.Write([]byte("x"))
	w2, _ := zw.Create("app.db")
	_, _ = w2.Write([]byte("SQLite format 3\x00"))
	w3, _ := zw.Create("config.json")
	_, _ = w3.Write([]byte("{}"))
	zw.Close()
	ef.Close()
	if err := Restore(dir, evil); err == nil || !strings.Contains(err.Error(), "不支持") {
		t.Errorf("Restore traversal error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Errorf("config.json missing after failed restore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Error("path traversal wrote outside data dir")
	}
	var _ = errors.Is
}
