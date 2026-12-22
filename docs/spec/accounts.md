# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.2**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.2 账号、安装向导与账户设置

- **路由白名单**：只注册 `/`、`/install`、`/install.php`、`/m/{id}`、`/u/{username}`、`/search`（303 → `/?q=…`）、`/login`、`/register`、`/logout`、`/settings`、`/admin*`、`/api/v1/*`、`/owner/recover`、`/media/{key}/{variant}`、`/avatar/{key}/{variant}`、`/feed.xml`、`/assets/*`、`/__health`；其余 404，数据目录从不作静态目录。`/__health` 返回 200 `text/plain` 正文 `jotty-health-ok`（不查库、不泄配置）。默认监听 `127.0.0.1:8080`（`--listen` / `listen_addr`），`--data-dir` 默认 `./data`。
- **网页安装向导**：`data/config.json` 不存在或库中无 owner 即安装态；此时 `/`、`/install`、`/install.php` 渲染安装页，其它非静态路由 302 到 `/install`，`/media/*`、`/avatar/*`、`/feed.xml` 404。表单：站点地址（预填当前请求地址，旁注「自动探测，可修改；反代部署请填 https 域名」）、管理员用户名、显示名（可选）、密码 + 确认。提交：校验 → `0600` 原子写 `config.json`（`session_secret` ≥64 hex、`recovery_token: ""`、`listen_addr`、`app_url`、`trusted_proxies: ["127.0.0.1","::1"]`、`timezone: "Asia/Shanghai"`）→ 建库（单事务建全表）→ 复查无 owner 后建 owner → 自动登录 → 跳首页。已安装后 `/install*` 及安装端点一律 404；被抢注则停服务删整个 `data/` 重装。
- **`jotty init`**：无头初始化（`--data-dir --listen --site-url --username --password`），写同样的 `config.json` + 建库 + 建 owner；已安装时报错退出。
- **注册**：`registration_open=1` 时开放；用户名 2–20 字符（中英文、数字、下划线、连字符，唯一不分大小写）；密码 8–72 + 二次确认；IP 限流 3 次/小时；成功自动登录；提示「无邮箱验证，忘记密码请联系站长重置」。关闭时前台隐藏**全部**注册入口，`/register` GET/POST 显示「当前暂停注册」且不建号（服务端强制）。
- **密码**：argon2id（m=64MB、t=2、p=2，PHC 编码，常量时间比较）；参数偏低时登录成功透明 rehash；不写日志 / URL / 导出。
- **登录与会话**：用户名 + 密码，错误统一提示；同 IP 连续失败 5 次锁 15 分钟。`sessions` 存 `sha256(token)`，Cookie `HttpOnly` + `Secure` + `SameSite=Lax`，30 天绝对有效期；每请求校验 `expires_at` / `revoked_at` / 用户状态与角色；登出吊销当前会话；改密吊销本人其他会话；重置密码 / 禁用 / 删除用户吊销其全部会话。
- **强制改密与恢复**：owner 重置密码后 `must_change_password=1`，下次登录必须先改密。owner 忘记密码：`recovery_token` 填 ≥24 位自定口令后访问 `/owner/recover`（5 次/小时，默认空 = 禁用），成功后吊销全部旧会话；README 提醒用后清空。
- **账户设置 `/settings`**：用户名（2–20 字符，唯一不分大小写，需验证当前密码，改后保留当前会话）；显示名（1–40，留空用用户名）；修改密码；注册时间 / 角色 / 已用空间与配额；头像；我的头衔；我的徽标；API 令牌。
  - 身份预览行：「显示名 → 头衔胶囊 → 徽标胶囊 → `@用户名`」；显示名与用户名相同时不重复 `@用户名`；站长默认佩戴系统徽标「站长」。
  - 配额条：owner「不限」时不显示满格填充；普通用户填充 = min(已用 / 上限, 100%)，0 字节时宽 0；填充 `primary`、轨道 `surface-container-highest`。
  - 帮助文案不重复 label 信息。改名 / 改头像 / 换头衔后全站即时更新。
- **表单不留大片空白（硬性）**：账户设置与后台各表单高度由内容决定；保存按钮行紧跟最后一个字段（间距 16–24px），按钮下方到页脚 ≤24px；禁止 `margin-top:auto`、`space-between`、`min-height:100dvh`、`flex:1` 撑高。360 / 390 / 412px 逐档验收。
