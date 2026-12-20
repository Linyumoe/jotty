package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type updateFakeServer struct {
	srv       *httptest.Server
	tag       string
	assetName string
	asset     []byte
	checksums string
	hits      atomic.Int32
}

func newUpdateFakeServer(t *testing.T, tag string, asset []byte, checksumOverride string) *updateFakeServer {
	t.Helper()
	f := &updateFakeServer{
		tag:       tag,
		assetName: "jotty-" + runtime.GOOS + "-" + runtime.GOARCH,
		asset:     asset,
	}
	if checksumOverride != "" {
		f.checksums = checksumOverride + "  " + f.assetName + "\n"
	} else {
		sum := sha256.Sum256(asset)
		f.checksums = hex.EncodeToString(sum[:]) + "  " + f.assetName + "\n"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		type assetJSON struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		}
		assets := []assetJSON{
			{Name: "SHA256SUMS", BrowserDownloadURL: f.srv.URL + "/download/SHA256SUMS", Size: int64(len(f.checksums))},
			{Name: f.assetName, BrowserDownloadURL: f.srv.URL + "/download/" + f.assetName, Size: int64(len(f.asset))},
		}
		payload := map[string]any{
			"tag_name":     f.tag,
			"html_url":     f.srv.URL + "/release/" + f.tag,
			"body":         "Big release notes for " + f.tag,
			"published_at": "2026-12-21T00:00:00Z",
			"assets":       assets,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	})
	mux.HandleFunc("/download/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(f.checksums))
	})
	mux.HandleFunc("/download/"+f.assetName, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(f.asset)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func setupUpdateTest(t *testing.T, version, tag string, asset []byte, checksumOverride string) (*App, string, string, *updateFakeServer, chan string) {
	t.Helper()
	app, base, _ := aiTestApp(t)
	app.version = version
	fake := newUpdateFakeServer(t, tag, asset, checksumOverride)
	app.updater.APIBase = fake.srv.URL
	app.updater.HTTP = fake.srv.Client()
	target := filepath.Join(t.TempDir(), "jotty")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write target: %v", err)
	}
	app.updateExeOverride = target
	app.updateCanRestart = true
	restarted := make(chan string, 1)
	app.updateRestartFn = func(exe string) { restarted <- exe }
	app.updateDelay = 10 * time.Millisecond
	app.updateMu.Lock()
	app.updateCheckedAt = time.Time{}
	app.updateCache = nil
	app.updateCheckErr = ""
	app.updateMu.Unlock()
	return app, base, target, fake, restarted
}

func formSnippet(page, marker string) string {
	i := strings.Index(page, marker)
	if i < 0 {
		return ""
	}
	rest := page[i:]
	if j := strings.Index(rest, "</form>"); j >= 0 {
		return rest[:j]
	}
	if len(rest) > 800 {
		return rest[:800]
	}
	return rest
}
