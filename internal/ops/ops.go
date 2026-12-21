// Package ops implements the headless CLI operations: init, passwd, backup and restore.
package ops

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/config"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/store"
)

func absDir(dataDir string) (string, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = "./data"
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return "", fmt.Errorf("创建数据目录失败: %w", err)
	}
	_ = os.Chmod(abs, 0o700)
	return abs, nil
}

// Init performs headless initialization: validate → open+Migrate DB → write config.json (0600)
// → create the single owner in an IMMEDIATE transaction.
func Init(dataDir, listen, siteURL, username, password, displayName string) (*store.User, error) {
	if strings.TrimSpace(listen) == "" {
		listen = config.DefaultListen
	}
	if err := config.ValidateListen(listen); err != nil {
		return nil, err
	}
	appURL, err := config.ValidateAppURL(siteURL)
	if err != nil {
		return nil, err
	}
	username, err = auth.ValidateUsername(username)
	if err != nil {
		return nil, err
	}
	if err := auth.ValidatePassword(password); err != nil {
		return nil, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = username
	} else {
		if displayName, err = auth.ValidateDisplayName(displayName); err != nil {
			return nil, err
		}
	}
	abs, err := absDir(dataDir)
	if err != nil {
		return nil, err
	}
	if _, statErr := os.Stat(config.Path(abs)); statErr == nil {
		//lint:ignore ST1005 Jotty is the product name
		return nil, errors.New("检测到 Jotty 已安装（data/config.json 已存在）；如需重装请先卸载并删除 data/ 目录")
	}
	sqlDB, err := db.Open(abs)
	if err != nil {
		return nil, err
	}
	defer sqlDB.Close()
	ctx := context.Background()
	n, err := store.CountOwners(ctx, sqlDB)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		//lint:ignore ST1005 Jotty is the product name
		return nil, errors.New("检测到 Jotty 已安装（数据库中已存在 owner 账号）；如需重装请先卸载并删除 data/ 目录")
	}
	cfg, err := config.New(listen, appURL)
	if err != nil {
		return nil, err
	}
	if err := config.Save(abs, cfg); err != nil {
		return nil, fmt.Errorf("写入 config.json 失败: %w", err)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	user, err := store.CreateOwnerTx(ctx, tx, username, displayName, hash)
	if err != nil {
		if errors.Is(err, store.ErrAlreadyInstalled) {
			//lint:ignore ST1005 Jotty is the product name
			return nil, errors.New("检测到 Jotty 已安装（并发检测到 owner 账号已存在）")
		}
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := os.Chmod(config.Path(abs), 0o600); err != nil {
		return nil, err
	}
	return user, nil
}

// Passwd resets a user's password and revokes all of their sessions.
func Passwd(dataDir, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return errors.New("缺少 --username")
	}
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	abs, err := absDir(dataDir)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(db.FilePath(abs)); statErr != nil {
		return errors.New("未找到数据库，请先安装 Jotty")
	}
	if _, cfgErr := config.Load(abs); cfgErr != nil {
		return errors.New("尚未安装或 config.json 无效，无法重置密码")
	}
	sqlDB, err := db.Open(abs)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	ctx := context.Background()
	u, err := store.GetUserByUsername(ctx, sqlDB, username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("用户不存在：%s", username)
		}
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if err := store.SetPasswordAndRevoke(ctx, sqlDB, u.ID, hash, false, ""); err != nil {
		return err
	}
	return nil
}

// Backup writes a consistent backup zip (config.json, app.db via VACUUM INTO, uploads,
// private_uploads, avatars). The output file must be outside the data directory.
func Backup(dataDir, out string) (string, error) {
	abs, err := absDir(dataDir)
	if err != nil {
		return "", err
	}
	if _, statErr := os.Stat(db.FilePath(abs)); statErr != nil {
		return "", errors.New("未找到 data/app.db，无法备份")
	}
	if strings.TrimSpace(out) == "" {
		return "", errors.New("缺少 --out 参数")
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	if rel, rerr := filepath.Rel(abs, absOut); rerr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("备份文件必须保存在数据目录之外（请使用 --out 指向其他目录）")
	}
	if err := os.MkdirAll(filepath.Dir(absOut), 0o700); err != nil {
		return "", err
	}
	// Consistent SQLite snapshot using VACUUM INTO (safe while the service is running).
	snap, err := os.CreateTemp("", "jotty-snapshot-*.db")
	if err != nil {
		return "", err
	}
	snapPath := snap.Name()
	_ = snap.Close()
	_ = os.Remove(snapPath) // VACUUM INTO requires a non-existent target
	defer os.Remove(snapPath)

	sqlDB, err := db.Open(abs)
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	quoted := strings.ReplaceAll(snapPath, "'", "''")
	if _, err := sqlDB.ExecContext(ctx, "VACUUM INTO '"+quoted+"'"); err != nil {
		sqlDB.Close()
		return "", fmt.Errorf("创建 SQLite 一致性快照失败: %w", err)
	}
	_ = sqlDB.Close()

	tmp, err := os.CreateTemp(filepath.Dir(absOut), ".jotty-backup-*.zip")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	zw := zip.NewWriter(tmp)

	addBytes := func(name string, data []byte, mode os.FileMode) error {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		hdr.Modified = time.Now()
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	addDisk := func(name, diskPath string) error {
		fi, err := os.Stat(diskPath)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		hdr.Name = name
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(diskPath)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(w, f)
		return err
	}

	// config.json
	if b, err := os.ReadFile(config.Path(abs)); err == nil {
		if err := addBytes("config.json", b, 0o600); err != nil {
			cleanup()
			return "", err
		}
	}
	// app.db snapshot
	if err := addDisk("app.db", snapPath); err != nil {
		cleanup()
		return "", err
	}
	// media directories
	for _, dir := range []string{"uploads", "private_uploads", "avatars"} {
		root := filepath.Join(abs, dir)
		info, statErr := os.Stat(root)
		if statErr != nil || !info.IsDir() {
			continue
		}
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(abs, p)
			if rerr != nil {
				return rerr
			}
			return addDisk(filepath.ToSlash(rel), p)
		})
		if err != nil {
			cleanup()
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	_ = os.Chmod(tmpName, 0o600)
	if err := os.Rename(tmpName, absOut); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return absOut, nil
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func isAllowedRestoreName(name string) bool {
	if name == "config.json" || name == "app.db" {
		return true
	}
	for _, prefix := range []string{"uploads/", "private_uploads/", "avatars/"} {
		if strings.HasPrefix(name, prefix) {
			rest := strings.TrimPrefix(name, prefix)
			if rest == "" {
				return true
			}
			if !strings.Contains(rest, "..") && !strings.HasPrefix(rest, "/") {
				return true
			}
		}
	}
	return false
}

// Restore validates a backup zip and replaces the data directory contents with it.
// The service must be stopped before calling Restore.
func Restore(dataDir, zipPath string) error {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("无法打开备份文件: %w", err)
	}
	defer zr.Close()

	hasDB, hasConfig := false, false
	for _, f := range zr.File {
		if strings.Contains(f.Name, "\\") || strings.HasPrefix(f.Name, "/") || !isAllowedRestoreName(f.Name) {
			return fmt.Errorf("备份文件包含不支持的条目：%s", f.Name)
		}
		if f.Name == "app.db" {
			hasDB = true
		}
		if f.Name == "config.json" {
			hasConfig = true
		}
	}
	if !hasDB || !hasConfig {
		return errors.New("备份不完整：缺少 app.db 或 config.json")
	}

	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return err
	}
	tmpDir := abs + ".restore-" + randomSuffix()
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(filepath.Join(tmpDir, filepath.FromSlash(f.Name)), 0o700); err != nil {
				return err
			}
			continue
		}
		target := filepath.Join(tmpDir, filepath.FromSlash(f.Name))
		// Double-check the cleaned path stays inside tmpDir.
		if rel, rerr := filepath.Rel(tmpDir, target); rerr != nil || strings.HasPrefix(rel, "..") {
			return errors.New("备份文件包含非法路径")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}

	// Validate SQLite header and config.json.
	dbBytes := make([]byte, 16)
	f, err := os.Open(filepath.Join(tmpDir, "app.db"))
	if err != nil {
		return err
	}
	_, readErr := io.ReadFull(f, dbBytes)
	f.Close()
	if readErr != nil || !bytes.HasPrefix(dbBytes, []byte("SQLite format 3\x00")) {
		return errors.New("备份中的 app.db 不是有效的 SQLite 数据库")
	}
	cfgRaw, err := os.ReadFile(filepath.Join(tmpDir, "config.json"))
	if err != nil {
		return err
	}
	var cfg config.Config
	if err := json.Unmarshal(cfgRaw, &cfg); err != nil {
		return errors.New("备份中的 config.json 无法解析")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("备份中的 config.json 无效: %w", err)
	}
	_ = os.Chmod(filepath.Join(tmpDir, "config.json"), 0o600)
	_ = os.Chmod(filepath.Join(tmpDir, "app.db"), 0o600)
	_ = os.Chmod(tmpDir, 0o700)

	// Swap directories (rollback on failure).
	oldDir := abs + ".pre-restore-" + randomSuffix()
	hadOld := false
	if _, statErr := os.Stat(abs); statErr == nil {
		if err := os.Rename(abs, oldDir); err != nil {
			return fmt.Errorf("无法替换原数据目录（请确认服务已停止）: %w", err)
		}
		hadOld = true
	}
	if err := os.Rename(tmpDir, abs); err != nil {
		if hadOld {
			_ = os.Rename(oldDir, abs)
		}
		return fmt.Errorf("恢复数据失败，已回滚: %w", err)
	}
	cleanupTmp = false
	_ = os.Chmod(abs, 0o700)
	if hadOld {
		_ = os.RemoveAll(oldDir)
	}
	return nil
}
