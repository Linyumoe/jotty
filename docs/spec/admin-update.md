# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.23**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.23 后台一键更新

- **入口与权限**：`/admin/update`（`admin_nav` 用 `refresh` 图标，仅 owner，`mwOwner`），POST 走 CSRF。页面显示当前版本、平台、程序路径、最新 Release 版本 / 时间 / 更新说明（截断 1500 rune）与发布页链接；最新 Release 内存缓存 5 分钟（失败也缓存），「检查更新」强制刷新并 303 `?ok=update_checked`。
- **检查更新**：`internal/updater` 请求 `GET {JOTTY_UPDATE_API_BASE 或 https://api.github.com/repos/Linyumoe/jotty}/releases/latest`，读 `tag_name`（必须 `vX.Y.Z`）、`body`、`html_url`、`published_at`、资产；按 `jotty-{GOOS}-{GOARCH}` 选包且必须有 `SHA256SUMS`；缺失或无效应报错。仅当前版本为正式 Release 时查询与展示；`dev` / `ci-*` 不查询、不可一键更新。
- **一键更新（`POST /admin/update/apply`）**：① 校验 owner + CSRF，`updateApplyMu.TryLock` 防并发（409）；重新强制检查版本，已不旧于最新则 303 `?ok=update_latest`；② 下载 `SHA256SUMS`（≤64 KiB）取期望摘要，资产流式写程序同目录 `.jotty-update-*`（≤96 MiB，含 `size` 时校验字节数），校验失败或下载错误清临时文件、原二进制不动；③ `chmod 0755`，旧二进制改名 `<exe>.bak`，临时文件改名 `<exe>`（失败恢复 `.bak`）；路径由 `os.Executable()` + `EvalSymlinks`。
- **重启与回跳**：写 `admin_log` `update.apply`（含前后版本）；响应重启页（`data-update-restarting`、`data-target-version`），nonce 内联脚本轮询 `/__health`，就绪后跳 `/admin/update?ok=update_done`；约 800ms 后 `App.Shutdown` 平滑关闭 HTTP / AI 调度 / 数据库，再 `syscall.Exec(exe, os.Args, os.Environ())` 同 PID 重启；exec 失败记日志并 `os.Exit(1)` 交 systemd 拉起。
- **平台与边界**：`syscall.Exec` 仅 Unix（`updater.CanRestart()`）；Windows 可编译但页面禁用并说明、POST 400。服务用户须能写程序目录：`install.sh` 把 `/opt/jotty` 设为 `root:${RUN_GROUP} 0775`；不可写时页面显示警告与修复命令（`sudo chown root:jotty /opt/jotty && sudo chmod 775 /opt/jotty`）。
- **安全与验收**：只从 GitHub API 返回的资产地址下载并与同一 Release 的 `SHA256SUMS` 校验，不提供任意 URL 参数；`JOTTY_UPDATE_API_BASE` 仅服务端环境变量覆盖。测试：`updater_test.go`、`update_test.go` / `update_page_test.go` / `update_apply_test.go`；Playwright 覆盖更新页桌面与手机。
