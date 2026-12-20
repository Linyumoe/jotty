// Package updater implements Jotty's in-app self-update flow: look up the
// latest GitHub Release, download the asset matching the running platform,
// verify its SHA256 against the release's SHA256SUMS, atomically replace the
// running executable (keeping the previous one as <exe>.bak), and re-exec on
// Unix. Windows builds compile but report the platform as unsupported.
package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultAPIBase is the GitHub Releases API root for the official repo.
	DefaultAPIBase = "https://api.github.com/repos/Linyumoe/jotty"

	maxMetadataBytes  = 1 << 20  // 1 MiB release JSON
	maxChecksumsBytes = 64 << 10 // 64 KiB SHA256SUMS
	// MaxAssetBytes caps the downloaded binary size. Release binaries are
	// ~20 MiB today; 96 MiB leaves room for growth without allowing a rogue
	// endpoint to fill the disk.
	MaxAssetBytes = 96 << 20
)

// ErrUnsupportedPlatform is returned when the process cannot re-exec itself.
var ErrUnsupportedPlatform = errors.New("当前平台不支持进程内自动重启")

// PermissionError means the service user may not create files in the
// executable's directory. Handlers surface an actionable hint for it.
type PermissionError struct {
	Dir string
	Err error
}

func (e *PermissionError) Error() string {
	return fmt.Sprintf("无法写入程序目录 %s：%v", e.Dir, e.Err)
}

// Unwrap exposes the underlying OS error.
func (e *PermissionError) Unwrap() error { return e.Err }

// Release is one published GitHub Release resolved for the current platform.
type Release struct {
	Version      string
	Notes        string
	PageURL      string
	PublishedAt  time.Time
	AssetName    string
	AssetURL     string
	AssetSize    int64
	ChecksumsURL string
}

// Client checks for and downloads releases. Call New to build a configured
// client; fields are exported so tests and API-compatible mirrors can
// override them.
type Client struct {
	APIBase string
	HTTP    *http.Client
	GOOS    string
	GOARCH  string
}

// New returns a client for the official repo, or the mirror given by the
// JOTTY_UPDATE_API_BASE environment variable (must behave like the GitHub
// releases API).
func New() *Client {
	base := strings.TrimSpace(os.Getenv("JOTTY_UPDATE_API_BASE"))
	if base == "" {
		base = DefaultAPIBase
	}
	return &Client{
		APIBase: strings.TrimRight(base, "/"),
		HTTP:    &http.Client{Timeout: 5 * time.Minute},
		GOOS:    runtime.GOOS,
		GOARCH:  runtime.GOARCH,
	}
}

func (c *Client) apiBase() string {
	if v := strings.TrimRight(strings.TrimSpace(c.APIBase), "/"); v != "" {
		return v
	}
	return DefaultAPIBase
}

func (c *Client) goos() string {
	if v := strings.TrimSpace(c.GOOS); v != "" {
		return v
	}
	return runtime.GOOS
}

func (c *Client) goarch() string {
	if v := strings.TrimSpace(c.GOARCH); v != "" {
		return v
	}
	return runtime.GOARCH
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

type releasePayload struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
	} `json:"assets"`
}

// Latest fetches the newest published release and picks the asset for the
// client's platform. It never includes draft or pre-release entries (GitHub's
// "latest" endpoint excludes them).
func (c *Client) Latest(ctx context.Context) (*Release, error) {
	url := c.apiBase() + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "jotty-updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接更新服务：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadataBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取更新信息失败：%w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("更新服务返回 HTTP %d", resp.StatusCode)
	}
	if len(body) > maxMetadataBytes {
		return nil, errors.New("更新服务返回的数据过大")
	}
	var payload releasePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析更新信息失败：%w", err)
	}
	if !IsReleaseVersion(payload.TagName) {
		return nil, fmt.Errorf("更新服务返回了无效的版本号 %q", payload.TagName)
	}
	assetName := "jotty-" + c.goos() + "-" + c.goarch()
	rel := &Release{
		Version:     payload.TagName,
		Notes:       payload.Body,
		PageURL:     payload.HTMLURL,
		PublishedAt: payload.PublishedAt,
		AssetName:   assetName,
	}
	for _, as := range payload.Assets {
		switch as.Name {
		case assetName:
			rel.AssetURL = as.BrowserDownloadURL
			rel.AssetSize = as.Size
		case "SHA256SUMS":
			rel.ChecksumsURL = as.BrowserDownloadURL
		}
	}
	if rel.AssetURL == "" {
		return nil, fmt.Errorf("最新版本 %s 未提供适配当前平台（%s）的安装包", payload.TagName, c.goos()+"/"+c.goarch())
	}
	if rel.ChecksumsURL == "" {
		return nil, fmt.Errorf("最新版本 %s 缺少 SHA256SUMS，无法校验", payload.TagName)
	}
	return rel, nil
}

func (c *Client) get(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "jotty-updater")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("返回的数据过大")
	}
	return data, nil
}

// LookupChecksum finds the SHA256 hex digest for assetName in the content of
// a SHA256SUMS file (sha256sum text format: "<hex>  <name>" or "<hex> *<name>").
func LookupChecksum(sums []byte, assetName string) (string, error) {
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if strings.TrimPrefix(fields[1], "*") != assetName {
			continue
		}
		h := strings.ToLower(fields[0])
		if len(h) != 64 {
			return "", fmt.Errorf("SHA256SUMS 中 %s 的校验值格式无效", assetName)
		}
		if _, err := hex.DecodeString(h); err != nil {
			return "", fmt.Errorf("SHA256SUMS 中 %s 的校验值格式无效", assetName)
		}
		return h, nil
	}
	return "", fmt.Errorf("SHA256SUMS 中缺少 %s 的校验值", assetName)
}

// DownloadAndReplace downloads rel's asset, verifies it against the release's
// SHA256SUMS and atomically swaps it into targetPath; the previous executable
// is kept at targetPath+".bak". On any error targetPath is left untouched and
// temporary files are removed.
func (c *Client) DownloadAndReplace(ctx context.Context, rel *Release, targetPath string) error {
	if rel == nil || rel.Version == "" || rel.AssetName == "" || rel.AssetURL == "" || rel.ChecksumsURL == "" {
		return errors.New("发布信息不完整，无法更新")
	}
	if !IsReleaseVersion(rel.Version) {
		return fmt.Errorf("无效的发布版本号：%s", rel.Version)
	}
	if rel.AssetSize > MaxAssetBytes {
		return fmt.Errorf("安装包过大（%d 字节），已拒绝下载", rel.AssetSize)
	}
	targetPath = filepath.Clean(targetPath)
	dir := filepath.Dir(targetPath)
	fi, err := os.Stat(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("找不到当前程序文件：%s", targetPath)
		}
		return fmt.Errorf("无法读取当前程序文件：%w", err)
	}
	if fi.IsDir() {
		return fmt.Errorf("程序路径是一个目录：%s", targetPath)
	}

	sums, err := c.get(ctx, rel.ChecksumsURL, maxChecksumsBytes)
	if err != nil {
		return fmt.Errorf("下载 SHA256SUMS 失败：%w", err)
	}
	expected, err := LookupChecksum(sums, rel.AssetName)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".jotty-update-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return &PermissionError{Dir: dir, Err: err}
		}
		return fmt.Errorf("无法在程序目录创建临时文件：%w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rel.AssetURL, nil)
	if err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	req.Header.Set("User-Agent", "jotty-updater")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("下载安装包失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("下载安装包失败：HTTP %d", resp.StatusCode)
	}
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(resp.Body, MaxAssetBytes+1))
	if err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("下载安装包失败：%w", err)
	}
	if written > MaxAssetBytes {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("安装包超过大小上限（%d MiB）", MaxAssetBytes>>20)
	}
	if rel.AssetSize > 0 && written != rel.AssetSize {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("安装包大小与发布信息不一致（%d != %d）", written, rel.AssetSize)
	}
	if got := hex.EncodeToString(hasher.Sum(nil)); !strings.EqualFold(got, expected) {
		_ = tmp.Close()
		cleanup()
		return errors.New("SHA256 校验失败，已中止更新")
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("写入临时文件失败：%w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("写入临时文件失败：%w", err)
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		cleanup()
		return fmt.Errorf("设置程序权限失败：%w", err)
	}
	if err := swapExecutable(targetPath, tmpName); err != nil {
		cleanup()
		return fmt.Errorf("替换程序文件失败：%w", err)
	}
	return nil
}

// swapExecutable moves targetPath to targetPath+".bak" and then moves tmpName
// into place. If the second rename fails, the backup is restored.
func swapExecutable(targetPath, tmpName string) error {
	bak := targetPath + ".bak"
	_ = os.Remove(bak) // Windows: Rename fails when the destination exists.
	hadOld := true
	if err := os.Rename(targetPath, bak); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			hadOld = false
		} else {
			return err
		}
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		if hadOld {
			_ = os.Rename(bak, targetPath)
		}
		return err
	}
	return nil
}

// IsReleaseVersion reports whether v is a release tag of the form vX.Y.Z.
func IsReleaseVersion(v string) bool {
	_, ok := parseVersion(v)
	return ok
}

// Newer reports whether latest is a newer release than current. Non-release
// versions (dev, ci-xxxx) never compare as older.
func Newer(current, latest string) bool {
	cur, ok1 := parseVersion(current)
	lat, ok2 := parseVersion(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if lat[i] != cur[i] {
			return lat[i] > cur[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimSpace(v)
	if len(v) < 2 || (v[0] != 'v' && v[0] != 'V') {
		return out, false
	}
	v = v[1:]
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		if p == "" {
			return out, false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return out, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 1_000_000 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
