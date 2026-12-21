package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Linyumoe/jotty/internal/updater"
)

const (
	updateCacheTTL        = 5 * time.Minute
	updateNotesRunes      = 1500
	updateCheckTimeout    = 15 * time.Second
	updateDownloadTimeout = 5 * time.Minute
)

// AdminUpdatePage is the /admin/update view model.
type AdminUpdatePage struct {
	PageBase
	Version       string
	IsRelease     bool
	PlatformOK    bool
	Supported     bool
	CanApply      bool
	HasUpdate     bool
	OSArch        string
	ExePath       string
	ExeDir        string
	Writable      bool
	WritableHint  string
	LatestVersion string
	LatestURL     string
	PublishedText string
	Notes         string
	CheckError    string
	UpdateError   string
	Restarting    bool
	TargetVersion string
}

func (a *App) updateExecutable() (string, error) {
	if p := strings.TrimSpace(a.updateExeOverride); p != "" {
		return filepath.Clean(p), nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe, nil
}

func dirWritable(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".jotty-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func (a *App) updateWritableHint(dir string) string {
	return fmt.Sprintf("服务用户对程序目录 %s 没有写权限，一键更新无法替换程序文件。若使用官方安装脚本，请用 SSH 执行一次：sudo chown root:jotty /opt/jotty && sudo chmod 775 /opt/jotty；之后即可在后台一键更新。", dir)
}

// latestRelease returns the cached latest-release lookup, refreshing it when
// force is set or the cache is older than updateCacheTTL. Errors are cached
// too so a failing API does not add a timeout to every admin page load.
func (a *App) latestRelease(ctx context.Context, force bool) (*updater.Release, string) {
	a.updateMu.Lock()
	if !force && !a.updateCheckedAt.IsZero() && time.Since(a.updateCheckedAt) < updateCacheTTL {
		rel, msg := a.updateCache, a.updateCheckErr
		a.updateMu.Unlock()
		return rel, msg
	}
	a.updateMu.Unlock()

	c, cancel := context.WithTimeout(ctx, updateCheckTimeout)
	rel, err := a.updater.Latest(c)
	cancel()

	a.updateMu.Lock()
	a.updateCheckedAt = time.Now()
	if err != nil {
		a.updateCache = nil
		a.updateCheckErr = err.Error()
		msg := a.updateCheckErr
		a.updateMu.Unlock()
		return nil, msg
	}
	a.updateCache = rel
	a.updateCheckErr = ""
	a.updateMu.Unlock()
	return rel, ""
}

func (a *App) buildAdminUpdate(r *http.Request, ok, updateErr string) *AdminUpdatePage {
	page := &AdminUpdatePage{
		PageBase:    a.newBase(r, "admin_update", "更新", "admin"),
		Version:     a.version,
		IsRelease:   updater.IsReleaseVersion(a.version),
		PlatformOK:  a.updateCanRestart,
		OSArch:      runtime.GOOS + "/" + runtime.GOARCH,
		UpdateError: updateErr,
	}
	page.AdminTab = "update"
	page.setFlash(ok)
	if exe, err := a.updateExecutable(); err == nil {
		page.ExePath = exe
		page.ExeDir = filepath.Dir(exe)
		page.Writable = dirWritable(page.ExeDir)
	}
	if page.IsRelease && page.ExeDir != "" && !page.Writable {
		page.WritableHint = a.updateWritableHint(page.ExeDir)
	}
	page.Supported = page.IsRelease && page.PlatformOK
	if !page.IsRelease {
		return page
	}
	rel, msg := a.latestRelease(r.Context(), false)
	if msg != "" {
		page.CheckError = msg
		return page
	}
	if rel == nil {
		return page
	}
	page.LatestVersion = rel.Version
	page.LatestURL = rel.PageURL
	if !rel.PublishedAt.IsZero() {
		page.PublishedText = rel.PublishedAt.In(a.loc).Format("2006-01-02 15:04")
	}
	page.HasUpdate = updater.Newer(a.version, rel.Version)
	if page.HasUpdate {
		page.Notes = truncateRunes(strings.TrimSpace(rel.Notes), updateNotesRunes)
	}
	page.CanApply = page.Supported && page.Writable && page.HasUpdate
	return page
}

func (a *App) handleAdminUpdate(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, "admin_update", http.StatusOK, a.buildAdminUpdate(r, r.URL.Query().Get("ok"), ""))
}

func (a *App) handleAdminUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if !updater.IsReleaseVersion(a.version) {
		http.Redirect(w, r, "/admin/update", http.StatusSeeOther)
		return
	}
	if _, msg := a.latestRelease(r.Context(), true); msg != "" {
		a.adminLog(r, "update.check", "检查更新失败："+msg)
		http.Redirect(w, r, "/admin/update", http.StatusSeeOther)
		return
	}
	a.adminLog(r, "update.check", "手动检查更新")
	http.Redirect(w, r, "/admin/update?ok=update_checked", http.StatusSeeOther)
}

func (a *App) handleAdminUpdateApply(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, msg string) {
		page := a.buildAdminUpdate(r, "", msg)
		a.render(w, r, "admin_update", status, page)
	}
	if !updater.IsReleaseVersion(a.version) {
		fail(http.StatusBadRequest, "当前运行的是开发版本（"+a.version+"），只有正式 Release 版本支持后台一键更新。")
		return
	}
	if !a.updateCanRestart {
		fail(http.StatusBadRequest, "当前平台（"+runtime.GOOS+"/"+runtime.GOARCH+"）不支持进程内自动重启，请手动更新。")
		return
	}
	if !a.updateApplyMu.TryLock() {
		fail(http.StatusConflict, "已有更新正在进行，请稍候。")
		return
	}
	defer a.updateApplyMu.Unlock()

	rel, msg := a.latestRelease(r.Context(), true)
	if msg != "" {
		fail(http.StatusBadRequest, "检查更新失败："+msg)
		return
	}
	if rel == nil || !updater.Newer(a.version, rel.Version) {
		http.Redirect(w, r, "/admin/update?ok=update_latest", http.StatusSeeOther)
		return
	}
	exe, err := a.updateExecutable()
	if err != nil {
		fail(http.StatusBadRequest, "无法定位当前程序文件："+err.Error())
		return
	}
	dlCtx, cancel := context.WithTimeout(r.Context(), updateDownloadTimeout)
	err = a.updater.DownloadAndReplace(dlCtx, rel, exe)
	cancel()
	if err != nil {
		var perm *updater.PermissionError
		if errors.As(err, &perm) {
			fail(http.StatusBadRequest, a.updateWritableHint(perm.Dir))
		} else {
			fail(http.StatusBadRequest, "更新失败："+err.Error())
		}
		a.adminLog(r, "update.failed", fmt.Sprintf("更新到 %s 失败：%v", rel.Version, err))
		return
	}
	a.adminLog(r, "update.apply", fmt.Sprintf("从 %s 更新到 %s（重启生效）", a.version, rel.Version))

	delay := a.updateDelay
	if delay <= 0 {
		delay = 800 * time.Millisecond
	}
	restart := a.updateRestartFn
	if restart == nil {
		restart = a.restartProcess
	}
	go func() {
		time.Sleep(delay)
		restart(exe)
	}()

	page := &AdminUpdatePage{
		PageBase:      a.newBase(r, "admin_update", "更新", "admin"),
		Version:       a.version,
		IsRelease:     true,
		PlatformOK:    true,
		Supported:     true,
		OSArch:        runtime.GOOS + "/" + runtime.GOARCH,
		ExePath:       exe,
		Restarting:    true,
		TargetVersion: rel.Version,
	}
	page.AdminTab = "update"
	a.render(w, r, "admin_update", http.StatusOK, page)
}

// restartProcess gracefully stops the server and re-execs the new binary in
// place (same PID, so systemd's Restart=always is not involved). On failure it
// exits non-zero so a supervising systemd unit restarts the service.
func (a *App) restartProcess(exe string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	_ = a.Shutdown(ctx)
	cancel()
	if err := updater.Restart(exe); err != nil {
		slog.Error("auto restart failed", "err", err)
		os.Exit(1)
	}
}
