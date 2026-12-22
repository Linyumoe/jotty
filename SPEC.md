# Jotty（小记）· 碎片笔记站 — 需求规格（SPEC v3.62）

> **版本**：v3.62（2026-12-22，随 v0.37.0 发布）｜**线上试看**：https://www.malaoer.top/
> **唯一需求来源**：本文件及其 §3 拆分文件 `docs/spec/*.md`（经 §3 索引表定位）（功能需求）。与聊天记忆、旧摘要冲突时以本文件为准；**开发流程 / 验证门槛 / 发版权限**以 `AGENTS.md` 为准（流程冲突按 AGENTS.md，功能冲突按本文件）。
> **视觉权威**：所有界面**严格遵循 Material Design 3**，见 §3.24；本文其它条款与 M3 冲突时以 M3 为准。
> **本文件只写「当前有效需求」**：历史演变归档在 `docs/CHANGELOG.md`（除追溯外不必读）；没用的内容一律不留。
> **按需阅读**：改界面读 §3.1–§3.13 与 §3.24；后台 §3.10；评论 §3.21；AI §3.22；pjax §3.17；字段 §6；发版读 `AGENTS.md`。不要整篇通读对齐上下文。§3 条款已按功能域拆到 `docs/spec/`，按编号 / 功能域经 §3 索引表打开。
> **项目名**：Jotty（中文「小记」），命令行 `jotty`，服务 `jotty.service`，仓库 `Linyumoe/jotty`，线上目录 `/opt/jotty`。

## 1. 已确认决策

| 议题 | 结论 |
|---|---|
| 定位 | 自托管碎片笔记站：自用为主、公开可读；注册用户可发布，站长 owner 最高权限 |
| 托管与部署 | 自购 Linux VPS（2C2G 起，香港/新加坡/日本免备案）；GitHub Actions 交叉编译单二进制（`CGO_ENABLED=0`，linux amd64/arm64）发 Release；一键脚本 `curl … \| bash` 安装/更新/卸载/管理；兼容网页安装向导 + 1Panel/宝塔反代 + HTTPS |
| 数据库 | SQLite 单文件 `data/app.db`（`modernc.org/sqlite`，WAL，无 cgo）；**无迁移历史**：单份最终 `schemaDDL`，新库首次启动一次建全表；改结构直接改 DDL，旧库删 `data/` 重建 |
| 账号 | 多用户；开放注册（owner 可关，关闭时前台隐藏全部注册入口并拒绝注册）；owner 由安装向导 / `jotty init` 创建，不可删除 / 降级；其余均为 user |
| 权限 | 访客只读 + 可点表情反应；登录用户发布并管理自己的笔记；owner 另有后台、站点设置、成员管理、删除可见范围内任意笔记（不含他人「仅自己可见」） |
| 密码与找回 | argon2id；登录后改密；owner 忘记密码：`config.json` 填 `recovery_token` 后走 `/owner/recover`；普通用户由 owner 后台重置临时密码（强制改密） |
| 可见性 | 公开（默认）/ 登录可见 / 仅自己可见；不可见资源一律 404，不泄露存在性 |
| 首页 | 无顶栏；文档流「内联编辑器 →（筛选时）筛选状态 → 日期分组时间线 → 页脚」；检索统一在左侧导航侧栏 |
| 卡片操作 | 右上角唯一一枚 ⋮ 菜单（按权限过滤：复制链接 / 编辑 / 置顶 / 删除）；头部身份两行（头像+显示名+头衔+徽标 / 时间） |
| 导航 | 站内跳转走 pjax（DOM morph + 同文档过渡），保留真实 `<a>` / 表单与 SSR，失败或禁用 JS 回退整页；设置与后台操作表单 `data-pjax-form` 无刷新保存 |
| 图片 | 全部存 `data/`，无直链，统一经受控路由 `/media/{base_key}/{variant}`；WebP 三档（480/1080/≤2048）+ GIF 原图 / 静帧；按用户配额与限流；头像经 `/avatar/{key}/{variant}` |
| 头衔与徽标 | 站长建库并授予，纯装饰不改权限；头衔与徽标各最多佩戴 1 枚；「站长」为系统内置徽标（仅站长持有 / 佩戴，可改色与图标） |
| 热力图 | 用户主页近 12 个月（53 周 × 7 天），按访客可见范围统计，点日期筛选当日笔记 |
| 其它功能 | 表情反应（24 白名单）、搜索、标签筛选 / 补全、长文折叠、RSS、置顶、回收站、统计 PV/UV、PWA、`/api/v1` 令牌、全站导出 / 导入、评论区、AI 角色、一键更新 |
| 外观 | **Material Design 3**（§3.24）+ 动态取色（12 预设 + 自定义 HEX + 自动明暗）；手机 / 平板 / 桌面三档；成体系动效是核心卖点 |
| 费用 | VPS 二三十至五十元/月 + 域名；全部本地存储，不引入对象存储 |

## 2. 目标与非目标

**目标**：① 访客打开即看公开时间线；登录后可发、改、删笔记并选可见性。② 一条命令完成安装 / 更新 / 卸载与日常管理，装完即生成随机账号密码端口且可在后台修改。③ 全站 UI 先于功能完成并严格符合 M3。④ 安全基线完整（权限 / 可见性 / CSRF / XSS / 限流 / 受控媒体 / 配额 / 安全头）。⑤ 视觉与动效打磨到位。

**非目标**：关注 / 私信 / 通知 / 团队空间；邮件验证与找回；细分角色；链接预览抓取；非图片附件；对象存储；MySQL；容器编排与自动发布到生产机；原生 App；实时协作；完整日历视图（侧栏月历仅日期筛选）；编辑历史（候选）。

## 3. 功能规格

> **§3 已按功能域拆分（v3.63，2026-12-22）**：各小节条款原文原样搬移到 `docs/spec/`，编号（§3.x）与条款文字不变、未删未并；本表只是索引，改需求时打开对应文件。

| 编号 | 主题 | 条款文件 | 一句话摘要 |
|---|---|---|---|
| §3.1 | 首页、时间线与卡片 | [home-timeline.md](docs/spec/home-timeline.md) | 无顶栏文档流：内联编辑器、日期分组时间线、卡片结构与页脚。 |
| §3.2 | 账号、安装向导与账户设置 | [accounts.md](docs/spec/accounts.md) | 路由白名单、安装向导、注册 / 登录 / 找回与账户设置表单。 |
| §3.3 | 编辑器、Markdown 与发布 | [editor.md](docs/spec/editor.md) | 内联编辑器结构、工具栏与弹层、Markdown 渲染、草稿、发布与归属。 |
| §3.4 | 可见性与访问控制 | [visibility.md](docs/spec/visibility.md) | 公开 / 登录可见 / 仅自己可见矩阵、不可见 404 与图片存储作用域。 |
| §3.5 | 表情反应 | [reactions.md](docs/spec/reactions.md) | 24 个白名单表情的反应条、选择器与匿名 / 登录权限。 |
| §3.6 | 图片、媒体路由、头像与配额 | [media.md](docs/spec/media.md) | 图片输入校验、WebP 三档变体、受控媒体 / 头像路由、配额、限流与灯箱。 |
| §3.7 | 用户主页与热力图 | [profile-heatmap.md](docs/spec/profile-heatmap.md) | `/u/{username}` 用户信息头、近 12 个月热力图与按日期筛选。 |
| §3.8 | 搜索与标签 | [search-tags.md](docs/spec/search-tags.md) | 侧栏唯一搜索入口、搜索 / 标签 / 日期筛选与结果展示。 |
| §3.9 | 头衔 | [titles.md](docs/spec/titles.md) | 纯装饰头衔库、授予 / 佩戴、审计与导出。 |
| §3.10 | 管理后台（仅 owner，`/admin`） | [admin.md](docs/spec/admin.md) | 后台页签顺序与各页职责、owner 中间件、CSRF 与审计。 |
| §3.11 | 外观与动态取色 | [appearance.md](docs/spec/appearance.md) | 12 预设 + 自定义 HEX + 自动明暗，完整 M3 color roles 与本地图标。 |
| §3.12 | 多端布局 | [layout.md](docs/spec/layout.md) | 手机 / 平板 / 桌面断点布局要点与三档验收矩阵。 |
| §3.13 | 视觉与动效（核心验收项） | [motion.md](docs/spec/motion.md) | M3 motion tokens、页面 / 抽屉 / 菜单 / 列表动效编排与 reduced-motion。 |
| §3.14 | RSS 与导出 | [rss.md](docs/spec/rss.md) | `/feed.xml` Atom 输出（最新公开笔记、纯文字、可选筛选）。 |
| §3.15 | 一键安装与管理脚本（核心交付） | [install-scripts.md](docs/spec/install-scripts.md) | `install.sh` 安装 / 更新 / 卸载 / 管理命令与无脚本手动部署方式。 |
| §3.16 | 后续候选 | [future.md](docs/spec/future.md) | 未排期候选功能清单（不实现，除非用户指定）。 |
| §3.17 | 无刷新站内导航（pjax，核心体验） | [pjax.md](docs/spec/pjax.md) | 外壳复用、主内容替换、过渡动画、地址 / 状态同步与失败回退整页。 |
| §3.18 | 个人 API v1 与令牌作用域 | [api-v1.md](docs/spec/api-v1.md) | `/api/v1` 端点、令牌作用域、限流、错误码与 `docs/API.md`。 |
| §3.19 | 自定义徽标、系统徽标与头衔图标 | [badges.md](docs/spec/badges.md) | 徽标库、「站长」系统徽标、佩戴上限与内置图标白名单。 |
| §3.20 | 导出 ZIP 导入恢复 | [import-export.md](docs/spec/import-export.md) | `jotty-export-v2` 导出、导入恢复摘要、幂等与安全校验。 |
| §3.21 | 评论区 | [comments.md](docs/spec/comments.md) | 详情页评论区、只限登录账号可评、扁平论坛楼层与回复框互斥展开。 |
| §3.22 | AI 角色 | [ai-personas.md](docs/spec/ai-personas.md) | 绑定普通账号的 AI 人设、OpenAI 兼容模型配置、随机调度节奏与手动运行。 |
| §3.23 | 后台一键更新 | [admin-update.md](docs/spec/admin-update.md) | `/admin/update` 检查更新、SHA256 校验、原子替换与重启回跳。 |
| §3.24 | Material Design 3 规范（硬性，视觉唯一权威） | [md3.md](docs/spec/md3.md) | M3 组件、color roles、字阶、形状、层级、状态层、动效、可访问性与允许偏离。 |

## 4. 权限与安全

### 4.1 权限矩阵

| 能力 | 访客 | user | owner |
|---|---|---|---|
| 浏览公开笔记 / 用户主页 / 搜索 / RSS | ✓ | ✓ | ✓ |
| 浏览「登录可见」 | 404 | ✓ | ✓ |
| 浏览「仅自己可见」 | 404 | 仅自己的 | 仅自己的（不含他人） |
| 热力图统计 | 仅公开 | 公开 + 登录可见 | 同上；本人含仅自己可见，不含他人仅自己可见 |
| 表情反应 | 仅公开（开关开时） | 可见笔记 | 可见笔记 |
| 评论 / 回复 | ✗（显示登录提示） | 可见笔记；≤1 层回复；删自己的 | 可见笔记；删任意（含 AI 角色） |
| AI 角色管理 / 模型配置 / 话题卡 / 手动运行 | ✗ | ✗ | ✓（`/admin/ai`） |
| 检查更新与一键更新 | ✗ | ✗ | ✓（`/admin/update`） |
| 发布 / 上传 / 编辑 / 置顶 | ✗ | 仅自己的 | 仅自己的 |
| 删除笔记 | ✗ | 仅自己的 | 自己的 + 可见范围他人（不含他人仅自己可见） |
| 账户设置 / 改用户名 / 改密 / 头像 / 佩戴头衔与徽标 | ✗ | 自己的；头衔 / 徽标仅已授予 | 头衔 / 徽标任意 |
| 后台、站点 / 外观 / 存储 / 系统设置、成员管理、头衔与徽标库及授予、导出与导入、日志、回收站 | ✗ | ✗ | ✓（禁用 / 重置 / 删除 / 配额不可操作 owner 自身；站长自身可管理并摘下头衔 / 徽标；系统徽标仅站长持有 / 佩戴；徽标不赋权） |
| 修改配额 / 查看全站占用 | ✗ | ✗ | ✓ |
| API 令牌 | ✗ | 仅自己的；有效权限 = 作用域 ∩ 账号权限；管理类永不开放 | 同左；可为成员签发 |

### 4.2 安全基线

- **安装安全**：仅未安装态可用；单进程互斥 + 事务 + 唯一约束只建一个 owner；任何参数不能指定 role；`config.json` 0600 原子写，`data/` 0700；安装后 `/install*` 一律 404。
- **鉴权与归属**：中间件每请求从库读当前用户（不信任会话缓存 role）；写操作校验归属；不接收前端 `user_id`；头衔 / 徽标只读不参与权限；SQL 全参数化，`LIKE` 转义，错误不暴露 SQL；统一 `visibleTo`；`date` 严格 `YYYY-MM-DD` 且在近 12 个月。
- **所有者保护**：owner 不可删除 / 禁用 / 降级；事务内复查；`/owner/recover` 需 `recovery_token`（常量时间比较，默认禁用）。
- **会话与 Cookie**：见 3.2；`session_secret` 用于访客 Cookie 等签名；`config.json` 不进 Git、不写日志。
- **客户端 IP**：默认只取对端地址；仅当来源在 `trusted_proxies` 时解析 `X-Forwarded-For` 最右侧可信跳。
- **限流**：登录失败 5 次/IP 锁 15 分钟；其余见 §9 第 5 条；`rate_limits` 用 `INSERT … ON CONFLICT(rate_key) DO UPDATE` 原子自增；超限 429 + `Retry-After`。
- **XSS**：Markdown 禁原始 HTML + bluemonday 白名单；拒绝 `javascript:` 等协议；外链 `rel="noopener noreferrer"`；模板全转义（用户名、显示名、头衔、徽标、站点设置、备案号、RSS XML、JSON、AI 输出）；后台无存储型 XSS。
- **CSRF**：所有非 GET 校验 Session 内随机 Token + Origin / Sec-Fetch-Site。
- **响应头**：CSP（`default-src 'self'`、`script-src 'self'` + nonce、`style-src 'self' 'unsafe-inline'`、`img-src 'self' data: blob:`、`frame-ancestors 'none'`、`base-uri 'self'`、`form-action 'self'`）、`nosniff`、`Referrer-Policy: strict-origin-when-cross-origin`、`Permissions-Policy`；媒体 / 头像额外 `Cross-Origin-Resource-Policy: same-origin`；HTTPS 强制 + HSTS。
- **上传与媒体**：见 3.6；文件只写数据目录；`data/` 不被任何路由或反代静态映射暴露；未知路由 404；错误日志写 stdout / `data/logs/`，错误页不含堆栈 / 路径 / SQL。
- **导出 / 导入 / 备份**：仅 owner、二次确认、CSRF；导出临时文件下载后即删；导入 ZIP 白名单、体积与条目上限、单事务回滚并清理已复制媒体、不恢复密码 / 会话 / 令牌；备份含密钥与非公开图片需妥善保管；禁止直接拷贝运行中的 `app.db`。
- **隐私**：公开笔记与图片所有人可见，README 提示勿公开敏感信息；头像为公开资料；非公开永久链接 404；媒体 URL 不可站外使用。

## 5. 技术栈

| 层 | 选型 |
|---|---|
| 语言 | Go（以 `go.mod` 为准，当前 `go 1.27.5`）；单二进制 `CGO_ENABLED=0`，交叉编译 linux amd64/arm64；无运行时依赖 |
| HTTP | 标准库 `net/http` + `chi v5`；`html/template` + `embed` 内嵌模板与静态资源；中间件：安全头 / CSP nonce、会话、CSRF、限流、owner |
| 数据库 | `modernc.org/sqlite` + `database/sql`；WAL、`foreign_keys=ON`、`busy_timeout=5000`、`synchronous=NORMAL`；写操作 `BEGIN IMMEDIATE` 短事务 |
| 图片 | 标准库 `image/*` + `golang.org/x/image`（解码 / `draw` 缩放）+ `gen2brain/webp`（纯 Go 编码）；`archive/zip` 导入导出 |
| Markdown | `yuin/goldmark`（GFM 表格 / 删除线 / 任务清单，禁原始 HTML）+ `microcosm-cc/bluemonday` + 自写上标 / 下标扩展与轻量语法高亮（`internal/markdown/highlight.go`） |
| 认证 | `sessions` 表 + `golang.org/x/crypto/argon2`；Cookie 令牌 `crypto/rand` |
| 前端 | Go 模板 + 原生 JS（按页面拆分经典脚本，加载顺序见 `layout.html` 与 `appJSParts`）+ 手写 CSS（MD3 token），`embed` 内嵌带内容哈希查询串；无 SPA、无构建步骤；动效 CSS + WAAPI + View Transitions；图标本地内联 SVG sprite；动态取色 `@material/material-color-utilities` 本地打包 |
| RSS / 导出 | `encoding/xml` 写 Atom；`archive/zip` 流式导出 |
| 配置 | `data/config.json`（0600）：`app_env`、`app_url`、`listen_addr`、`session_secret`、`recovery_token`、`trusted_proxies`、`timezone`；`--data-dir` / `--listen` 可覆盖；`JOTTY_DATA_DIR` 可选 |
| 部署 | GitHub Actions 交叉编译 → Release（二进制、`SHA256SUMS`、`jotty.service`、`install.sh`）；一键脚本；兼容 1Panel/宝塔 + 反代 + HTTPS 或 systemd + Caddy |

## 6. 数据模型（SQLite）

通用：主键 `INTEGER PRIMARY KEY AUTOINCREMENT`；`*_at` 存 UTC ISO-8601 文本 `YYYY-MM-DDTHH:MM:SSZ`；布尔 `INTEGER` 0/1；枚举 `TEXT` + `CHECK`；外键显式 `ON DELETE CASCADE / SET NULL`；**无版本号表、无迁移历史**——启动时若无 `titles` 表则单事务执行完整 `schemaDDL`，已有库不改动。**字段以 `internal/db/db.go` 的 `schemaDDL` 为准**，此处只列结构与要点：

- 身份：`titles`（name 唯一不分大小写、color 9 色枚举、icon）、`badges`（同构 + `system`）、`users`（username 唯一不分大小写、role owner/user、status active/disabled、must_change_password、storage_quota_bytes、avatar_key、title_id / badge_id → SET NULL）、`user_titles` / `user_badges`（组合 PK + 反查索引）。
- 会话与安全：`sessions`（token_hash 唯一、expires_at、revoked_at）、`login_attempts`、`rate_limits`（rate_key PK）、`admin_logs`、`api_tokens`（token_hash 唯一、scopes）。
- 内容：`memos`（tags JSON 数组、visibility public/login/private、pinned、deleted_at；索引 created_at / (pinned,created_at) / (user_id,created_at) / (visibility,created_at)）、`memo_images`（memo_id NULL = 待发布、storage_scope、base_key 唯一、dominant_color、三档字节数）、`reactions`（UNIQUE(memo_id, emoji, actor_key)）、`comments`（parent_id 自引用 CASCADE、is_ai CHECK(0,1)、**无 sticker 列**）、`settings`（各键见 §3 / §4 与 `ai_*`）。
- AI：`ai_personas`（user_id 唯一 1:1、temperature 存 0–150 百分数、daily_limit / reply_limit）、`ai_topic_cards`、`ai_triggers`（status pending/done/expired、UNIQUE(persona_id, comment_id)）、`ai_runs`（action post/comment/reply、cue_kind card/memo/free/reply/manual、ok / error / tokens）。
- 统计：`stats_daily`（date PK、pv、uv）、`stats_uv_hashes`（UNIQUE(date, hash)）。
- 外键只清行数据；**图片 / 头像文件由应用层在删笔记、删图、删用户、换头像时同步删除**。
- 并发：写操作短事务；配额复核、owner 保护、头衔 / 徽标撤销用 `BEGIN IMMEDIATE`；`SQLITE_BUSY` 短暂重试 ≤2 次；事务内不做转码。

## 7. 里程碑（全部已交付）

| 里程碑 | 内容 |
|---|---|
| M1 | 全站 UI + 安装脚本 + 系统闭环 + 演示数据 |
| M2 | 注册 / 登录 / 会话、笔记 CRUD、可见性、Markdown 安全渲染、标签 / 搜索 / 分页、表情反应、热力图、RSS、安全头与限流 |
| M3 | 图片管线、WebP 三档、受控媒体路由、配额、灯箱、自定义头像 |
| M4 | 后台完整、头衔 / 徽标、导出 / 导入、审计、备份、动效打磨、文档与手测清单 |
| M5 | 回收站、PV/UV 统计、PWA、API v1 与令牌、后台一键更新 |
| 增量 | 评论区、AI 角色、后台页签重排、AI 容错、评论区视觉（细节见 `docs/CHANGELOG.md`） |

后续优先级由用户在每次迭代中指定；候选见 §3.16。

## 8. 云服务器与部署核对清单

- [ ] VPS：Linux，2C2G 起，系统盘 ≥20GB，Debian 12/13 或 Ubuntu 22.04/24.04（amd64/arm64）；香港 / 新加坡 / 日本（免备案）或内地（备案）
- [ ] 安全组 / 防火墙：放行 22、80、443；脚本直装时放行随机应用端口；面板 / 反代模式只监听回环
- [ ] 二选一：**脚本直装**（`curl … | sudo bash`，随机端口 + 随机账号密码）或**面板**（1Panel/宝塔进程守护 + 反代 + Let's Encrypt + 强制 HTTPS，`client_max_body_size ≥ 16m`，透传 Host / X-Forwarded-For / X-Forwarded-Proto）
- [ ] 反代只做纯反代，**不得**把 `/opt/jotty` 或 `data/` 配成 `root` / `alias`；面板改强密码 + 安全入口
- [ ] 备份：`jotty backup` 或每日计划任务，文件放服务器外；`data/` 0700、`config.json` 0600、运行用户 `jotty`
- [ ] 域名 A/AAAA 解析到服务器 IP，DNS 生效后再签证书

## 9. 默认值（未另行指定时按此执行）

1. 账号：用户名 2–20、密码 8–72、显示名 1–40；会话 30 天；登录失败 5 次锁 15 分钟；注册 3 次/小时；恢复 5 次/小时。
2. 安装：`config.json` 不存在或无 owner 即安装态；`/install*` 安装后 404；`/__health` 返回 `jotty-health-ok`。
3. 笔记：默认公开；长文折叠约 12 行或 600 字；回收站保留 7 天（到期定时清理并清文件）。
4. 媒体：变体 `thumb` 480 / `medium` 1080 / `full` ≤2048（WebP），`full` 单张 ≤1.5MB；GIF 原图 ≤5MB + 静态缩略图；输入 ≤10MB、≤4000 万像素；单条 ≤4 图；全部懒加载 + 主色占位。
5. 配额与限流：普通用户 200MB（全部变体字节，含待发布、不含头像）；owner 不限；待发布图片 24 小时清理；发帖 20/时、上传 40/时、头像 10/时、头衔 20/时、徽标 20/时、评论 30/时、反应 30/分、媒体与头像 60/分 & 600/10 分/IP、API 令牌 60/时。
6. 头像：≤5MB、GIF 首帧、居中裁切、输出 96 / 256 WebP，存 `data/avatars/{key}/`；未设置 / 失败回退显示名首字 + 稳定色；更换 / 恢复 / 删用户清旧文件。
7. 表情：白名单 24 个；单条最多 20 种；匿名默认允许（可关）。
8. 头衔 / 徽标：名称 1–12 字符、9 色、各上限 50、每人各佩戴 ≤1 枚；显示顺序「显示名 → 头衔 → 徽标 → `@用户名`」；RSS / 搜索不含；系统徽标「站长」默认金色 + `admin_panel_settings`。
9. 热力图：53 周 × 7 天周一起始；色阶 0 / 1–2 / 3–4 / 5–7 / ≥8；摘要「近一年 N 条 · 最长连续 M 天 · 当前连续 K 天」；按 `Asia/Shanghai` 聚合。
10. 时间与主题：库内 UTC，展示相对时间 + 悬停绝对时间；默认种子色 `#6750A4`；预设 12 色；明暗默认跟随系统；访客端无换色入口。
11. 动效：M3 motion tokens（§3.24）；pjax 进度条延迟 250ms；默认过渡 60ms 淡出 + 140ms 淡入（≤200ms，无位移无缩放）；`prefers-reduced-motion` 全量降级；pjax gzip ≤8192 B。
12. 脚本安装：`/opt/jotty`（二进制、`data/`、`backups/`）、用户 `jotty`、`jotty.service`、凭据 `/opt/jotty/install-info.txt`（0600）；随机端口 20000–29999、用户名 `jotty_` + 4 位、密码 16 位；卸载必须输入 `delete`。
13. 备份：整个 `data/` 的一致性 zip（`config.json` + `app.db` 在线备份 + `uploads/` + `private_uploads/` + `avatars/`）；恢复 = 停服务 → 还原 → 启动。
14. 统计：日 PV/UV 保留 90 天，UV 哈希次日清理，不存原 IP。
15. 导出：仅 owner；含非公开笔记与全部变体 / 头像；不含密码哈希 / 会话 / 令牌；临时文件下载后即删。
16. 验证方式：代码审查 + `go test` / httptest + 静态检查 + 真实浏览器实拍（Playwright，桌面 + 手机 + reduced-motion）+ 用户真机手测；门槛见 `AGENTS.md` §4。

## 10. 风险与边界

- **安装抢注**：向导无口令保护，启动后立即完成安装或用脚本；被抢注删 `data/` 重装。
- **数据目录隔离**：`data/` 不在任何反代 `root`/`alias` 下；尽快上 HTTPS；`config.json` 0600、`data/` 0700、运行用户非 root。
- **可见性是最大回归点**：所有查询走 `visibleTo`，热力图 / 搜索 / 媒体 / 反应 / 评论 / RSS 专项越权测试。
- **受控媒体兼容性**：依赖 `Sec-Fetch-*` / `Referer` 与 CORP，极旧 WebView 可能误拒；站外无法直链、RSS 无图属预期。
- **带宽与 CPU**：靠三档变体、懒加载、GIF 点击播放、强缓存 / 304、媒体限流缓解；WebP 转码是峰值点。
- **磁盘**：变体约占原图 1.3–1.5 倍；配额按全部变体计；开放注册可被刷配额，靠限流 + 关闭注册 + 禁用用户兜底。
- **SQLite 单写入者**：短事务 + `busy_timeout` + 重试 + 限流足够本站量级；不提供 MySQL 迁移。
- **脚本风险**：需 root 与 systemd；随机密码仅打印一次并存 `install-info.txt`；卸载不可恢复必须输入 `delete`；更新失败自动回滚；无迁移历史，结构变更需删旧库（更新前自动备份）。
- **动画与浏览器差异**：View Transitions / scroll-driven / `@property` 渐进增强；低端机降级；共享元素与灯箱手势需真机验证。
- **注册滥用与找回**：无邮箱验证，靠限流 / 关闭注册 / 禁用兜底；动态取色不能读手机壁纸。
- **头衔 / 徽标防冒充**：均不改变权限；避免「官方 / 管理员」等名称；纯文本转义 + 白名单；后台固定提示「头衔 / 徽标仅作展示，不代表任何权限」。
- **AI 角色**：模型输出可能夹带思考过程或非 JSON，已有字段兼容与原始返回记录，但无法百分百杜绝；每日调用上限含失败；API Key 只写不读；AI 评论不触发 AI 防循环。
- **评论区**：纯文本、单层回复；XSS 依赖模板自动转义；`parent_id` 归属与层级由 store 强制（`ErrBadParent`）。
- **MD3 偏离**：仅保留 §3.24 的 4 条允许偏离；`app.css` 全部规则（含评论区块）已 token 化、无散值，卡片表面统一 `--md-shape-lg`（16，v3.54 起，比 M3 卡片默认 `medium` 更圆润）、文本输入框统一 `--md-shape-lg`（16，v3.61 起，比 M3 文本框默认 `extra-small` 更圆润），新界面一律用 `--md-*` token。

## 11. 变更记录

已移至 `docs/CHANGELOG.md`（按版本倒序，只追加）。新增 / 修改需求时在那边顶部追加一条 `- **v3.xx（日期，版本状态）**`；本文件只保留当前有效需求。

## 12. 新会话上手

- **源码定位**：开工第一步确认仓库位置（含 `go.mod` 与 `SPEC.md`）——用户已给路径则以路径为准，否则在本地找已克隆的 `jotty` 仓库，找不到再 `git clone https://github.com/Linyumoe/jotty.git`，用 `git log -1` 核对并回报绝对路径。
- **先读 `AGENTS.md`**：开发流程、验证门槛、发版审批与文档同步矩阵都在那里。
- **按需读 SPEC**：不要整篇通读；按任务定位章节（§3.x / §3.24 / §6 / §4.1），§3.x 与 §3.24 先查 §3 索引表再打开 `docs/spec/<功能>.md`。迭代历史查 `docs/CHANGELOG.md`。
- **动效与视觉**：改动任何界面、动画、过渡、pjax、菜单 / 弹窗前加载 `jotty-motion` 技能，并遵守 §3.24 的 M3 硬性条款。
