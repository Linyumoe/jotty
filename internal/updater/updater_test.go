package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionHelpers(t *testing.T) {
	valid := map[string]bool{
		"v0.29.1": true, "v1.2.3": true, "V2.0.0": true, "v0.29.1-rc1": true,
		"dev": false, "ci-abc1234": false, "0.29.1": false, "v1.2": false,
		"v1.2.x": false, "v1..3": false, "v+1.2.3": false, "": false, "v1.2.3.4": false,
	}
	for in, want := range valid {
		if got := IsReleaseVersion(in); got != want {
			t.Errorf("IsReleaseVersion(%q) = %v, want %v", in, got, want)
		}
	}
	cases := []struct {
		cur, latest string
		want        bool
	}{
		{"v0.29.1", "v0.30.0", true},
		{"v0.29.1", "v0.29.2", true},
		{"v0.29.9", "v0.30.0", true},
		{"v1.0.0", "v1.0.0", false},
		{"v0.30.0", "v0.29.1", false},
		{"v0.29.1", "v0.29.1-rc1", false},
		{"dev", "v0.30.0", false},
		{"ci-abc1234", "v0.30.0", false},
	}
	for _, tc := range cases {
		if got := Newer(tc.cur, tc.latest); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.cur, tc.latest, got, tc.want)
		}
	}
}

func TestLookupChecksum(t *testing.T) {
	h := strings.Repeat("a", 64)
	sums := []byte(strings.Repeat("b", 64) + "  other-file\n" + h + "  jotty-linux-amd64\n" + strings.Repeat("c", 64) + " *starred\n")
	got, err := LookupChecksum(sums, "jotty-linux-amd64")
	if err != nil || got != h {
		t.Fatalf("LookupChecksum = %q, %v", got, err)
	}
	got, err = LookupChecksum([]byte(strings.Repeat("d", 64)+" *starred\n"), "starred")
	if err != nil || got != strings.Repeat("d", 64) {
		t.Fatalf("LookupChecksum starred = %q, %v", got, err)
	}
	if _, err := LookupChecksum(sums, "missing"); err == nil || !strings.Contains(err.Error(), "缺少") {
		t.Fatalf("missing asset error = %v", err)
	}
	if _, err := LookupChecksum([]byte("nothex  other\n"), "other"); err == nil {
		t.Fatalf("bad digest should fail")
	}
}

type fakeReleaseServer struct {
	srv          *httptest.Server
	tag          string
	assetName    string
	asset        []byte
	checksums    string
	missingAsset bool
	latestStatus int
	hits         int
}

func newFakeReleaseServer(t *testing.T, tag string, asset []byte) *fakeReleaseServer {
	t.Helper()
	f := &fakeReleaseServer{
		tag:       tag,
		assetName: "jotty-" + runtime.GOOS + "-" + runtime.GOARCH,
		asset:     asset,
	}
	h := sha256.Sum256(asset)
	f.checksums = hex.EncodeToString(h[:]) + "  " + f.assetName + "\n"
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		f.hits++
		if f.latestStatus != 0 {
			w.WriteHeader(f.latestStatus)
			return
		}
		type assetJSON struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		}
		assets := []assetJSON{
			{Name: "SHA256SUMS", BrowserDownloadURL: f.srv.URL + "/download/SHA256SUMS", Size: int64(len(f.checksums))},
		}
		if !f.missingAsset {
			assets = append(assets, assetJSON{Name: f.assetName, BrowserDownloadURL: f.srv.URL + "/download/" + f.assetName, Size: int64(len(f.asset))})
		}
		payload := map[string]any{
			"tag_name":     f.tag,
			"html_url":     f.srv.URL + "/release",
			"body":         "Release notes",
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

func (f *fakeReleaseServer) client() *Client {
	return &Client{APIBase: f.srv.URL, HTTP: f.srv.Client(), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
}

func TestLatestPicksPlatformAsset(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.30.0", []byte("new-binary-data"))
	rel, err := fake.client().Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if rel.Version != "v0.30.0" || rel.AssetName != fake.assetName || rel.AssetSize != int64(len(fake.asset)) {
		t.Fatalf("unexpected release: %+v", rel)
	}
	if rel.ChecksumsURL == "" || rel.AssetURL == "" || rel.Notes != "Release notes" || rel.PublishedAt.IsZero() {
		t.Fatalf("release fields missing: %+v", rel)
	}
	if fake.hits != 1 {
		t.Fatalf("hits = %d", fake.hits)
	}

	fake.missingAsset = true
	if _, err := fake.client().Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "未提供适配当前平台") {
		t.Fatalf("missing platform asset error = %v", err)
	}
	fake.latestStatus = 404
	if _, err := fake.client().Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("HTTP error = %v", err)
	}
	fake.latestStatus = 0
	fake.tag = "nightly"
	if _, err := fake.client().Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "无效的版本号") {
		t.Fatalf("bad tag error = %v", err)
	}
}

func TestDownloadAndReplaceSuccess(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.30.0", []byte("new-binary-data"))
	c := fake.client()
	rel, err := c.Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "jotty")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := c.DownloadAndReplace(context.Background(), rel, target); err != nil {
		t.Fatalf("DownloadAndReplace: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "new-binary-data" {
		t.Fatalf("target content = %q, err=%v", got, err)
	}
	bak, err := os.ReadFile(target + ".bak")
	if err != nil || string(bak) != "old-binary" {
		t.Fatalf("backup content = %q, err=%v", bak, err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(target)
		if err != nil || fi.Mode().Perm()&0o111 == 0 {
			t.Fatalf("new binary is not executable: mode=%v err=%v", fi.Mode().Perm(), err)
		}
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".jotty-update-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
}

func TestDownloadChecksumMismatchLeavesTargetUntouched(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.30.0", []byte("new-binary-data"))
	c := fake.client()
	rel, err := c.Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	fake.checksums = strings.Repeat("0", 64) + "  " + fake.assetName + "\n"
	dir := t.TempDir()
	target := filepath.Join(dir, "jotty")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	err = c.DownloadAndReplace(context.Background(), rel, target)
	if err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatalf("expected checksum error, got %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "old-binary" {
		t.Fatalf("target changed after failed update: %q", got)
	}
	if _, err := os.Stat(target + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("backup should not exist after failure")
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".jotty-update-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
}

func TestDownloadRejectsInvalidInputs(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.30.0", []byte("new-binary-data"))
	c := fake.client()
	rel, err := c.Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "jotty")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := c.DownloadAndReplace(context.Background(), nil, target); err == nil {
		t.Fatal("nil release should fail")
	}
	tooBig := *rel
	tooBig.AssetSize = MaxAssetBytes + 1
	if err := c.DownloadAndReplace(context.Background(), &tooBig, target); err == nil || !strings.Contains(err.Error(), "过大") {
		t.Fatalf("oversized asset error = %v", err)
	}
	if err := c.DownloadAndReplace(context.Background(), rel, filepath.Join(dir, "missing")); err == nil || !strings.Contains(err.Error(), "找不到") {
		t.Fatalf("missing target error = %v", err)
	}
	fake.checksums = "deadbeef  " + fake.assetName + "\n"
	if err := c.DownloadAndReplace(context.Background(), rel, target); err == nil || !strings.Contains(err.Error(), "格式无效") {
		t.Fatalf("bad sum error = %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "old" {
		t.Fatalf("target changed: %q", got)
	}
}

func TestWindowsRestartIsUnsupported(t *testing.T) {
	if runtime.GOOS != "windows" {
		if !CanRestart() {
			t.Fatal("CanRestart should be true on non-Windows")
		}
		return
	}
	if CanRestart() {
		t.Fatal("CanRestart should be false on Windows")
	}
	if err := Restart("jotty.exe"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Restart error = %v", err)
	}
}
