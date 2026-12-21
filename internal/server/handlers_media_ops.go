package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// bindImagesWithScope binds the viewer's pending images to a memo and keeps
// the files on disk consistent with the target visibility scope: pending images
// uploaded under another visibility are moved between uploads/ and
// private_uploads/ before the rows are updated, and moved back if binding
// fails. A missing/foreign/bound/duplicate key fails without touching anything.
func (a *App) bindImagesWithScope(ctx context.Context, sqlDB *sql.DB, memoID, userID int64, keys []string, scope string) error {
	if len(keys) == 0 {
		return nil
	}
	if len(keys) > 4 {
		return errors.New("too many images")
	}
	dirFor := func(s string) string {
		if s == "private" {
			return "private_uploads"
		}
		return "uploads"
	}
	seen := map[string]bool{}
	type moveOp struct{ from, to, key string }
	var toMove []moveOp
	for _, key := range keys {
		if seen[key] {
			return errors.New("duplicate image key")
		}
		seen[key] = true
		row, err := store.GetImageByKey(ctx, sqlDB, key)
		if err != nil || row.UserID != userID || row.MemoID.Valid {
			return errors.New("image not found or not pending")
		}
		if row.StorageScope != scope {
			toMove = append(toMove, moveOp{dirFor(row.StorageScope), dirFor(scope), row.BaseKey})
		}
	}
	var moved []moveOp
	rollback := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			m := moved[i]
			_ = media.MoveDir(a.DataDir(), m.to, m.from, m.key)
		}
	}
	for _, m := range toMove {
		if err := media.MoveDir(a.DataDir(), m.from, m.to, m.key); err != nil {
			rollback()
			return err
		}
		moved = append(moved, m)
	}
	if err := store.BindPendingImages(ctx, sqlDB, memoID, userID, keys, scope); err != nil {
		rollback()
		return err
	}
	return nil
}

func (a *App) rollbackUploaded(keys []string, scope string) {
	for _, k := range keys {
		_ = media.RemoveDir(a.DataDir(), scope, k)
		_, _ = a.DB().ExecContext(context.Background(), `DELETE FROM memo_images WHERE base_key = ? AND memo_id IS NULL`, k)
	}
}

func visibilityFromForm(r *http.Request) string {
	v := r.FormValue("visibility")
	if v == "" {
		v = r.Header.Get("X-Jotty-Visibility")
	}
	if v != "public" && v != "login" && v != "private" {
		return "public"
	}
	return v
}

func scopeOfVisibility(scope string) string {
	if scope == "uploads" {
		return "public"
	}
	return "private"
}

// handleMediaDelete removes one pending image owned by the viewer and frees quota.
func (a *App) handleMediaDelete(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMediaResult(w, http.StatusUnauthorized, mediaResponse{Message: "请先登录"})
		return
	}
	key := chi.URLParam(r, "key")
	if !media.ValidateKey(key) {
		writeMediaResult(w, http.StatusNotFound, mediaResponse{Message: "图片不存在"})
		return
	}
	sqlDB := a.DB()
	im, err := store.GetImageByKey(r.Context(), sqlDB, key)
	if err != nil || im.UserID != u.ID || im.MemoID.Valid {
		writeMediaResult(w, http.StatusNotFound, mediaResponse{Message: "图片不存在"})
		return
	}
	if err := store.DeleteImage(r.Context(), sqlDB, key, u.ID); err != nil {
		writeMediaResult(w, http.StatusNotFound, mediaResponse{Message: "图片不存在"})
		return
	}
	dir := "uploads"
	if im.StorageScope == "private" {
		dir = "private_uploads"
	}
	_ = media.RemoveDir(a.DataDir(), dir, key)
	writeMediaResult(w, http.StatusOK, mediaResponse{OK: true, Message: "图片已移除"})
}

// handleAvatarUpload uploads, crops and installs a new avatar. Old files are
// removed after the DB key is written; the old key then 404s immediately.
func (a *App) handleAvatarUpload(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMediaResult(w, http.StatusUnauthorized, mediaResponse{Message: "请先登录"})
		return
	}
	if !a.userRateAllowed(w, r, u.ID, "avatar:u:", time.Hour, 10) {
		writeMediaResult(w, http.StatusTooManyRequests, mediaResponse{Message: "头像更换过于频繁"})
		return
	}
	datas, err := parseImages(r, 1)
	if err != nil {
		writeMediaResult(w, http.StatusBadRequest, mediaResponse{Message: "头像读取失败"})
		return
	}
	files, err := media.ProcessAvatar(datas[0])
	if err != nil {
		writeMediaResult(w, http.StatusBadRequest, mediaResponse{Message: "不支持的头像格式或文件超过 5MB"})
		return
	}
	onDisk := map[string][]byte{}
	for name, data := range files {
		onDisk[media.VariantFile(name)] = data
	}
	key, err := newMediaKey()
	if err != nil {
		writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "生成头像标识失败"})
		return
	}
	if _, err := media.WriteFiles(a.DataDir(), "avatars", key, onDisk); err != nil {
		writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "写入头像失败"})
		return
	}
	oldKey, err := store.SetAvatarKey(r.Context(), a.DB(), u.ID, sql.NullString{String: key, Valid: true})
	if err != nil {
		_ = media.RemoveDir(a.DataDir(), "avatars", key)
		writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "保存头像失败"})
		return
	}
	if oldKey != "" && oldKey != key {
		_ = media.RemoveDir(a.DataDir(), "avatars", oldKey)
	}
	a.adminLog(r, "avatar.change", "更换头像")
	writeMediaResult(w, http.StatusOK, mediaResponse{OK: true, Key: key, URL: "/avatar/" + key + "/thumb", Message: "头像已更新"})
}

// handleAvatarReset clears the avatar and deletes its files.
func (a *App) handleAvatarReset(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMediaResult(w, http.StatusUnauthorized, mediaResponse{Message: "请先登录"})
		return
	}
	if !a.userRateAllowed(w, r, u.ID, "avatar:u:", time.Hour, 10) {
		writeMediaResult(w, http.StatusTooManyRequests, mediaResponse{Message: "头像更换过于频繁"})
		return
	}
	oldKey, err := store.SetAvatarKey(r.Context(), a.DB(), u.ID, sql.NullString{})
	if err != nil {
		writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "恢复默认失败"})
		return
	}
	if oldKey != "" {
		_ = media.RemoveDir(a.DataDir(), "avatars", oldKey)
	}
	a.adminLog(r, "avatar.reset", "恢复默认头像")
	writeMediaResult(w, http.StatusOK, mediaResponse{OK: true, Message: "已恢复默认头像"})
}

// cleanupPendingImages removes pending images older than 24h (called by the
// daily goroutine, and directly in tests).
func (a *App) cleanupPendingImages(now time.Time) {
	sqlDB := a.DB()
	if sqlDB == nil {
		return
	}
	rows, err := store.ExpiredPending(context.Background(), sqlDB, now.Add(-24*time.Hour))
	if err != nil {
		return
	}
	for _, im := range rows {
		dir := "uploads"
		if im.StorageScope == "private" {
			dir = "private_uploads"
		}
		if err := store.DeleteImageByKey(context.Background(), sqlDB, im.BaseKey); err == nil {
			_ = media.RemoveDir(a.DataDir(), dir, im.BaseKey)
		}
	}
}
