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
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/auth"
	"github.com/Linyumoe/jotty/internal/db"
	"github.com/Linyumoe/jotty/internal/markdown"
	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// Full-site export import (v0.26.0, SPEC §3.20).
//
// The owner uploads a ZIP previously produced by /admin/export (jotty-export-v2
// only; older v1 archives are rejected).
// on a fresh or existing site. Archives are untrusted input: every entry name
// is validated (no absolute paths, traversal, backslashes or drive letters),
// media entries are limited to validated 32-hex keys and known variant names,
// and JSON / file sizes are capped. Passwords, sessions, API tokens and site
// settings are deliberately not part of the export and therefore not imported.

const (
	// maxImportUploadBytes caps the uploaded ZIP (multipart body).
	maxImportUploadBytes = 512 << 20
	// maxImportUncompressed caps the total decompressed bytes we read.
	maxImportUncompressed = int64(2) << 30
	// maxImportEntries caps the number of ZIP entries.
	maxImportEntries = 20000
	// maxImportJSONBytes caps each JSON document in the archive.
	maxImportJSONBytes = 64 << 20
	// maxImportImageFileBytes caps one image variant.
	maxImportImageFileBytes = 64 << 20
	// maxImportAvatarFileBytes caps one avatar variant.
	maxImportAvatarFileBytes = 8 << 20
	// importParseMemory is kept in memory per multipart upload; larger files
	// spill to system temp files which are removed after the request.
	importParseMemory = 16 << 20
	// maxImportReactionPerEmoji caps synthetic reaction rows per emoji.
	maxImportReactionPerEmoji = 2000
	// maxImportWarnings caps the warnings kept for the UI summary.
	maxImportWarnings = 20
	// maxImportCreatedNames caps the created-usernames list kept for the UI.
	maxImportCreatedNames = 30
)

var (
	errImportInvalid  = errors.New("invalid import archive")
	errImportTooLarge = errors.New("import archive too large")
)

// ImportSummary is the one-time result shown on /admin/export after an import.
type ImportSummary struct {
	UsersMatched      int
	UsersCreated      int
	CreatedUsers      []string
	CreatedTruncated  bool
	TitlesCreated     int
	BadgesCreated     int
	GrantsAdded       int
	NotesImported     int
	NotesSkipped      int
	ImagesImported    int
	ImagesSkipped     int
	ReactionsImported int
	AvatarsImported   int
	IgnoredEntries    int
	Warnings          []string
}

type importArchive struct {
	manifest     exportManifest
	notes        []exportNote
	users        []exportUser
	titles       []exportTitle
	badges       []exportBadge
	manifestFile *zip.File
	notesFile    *zip.File
	usersFile    *zip.File
	titlesFile   *zip.File
	badgesFile   *zip.File
	// baseKey -> variant file name -> entry
	imageFiles  map[string]map[string]*zip.File
	avatarFiles map[string]map[string]*zip.File
	ignored     int
}

type importParseStats struct {
	notesSkipped  int
	imagesSkipped int
	warnings      []string
}

func (s *importParseStats) warn(format string, args ...any) {
	if len(s.warnings) >= maxImportWarnings {
		return
	}
	s.warnings = append(s.warnings, fmt.Sprintf(format, args...))
}

func (a *App) putImportSummary(ownerID int64, s ImportSummary) {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	if a.importSummaries == nil {
		a.importSummaries = map[int64]ImportSummary{}
	}
	a.importSummaries[ownerID] = s
}

func (a *App) popImportSummary(ownerID int64) (ImportSummary, bool) {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	if a.importSummaries == nil {
		return ImportSummary{}, false
	}
	s, ok := a.importSummaries[ownerID]
	if ok {
		delete(a.importSummaries, ownerID)
	}
	return s, ok
}

// handleAdminImportPost restores an export ZIP uploaded from /admin/export.
// Owner-only (mwOwner), CSRF protected, multipart field name "file".
func (a *App) handleAdminImportPost(w http.ResponseWriter, r *http.Request) {
	redirect := func(code string) {
		http.Redirect(w, r, "/admin/export?ok="+code, http.StatusSeeOther)
	}
	owner := userFromCtx(r)
	if owner == nil || !owner.IsOwner() {
		a.renderError(w, r, http.StatusForbidden)
		return
	}
	if a.DB() == nil {
		redirect("import_failed")
		return
	}
	// The global CSRF middleware may already have parsed the multipart body
	// for owner requests to this path (to read the hidden _csrf field).
	if r.MultipartForm == nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxImportUploadBytes)
		if err := r.ParseMultipartForm(importParseMemory); err != nil {
			if isHTTPTooLarge(err) {
				redirect("import_too_large")
			} else {
				redirect("import_invalid")
			}
			return
		}
	}
	defer r.MultipartForm.RemoveAll()

	file, hdr, err := r.FormFile("file")
	if err != nil {
		redirect("import_missing")
		return
	}
	defer file.Close()
	if hdr.Size > maxImportUploadBytes {
		redirect("import_too_large")
		return
	}

	tmp, err := os.CreateTemp("", "jotty-import-*.zip")
	if err != nil {
		redirect("import_failed")
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	n, cerr := io.Copy(tmp, io.LimitReader(file, maxImportUploadBytes+1))
	if closeErr := tmp.Close(); cerr == nil {
		cerr = closeErr
	}
	if cerr != nil {
		if isHTTPTooLarge(cerr) {
			redirect("import_too_large")
		} else {
			redirect("import_invalid")
		}
		return
	}
	if n == 0 {
		redirect("import_invalid")
		return
	}
	if n > maxImportUploadBytes {
		redirect("import_too_large")
		return
	}

	summary, ierr := a.importExportZip(r.Context(), tmpName, owner)
	if ierr != nil {
		switch {
		case errors.Is(ierr, errImportTooLarge):
			redirect("import_too_large")
		case errors.Is(ierr, errImportInvalid):
			redirect("import_invalid")
		default:
			redirect("import_failed")
		}
		return
	}
	a.putImportSummary(owner.ID, summary)
	detail := fmt.Sprintf("导入全站数据 ZIP：恢复 %d 条笔记、%d 位成员（新建 %d）、%d 张图片、%d 个头像、%d 个头衔、%d 个徽标，跳过 %d 条重复笔记",
		summary.NotesImported, summary.UsersMatched+summary.UsersCreated, summary.UsersCreated,
		summary.ImagesImported, summary.AvatarsImported, summary.TitlesCreated, summary.BadgesCreated, summary.NotesSkipped)
	a.adminLog(r, "export.import", detail)
	redirect("imported")
}

func isHTTPTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return true
	}
	return strings.Contains(err.Error(), "request body too large")
}

// importExportZip parses, validates and applies one export ZIP.
func (a *App) importExportZip(ctx context.Context, zipPath string, owner *store.User) (ImportSummary, error) {
	var summary ImportSummary
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return summary, fmt.Errorf("%w: not a zip archive", errImportInvalid)
	}
	defer zr.Close()
	if len(zr.File) == 0 || len(zr.File) > maxImportEntries {
		if len(zr.File) > maxImportEntries {
			return summary, fmt.Errorf("%w: too many entries", errImportInvalid)
		}
		return summary, fmt.Errorf("%w: empty archive", errImportInvalid)
	}

	ar := &importArchive{
		imageFiles:  map[string]map[string]*zip.File{},
		avatarFiles: map[string]map[string]*zip.File{},
	}
	seen := map[string]bool{}
	var declared uint64
	for _, f := range zr.File {
		name := f.Name
		if err := validateZipEntryName(name); err != nil {
			return summary, fmt.Errorf("%w: %v", errImportInvalid, err)
		}
		if strings.HasSuffix(name, "/") {
			continue // directory entry
		}
		if seen[name] {
			return summary, fmt.Errorf("%w: duplicate entry", errImportInvalid)
		}
		seen[name] = true
		if f.UncompressedSize64 > uint64(maxImportUncompressed) {
			return summary, errImportTooLarge
		}
		declared += f.UncompressedSize64
		if declared > uint64(maxImportUncompressed) {
			return summary, errImportTooLarge
		}
		switch {
		case name == "manifest.json":
			ar.manifestFile = f
		case name == "notes.json":
			ar.notesFile = f
		case name == "users_public.json":
			ar.usersFile = f
		case name == "titles.json":
			ar.titlesFile = f
		case name == "badges.json":
			ar.badgesFile = f
		case strings.HasPrefix(name, "images/"):
			parts := strings.Split(name, "/")
			if len(parts) != 3 {
				ar.ignored++
				continue
			}
			key, variant := parts[1], parts[2]
			if !media.ValidateKey(key) || !media.SafeName(variant) {
				return summary, fmt.Errorf("%w: invalid image entry", errImportInvalid)
			}
			if !isImportImageVariant(variant) {
				ar.ignored++
				continue
			}
			if ar.imageFiles[key] == nil {
				ar.imageFiles[key] = map[string]*zip.File{}
			}
			ar.imageFiles[key][variant] = f
		case strings.HasPrefix(name, "avatars/"):
			parts := strings.Split(name, "/")
			if len(parts) != 3 {
				ar.ignored++
				continue
			}
			key, variant := parts[1], parts[2]
			if !media.ValidateKey(key) || !media.SafeName(variant) {
				return summary, fmt.Errorf("%w: invalid avatar entry", errImportInvalid)
			}
			if variant != "thumb.webp" && variant != "medium.webp" {
				ar.ignored++
				continue
			}
			if ar.avatarFiles[key] == nil {
				ar.avatarFiles[key] = map[string]*zip.File{}
			}
			ar.avatarFiles[key][variant] = f
		default:
			ar.ignored++
		}
	}

	if ar.manifestFile == nil {
		return summary, fmt.Errorf("%w: manifest.json missing", errImportInvalid)
	}
	if err := decodeZipJSON(ar.manifestFile, &ar.manifest); err != nil {
		return summary, fmt.Errorf("%w: manifest.json: %v", errImportInvalid, err)
	}
	format := strings.TrimSpace(ar.manifest.Format)
	if format != exportFormatV2 {
		return summary, fmt.Errorf("%w: unsupported format %q (want %s)", errImportInvalid, format, exportFormatV2)
	}
	if ar.notesFile == nil || ar.usersFile == nil {
		return summary, fmt.Errorf("%w: notes.json or users_public.json missing", errImportInvalid)
	}
	if err := decodeZipJSON(ar.notesFile, &ar.notes); err != nil {
		return summary, fmt.Errorf("%w: notes.json: %v", errImportInvalid, err)
	}
	if err := decodeZipJSON(ar.usersFile, &ar.users); err != nil {
		return summary, fmt.Errorf("%w: users_public.json: %v", errImportInvalid, err)
	}
	if ar.titlesFile != nil {
		if err := decodeZipJSON(ar.titlesFile, &ar.titles); err != nil {
			return summary, fmt.Errorf("%w: titles.json: %v", errImportInvalid, err)
		}
	}
	if ar.badgesFile != nil {
		if err := decodeZipJSON(ar.badgesFile, &ar.badges); err != nil {
			return summary, fmt.Errorf("%w: badges.json: %v", errImportInvalid, err)
		}
	}

	plan, ps, err := a.buildImportPlan(ar, time.Now().UTC())
	if err != nil {
		return summary, err
	}

	dataDir := a.DataDir()
	type copiedImage struct{ subdir, key string }
	var copiedImages []copiedImage
	var copiedAvatars []string
	var totalCopied int64
	cleanup := func() {
		for _, im := range copiedImages {
			_ = media.RemoveDir(dataDir, im.subdir, im.key)
		}
		for _, key := range copiedAvatars {
			_ = media.RemoveDir(dataDir, "avatars", key)
		}
	}

	// dirExists reports whether a key directory is already present so rollback
	// never deletes files that predate this import.
	dirExists := func(subdir, key string) bool {
		_, statErr := os.Stat(media.Dir(dataDir, subdir, key))
		return statErr == nil
	}

	hooks := store.ImportHooks{
		CopyImage: func(scope, baseKey, mime string) (int64, int64, int64, error) {
			variants, ok := importImageVariants(mime)
			if !ok {
				return 0, 0, 0, fmt.Errorf("%w: unsupported image type", errImportInvalid)
			}
			files := ar.imageFiles[baseKey]
			if files == nil {
				return 0, 0, 0, fmt.Errorf("%w: image files missing", errImportInvalid)
			}
			subdir := "uploads"
			if scope == "private" {
				subdir = "private_uploads"
			}
			existed := dirExists(subdir, baseKey)
			out := make(map[string][]byte, len(variants))
			var full, medium, thumb int64
			for _, v := range variants {
				zf := files[v]
				if zf == nil {
					return 0, 0, 0, fmt.Errorf("%w: image variant missing", errImportInvalid)
				}
				data, rerr := readZipEntry(zf, maxImportImageFileBytes)
				if rerr != nil {
					return 0, 0, 0, rerr
				}
				totalCopied += int64(len(data))
				if totalCopied > maxImportUncompressed {
					return 0, 0, 0, errImportTooLarge
				}
				out[v] = data
				switch v {
				case "full.webp", "full.gif":
					full = int64(len(data))
				case "medium.webp":
					medium = int64(len(data))
				case "thumb.webp":
					thumb = int64(len(data))
				}
			}
			if _, werr := media.WriteFiles(dataDir, subdir, baseKey, out); werr != nil {
				return 0, 0, 0, werr
			}
			if !existed {
				copiedImages = append(copiedImages, copiedImage{subdir: subdir, key: baseKey})
			}
			return full, medium, thumb, nil
		},
		CopyAvatar: func(avatarKey string) error {
			files := ar.avatarFiles[avatarKey]
			if files == nil || files["thumb.webp"] == nil || files["medium.webp"] == nil {
				return fmt.Errorf("%w: avatar files missing", errImportInvalid)
			}
			existed := dirExists("avatars", avatarKey)
			out := make(map[string][]byte, 2)
			for _, v := range []string{"thumb.webp", "medium.webp"} {
				data, rerr := readZipEntry(files[v], maxImportAvatarFileBytes)
				if rerr != nil {
					return rerr
				}
				totalCopied += int64(len(data))
				if totalCopied > maxImportUncompressed {
					return errImportTooLarge
				}
				out[v] = data
			}
			if _, werr := media.WriteFiles(dataDir, "avatars", avatarKey, out); werr != nil {
				return werr
			}
			if !existed {
				copiedAvatars = append(copiedAvatars, avatarKey)
			}
			return nil
		},
	}

	res, aerr := store.ApplyImport(ctx, a.DB(), owner.ID, plan, hooks)
	if aerr != nil {
		cleanup()
		if errors.Is(aerr, errImportInvalid) || errors.Is(aerr, errImportTooLarge) {
			return summary, aerr
		}
		return summary, aerr
	}

	summary = ImportSummary{
		UsersMatched:      res.UsersMatched,
		UsersCreated:      len(res.UsersCreated),
		CreatedTruncated:  len(res.UsersCreated) > maxImportCreatedNames,
		TitlesCreated:     res.TitlesCreated,
		BadgesCreated:     res.BadgesCreated,
		GrantsAdded:       res.GrantsAdded,
		NotesImported:     res.NotesImported,
		NotesSkipped:      res.NotesSkipped + ps.notesSkipped,
		ImagesImported:    res.ImagesImported,
		ImagesSkipped:     res.ImagesSkipped + ps.imagesSkipped,
		ReactionsImported: res.ReactionsImported,
		AvatarsImported:   res.AvatarsImported,
		IgnoredEntries:    ar.ignored,
	}
	if len(res.UsersCreated) > maxImportCreatedNames {
		summary.CreatedUsers = append(summary.CreatedUsers, res.UsersCreated[:maxImportCreatedNames]...)
	} else {
		summary.CreatedUsers = res.UsersCreated
	}
	warnings := append([]string{}, ps.warnings...)
	for _, w := range res.Warnings {
		if len(warnings) >= maxImportWarnings {
			break
		}
		warnings = append(warnings, w)
	}
	summary.Warnings = warnings
	return summary, nil
}

func validateZipEntryName(name string) error {
	if name == "" || len(name) > 512 {
		return errors.New("empty or overlong entry name")
	}
	if strings.ContainsAny(name, "\\\x00:") {
		return errors.New("unsafe entry name")
	}
	if strings.HasPrefix(name, "/") {
		return errors.New("absolute entry name")
	}
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" {
		return errors.New("invalid entry name")
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errors.New("path traversal entry")
		}
	}
	return nil
}

func readZipEntry(zf *zip.File, limit int64) ([]byte, error) {
	if zf.UncompressedSize64 > uint64(limit) {
		return nil, errImportTooLarge
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: corrupt entry", errImportInvalid)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: corrupt entry", errImportInvalid)
	}
	if int64(len(data)) > limit {
		return nil, errImportTooLarge
	}
	return data, nil
}

func decodeZipJSON(zf *zip.File, dst any) error {
	data, err := readZipEntry(zf, maxImportJSONBytes)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func isImportImageVariant(name string) bool {
	switch name {
	case "thumb.webp", "medium.webp", "full.webp", "full.gif":
		return true
	}
	return false
}

// importImageVariants mirrors imageVariantNames for untrusted input: only the
// four known image MIME types are accepted.
func importImageVariants(mime string) ([]string, bool) {
	switch mime {
	case "image/gif":
		return []string{"thumb.webp", "full.gif"}, true
	case "image/webp", "image/png", "image/jpeg":
		return []string{"thumb.webp", "medium.webp", "full.webp"}, true
	}
	return nil, false
}

func validImportAvatarKey(key string, files map[string]*zip.File) bool {
	if !media.ValidateKey(key) || files == nil {
		return false
	}
	return files["thumb.webp"] != nil && files["medium.webp"] != nil
}

// buildImportPlan converts parsed archive JSON into a validated store plan,
// applying the same input rules as the interactive write paths (username,
// display name, title names, colors, icons, tags, visibility, content length,
// timestamps, reaction whitelist, image variants).
func (a *App) buildImportPlan(ar *importArchive, now time.Time) (*store.ImportPlan, importParseStats, error) {
	ps := importParseStats{}
	plan := &store.ImportPlan{}

	// Random one-way hash for newly created members; the plaintext is discarded
	// and must_change_password=1 forces a reset before they can log in.
	tmpPw, err := auth.GeneratePassword(32)
	if err != nil {
		return nil, ps, err
	}
	hash, err := auth.HashPassword(tmpPw)
	if err != nil {
		return nil, ps, err
	}
	plan.PasswordHash = hash

	// --- title / badge catalogs (explicit titles.json / badges.json) ---
	titleSeen := map[string]string{} // lower key -> canonical name
	badgeSeen := map[string]string{}
	addTitle := func(name, color, icon string) string {
		clean, verr := auth.ValidateTitleName(name)
		if verr != nil {
			ps.warn("忽略无效头衔名称「%s」", strings.TrimSpace(name))
			return ""
		}
		key := strings.ToLower(clean)
		if existing, ok := titleSeen[key]; ok {
			return existing
		}
		titleSeen[key] = clean
		c := strings.TrimSpace(color)
		if !ValidTitleColor(c) {
			c = "auto"
		}
		ic := strings.TrimSpace(icon)
		if !ValidBadgeIcon(ic) {
			ic = ""
		}
		plan.Titles = append(plan.Titles, store.ImportCatalog{Name: clean, Color: c, Icon: ic})
		return clean
	}
	addBadge := func(name, color, icon string, system bool) string {
		clean, verr := auth.ValidateTitleName(name)
		if verr != nil {
			ps.warn("忽略无效徽标名称「%s」", strings.TrimSpace(name))
			return ""
		}
		// v0.27.0: the built-in「站长」badge is a system badge. The target site
		// already owns it (imports map the archive name to the local row), so
		// it is flagged as System and never created as a regular library row.
		if system || strings.EqualFold(clean, store.SystemBadgeName) {
			clean = store.SystemBadgeName
			key := strings.ToLower(clean)
			if existing, ok := badgeSeen[key]; ok {
				return existing
			}
			badgeSeen[key] = clean
			plan.Badges = append(plan.Badges, store.ImportCatalog{Name: clean, Color: store.SystemBadgeColor, Icon: store.SystemBadgeIcon, System: true})
			return clean
		}
		key := strings.ToLower(clean)
		if existing, ok := badgeSeen[key]; ok {
			return existing
		}
		badgeSeen[key] = clean
		c := strings.TrimSpace(color)
		if !ValidTitleColor(c) {
			c = "auto"
		}
		ic := strings.TrimSpace(icon)
		if !ValidBadgeIcon(ic) {
			ic = ""
		}
		plan.Badges = append(plan.Badges, store.ImportCatalog{Name: clean, Color: c, Icon: ic})
		return clean
	}
	for _, t := range ar.titles {
		addTitle(t.Name, t.Color, t.Icon)
	}
	for _, b := range ar.badges {
		addBadge(b.Name, b.Color, b.Icon, b.System)
	}

	// --- users ---
	userNames := map[string]string{} // lower key -> canonical username
	for _, eu := range ar.users {
		username, uerr := auth.ValidateUsername(eu.Username)
		if uerr != nil {
			ps.warn("忽略无效用户名「%s」", strings.TrimSpace(eu.Username))
			continue
		}
		key := strings.ToLower(username)
		if _, dup := userNames[key]; dup {
			ps.warn("导出包中用户名 @%s 重复，已忽略后一条", username)
			continue
		}
		userNames[key] = username
		display := username
		if dn, derr := auth.ValidateDisplayName(auth.NormalizeDisplayName(eu.DisplayName)); derr == nil {
			display = dn
		}
		avatarKey := ""
		if eu.AvatarKey != "" {
			if validImportAvatarKey(eu.AvatarKey, ar.avatarFiles[eu.AvatarKey]) {
				avatarKey = eu.AvatarKey
			} else {
				ps.warn("成员 @%s 的头像文件缺失或不完整，已跳过头像恢复", username)
			}
		}
		iu := store.ImportUser{
			Username:    username,
			DisplayName: display,
			Status:      "active",
			CreatedAt:   normalizeImportTime(eu.CreatedAt),
			AvatarKey:   avatarKey,
		}
		if eu.Status == "disabled" {
			iu.Status = "disabled"
		}
		seenT := map[string]bool{}
		addGrantedTitle := func(t *exportTitle) {
			if t == nil {
				return
			}
			name := addTitle(t.Name, t.Color, t.Icon)
			if name == "" {
				return
			}
			k := strings.ToLower(name)
			if !seenT[k] {
				seenT[k] = true
				iu.GrantedTitles = append(iu.GrantedTitles, name)
			}
		}
		for i := range eu.GrantedTitles {
			addGrantedTitle(&eu.GrantedTitles[i])
		}
		addGrantedTitle(eu.CurrentTitle)
		if eu.CurrentTitle != nil {
			if n, verr := auth.ValidateTitleName(eu.CurrentTitle.Name); verr == nil {
				iu.WornTitle = titleSeen[strings.ToLower(n)]
			}
		}
		seenB := map[string]bool{}
		addGrantedBadge := func(b *exportBadge) {
			if b == nil {
				return
			}
			name := addBadge(b.Name, b.Color, b.Icon, b.System)
			if name == "" {
				return
			}
			k := strings.ToLower(name)
			if !seenB[k] {
				seenB[k] = true
				iu.GrantedBadges = append(iu.GrantedBadges, name)
			}
		}
		for i := range eu.GrantedBadges {
			addGrantedBadge(&eu.GrantedBadges[i])
		}
		addGrantedBadge(eu.CurrentBadge)
		if eu.CurrentBadge != nil {
			if n, verr := auth.ValidateTitleName(eu.CurrentBadge.Name); verr == nil {
				iu.WornBadge = badgeSeen[strings.ToLower(n)]
			}
		}
		plan.Users = append(plan.Users, iu)
	}

	// --- notes ---
	nowStr := db.FormatTime(now)
	for idx, en := range ar.notes {
		authorKey := strings.ToLower(strings.TrimSpace(en.Author.Username))
		author, ok := userNames[authorKey]
		if !ok {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记的作者 @%s 不在导出包成员中，已跳过", idx+1, strings.TrimSpace(en.Author.Username))
			continue
		}
		content := strings.TrimSpace(en.Content)
		if content == "" {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记内容为空，已跳过", idx+1)
			continue
		}
		if len([]rune(content)) > 10000 {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记超过 10000 个字符，已跳过", idx+1)
			continue
		}
		visibility := strings.TrimSpace(en.Visibility)
		if visibility == "" {
			visibility = "public"
		}
		if visibility != "public" && visibility != "login" && visibility != "private" {
			ps.notesSkipped++
			ps.warn("第 %d 条笔记的可见范围无效，已跳过", idx+1)
			continue
		}
		created := normalizeImportTime(en.CreatedAt)
		if created == "" {
			created = nowStr
		}
		updated := normalizeImportTime(en.UpdatedAt)
		if updated == "" || updated < created {
			updated = created
		}
		normTags, _ := markdown.NormalizeTags(en.Tags)
		in := store.ImportNote{
			Author:     author,
			Content:    content,
			Visibility: visibility,
			Tags:       normTags,
			Pinned:     en.Pinned,
			CreatedAt:  created,
			UpdatedAt:  updated,
		}
		for _, rx := range en.Reactions {
			emoji := strings.TrimSpace(rx.Emoji)
			if emoji == "" || !allowedEmoji(emoji) || rx.Count <= 0 {
				continue
			}
			count := rx.Count
			if count > maxImportReactionPerEmoji {
				count = maxImportReactionPerEmoji
			}
			in.Reactions = append(in.Reactions, store.ImportReaction{Emoji: emoji, Count: count})
		}
		for _, im := range en.Images {
			key := strings.TrimSpace(im.BaseKey)
			mime := strings.TrimSpace(im.Mime)
			variants, ok := importImageVariants(mime)
			if !ok || !media.ValidateKey(key) {
				ps.imagesSkipped++
				ps.warn("第 %d 条笔记包含无效图片记录，已跳过该图片", idx+1)
				continue
			}
			files := ar.imageFiles[key]
			complete := files != nil
			if complete {
				for _, v := range variants {
					if files[v] == nil {
						complete = false
						break
					}
				}
			}
			if !complete {
				ps.imagesSkipped++
				ps.warn("第 %d 条笔记的图片文件不完整，已跳过该图片", idx+1)
				continue
			}
			if len(in.Images) >= 4 {
				ps.imagesSkipped++
				ps.warn("第 %d 条笔记的图片超过 4 张上限，已跳过多余图片", idx+1)
				continue
			}
			w, h := im.Width, im.Height
			if w < 0 {
				w = 0
			}
			if h < 0 {
				h = 0
			}
			if w > 100000 {
				w = 100000
			}
			if h > 100000 {
				h = 100000
			}
			in.Images = append(in.Images, store.ImportImage{BaseKey: key, Mime: mime, Width: w, Height: h})
		}
		plan.Notes = append(plan.Notes, in)
	}
	return plan, ps, nil
}

// normalizeImportTime accepts RFC3339 timestamps (the export writes UTC with
// second precision) and returns the canonical DB format, or "" when invalid.
func normalizeImportTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return db.FormatTime(t)
}
