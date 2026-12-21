package server

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// M4 admin helpers: one-time temporary passwords and the owner-only full-site
// export ZIP (SPEC §3.10, §4.2, §9 #22).

type oneTimeSecret struct {
	Username string
	Password string
	Expires  time.Time
}

func (a *App) putOneTimeSecret(ownerID int64, username, password string) {
	a.oneTimeMu.Lock()
	defer a.oneTimeMu.Unlock()
	if a.oneTimePwd == nil {
		a.oneTimePwd = map[string]oneTimeSecret{}
	}
	a.oneTimePwd[strconv.FormatInt(ownerID, 10)] = oneTimeSecret{
		Username: username,
		Password: password,
		Expires:  time.Now().Add(10 * time.Minute),
	}
}

func (a *App) popOneTimeSecret(ownerID int64) (oneTimeSecret, bool) {
	a.oneTimeMu.Lock()
	defer a.oneTimeMu.Unlock()
	if a.oneTimePwd == nil {
		return oneTimeSecret{}, false
	}
	key := strconv.FormatInt(ownerID, 10)
	s, ok := a.oneTimePwd[key]
	if !ok {
		return oneTimeSecret{}, false
	}
	delete(a.oneTimePwd, key)
	if time.Now().After(s.Expires) {
		return oneTimeSecret{}, false
	}
	return s, true
}

// parseIDCSV parses a comma-separated list of positive int64 ids, ignoring
// blanks and duplicates. Invalid tokens are reported so callers can reject.
func parseIDCSV(raw string) ([]int64, bool) {
	var out []int64
	seen := map[int64]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil || n <= 0 || seen[n] {
			if err != nil {
				return nil, false
			}
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out, true
}

// --- Export ZIP ---

const (
	// exportFormatV2 (v0.26.0) is the only archive format: users_public[].avatar_key
	// plus explicit titles.json and badges.json catalogs so a fresh site can be
	// restored completely (avatars included).
	exportFormatV2 = "jotty-export-v2"
)

type exportManifest struct {
	Format          string         `json:"format"`
	Version         string         `json:"version"`
	GeneratedAt     string         `json:"generated_at"`
	IncludesPrivate bool           `json:"includes_private"`
	Counts          map[string]int `json:"counts"`
	Notice          string         `json:"notice"`
}

type exportTitle struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Icon  string `json:"icon,omitempty"`
}

type exportBadge struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Icon   string `json:"icon,omitempty"`
	System bool   `json:"system,omitempty"`
}

type exportUser struct {
	ID            int64         `json:"id"`
	Username      string        `json:"username"`
	DisplayName   string        `json:"display_name"`
	Role          string        `json:"role"`
	Status        string        `json:"status"`
	AvatarKey     string        `json:"avatar_key,omitempty"`
	CreatedAt     string        `json:"created_at"`
	CurrentTitle  *exportTitle  `json:"current_title"`
	GrantedTitles []exportTitle `json:"granted_titles"`
	CurrentBadge  *exportBadge  `json:"current_badge"`
	GrantedBadges []exportBadge `json:"granted_badges"`
}

type exportAuthor struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

type exportReaction struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
}

type exportNoteImage struct {
	BaseKey      string   `json:"base_key"`
	Mime         string   `json:"mime"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	StorageScope string   `json:"storage_scope"`
	Files        []string `json:"files"`
}

type exportNote struct {
	ID            int64             `json:"id"`
	Author        exportAuthor      `json:"author"`
	Content       string            `json:"content"`
	Visibility    string            `json:"visibility"`
	Pinned        bool              `json:"pinned"`
	CreatedAt     string            `json:"created_at"`
	UpdatedAt     string            `json:"updated_at"`
	Tags          []string          `json:"tags"`
	Reactions     []exportReaction  `json:"reactions"`
	ReactionTotal int               `json:"reaction_total"`
	Images        []exportNoteImage `json:"images"`
}

func imageVariantNames(mime string) []string {
	if mime == "image/gif" {
		return []string{"thumb.webp", "full.gif"}
	}
	return []string{"thumb.webp", "medium.webp", "full.webp"}
}

type exportCounts struct {
	Notes   int
	Users   int
	Images  int
	Avatars int
}

// writeExportZip streams the full-site export into w. It never includes
// password hashes, session tokens or API token hashes.
func (a *App) writeExportZip(ctx context.Context, w io.Writer) (exportCounts, error) {
	var counts exportCounts
	if a.DB() == nil {
		return counts, errors.New("database unavailable")
	}
	snap, err := a.collectExportSnapshot(ctx)
	if err != nil {
		return counts, err
	}
	zw := zip.NewWriter(w)
	writeExportMedia(zw, a.DataDir())

	manifest := exportManifest{
		Format:          exportFormatV2,
		Version:         a.version,
		GeneratedAt:     time.Now().UTC().Format(time.RFC3339),
		IncludesPrivate: true,
		Counts: map[string]int{
			"notes":  len(snap.notes),
			"users":  len(snap.users),
			"images": snap.imageCount,
			"titles": len(snap.titles),
			"badges": len(snap.badges),
		},
		Notice: "导出包含非公开笔记、图片、头像与头衔 / 徽标库，不含密码哈希、会话令牌或 API 令牌。",
	}
	counts = exportCounts{Notes: len(snap.notes), Users: len(snap.users), Images: snap.imageCount, Avatars: len(snap.avatarKeys)}
	for _, doc := range []struct {
		name string
		v    any
	}{
		{"manifest.json", manifest},
		{"notes.json", snap.notes},
		{"users_public.json", snap.users},
		{"titles.json", snap.titles},
		{"badges.json", snap.badges},
	} {
		if err := writeZipJSON(zw, doc.name, doc.v); err != nil {
			return counts, err
		}
	}
	if err := zw.Close(); err != nil {
		return counts, err
	}
	return counts, nil
}

func writeZipJSON(zw *zip.Writer, name string, v any) error {
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

type exportSnapshot struct {
	notes      []exportNote
	users      []exportUser
	titles     []exportTitle
	badges     []exportBadge
	imageCount int
	avatarKeys map[string]bool
}

// collectExportSnapshot loads every exported entity from the database and
// builds the JSON documents written into the archive.
func (a *App) collectExportSnapshot(ctx context.Context) (*exportSnapshot, error) {
	sqlDB := a.DB()
	memos, err := store.ListAllMemosForExport(ctx, sqlDB)
	if err != nil {
		return nil, err
	}
	images, err := store.ListAllImages(ctx, sqlDB)
	if err != nil {
		return nil, err
	}
	reactions, err := store.ListAllReactionCounts(ctx, sqlDB)
	if err != nil {
		return nil, err
	}
	users, err := store.ListUsers(ctx, sqlDB)
	if err != nil {
		return nil, err
	}

	imagesByMemo := map[int64][]exportNoteImage{}
	for _, im := range images {
		if !im.MemoID.Valid {
			continue
		}
		scope := "public"
		if im.StorageScope == "private" {
			scope = "private"
		}
		imagesByMemo[im.MemoID.Int64] = append(imagesByMemo[im.MemoID.Int64], exportNoteImage{
			BaseKey:      im.BaseKey,
			Mime:         im.Mime,
			Width:        im.Width,
			Height:       im.Height,
			StorageScope: scope,
			Files:        imageVariantNames(im.Mime),
		})
	}

	notes := make([]exportNote, 0, len(memos))
	for _, m := range memos {
		author := exportAuthor{ID: m.UserID, Username: m.Username, DisplayName: m.DisplayName}
		if author.DisplayName == "" {
			author.DisplayName = m.Username
		}
		en := exportNote{
			ID:         m.ID,
			Author:     author,
			Content:    m.Content,
			Visibility: m.Visibility,
			Pinned:     m.Pinned,
			CreatedAt:  m.CreatedAt,
			UpdatedAt:  m.UpdatedAt,
			Tags:       m.Tags,
			Reactions:  []exportReaction{},
			Images:     []exportNoteImage{},
		}
		if en.Tags == nil {
			en.Tags = []string{}
		}
		for _, r := range reactions[m.ID] {
			en.Reactions = append(en.Reactions, exportReaction{Emoji: r.Emoji, Count: r.Count})
			en.ReactionTotal += r.Count
		}
		if list := imagesByMemo[m.ID]; len(list) > 0 {
			en.Images = list
		}
		notes = append(notes, en)
	}

	exports := make([]exportUser, 0, len(users))
	avatarKeys := map[string]bool{}
	for _, u := range users {
		eu := exportUser{
			ID:            u.ID,
			Username:      u.Username,
			DisplayName:   u.EffectiveDisplayName(),
			Role:          u.Role,
			Status:        u.Status,
			CreatedAt:     u.CreatedAt,
			GrantedTitles: []exportTitle{},
			GrantedBadges: []exportBadge{},
		}
		if u.TitleID.Valid {
			if t, terr := store.GetTitleByID(ctx, sqlDB, u.TitleID.Int64); terr == nil {
				eu.CurrentTitle = &exportTitle{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon}
			}
		}
		if granted, gerr := store.ListGrantedTitles(ctx, sqlDB, u.ID); gerr == nil {
			for _, t := range granted {
				eu.GrantedTitles = append(eu.GrantedTitles, exportTitle{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon})
			}
		}
		if u.BadgeID.Valid {
			if b, berr := store.GetBadgeByID(ctx, sqlDB, u.BadgeID.Int64); berr == nil {
				eu.CurrentBadge = &exportBadge{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System}
			}
		}
		if granted, gerr := store.ListGrantedBadges(ctx, sqlDB, u.ID); gerr == nil {
			for _, b := range granted {
				eu.GrantedBadges = append(eu.GrantedBadges, exportBadge{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System})
			}
		}
		if u.AvatarKey.Valid && u.AvatarKey.String != "" {
			eu.AvatarKey = u.AvatarKey.String
			avatarKeys[u.AvatarKey.String] = true
		}
		exports = append(exports, eu)
	}

	// Full title / badge libraries (including entries with no holders) so a
	// fresh site can be restored with the same identity catalog.
	titleList, terr := store.ListTitles(ctx, sqlDB)
	if terr != nil {
		return nil, terr
	}
	badgeList, berr := store.ListBadges(ctx, sqlDB)
	if berr != nil {
		return nil, berr
	}
	titlesExport := make([]exportTitle, 0, len(titleList))
	for _, t := range titleList {
		titlesExport = append(titlesExport, exportTitle{ID: t.ID, Name: t.Name, Color: t.Color, Icon: t.Icon})
	}
	badgesExport := make([]exportBadge, 0, len(badgeList))
	for _, b := range badgeList {
		badgesExport = append(badgesExport, exportBadge{ID: b.ID, Name: b.Name, Color: b.Color, Icon: b.Icon, System: b.System})
	}

	return &exportSnapshot{
		notes:      notes,
		users:      exports,
		titles:     titlesExport,
		badges:     badgesExport,
		imageCount: len(images),
		avatarKeys: avatarKeys,
	}, nil
}

// writeExportMedia streams images/ and avatars/ entries into the archive.
// Best-effort: unreadable media files are skipped, matching the old export.
func writeExportMedia(zw *zip.Writer, dataDir string) {
	// images/: every variant directory (public + private + pending).
	addedImages := map[string]bool{}
	for _, root := range []string{"uploads", "private_uploads"} {
		base := filepath.Join(dataDir, root)
		_ = media.CopyAll(base, func(rel string, r io.Reader) error {
			rel = filepath.ToSlash(rel)
			parts := strings.SplitN(rel, "/", 2)
			if len(parts) != 2 || !media.ValidateKey(parts[0]) || !media.SafeName(parts[1]) {
				return nil
			}
			name := "images/" + parts[0] + "/" + parts[1]
			if addedImages[name] {
				return nil
			}
			addedImages[name] = true
			f, cerr := zw.Create(name)
			if cerr != nil {
				return cerr
			}
			_, cerr = io.Copy(f, r)
			return cerr
		})
	}
	// avatars/: only directories that actually exist on disk.
	if entries, derr := os.ReadDir(filepath.Join(dataDir, "avatars")); derr == nil {
		for _, e := range entries {
			if !e.IsDir() || !media.ValidateKey(e.Name()) {
				continue
			}
			_ = media.CopyAll(filepath.Join(dataDir, "avatars", e.Name()), func(rel string, r io.Reader) error {
				rel = filepath.ToSlash(rel)
				if !media.SafeName(rel) {
					return nil
				}
				f, cerr := zw.Create("avatars/" + e.Name() + "/" + rel)
				if cerr != nil {
					return cerr
				}
				_, cerr = io.Copy(f, r)
				return cerr
			})
		}
	}
}

// handleAdminExportPost builds the ZIP into a system temp file (streamed to
// disk first), then streams it to the client and deletes the temp file.
func (a *App) handleAdminExportPost(w http.ResponseWriter, r *http.Request) {
	tmp, err := os.CreateTemp("", "jotty-export-*.zip")
	if err != nil {
		http.Redirect(w, r, "/admin/export?ok=export_failed", http.StatusSeeOther)
		return
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	defer cleanup()

	counts, err := a.writeExportZip(r.Context(), tmp)
	if err != nil {
		cleanup()
		http.Redirect(w, r, "/admin/export?ok=export_failed", http.StatusSeeOther)
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		cleanup()
		http.Redirect(w, r, "/admin/export?ok=export_failed", http.StatusSeeOther)
		return
	}
	st, err := tmp.Stat()
	if err != nil {
		cleanup()
		http.Redirect(w, r, "/admin/export?ok=export_failed", http.StatusSeeOther)
		return
	}
	a.adminLog(r, "export.download",
		fmt.Sprintf("导出全站数据 ZIP：%d 条笔记，%d 位成员，%d 张图片", counts.Notes, counts.Users, counts.Images))

	filename := "jotty-export-" + time.Now().In(a.loc).Format("20060102-150405") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := io.Copy(w, tmp); err != nil {
		return
	}
	// Download finished: remove the temp file immediately.
	cleanup()
}
