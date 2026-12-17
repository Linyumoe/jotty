// Package config manages Jotty's data/config.json (0600) and related helpers.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// DefaultListen is the manual-mode default listening address.
	DefaultListen = "127.0.0.1:8080"
	// DefaultTimezone is used for display grouping and heatmaps.
	DefaultTimezone = "Asia/Shanghai"
)

// ErrNotExist is returned by Load when data/config.json does not exist.
var ErrNotExist = errors.New("config not found")

// Config mirrors data/config.json. Field order is stable for readability.
type Config struct {
	AppEnv         string   `json:"app_env"`
	AppURL         string   `json:"app_url"`
	ListenAddr     string   `json:"listen_addr"`
	SessionSecret  string   `json:"session_secret"`
	RecoveryToken  string   `json:"recovery_token"`
	TrustedProxies []string `json:"trusted_proxies"`
	Timezone       string   `json:"timezone"`
}

// Path returns the config file path for a data directory.
func Path(dataDir string) string { return filepath.Join(dataDir, "config.json") }

// New builds a fresh production config with a random session secret (96 hex chars).
func New(listen, appURL string) (*Config, error) {
	secret, err := RandomHex(48)
	if err != nil {
		return nil, err
	}
	c := &Config{
		AppEnv:         "production",
		AppURL:         strings.TrimRight(strings.TrimSpace(appURL), "/"),
		ListenAddr:     strings.TrimSpace(listen),
		SessionSecret:  secret,
		RecoveryToken:  "",
		TrustedProxies: []string{"127.0.0.1", "::1"},
		Timezone:       DefaultTimezone,
	}
	if c.ListenAddr == "" {
		c.ListenAddr = DefaultListen
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// Validate checks every field that the rest of the app relies on.
func (c *Config) Validate() error {
	if c.AppEnv == "" {
		c.AppEnv = "production"
	}
	if c.Timezone == "" {
		c.Timezone = DefaultTimezone
	}
	if _, err := url.ParseRequestURI(c.AppURL); err != nil || !(strings.HasPrefix(c.AppURL, "http://") || strings.HasPrefix(c.AppURL, "https://")) {
		return fmt.Errorf("站点地址必须是 http:// 或 https:// 开头的完整地址")
	}
	if err := ValidateListen(c.ListenAddr); err != nil {
		return err
	}
	if len(c.SessionSecret) < 64 || !isHex(c.SessionSecret) {
		return fmt.Errorf("session_secret 必须是至少 64 位十六进制字符串")
	}
	if c.TrustedProxies == nil {
		c.TrustedProxies = []string{"127.0.0.1", "::1"}
	}
	return nil
}

func isHex(s string) bool {
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return len(s) > 0
}

// Load reads data/config.json.
func Load(dataDir string) (*Config, error) {
	b, err := os.ReadFile(Path(dataDir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotExist
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("解析 config.json 失败: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("config.json 无效: %w", err)
	}
	return &c, nil
}

// Save writes config.json atomically with mode 0600 (directory 0700).
func Save(dataDir string, c *Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(dataDir, 0o700)
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return WriteFileAtomic(Path(dataDir), b, 0o600)
}

// WriteFileAtomic writes data to a temporary file in the same directory, fsyncs it,
// then renames it over path with the requested permissions.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// RandomHex returns n random bytes hex-encoded (2n characters).
func RandomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidateAppURL validates and normalizes a site URL (no trailing slash, no path).
func ValidateAppURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("请填写站点地址")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("站点地址格式不正确，例如 http://www.example.com")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("站点地址必须以 http:// 或 https:// 开头")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("站点地址不能带查询参数或片段")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

// ValidateListen validates a "host:port" listen address.
func ValidateListen(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return errors.New("监听地址不能为空")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return errors.New("监听地址格式应为 主机:端口，例如 127.0.0.1:8080")
	}
	if host != "" && net.ParseIP(host) == nil && host != "localhost" {
		return errors.New("监听地址的主机部分必须是 IP 或 localhost")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("端口必须是 1–65535 之间的整数")
	}
	return nil
}

// SplitListen returns host and port of a validated listen address.
func SplitListen(addr string) (string, int, error) {
	if err := ValidateListen(addr); err != nil {
		return "", 0, err
	}
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portStr)
	return host, port, nil
}
