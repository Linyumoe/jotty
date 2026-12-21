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

	ar, err := readImportArchive(zr.File)
	if err != nil {
		return summary, err
	}
	if err := decodeImportArchive(ar); err != nil {
		return summary, err
	}
	plan, ps, err := a.buildImportPlan(ar, time.Now().UTC())
	if err != nil {
		return summary, err
	}

	tracker := &importCopyTracker{dataDir: a.DataDir()}
	res, err := store.ApplyImport(ctx, a.DB(), owner.ID, plan, newImportHooks(ar, tracker))
	if err != nil {
		tracker.cleanup()
		return summary, err
	}
	return buildImportSummary(res, ps, ar.ignored), nil
}

// readImportArchive indexes ZIP entries, rejecting unsafe names, duplicates
// and archives whose declared uncompressed size exceeds the budget.
func readImportArchive(files []*zip.File) (*importArchive, error) {
	ar := &importArchive{
		imageFiles:  map[string]map[string]*zip.File{},
		avatarFiles: map[string]map[string]*zip.File{},
	}
	seen := map[string]bool{}
	var declared uint64
	for _, f := range files {
		name := f.Name
		if err := validateZipEntryName(name); err != nil {
			return nil, fmt.Errorf("%w: %w", errImportInvalid, err)
		}
		if strings.HasSuffix(name, "/") {
			continue // directory entry
		}
		if seen[name] {
			return nil, fmt.Errorf("%w: duplicate entry", errImportInvalid)
		}
		seen[name] = true
		if f.UncompressedSize64 > uint64(maxImportUncompressed) {
			return nil, errImportTooLarge
		}
		declared += f.UncompressedSize64
		if declared > uint64(maxImportUncompressed) {
			return nil, errImportTooLarge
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
			if err := ar.addMediaEntry(name, "image", f); err != nil {
				return nil, err
			}
		case strings.HasPrefix(name, "avatars/"):
			if err := ar.addMediaEntry(name, "avatar", f); err != nil {
				return nil, err
			}
		default:
			ar.ignored++
		}
	}
	return ar, nil
}

// addMediaEntry registers an images/<key>/<variant> or avatars/<key>/<variant>
// entry. Unknown or malformed variants are counted as ignored.
func (ar *importArchive) addMediaEntry(name, kind string, f *zip.File) error {
	parts := strings.Split(name, "/")
	if len(parts) != 3 {
		ar.ignored++
		return nil
	}
	key, variant := parts[1], parts[2]
	if !media.ValidateKey(key) || !media.SafeName(variant) {
		return fmt.Errorf("%w: invalid %s entry", errImportInvalid, kind)
	}
	target := ar.imageFiles
	allowed := isImportImageVariant(variant)
	if kind == "avatar" {
		target = ar.avatarFiles
		allowed = variant == "thumb.webp" || variant == "medium.webp"
	}
	if !allowed {
		ar.ignored++
		return nil
	}
	if target[key] == nil {
		target[key] = map[string]*zip.File{}
	}
	target[key][variant] = f
	return nil
}

// decodeImportArchive reads manifest.json and the data documents, enforcing
// the export format version.
func decodeImportArchive(ar *importArchive) error {
	if ar.manifestFile == nil {
		return fmt.Errorf("%w: manifest.json missing", errImportInvalid)
	}
	if err := decodeZipJSON(ar.manifestFile, &ar.manifest); err != nil {
		return fmt.Errorf("%w: manifest.json: %w", errImportInvalid, err)
	}
	format := strings.TrimSpace(ar.manifest.Format)
	if format != exportFormatV2 {
		return fmt.Errorf("%w: unsupported format %q (want %s)", errImportInvalid, format, exportFormatV2)
	}
	if ar.notesFile == nil || ar.usersFile == nil {
		return fmt.Errorf("%w: notes.json or users_public.json missing", errImportInvalid)
	}
	if err := decodeZipJSON(ar.notesFile, &ar.notes); err != nil {
		return fmt.Errorf("%w: notes.json: %w", errImportInvalid, err)
	}
	if err := decodeZipJSON(ar.usersFile, &ar.users); err != nil {
		return fmt.Errorf("%w: users_public.json: %w", errImportInvalid, err)
	}
	if ar.titlesFile != nil {
		if err := decodeZipJSON(ar.titlesFile, &ar.titles); err != nil {
			return fmt.Errorf("%w: titles.json: %w", errImportInvalid, err)
		}
	}
	if ar.badgesFile != nil {
		if err := decodeZipJSON(ar.badgesFile, &ar.badges); err != nil {
			return fmt.Errorf("%w: badges.json: %w", errImportInvalid, err)
		}
	}
	return nil
}

// buildImportSummary merges the store result with parse-time skips and
// warnings into the one-time UI summary.
func buildImportSummary(res store.ImportResult, ps importParseStats, ignored int) ImportSummary {
	summary := ImportSummary{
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
		IgnoredEntries:    ignored,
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
	return summary
}
