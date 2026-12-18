package media

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Dir builds the on-disk directory for a media key. subDir is one of
// "uploads", "private_uploads" or "avatars"; keys are validated by callers.
func Dir(dataDir, subDir, key string) string {
	return filepath.Join(dataDir, subDir, key)
}

// WriteFiles atomically writes every variant into a fresh key directory. It
// returns the combined byte count actually written.
func WriteFiles(dataDir, subDir, key string, files map[string][]byte) (int64, error) {
	dir := Dir(dataDir, subDir, key)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	var total int64
	for name, data := range files {
		if !SafeName(name) {
			return 0, fmt.Errorf("invalid variant name %q", name)
		}
		tmp, err := os.CreateTemp(dir, ".part-*")
		if err != nil {
			return 0, err
		}
		_, err = tmp.Write(data)
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(tmp.Name())
			_ = os.RemoveAll(dir)
			return 0, err
		}
		if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
			_ = os.Remove(tmp.Name())
			_ = os.RemoveAll(dir)
			return 0, err
		}
		total += int64(len(data))
	}
	return total, nil
}

// Open returns a reader for one variant file plus its stat info.
func Open(dataDir, subDir, key, variant string) (*os.File, os.FileInfo, error) {
	path := filepath.Join(Dir(dataDir, subDir, key), VariantFile(variant))
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, nil, errors.New("media: path is a directory")
	}
	return f, info, nil
}

// RemoveDir deletes a whole key directory (used on delete/reset/replace).
func RemoveDir(dataDir, subDir, key string) error {
	if !ValidateKey(key) {
		return errors.New("media: invalid key")
	}
	return os.RemoveAll(Dir(dataDir, subDir, key))
}

// MoveDir moves a key directory between public and private storage. On
// failure the caller must roll back the DB change; MoveDir itself leaves the
// source in place when the rename fails.
func MoveDir(dataDir, from, to, key string) error {
	if !ValidateKey(key) {
		return errors.New("media: invalid key")
	}
	src := Dir(dataDir, from, key)
	dst := Dir(dataDir, to, key)
	if _, err := os.Stat(src); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	_ = os.RemoveAll(dst)
	return os.Rename(src, dst)
}

// CopyAll reads all regular files under root (used by export in M4). Exposed
// here so the backup/export paths share one file-walking implementation.
func CopyAll(root string, fn func(rel string, r io.Reader) error) error {
	return filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		return fn(filepath.ToSlash(rel), f)
	})
}
