package server

import (
	"archive/zip"
	"fmt"
	"os"

	"github.com/Linyumoe/jotty/internal/media"
	"github.com/Linyumoe/jotty/internal/store"
)

// copiedImportImage records one directory written during an import.
type copiedImportImage struct{ subdir, key string }

// importCopyTracker records files written to disk during one import so a
// failed store.ApplyImport can remove only the directories it created.
type importCopyTracker struct {
	dataDir string
	images  []copiedImportImage
	avatars []string
	total   int64
}

func (t *importCopyTracker) cleanup() {
	for _, im := range t.images {
		_ = media.RemoveDir(t.dataDir, im.subdir, im.key)
	}
	for _, key := range t.avatars {
		_ = media.RemoveDir(t.dataDir, "avatars", key)
	}
}

// dirExists reports whether a key directory is already present so rollback
// never deletes files that predate this import.
func (t *importCopyTracker) dirExists(subdir, key string) bool {
	_, err := os.Stat(media.Dir(t.dataDir, subdir, key))
	return err == nil
}

// readEntry reads one ZIP entry and accounts for it against the decompressed
// byte budget shared by all image and avatar copies.
func (t *importCopyTracker) readEntry(zf *zip.File, limit int64) ([]byte, error) {
	data, err := readZipEntry(zf, limit)
	if err != nil {
		return nil, err
	}
	t.total += int64(len(data))
	if t.total > maxImportUncompressed {
		return nil, errImportTooLarge
	}
	return data, nil
}

// newImportHooks returns the store import callbacks that copy image and avatar
// variants out of the archive onto disk.
func newImportHooks(ar *importArchive, t *importCopyTracker) store.ImportHooks {
	return store.ImportHooks{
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
			existed := t.dirExists(subdir, baseKey)
			out := make(map[string][]byte, len(variants))
			var full, medium, thumb int64
			for _, v := range variants {
				zf := files[v]
				if zf == nil {
					return 0, 0, 0, fmt.Errorf("%w: image variant missing", errImportInvalid)
				}
				data, rerr := t.readEntry(zf, maxImportImageFileBytes)
				if rerr != nil {
					return 0, 0, 0, rerr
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
			if _, werr := media.WriteFiles(t.dataDir, subdir, baseKey, out); werr != nil {
				return 0, 0, 0, werr
			}
			if !existed {
				t.images = append(t.images, copiedImportImage{subdir: subdir, key: baseKey})
			}
			return full, medium, thumb, nil
		},
		CopyAvatar: func(avatarKey string) error {
			files := ar.avatarFiles[avatarKey]
			if files == nil || files["thumb.webp"] == nil || files["medium.webp"] == nil {
				return fmt.Errorf("%w: avatar files missing", errImportInvalid)
			}
			existed := t.dirExists("avatars", avatarKey)
			out := make(map[string][]byte, 2)
			for _, v := range []string{"thumb.webp", "medium.webp"} {
				data, rerr := t.readEntry(files[v], maxImportAvatarFileBytes)
				if rerr != nil {
					return rerr
				}
				out[v] = data
			}
			if _, werr := media.WriteFiles(t.dataDir, "avatars", avatarKey, out); werr != nil {
				return werr
			}
			if !existed {
				t.avatars = append(t.avatars, avatarKey)
			}
			return nil
		},
	}
}
