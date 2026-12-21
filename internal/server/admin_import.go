package server

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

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
	defer func() { _ = r.MultipartForm.RemoveAll() }()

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
			return summary, fmt.Errorf("%w: %w", errImportInvalid, err)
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
		return summary, fmt.Errorf("%w: manifest.json: %w", errImportInvalid, err)
	}
	format := strings.TrimSpace(ar.manifest.Format)
	if format != exportFormatV2 {
		return summary, fmt.Errorf("%w: unsupported format %q (want %s)", errImportInvalid, format, exportFormatV2)
	}
	if ar.notesFile == nil || ar.usersFile == nil {
		return summary, fmt.Errorf("%w: notes.json or users_public.json missing", errImportInvalid)
	}
	if err := decodeZipJSON(ar.notesFile, &ar.notes); err != nil {
		return summary, fmt.Errorf("%w: notes.json: %w", errImportInvalid, err)
	}
	if err := decodeZipJSON(ar.usersFile, &ar.users); err != nil {
		return summary, fmt.Errorf("%w: users_public.json: %w", errImportInvalid, err)
	}
	if ar.titlesFile != nil {
		if err := decodeZipJSON(ar.titlesFile, &ar.titles); err != nil {
			return summary, fmt.Errorf("%w: titles.json: %w", errImportInvalid, err)
		}
	}
	if ar.badgesFile != nil {
		if err := decodeZipJSON(ar.badgesFile, &ar.badges); err != nil {
			return summary, fmt.Errorf("%w: badges.json: %w", errImportInvalid, err)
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
