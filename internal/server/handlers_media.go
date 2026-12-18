package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
	"github.com/go-chi/chi/v5"
)

// M3 controlled media routes. Every image/avatar byte on the site is served
// from here — the data directory is never mapped as a static path.

// mediaResponse is returned by the JSON upload endpoints.
type mediaResponse struct {
	OK        bool         `json:"ok"`
	Message   string       `json:"message,omitempty"`
	Key       string       `json:"key,omitempty"`
	URL       string       `json:"url,omitempty"`
	MediumURL string       `json:"mediumUrl,omitempty"`
	FullURL   string       `json:"fullUrl,omitempty"`
	Width     int          `json:"width,omitempty"`
	Height    int          `json:"height,omitempty"`
	Color     string       `json:"color,omitempty"`
	IsGIF     bool         `json:"isGif,omitempty"`
	Keys      []string     `json:"keys,omitempty"`
	Images    []mediaImage `json:"images,omitempty"`
}

type mediaImage struct {
	Key       string `json:"key"`
	URL       string `json:"url"`
	MediumURL string `json:"mediumUrl"`
	FullURL   string `json:"fullUrl"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Color     string `json:"color"`
	IsGIF     bool   `json:"isGif"`
}

func writeMediaResult(w http.ResponseWriter, status int, v mediaResponse) { writeJSON(w, status, v) }

// newMediaKey returns a random 32-hex base key (16 random bytes).
func newMediaKey() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// sameOriginImage rejects address-bar navigation, cross-site embeds and
// no-source script fetches: Sec-Fetch headers first, Referer fallback for
// older browsers (must equal the configured app_url host).
func (a *App) sameOriginImage(r *http.Request) bool {
	dest := r.Header.Get("Sec-Fetch-Dest")
	site := r.Header.Get("Sec-Fetch-Site")
	if dest != "" || site != "" {
		return dest == "image" && (site == "same-origin" || site == "none")
	}
	ref := r.Header.Get("Referer")
	if ref == "" {
		return false
	}
	ru, err := url.Parse(ref)
	if err != nil {
		return false
	}
	appURL := a.appURL()
	au, err := url.Parse(appURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(ru.Host, au.Host)
}

// mediaRateResult: 0 = allowed, 1 = rate-limited (429 already prepared).
func (a *App) mediaRateAllowed(w http.ResponseWriter, r *http.Request) int {
	sqlDB := a.DB()
	if sqlDB == nil {
		return 1
	}
	ip := a.clientIP(r)
	perMin := store.SettingInt(a.Settings(), "media_rate_per_min", 60)
	per10 := store.SettingInt(a.Settings(), "media_rate_per_10min", 600)
	minOK, _, retry1, err1 := store.HitRateLimit(r.Context(), sqlDB, "media:min:"+ip, time.Minute, perMin, time.Now())
	tenOK, _, retry2, err2 := store.HitRateLimit(r.Context(), sqlDB, "media:10min:"+ip, 10*time.Minute, per10, time.Now())
	if err1 != nil || err2 != nil {
		return 1
	}
	if !minOK || !tenOK {
		retry := retry1
		if !tenOK {
			retry = retry2
		}
		w.Header().Set("Retry-After", formatRetryAfter(retry))
		return 1
	}
	return 0
}

func (a *App) setMediaHeaders(w http.ResponseWriter, variant, etag string, public bool) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Type", media.ContentType(variant))
	if !public {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Pragma", "no-cache")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
}

// variantETag is a strong tag derived from key, variant and file size. The
// underlying bytes are immutable for a given key, so this is collision-safe
// in practice; modtime is deliberately not used (files may be moved).
func variantETag(key, variant string, size int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d", key, variant, size)))
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

func notModified(r *http.Request, etag string) bool {
	if etag == "" {
		return false
	}
	for _, tag := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimSpace(tag) == etag || strings.TrimSpace(tag) == "*" {
			return true
		}
	}
	return false
}

// handleMedia serves GET /media/{key}/{variant}.
func (a *App) handleMedia(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	variant := chi.URLParam(r, "variant")
	if !media.ValidateKey(key) || !media.ValidateVariant("image", variant) {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	if !a.sameOriginImage(r) {
		a.renderError(w, r, http.StatusForbidden)
		return
	}
	if a.mediaRateAllowed(w, r) != 0 {
		a.renderError(w, r, http.StatusTooManyRequests)
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	im, err := store.GetImageByKey(r.Context(), sqlDB, key)
	if err != nil {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	// Visibility: pending images are visible only to their uploader; bound
	// images follow the memo's visibleTo scope.
	if !im.MemoID.Valid {
		u := userFromCtx(r)
		if u == nil || u.ID != im.UserID {
			a.renderError(w, r, http.StatusNotFound)
			return
		}
	} else {
		viewerID := int64(0)
		if u := userFromCtx(r); u != nil {
			viewerID = u.ID
		}
		if _, err := store.GetVisibleMemo(r.Context(), sqlDB, im.MemoID.Int64, viewerID); err != nil {
			a.renderError(w, r, http.StatusNotFound)
			return
		}
	}
	dir := "uploads"
	if im.StorageScope == "private" {
		dir = "private_uploads"
	}
	if variant == "full" && im.Mime == "image/gif" {
		variant = "full.gif"
	}
	f, info, err := media.Open(a.DataDir(), dir, key, variant)
	if err != nil {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	defer f.Close()
	public := im.StorageScope == "public"
	etag := variantETag(key, variant, info.Size())
	a.setMediaHeaders(w, variant, etag, public)
	if public && notModified(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	http.ServeContent(w, r, media.VariantFile(variant), time.Time{}, f)
}

// handleAvatar serves GET /avatar/{key}/{variant}.
func (a *App) handleAvatar(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	variant := chi.URLParam(r, "variant")
	if !media.ValidateKey(key) || !media.ValidateVariant("avatar", variant) {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	if !a.sameOriginImage(r) {
		a.renderError(w, r, http.StatusForbidden)
		return
	}
	if a.mediaRateAllowed(w, r) != 0 {
		a.renderError(w, r, http.StatusTooManyRequests)
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	var n int
	if err := sqlDB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users WHERE avatar_key = ?`, key).Scan(&n); err != nil || n == 0 {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	f, info, err := media.Open(a.DataDir(), "avatars", key, variant)
	if err != nil {
		a.renderError(w, r, http.StatusNotFound)
		return
	}
	defer f.Close()
	etag := variantETag(key, variant, info.Size())
	a.setMediaHeaders(w, variant, etag, true)
	if notModified(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	http.ServeContent(w, r, media.VariantFile(variant), time.Time{}, f)
}

// parseImages reads up to 12MB of multipart image files from a request.
func parseImages(r *http.Request, maxFiles int) ([][]byte, error) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		return nil, err
	}
	files := r.MultipartForm.File["images"]
	if len(files) == 0 {
		files = r.MultipartForm.File["image"]
	}
	if len(files) == 0 || len(files) > maxFiles {
		return nil, errors.New("invalid file count")
	}
	out := make([][]byte, 0, len(files))
	for _, fh := range files {
		if fh.Size > media.MaxOriginalBytes+64<<10 {
			return nil, media.ErrTooLarge
		}
		f, err := fh.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, media.MaxOriginalBytes+1))
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, data)
	}
	return out, nil
}

// uploadRateAllowed enforces ≤40 uploads/hour/user (avatar handled separately).
func (a *App) userRateAllowed(w http.ResponseWriter, r *http.Request, userID int64, key string, window time.Duration, limit int) bool {
	sqlDB := a.DB()
	ok, _, retry, err := store.HitRateLimit(r.Context(), sqlDB, key+strconv.FormatInt(userID, 10), window, limit, time.Now())
	if err != nil || !ok {
		if !ok {
			w.Header().Set("Retry-After", formatRetryAfter(retry))
		}
		return false
	}
	return true
}

// handleMediaUpload accepts up to 4 images, processes them, writes files then
// rows, and lets the client bind the returned keys when publishing.
func (a *App) handleMediaUpload(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		writeMediaResult(w, http.StatusUnauthorized, mediaResponse{Message: "请先登录"})
		return
	}
	sqlDB := a.DB()
	if sqlDB == nil {
		writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "数据库尚未初始化"})
		return
	}
	if !a.userRateAllowed(w, r, u.ID, "upload:u:", time.Hour, 40) {
		writeMediaResult(w, http.StatusTooManyRequests, mediaResponse{Message: "上传过于频繁"})
		return
	}
	datas, err := parseImages(r, 4)
	if err != nil {
		writeMediaResult(w, http.StatusBadRequest, mediaResponse{Message: "图片读取失败或数量超过 4 张"})
		return
	}
	// Pre-process into memory so a failed decode writes nothing.
	type ready struct {
		p     *media.Processed
		scope string
	}
	processed := make([]ready, 0, len(datas))
	var addBytes int64
	for _, data := range datas {
		p, err := media.Process(data, media.MaxOriginalBytes)
		if err != nil {
			writeMediaResult(w, http.StatusBadRequest, mediaResponse{Message: "不支持的图片格式或图片过大"})
			return
		}
		scope := "uploads"
		if visibilityFromForm(r) != "public" {
			scope = "private_uploads"
		}
		processed = append(processed, ready{p: p, scope: scope})
		addBytes += p.TotalBytes
	}
	// Pre-check quota upfront (the authoritative re-check is in the tx).
	quota, err := store.EffectiveQuota(r.Context(), sqlDB, u.ID)
	if err != nil {
		writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "配额检查失败"})
		return
	}
	if quota >= 0 {
		used, err := store.UsedQuotaBytes(r.Context(), sqlDB, u.ID)
		if err != nil || used+addBytes > quota {
			writeMediaResult(w, http.StatusBadRequest, mediaResponse{Message: "图片空间不足，纯文字笔记仍可发布"})
			return
		}
	}
	var out mediaResponse
	for _, item := range processed {
		p := item.p
		key, err := newMediaKey()
		if err != nil {
			a.rollbackUploaded(out.Keys, item.scope)
			writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "生成图片标识失败"})
			return
		}
		files := map[string][]byte{}
		for name, data := range p.Files {
			files[media.VariantFile(name)] = data
		}
		if _, err := media.WriteFiles(a.DataDir(), item.scope, key, files); err != nil {
			a.rollbackUploaded(out.Keys, item.scope)
			writeMediaResult(w, http.StatusInternalServerError, mediaResponse{Message: "写入图片失败"})
			return
		}
		var full, medium, thumb int64
		if p.Kind == media.KindGIF {
			full = int64(len(p.Files["full.gif"]))
			thumb = int64(len(p.Files["thumb"]))
		} else {
			full = int64(len(p.Files["full"]))
			medium = int64(len(p.Files["medium"]))
			thumb = int64(len(p.Files["thumb"]))
		}
		err = store.InsertImageQuotaChecked(r.Context(), sqlDB, u.ID, p.TotalBytes, sql.NullInt64{},
			scopeOfVisibility(item.scope), key, p.Mime, p.Width, p.Height, p.DominantColor, full, medium, thumb)
		if err != nil {
			_ = media.RemoveDir(a.DataDir(), item.scope, key)
			a.rollbackUploaded(out.Keys, item.scope)
			writeMediaResult(w, http.StatusBadRequest, mediaResponse{Message: "图片空间不足，纯文字笔记仍可发布"})
			return
		}
		fullURL := "/media/" + key + "/full"
		mediumURL := "/media/" + key + "/medium"
		if p.Kind == media.KindGIF {
			fullURL = "/media/" + key + "/full.gif"
			mediumURL = "/media/" + key + "/thumb"
		}
		out.Keys = append(out.Keys, key)
		out.Images = append(out.Images, mediaImage{
			Key: key, URL: "/media/" + key + "/thumb", MediumURL: mediumURL,
			FullURL: fullURL, Width: p.Width, Height: p.Height,
			Color: p.DominantColor, IsGIF: p.Kind == media.KindGIF,
		})
	}
	out.OK = true
	writeMediaResult(w, http.StatusOK, out)
}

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
		_, _ = a.DB().Exec(`DELETE FROM memo_images WHERE base_key = ? AND memo_id IS NULL`, k)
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

// bindRequestKeys reads the imageKeys array from a JSON write body.
func bindRequestKeys(body []byte) []string {
	var v struct {
		ImageKeys []string `json:"imageKeys"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	return v.ImageKeys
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
