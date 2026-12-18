package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/store"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runWithIO(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVersionAndHelpOutput(t *testing.T) {
	oldVersion := Version
	Version = "v0.20.4-test"
	t.Cleanup(func() { Version = oldVersion })

	for _, flag := range []string{"version", "--version", "-v"} {
		code, out, errOut := runCLI(t, flag)
		if code != 0 || out != "jotty v0.20.4-test\n" || errOut != "" {
			t.Errorf("%s: code=%d out=%q err=%q", flag, code, out, errOut)
		}
	}

	for _, flag := range []string{"help", "--help", "-h"} {
		code, out, errOut := runCLI(t, flag)
		if code != 0 || errOut != "" {
			t.Errorf("%s: code=%d err=%q", flag, code, errOut)
		}
		for _, want := range []string{"Jotty（小记） vv0.20.4-test", "jotty init", "jotty backup", "jotty version"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: usage missing %q", flag, want)
			}
		}
	}

	code, out, errOut := runCLI(t, "no-such-command")
	if code != 2 || out != "" {
		t.Errorf("unknown command: code=%d out=%q", code, out)
	}
	if !strings.Contains(errOut, `未知命令 "no-such-command"`) || !strings.Contains(errOut, "用法：") {
		t.Errorf("unknown command stderr = %q", errOut)
	}
}

func TestFlagErrorsAndHelpFlags(t *testing.T) {
	for _, cmd := range []string{"serve", "init", "passwd", "backup", "restore"} {
		code, out, errOut := runCLI(t, cmd, "--definitely-not-a-flag")
		if code != 2 || out != "" {
			t.Errorf("%s bad flag: code=%d out=%q", cmd, code, out)
		}
		if !strings.Contains(errOut, "flag provided but not defined") {
			t.Errorf("%s bad flag stderr = %q", cmd, errOut)
		}

		code, _, errOut = runCLI(t, cmd, "-h")
		if code != 0 {
			t.Errorf("%s -h: code=%d, want 0", cmd, code)
		}
		if !strings.Contains(errOut, "Usage of "+cmd) {
			t.Errorf("%s -h: stderr missing flag usage: %q", cmd, errOut)
		}
	}
}

func TestInitPasswdBackupRestoreFlow(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	backupZip := filepath.Join(tmp, "backup.zip")
	restoredDir := filepath.Join(tmp, "restored")

	// init without --site-url derives it from --listen (0.0.0.0 -> 127.0.0.1).
	code, out, errOut := runCLI(t, "init",
		"--data-dir", dataDir,
		"--listen", "0.0.0.0:20931",
		"--username", "owner",
		"--password", "OwnerPass123",
		"--display-name", "站长",
	)
	if code != 0 || errOut != "" {
		t.Fatalf("init: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "初始化完成：owner=owner（ID 1）") ||
		!strings.Contains(out, "站点地址 http://127.0.0.1:20931") {
		t.Fatalf("init stdout = %q", out)
	}
	cfg, err := config.Load(dataDir)
	if err != nil {
		t.Fatalf("config.Load after init: %v", err)
	}
	if cfg.AppURL != "http://127.0.0.1:20931" || cfg.ListenAddr != "0.0.0.0:20931" {
		t.Fatalf("derived config = %+v", cfg)
	}
	if _, statErr := os.Stat(filepath.Join(dataDir, "app.db")); statErr != nil {
		t.Fatalf("app.db missing after init: %v", statErr)
	}

	// Re-running init on an installed data dir is rejected.
	code, _, errOut = runCLI(t, "init",
		"--data-dir", dataDir,
		"--listen", "127.0.0.1:20931",
		"--username", "owner",
		"--password", "OwnerPass123",
	)
	if code != 1 || !strings.Contains(errOut, "已安装") {
		t.Fatalf("duplicate init: code=%d err=%q", code, errOut)
	}

	// Init validation failures surface through the CLI exit code and stderr.
	badCases := [][]string{
		{"init", "--data-dir", filepath.Join(tmp, "bad1"), "--listen", "not-an-address", "--username", "owner", "--password", "OwnerPass123"},
		{"init", "--data-dir", filepath.Join(tmp, "bad2"), "--listen", "127.0.0.1:20932", "--site-url", "javascript:alert(1)", "--username", "owner", "--password", "OwnerPass123"},
		{"init", "--data-dir", filepath.Join(tmp, "bad3"), "--listen", "127.0.0.1:20932", "--username", "o", "--password", "OwnerPass123"},
		{"init", "--data-dir", filepath.Join(tmp, "bad4"), "--listen", "127.0.0.1:20932", "--username", "owner", "--password", "short"},
	}
	for _, args := range badCases {
		code, _, errOut = runCLI(t, args...)
		if code != 1 || !strings.Contains(errOut, "jotty init:") {
			t.Errorf("%v: code=%d err=%q", args, code, errOut)
		}
	}

	// passwd: unknown user fails, valid reset updates the stored hash.
	code, _, errOut = runCLI(t, "passwd", "--data-dir", dataDir, "--username", "ghost", "--password", "NewPass12345")
	if code != 1 || !strings.Contains(errOut, "jotty passwd:") || !strings.Contains(errOut, "用户不存在") {
		t.Fatalf("passwd unknown user: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLI(t, "passwd", "--data-dir", dataDir, "--username", "owner", "--password", "NewPass12345")
	if code != 0 || errOut != "" || !strings.Contains(out, "已重置 owner 的密码") {
		t.Fatalf("passwd: code=%d out=%q err=%q", code, out, errOut)
	}
	sqlDB, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	u, err := store.GetUserByUsername(context.Background(), sqlDB, "owner")
	if err != nil {
		_ = sqlDB.Close()
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if ok, _ := auth.VerifyPassword("NewPass12345", u.PasswordHash); !ok {
		_ = sqlDB.Close()
		t.Fatal("passwd did not update the password hash")
	}
	_ = sqlDB.Close()

	// backup: missing --out, output inside data dir, and a real backup.
	code, _, errOut = runCLI(t, "backup", "--data-dir", dataDir)
	if code != 1 || !strings.Contains(errOut, "缺少 --out") {
		t.Fatalf("backup missing out: code=%d err=%q", code, errOut)
	}
	inside := filepath.Join(dataDir, "backup.zip")
	code, _, errOut = runCLI(t, "backup", "--data-dir", dataDir, "--out", inside)
	if code != 1 || !strings.Contains(errOut, "数据目录之外") {
		t.Fatalf("backup inside data dir: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLI(t, "backup", "--data-dir", dataDir, "--out", backupZip)
	if code != 0 || errOut != "" || !strings.Contains(out, "备份完成："+backupZip) {
		t.Fatalf("backup: code=%d out=%q err=%q", code, out, errOut)
	}
	if st, statErr := os.Stat(backupZip); statErr != nil || st.Size() == 0 {
		t.Fatalf("backup zip missing or empty: %v", statErr)
	}

	// restore: missing --from, bad archive, and a real restore.
	code, _, errOut = runCLI(t, "restore", "--data-dir", restoredDir)
	if code != 2 || !strings.Contains(errOut, "缺少 --from 参数") {
		t.Fatalf("restore missing from: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runCLI(t, "restore", "--data-dir", restoredDir, "--from", filepath.Join(tmp, "missing.zip"))
	if code != 1 || !strings.Contains(errOut, "jotty restore:") {
		t.Fatalf("restore missing archive: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runCLI(t, "restore", "--data-dir", restoredDir, "--from", backupZip)
	if code != 0 || errOut != "" || !strings.Contains(out, "恢复完成："+restoredDir) {
		t.Fatalf("restore: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := config.Load(restoredDir); err != nil {
		t.Fatalf("config.Load after restore: %v", err)
	}
	restoredDB, err := db.Open(restoredDir)
	if err != nil {
		t.Fatalf("db.Open restored: %v", err)
	}
	restored, err := store.GetUserByUsername(context.Background(), restoredDB, "owner")
	_ = restoredDB.Close()
	if err != nil || restored.Username != "owner" {
		t.Fatalf("restored owner lookup: user=%+v err=%v", restored, err)
	}
}

func TestDefaultDataDirEnv(t *testing.T) {
	t.Setenv("JOTTY_DATA_DIR", "")
	if got := defaultDataDir(); got != "./data" {
		t.Errorf("default data dir = %q, want ./data", got)
	}
	t.Setenv("JOTTY_DATA_DIR", "  /srv/jotty  ")
	if got := defaultDataDir(); got != "/srv/jotty" {
		t.Errorf("env data dir = %q, want /srv/jotty", got)
	}
}
