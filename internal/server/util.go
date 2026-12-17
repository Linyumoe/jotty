package server

import (
	"os"
	"path/filepath"
)

func absPath(p string) (string, error) {
	return filepath.Abs(p)
}

func ensureDir0700(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(dir, 0o700)
	return nil
}

func randomHexOrEmpty(n int) string {
	// kept for small non-security identifiers; security tokens live in internal/auth
	return ""
}
