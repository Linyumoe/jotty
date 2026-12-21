// Package web embeds templates and static assets into the single binary.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"path"
	"strings"
)

//go:embed templates/*.html templates/partials/*.html static sw.js
var files embed.FS

var assetHashes map[string]string

func init() {
	assetHashes = map[string]string{}
	sub, err := fs.Sub(files, "static")
	if err != nil {
		return
	}
	_ = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // unreadable or non-file entries are skipped
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return nil //nolint:nilerr // unreadable embedded file is skipped
		}
		sum := sha256.Sum256(b)
		assetHashes[p] = hex.EncodeToString(sum[:])[:10]
		return nil
	})
}

// Templates returns the embedded template filesystem rooted at templates/.
func Templates() fs.FS {
	sub, _ := fs.Sub(files, "templates")
	return sub
}

// Static returns the embedded static filesystem rooted at static/.
func Static() fs.FS {
	sub, _ := fs.Sub(files, "static")
	return sub
}

// Asset returns a hashed asset URL ("/assets/css/app.css?v=abcd123456").
func Asset(p string) string {
	p = strings.TrimPrefix(path.Clean("/"+p), "/")
	if h, ok := assetHashes[p]; ok {
		return "/assets/" + p + "?v=" + h
	}
	return "/assets/" + p
}

// ServiceWorker returns the embedded service worker script served at /sw.js
// (M5 PWA — root scope so it can cache /assets/* only).
func ServiceWorker() []byte {
	b, err := files.ReadFile("sw.js")
	if err != nil {
		return []byte("")
	}
	return b
}
