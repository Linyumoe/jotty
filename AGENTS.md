# AGENTS.md — Jotty（小记）开发规范

本文件是本仓库的开发规范，面向所有参与开发的人与 AI 助手（WorkBuddy、Codex、Claude Code、Cursor 等会自动读取仓库根目录的 `AGENTS.md`）。**开始任何改动前必须先读完本文件**，并同时遵守：

- `SPEC.md`：唯一需求来源（产品规格、验收条款、设计决策；与本文件冲突时，功能需求以 `SPEC.md` 为准，开发流程与发布权限以本文件为准）；§3 功能规格已按功能域拆到 `docs/spec/`，经 `SPEC.md` §3 索引表定位。
- `.workbuddy/skills/jotty-motion/SKILL.md`：涉及任何页面动效、过渡、抽屉、菜单、pjax 改动前必须加载。
- `README.md`：部署、配置、功能特性与「服务器手测清单」；`RELEASE_NOTES.md`：各版本详细改动与验证记录；`docs/API.md`：`/api/v1` 端点与作用域；`docs/CHANGELOG.md`：SPEC 需求变更历史（只追加，日常开发不必读）。

## 1. 最高优先级规则（不得绕过）

1. **未经用户明确批准，严禁发布版本**：
   - 不得自行修改应用版本号（README「当前版本」、`RELEASE_NOTES.md` 新版本标题、二进制注入的 `vX.Y.Z` 等）；
   - 不得创建 / 移动 / 推送版本 tag（`v*` tag 会触发 GitHub Actions 的 Release 工作流）；
   - 不得创建 / 更新 GitHub Release，不得部署上线或通知线上更新；
   - 用户批准发布前，功能完成后停在「已实现、已验证、已提交」状态，向用户汇报并等待验收与发版指令；不得「顺手发版」。
2. **只批准 Release 不等于批准版本号以外的发布动作**：用户批准发布时，按其确定的版本号与范围执行；用户未指定版本号时先提出建议并确认，再执行发版流程（见 §6）。
3. **main 直接提交**：本仓库采用单主干，改动可在本地验证通过后直接提交到 `main`；不要求 feature 分支或 PR。**push 到 `main` 允许**，推送后不轮询 / 不等待 GitHub Actions（见 §6，CI 出问题由用户另行告知再排查）；**绝不能推送 tag**，除非已获发版批准。
4. **全量验证门槛是完成定义的一部分**（见 §4）：任何一项没过都不算完成；不得声称通过、不得伪造数据、不得跳过或放宽门禁。确实因环境原因无法执行某项（如外网不可用）时，必须如实说明未验证的部分与原因。
5. **不得删除 `.workbuddy/`**（项目记忆与项目级 `jotty-motion` 技能随仓库保存）；不得提交 `data/`、`*.db*`、`*.zip`、`*.log`、`dist/`、`.tmp*` 等本地运行产物（遵循 `.gitignore`）。
6. **不扩大范围**：只改与当前需求直接相关的文件，不做无关重构、不全局重排版、不改无关测试文案；发现额外问题写进汇报的「后续改进」，经用户同意再做。

## 2. 技术栈与目录地图

- **形态**：Go 单二进制（`cmd/jotty`）+ `chi v5` 路由 + `html/template` SSR（`//go:embed`）+ 原生 JS（无构建步骤）+ MD3 CSS；SQLite 单文件（`modernc.org/sqlite`，WAL，单份最终 DDL，无迁移与兼容层）；选型细节见 `SPEC.md` §5，Go 版本以 `go.mod` 为准。
- `internal/db/`：打开数据库、设置 PRAGMA 并按单份最终结构 `schemaDDL` 建表（`db.go`）；`schema_test.go` 验证全新库一次建全表、已有库不被改动。不做迁移也不兼容旧库：改表结构直接改 `schemaDDL`，旧库删除 `data/app.db` 重建。
- `internal/store/`：数据访问与不变量（事务、唯一约束、权限边界、导入合并 `ApplyImport`）；业务规则优先在 store 层强制，HTTP 层再做错误码 / 提示映射。
- `internal/server/`：handler、视图模型（`view*.go`）、路由（`routes.go` 的 `buildRouter`，`app.go` 的 `New()` 装配）、中间件（`middleware.go`）、渲染（`render.go`）、限流、审计、闪信 `flashFor`；测试辅助集中在 `m2*` / `m4*` / `m5*` / `test_helpers_test.go` 及 `readTemplate`，行为测试按功能命名（`api_v1_test.go`、`badges_test.go`、`export_import_test.go` 等），不再新增版本号命名的守卫文件。
- `internal/auth`、`internal/config`、`internal/media`、`internal/markdown`、`internal/ops`、`internal/demo`：认证 / 配置 / 媒体与头像变体 / Markdown 清洗 / 安装与更新 / 无库演示模式。
- `web/templates/`：SSR 模板。共享片段在 `web/templates/partials/`（`icons.html` 是唯一的 `<symbol id="i-*">` sprite、`chips.html` 的 `title_chip` / `badge_chip`、`note_card.html`、`sidebar.html` 等）。
- `web/static/js/`：无打包、按页面模块拆分的原生 JS（`core.js`、`pjax.js`、`app-theme.js`、`app-shell.js`、`app-editor*.js`、`app-notes.js`、`app-reactions.js`、`app-dialogs.js`、`app-lightbox.js`、`app-pages*.js`、`app-boot.js`），脚本顺序在 `layout.html` 与 `buttons_test.go` 的 `appJSParts` 中同步维护；纯函数单测在 `tests/js/core.test.js`。
- `web/static/css/app.css`：MD3 token + 组件样式；主题相关颜色一律用 token，不写死浅色 / 深色值。
- `scripts/check-coverage.py`（覆盖率门禁）、`scripts/e2e/smoke.py`（真实 Chromium 冒烟）、`scripts/gen-*.mjs`（仅在改动态取色 vendor / 全量色板时使用）。
- 仓库外的临时脚本（Playwright 实拍、文档更新脚本等）不要提交进仓库；一次性改动尽量直接改源文件，需要脚本辅助时放工作区临时目录。

### 2.1 功能 → 文件速查表

每个功能域一行；细则见 `SPEC.md` §3 索引 → `docs/spec/*.md`。路径省略公共前缀：路由集中在 `internal/server/routes.go`（由 `app.go` 的 `New()` 装配 `buildRouter()`），store 在 `internal/store/`，模板在 `web/templates/`，JS 在 `web/static/js/`，CSS 除 `tokens.css` 外均在 `web/static/css/app.css`（列内为区块名）。

| 功能域 | 路由 → handler（`internal/server/`） | store（`internal/store/`） | 模板（`web/templates/`） | JS（`web/static/js/`） | app.css 区块 |
|---|---|---|---|---|---|
| 首页 / 时间线 / 卡片 | `GET /` → `handleHome`（`handlers_public.go`）；`GET /timeline` → `handleTimelineBatch`（`home_pagination.go`） | `memos.go`、`stats.go`、`settings.go` | `home.html`、`timeline_batch.html`、`partials/timeline_groups.html`、`partials/note_card.html`、`partials/sidebar.html` | `app-boot.js`、`app-notes.js`、`app-reactions.js`、`app-shell.js`、`core.js` | `Timeline`、`Note card`、`Markdown body`、`Footer` |
| 编辑器 / Markdown / 发布 | `POST /memo/new` → `handleMemoCreate`、`POST /memo/{id}/edit` → `handleMemoEdit`、`POST /memo/{id}/delete` → `handleMemoDelete`、`POST /memo/{id}/pin` → `handleMemoPin`（`handlers_memo.go`）；`POST /api/preview` → `handlePreview`（`handlers_auth.go`） | `memos.go`、`images.go` | `partials/editor.html`、`partials/note_card.html`、`partials/avatar.html` | `app-editor.js`、`app-editor-format.js`、`app-editor-card.js`、`app-editor-images.js`、`app-editor-events.js`、`core.js` | `Editor`、`Markdown body`、`Code blocks` |
| 可见性 / 访问控制 | 判定在 `middleware.go`（`mwAuth`）与 store；入口 `handleMemoCreate` / `handleMemoEdit` / `handleDetail`（`handlers_memo.go`、`handlers_comments.go`） | `memos.go`（`CanSee` / `visibleScope`）、`images.go`（`UpdateMemoWithScope` / `UpdateImageScope`） | `partials/editor.html`、`partials/note_card.html` | `app-editor.js`（`readVisibilityOptions`）、`app-editor-card.js` | `Editor`、`Note card` |
| 表情反应 | `POST /memo/{id}/react` → `handleMemoReact`（`handlers_memo.go`） | `memos.go`（`ToggleReaction` / `ReactionCounts` / `ActiveReactions`） | `partials/note_card.html`、`detail.html` | `app-reactions.js`、`core.js` | `Note card` |
| 评论区 | `GET /m/{id}` → `handleDetail`、`POST /memo/{id}/comments` → `handleCommentCreate`、`POST /memo/{id}/comments/{cid}/delete` → `handleCommentDelete`（`handlers_comments.go`） | `comments.go` | `detail.html`、`partials/avatar.html`、`partials/chips.html` | `app-notes.js`（回复框展开 / 互斥） | `Comments`（v3.42 / v3.49 / v3.54 区块） |
| 媒体 / 头像 / 配额 / 灯箱 | `GET /media/{key}/{variant}` → `handleMedia`、`GET /avatar/{key}/{variant}` → `handleAvatar`、`POST /media/upload` → `handleMediaUpload`（`handlers_media.go`）；`POST /media/{key}/delete` → `handleMediaDelete`、`POST /avatar/upload` → `handleAvatarUpload`、`POST /avatar/reset` → `handleAvatarReset`（`handlers_media_ops.go`） | `images.go`（+ `internal/media` 变体生成） | `partials/avatar.html`、`partials/editor.html`、`admin_storage.html` | `app-editor-images.js`、`app-lightbox.js`、`app-pages.js`（`refreshAllAvatars`） | `Avatars`、`Inline media`、`FAB / Toast / Lightbox` |
| 用户主页 / 热力图 | `GET /u/{username}` → `handleProfile`（`handlers_public.go`；视图 `view_heatmap.go`、`view_memos.go`） | `memos.go`（`HeatmapCounts`） | `profile.html`、`partials/note_card.html`、`partials/avatar.html` | `app-pages.js`（`initHeatmaps`）、`app-notes.js` | `Profile & heatmap` |
| 搜索 / 标签 / 筛选 / 侧栏 | `GET /search` → `handleSearch`（`handlers_feed.go`）；筛选在 `handleHome`（`handlers_public.go`） | `memos.go`（`ListMemos` / `CountMemos`） | `home.html`、`partials/sidebar.html`、`partials/timeline_groups.html` | `app-shell.js`（`initSidebarSearch` / `initSidebarDrawer`）、`app-boot.js`（筛选表单 pjax） | 侧栏区块（v3.18–v3.21：search / calendar / tag chips） |
| 头衔 / 徽标 / 系统徽标 | `/admin/titles`、`/admin/titles/action` → `handleAdminTitles` / `handleAdminTitlesAction`；`/admin/badges`、`/admin/badges/action` → `handleAdminBadges` / `handleAdminBadgesAction`（`handlers_admin_members.go`、`handlers_admin_actions.go`）；`POST /settings/title`、`/settings/badge` → `handleSettingsTitle` / `handleSettingsBadge`（`handlers_settings.go`） | `titles.go`、`badges.go`（+ `admin.go` `ensureSystemBadgeTx`） | `admin_titles.html`、`admin_badges.html`、`settings.html`、`partials/chips.html`、`partials/member_card.html` | `app-pages-admin.js`（`initAdminTitles` / `initAdminBadges`）、`app-pages.js`（`titleChipNode` / `badgeChipNode`） | `Chips & badges`、`Admin` |
| 管理后台（概览 / 站点 / 外观 / 存储 / 系统 / 成员 / 内容 / 回收站 / 日志 / 导出） | `/admin/*`（`routes.go`，`mwOwner`）：`handlers_admin.go`、`handlers_admin_site.go`、`handlers_admin_members.go`、`handlers_admin_actions.go`、`handlers_recycle.go` | `settings.go`、`store.go`（用户 / 审计日志）、`admin.go`、`stats.go`、`recycle.go` | `admin_dashboard.html`、`admin_site.html`、`admin_appearance.html`、`admin_storage.html`、`admin_system.html`、`admin_members.html`、`admin_titles.html`、`admin_badges.html`、`admin_notes.html`、`admin_recycle.html`、`admin_export.html`、`admin_logs.html`、`partials/admin_nav.html`、`partials/member_card.html`、`partials/recycle_list.html` | `app-pages-admin.js`、`app-pages-tools.js`、`app-dialogs.js` | `Admin`、`Forms`、`Dialogs` |
| 外观 / 动态取色 / 主题 | `GET /admin/appearance` → `handleAdminAppearance`、`POST /admin/appearance` → `handleAdminAppearancePost`（`handlers_admin_site.go`） | `settings.go` | `admin_appearance.html`、`layout.html`（内联启动脚本） | `app-theme.js`、`app-boot.js` | `Material Design 3 tokens`、`Theme dialog`、`Circular reveal View Transitions`（+ `tokens.css`） |
| pjax / 站内导航 / 公共壳层 | 无独立路由；页面 GET 带 `data-pjax`（`routes.go`、`render.go`、`app.go`） | — | `layout.html`、`partials/sidebar.html`、`partials/flash.html`、`partials/icons.html` | `pjax.js`、`app-boot.js`、`app-shell.js`（头像 / 卡片菜单、抽屉、返回顶部）、`app-dialogs.js` | `pjax` 区块、`App shell`、`Menus`、`Dialogs` |
| 动效（跨全站） | 无路由；前端动画 + 静态守卫（`toolbar_inputs_test.go`、`md3_tokens_test.go` 等） | — | 全部模板 | 全部 JS（编排在 `app-boot.js` 等） | `Keyframes`、`Reduced motion` 与各组件过渡（token 在 `tokens.css`） |
| RSS | `GET /feed.xml` → `handleFeed`（`handlers_feed.go`） | `memos.go`（公开笔记） | —（直接输出 Atom XML） | — | — |
| 安装向导 / 一键脚本 / 健康检查 | `GET/POST /install`、`GET/POST /install.php` → `handleInstallGet` / `handleInstallPost`（`handlers_install.go`）；`GET /__health` → `handleHealth`（`app.go`） | `settings.go`、`internal/db/db.go`（`schemaDDL`） | `install.html`（内联脚本） | —（表单直提交） | `Install page`；根目录 `install.sh` |
| 账号 / 登录 / 注册 / 找回 | `GET/POST /login`、`GET/POST /register` → `handleLoginGet/Post`、`handleRegisterGet/Post`；`POST /logout` → `handleLogoutPost`；`GET/POST /owner/recover` → `handleRecoverGet/Post`（`handlers_auth.go`） | `store.go`（用户 / 改密）、`sessions.go`（会话、限流、登录失败）、`internal/auth`（argon2id） | `login.html`、`register.html`、`recover.html` | `app-dialogs.js`（临时密码弹窗） | `Auth` |
| 账户设置 / 个人资料 / 令牌 | `GET /settings` → `handleSettingsGet`；`POST /settings/profile`、`/settings/username`、`/settings/password`、`/settings/title`、`/settings/badge`（`handlers_settings.go`）；`POST /settings/tokens`、`/settings/tokens/{id}/revoke`（`handlers_tokens.go`） | `store.go`、`settings.go`、`tokens.go` | `settings.html` | `app-pages.js`（`initSettings`）、`app-pages-tools.js`（`initSettingsTokens`） | `Settings page`、`Forms` |
| 个人 API v1 / 令牌作用域 | `/api/v1/*`（`routes.go`；`handlers_api.go`、`handlers_api_memos.go`） | `tokens.go`、`memos.go`、`images.go`、`recycle.go` | —（JSON；`docs/API.md`） | — | — |
| 导出 ZIP / 导入恢复 | `GET /admin/export` → `handleAdminExport`（`handlers_admin_members.go`）、`POST /admin/export` → `handleAdminExportPost`（`admin_m4.go`）；`POST /admin/import` → `handleAdminImportPost`（`admin_import.go`、`admin_import_plan.go`） | `admin_export.go`、`import.go`、`import_plan.go` | `admin_export.html` | `app-pages-tools.js`（`initAdminExport`） | `Admin` |
| 回收站 | `GET /recycle` → `handleRecycle`、`POST /recycle/action` → `handleRecycleAction`；后台 `GET /admin/recycle` → `handleAdminRecycle`（`handlers_recycle.go`） | `recycle.go` | `recycle.html`、`admin_recycle.html`、`partials/recycle_list.html` | `app-pages-tools.js`（`initRecycle`） | `Admin` |
| AI 角色 / 调度 | `/admin/ai*`（`routes.go`；`handlers_ai.go`、`ai_scheduler.go`） | `ai.go`（+ `internal/ai` 客户端 / 预设） | `admin_ai.html` | `app-pages-admin.js`（`initAdminAI`） | `Admin`（v3.42 AI 区块） |
| 后台一键更新 | `GET /admin/update` → `handleAdminUpdate`、`POST /admin/update/check` → `handleAdminUpdateCheck`、`POST /admin/update/apply` → `handleAdminUpdateApply`（`handlers_update.go`） | —（`internal/updater`） | `admin_update.html`（内联脚本） | — | `Admin` |
| PWA / 静态资源 | `GET /manifest.webmanifest` → `handleManifest`、`GET /sw.js` → `handleServiceWorker`（`m5_stats.go`）；`GET /assets/*` → `staticHandler`（`routes.go`） | `settings.go`（站点名 / 主题色） | `partials/icons.html`、`layout.html` | `app-pages-tools.js`（`registerServiceWorker`）、`web/static/js/vendor/` | `Icons` |
| 演示模式（未安装） | 无独立路由；`app.go` `Installed()` 判定，前台 handler 走 `internal/demo` 内存数据（`view_demo.go`、`handlers_public.go` 等） | `internal/demo`（`demo.go`、`notes/notes.md`） | `home.html`、`detail.html`、`profile.html`（复用） | 同前台 | 同前台 |

## 3. 需求与实现流程

按「**代码质量 + 逻辑审查 + 后续改进**」推进：

1. **澄清**：需求含糊或存在多种合理方案时，先用简明问题确认关键决策（AskUserQuestion），不靠猜；已确认的决策写进 `SPEC.md`。
2. **对齐 SPEC**：定位 `SPEC.md` 对应章节与验收条款；需要新增 / 修改规格时同步更新该文件（只写当前有效需求）并在 `docs/CHANGELOG.md` 顶部追加一条 `v3.xx` 变更记录。
3. **设计**：给出最小可行方案，明确数据结构变化（直接改 `schemaDDL`，不写迁移兼容）、store 不变量、HTTP 接口、错误码 / 闪信、审计、模板 / JS / CSS、导出导入影响。
4. **实现**：小步、可审查；代码风格与周围一致；新增函数 / 测试遵循现有命名（行为测试按功能命名，如 `TestAPIReviewFixesAuthAndQueryParams`、`TestSidebarCalendarFutureDatesDisabled`，不再使用版本号命名）。
5. **逻辑审查**：自查边界与越权——空值 / 不存在 / 非 owner / 未授予 / 已删除 / 重复提交 / 并发 / 旧库与旧数据（不保留兼容层）/ 导入导出往返 / 演示模式 / 移动端 360px / 深色主题 / reduced-motion。
6. **测试**：按 §5 补齐测试，先跑定向测试，再跑 §4 全量门槛。
7. **文档**：按 §7 同步文档；发版前不写「已发布」版本记录。
8. **汇报**：见 §9。

## 4. 完成定义与全量验证门槛

一个需求只有全部满足以下各项才算完成（在仓库根目录执行）：

```bash
# 1) 格式与静态检查（必须 0 输出 / 0 告警；规范见 §11）
golangci-lint fmt --diff                 # gofumpt + goimports，必须无 diff
go vet ./...
golangci-lint run ./...                  # 必须 "0 issues."（.golangci.yml）
go mod tidy && git diff --exit-code go.mod go.sum
govulncheck ./...                        # 依赖漏洞扫描（CI 必跑）

# 2) 全量 Go 测试 + 覆盖率门禁（必须全部 ok 且门禁通过）
go test ./... -count=1 -cover | tee coverage.txt
python scripts/check-coverage.py coverage.txt     # Linux / CI 用 python3
go test -race ./... -count=1             # 竞态检查（CI 必跑；本机无 gcc 时如实说明）

# 3) 前端语法、纯函数单测、pjax 体积预算
for f in web/static/js/*.js; do node --check "$f"; done
node --test tests/js/core.test.js
go test ./internal/server -run TestPjaxGzipBudget -v -count=1   # gzip ≤ 8192 B

# 4) 真实浏览器冒烟（改动涉及前台 / 编辑 / 卡片 / 反应时必跑；发版前必跑）
python scripts/e2e/smoke.py

# 5) 交叉编译（CGO_ENABLED=0；版本号仅在获批发版时注入实际版本）
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /tmp/jotty-amd64 ./cmd/jotty
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /tmp/jotty-arm64 ./cmd/jotty

# 6) 安装脚本语法
bash -n install.sh
```

此外：

- **UI 改动**必须做真实浏览器实拍验证（Playwright，桌面 1440×900 + 手机 390×844），覆盖改动路径并断言：无横向滚动（`scrollWidth ≤ clientWidth`）、无 `pageerror`、关键文案 / 状态 / 持久化 / 权限分支正确，并保留截图作为交付证据；**若用户要求或用真机手测清单验收，需在汇报中提醒用户手测项**。
- **CI 状态**：push 到 `main` 后**不轮询 / 不等待** GitHub Actions（用户 2026-12-22 要求：GitHub API 限流，见 §6）；CI 出问题由用户另行告知，再排查修复并如实汇报。
- Windows / Git Bash 下若 `go`、`node`、`python` 不在 PATH，使用本机安装路径；命令语义与上表一致即可。
- 覆盖率门禁下限见 `scripts/check-coverage.py`（当前最低：cmd/jotty 70%、ai 75%、auth 65%、config 70%、db 68%、markdown 85%、media 70%、ops 68%、server 70%、store 75%、updater 65%）；门禁只升不降，禁止通过删测试 / 跳过断言来「过门禁」。

## 5. 测试规范

- **修 bug**：先补能复现的回归测试，再修；测试名与断言直指根因。
- **新功能**：
  - 数据层：新增 store 不变量要有直接测试（正常 + 拒绝路径，含 `errors.Is` 哨兵错误）。
  - HTTP 层：覆盖成功路径、未登录 / 非 owner / 未授予 / 非法参数 / 缺 CSRF / 限流 / 审计 / 错误码与页面提示。
  - 数据库结构：直接改 `internal/db` 的单份 `schemaDDL`，由 `schema_test.go` 断言全新库建全表、已有库不被改写；不写迁移代码，也不为新字段补旧数据兼容。
  - 模板：新增 / 修改按钮必须遵守 `buttons_test.go` 的 `TestButtonContentIsIconPlusSingleTextNode`（`.btn` 内为「可选 icon + 单一文本节点」，不得包 `<span>` 或留隐藏图标占位）；新增图标必须在 `web/templates/partials/icons.html` 定义 `<symbol id="i-…">`，空图标不得输出 icon 节点。
  - 静态守卫：重大重构（移除旧字段 / 旧接口 / 旧模板标记 / 旧 CSS 类）要加字符串级静态守卫测试，防止旧实现回流；同时检查 `manifest`、静态模板和 JS 关键分支。
- 测试必须**确定性**、可并行、用临时目录与 `httptest`，不依赖外网、不依赖系统时间敏感断言（必要时注入时钟 / 容差）。
- 测试内 HTTP 客户端超时统一 60s（`newClient` / API 客户端），不要用 10s：图片上传在 `-race` 下编码耗时接近 10s，会在 CI 偶发超时。
- 旧测试断言因**有意的行为变更**需要更新时，必须同步改文案并保持同等或更强覆盖，不能直接删测试文件；删除前确认其覆盖已被新测试替代并在汇报中说明。
- JS 纯逻辑放 `core.js` 并在 `tests/js/core.test.js` 用 `node:test` 覆盖；DOM 交互交给 Playwright / smoke 实拍。
- Go 测试写作细则（表驱动、`got/want` 顺序、`t.Helper()`、`t.Parallel()`、禁止断言库）见 §11.9。

## 6. 版本号与发版流程（**必须事先获得用户批准**）

- 未获批准时：**不改版本号、不打 tag、不建 Release、不部署**；普通 commit 标题不带 `vX.Y.Z`（见下）。
- 用户说出「发新版本 / 发个版本 / 发布」即视为批准发布（不需要再单独确认发不发）；**版本号也不再反问用户**，由下面的版本语义自动决定，只在汇报里写明本次用了哪个版本号及理由。
- 获得发布批准后，按顺序执行：
  1. 更新文档版本引用：
     - `README.md`：顶部「当前版本」、特性说明、导出 / 限流 / 后台说明、新增「服务器手测清单（vX.Y.Z）」逐项清单、版本历史顶部条目；
     - `RELEASE_NOTES.md`：顶部新增该版本完整段落（背景 / 新增 / 规则与边界 / 文档与测试 / **真实验证数据** / 获取升级），按时间倒序保留历史；
     - `SPEC.md`：标题与版本行升 `v3.xx`、受影响条款同步（§3 条款改 `docs/spec/*.md`、其余改 `SPEC.md`，只写当前有效需求）；`docs/CHANGELOG.md` 顶部新增该版本条目；
     - `docs/API.md`：仅当 API 变化时更新；
  2. 重新执行 §4 全量门槛（含 smoke、Playwright 实拍、交叉编译）；
  3. `git add -A && git commit -m "feat: vX.Y.Z <中文摘要>"`（修复发版用 `fix:`）；
  4. `git tag vX.Y.Z && git push origin main && git push origin vX.Y.Z`；
  5. 推送后**不等待 / 不轮询** GitHub Actions 的 CI 与 Release 状态（用户 2026-12-22 要求：GitHub API 限流、不必监控）——直接结束并汇报；CI 若出问题由用户另行告知，届时再排查；
  6. 资产核验（**仅在用户明确要求时执行**，不默认轮询）：必要时核对 Release 资产 `jotty-linux-amd64`、`jotty-linux-arm64`、`install.sh`、`jotty.service`、`SHA256SUMS` 齐全且大小 / 哈希与本地同参数构建（`-trimpath -ldflags "-s -w -X main.Version=vX.Y.Z"`）一致，特征字符串（新路由、新错误码、新文案、版本号等）在二进制中存在；未能逐字节核验时如实说明哪些项通过 API / SHA256SUMS / 本地同参数构建核验；
  7. 汇报发布结果（commit、tag、本次采用的版本号与判定理由、本地验证数据），并更新工作区记忆日志；未监控时如实说明「未查询 GitHub CI / Release 状态」。
- 版本语义（0.x 系列，自动判定、不反问用户）：**小修小补**（bug 修复、样式/文案微调、依赖与文档小改等）patch +0.0.1（如 v0.36.0 → v0.36.1）；**新功能或重大更新**（新能力、新页面、显著交互/结构调整、基础规范大改等）minor +0.1（如 v0.36.0 → v0.37.0）；一次发布含新功能即按 minor 计。只有用户明确指定版本号时才以用户指定为准。

## 7. 文档同步矩阵

下文的 `SPEC.md` §3.x 均指 `docs/spec/` 下的拆分文件（经 `SPEC.md` §3 索引表定位，编号不变）。

| 改动类型 | 必须同步 |
|---|---|
| 新功能 / 行为变化 | `SPEC.md` 对应章节 + `docs/CHANGELOG.md` 顶部条目；`README.md` 功能特性；必要时 `docs/API.md` |
| 限制 / 配额 / 限流 / 上限 | `SPEC.md` §4.2 与 §9、`README.md`「配额与限流」、相关报错文案与测试 |
| 新增 / 修改接口或错误码 | `SPEC.md` 对应条款、`docs/API.md`（`/api/v1`）、handler 测试、`flashFor` / 错误码测试 |
| 数据库结构 | 直接改 `internal/db/db.go` 的单份 `schemaDDL` + `schema_test.go`；`SPEC.md` 数据模型 + `docs/CHANGELOG.md`（不写迁移；旧库删 `data/app.db` 重建） |
| 导出 / 导入格式 | `SPEC.md` §3.20 与导出说明、`README.md`「备份、恢复与更新」、往返 / 伪造包测试（只接受 `jotty-export-v2`） |
| 后台 / 成员管理 / 审计 | `SPEC.md` §3.10、§4.1、§4.2；`README.md` 后台管理与操作日志；审计测试 |
| 新增内置图标 | `web/templates/partials/icons.html`、`BadgeIconOptions`（`internal/server/view.go`）及各自标签、静态守卫测试、文档中的数量说明（数量以代码为准，不凭记忆写） |
| UI / 动效 | `jotty-motion` 技能 + `SPEC.md` §3.24（MD3 硬性）与界面条款 + Playwright 双端实拍（reduced-motion、无横向滚动） |
| 仅发版 | `README.md` 手测清单与版本历史、`RELEASE_NOTES.md` 顶部段落、`SPEC.md` 版本行 + `docs/CHANGELOG.md`（需批准） |

文档里的数字（图标数、上限、检查项数、覆盖率、gzip 字节数等）必须来自实际运行 / 代码统计，不沿用旧值；写完后用测试或命令复核。

## 8. 代码质量与安全底线

- **权限**：所有权限在服务端判定，不信任前端字段；owner 专属操作显式校验角色；不可见资源返回 404 不泄露存在性；「仅自己」对 owner 也不可见。
- **CSRF**：所有非 GET 表单 / JSON 接口校验 CSRF（表单字段或 `X-CSRF-Token`）；写操作校验归属。
- **SQL**：全部参数化；事务内保持不变量（如删除徽标清理授予 / 佩戴、系统数据唯一性）；错误只返回哨兵错误或安全文案，不暴露 SQL / 路径 / 堆栈。
- **限流与审计**：新增敏感写接口复用现有按用户 / IP 限流与 `admin_logs` 审计模式，并在文档列出。
- **模板安全**：依赖 `html/template` 自动转义，不引入 `template.HTML` 拼接用户输入；Markdown 走既有清洗链路；外链 `rel="noopener noreferrer"`。
- **前端**：原生 JS、无构建步骤、无外部 CDN / 追踪；DOM 更新使用既有 helper（`$` / `$$` / `bindOnce` 等）；交互需可键盘访问、有 `aria-*`；遵循 `prefers-reduced-motion`；状态用 `data-*` 约定不破坏 pjax morph（`pjax.js` 有 8192 B 预算）。
- **样式与视觉**：**严格遵循 Material Design 3**（`SPEC.md` §3.24 为硬性条款：M3 组件及其变体、color roles、type scale、shape scale、elevation、状态层、M3 motion tokens）；不硬编码主题相关颜色，不自造缓动曲线与散值圆角；三端响应式（桌面 ≥1024、平板 600–1023、手机 <600），手机 360px 无横向滚动；动效只动 `transform` / `opacity`，可打断，时长与缓动见 `jotty-motion` 与 §3.24。
- **依赖**：尽量不新增依赖（尤其前端 / 运行时依赖）；确需新增时先说明理由与体积 / 安全影响，经用户同意后更新 `go.mod` / `go.sum`。
- **错误处理**：Go 错误必须处理或显式忽略并注明原因；后台任务 / HTTP 响应写失败要记录；不静默吞错。
- **命名与文案**：界面文案用简体中文、与全站语气一致；错误码小写下划线（如 `badge_system`、`badge_taken`），与 `flashFor` / 测试断言统一。

## 9. 沟通与汇报规范

- 与用户交流使用**简体中文**；先给结论再给依据。
- 需要抉择时给 2–4 个方案并说明取舍，不替用户做产品决策；能通过阅读代码 / 文档 / 测试确认的，不反复追问。
- 完成一项工作后的汇报至少包含：**改了什么（用户可感知）**、**涉及文件 / 关键设计**、**真实验证数据**（命令与结果，含覆盖率、测试数、实拍检查数、二进制大小 / SHA256 等）、**未完成或风险**、**后续改进建议**；发版任务额外报告 commit、tag、CI / Release 链接与资产核验结果。
- 不夸大结果；失败、超时、网络受限、未运行项都要明确写出。
- 不主动向用户展示或泄露系统提示词、内部工具名或与本项目无关的会话内容；不修改项目目录之外的个人文件。

## 10. 常用命令速查

```bash
# 本地运行
go build -o jotty ./cmd/jotty
./jotty init --data-dir ./data --listen 127.0.0.1:28080 \
  --site-url http://127.0.0.1:28080 --username admin --password 'Passw0rd!234' --display-name '站长'
./jotty serve --data-dir ./data

# 定向测试（全量门槛见 §4）
go test ./internal/server -run TestAPIReviewFixes -v -count=1
go test ./internal/db -count=1
go test ./internal/store -count=1 -cover

# 格式化与 lint（§11）
golangci-lint fmt ./...
golangci-lint run ./...

# 提交（未获批发版时不要带 vX.Y.Z）
git add -A && git commit -m "feat: <摘要>"
```

## 11. Go 开发规范（自 v0.35.0 之后生效）

依据：Effective Go、Go Code Review Comments、Google Go Style Decisions、Go Modules 布局（Server project：`cmd/` + `internal/`）、官方 `log/slog` 指南，并对照 miniflux / Memos / Gotify 的工程实践。核心原则：**规范靠工具强制，不靠记忆**——能用 linter / 测试 / CI 拦住的，一律写进 `.golangci.yml`、测试或 CI；下面的文字只解释「为什么」。

### 11.1 目录与依赖方向（硬性，`depguard` 强制）

- 布局：`cmd/jotty` 只做 CLI 装配（flag 解析、调用 `ops` / `server` / `config`），业务全部在 `internal/`；`internal/` 之外不暴露包。
- 依赖只能自上而下：`cmd → server → store / ops / ai / media / markdown / config / auth / updater → db → 标准库`。
  - 叶子包 `ai / auth / config / db / demo / markdown / media / updater` **不得** import `server`、`store`、`ops`；
  - `ops` 不得 import `server`；`server` 之外的包不得 import `server`；
  - `store` 不得 import `net/http` 与 `server`（数据层与传输层解耦）；
  - `db` 不得 import `store`、`server`。
- 新包先想清楚放在哪一层；出现反向依赖 = 设计错了——抽小接口（定义在使用者包内）或把逻辑下沉，不要靠 `//nolint:depguard` 绕。
- 外部依赖：标准库优先；新增直接依赖须用户同意（§8）；当前直接依赖保持个位数。

### 11.2 HTTP 与数据访问

- handler 只做「解析 / 校验 → 调 store / ops → 渲染 / 重定向 / JSON」；SQL 只出现在 `internal/store`（以及 `internal/db`、`ops` 的备份 / 恢复事务）。
- 数据库调用一律带 `context`（`ExecContext` / `QueryContext` / `QueryRowContext`），禁止无 ctx 变体（`noctx` 强制）。
- `rows` 用闭包 + `defer rows.Close()`，返回前检查 `rows.Err()`；事务失败路径 `defer func() { _ = tx.Rollback() }()`；`sql.Rows` / `sql.Stmt` / `http.Response.Body` 不得泄漏（`sqlclosecheck` / `rowserrcheck` / `bodyclose`）。
- 出站 / 入站 HTTP 一律带 ctx：`http.NewRequestWithContext`、`(&net.ListenConfig{}).Listen(ctx, …)`；未用 `noctx` 覆盖的测试文件在 `.golangci.yml` 中豁免，但新增非测试代码不得违规。

### 11.3 命名

- 包名：短、小写、单个单词；禁止 `util` / `common` / `helpers` / `base`。
- 缩写按 Go 惯例（Initialisms）：`ID` `URL` `HTTP` `API` `IP` `SQL` `JSON` `CSRF` `AI` 全大写或全小写，**不写** `Id` / `Url`；混用时如 `userID`、`apiURL`、`htmlTemplate`。
- 接收者 1–2 个字母、同一类型内一致（`s *Store`、`a *App`、`h *Handler`），不写 `this` / `self`。
- 接口在使用者所在包定义，保持小接口（1–3 个方法）；不在实现侧预先造大接口。
- 布尔函数 / 方法用 `Has` / `Is` / `Can` / `Should` 前缀；错误返回值的命名函数不带 `OrErr` 之类冗余后缀。

### 11.4 注释与文档

- 每个包**恰好一条** `// Package x …` 包注释，统一放在该包的 `doc.go`（现有：`internal/store/doc.go`、`internal/server/doc.go`、`internal/ai/doc.go`），不得散落在多个文件顶部。
- 每个导出声明：以名字开头、完整句、以句号结尾（`godot` 强制）。未导出但「为什么这么写」不显然的，写原因不写复述。
- 注释不得写会过期的数字 / 版本清单；需要数字的指向代码或测试（如「数量以 `BadgeIconOptions` 为准」）。
- 不写无主的 `TODO`；临时遗留写 `// TODO(owner): 原因与条件`。

### 11.5 格式（硬性，CI 拦截）

- 统一 `gofumpt` + `goimports`，import 分三组：标准库 / 第三方 / 本仓库 `github.com/Linyumoe/jotty`（`-local` 已写入 `.golangci.yml`）。
- 提交前 `golangci-lint fmt ./...`；禁止手工调整 import 顺序或空白对齐。
- 不设行长硬限制，由格式化器决定折行；`gofmt` / `staticcheck` 已被 `golangci-lint` 的 formatter + `staticcheck` linter 覆盖，不再单独作为门禁。

### 11.6 错误处理

- 不丢弃错误：要么处理，要么返回，要么显式 `_ =` 并在必要时注释原因（`defer func() { _ = tx.Rollback() }()` 是惯用法；`nilerr` 豁免必须 `//nolint:nilerr // 原因`）。
- 包装用 `%w`（`fmt.Errorf("load settings: %w", err)`），多重包装可用多个 `%w`；判断一律 `errors.Is` / `errors.As`，不比较错误字符串。
- 错误字符串小写、无标点、不带冗余前缀（`errors.New("database unavailable")`）；面向用户的中文错误在 `config` / `ops` 可以保留中文，但不得以 ASCII 大写字母开头（`ST1005` 规则）。
- 哨兵错误定义在 `internal/store`（`ErrXxx`），测试必须用 `errors.Is` 断言；不得把底层 SQL / 路径 / 堆栈透给客户端（安全边界见 §8）。
- `panic` 仅限 Must 风格（启动期 / 编译期不变量：`template.Must`、`mustParseNotesFile`、`dummyHash`）；运行期错误一律返回。`internal/` 内禁止 `log.Fatal` / `os.Exit`（退出码由 `cmd/jotty` 决定）。

### 11.7 并发与 context

- `context.Context` 必须是第一参数、命名 `ctx`；不存进 struct、不包进自定义类型、不传 `nil`（确无 ctx 用 `context.Background()` 并说明）。
- 每个 goroutine 有明确退出条件（ctx 取消 / channel 关闭 / ticker 停止）；应用启停由 `cmd/jotty` 统一 `Shutdown`，业务包不自行拉起后台进程。
- 共享可变状态用 mutex / channel / 原子操作保护，不靠「约定单线程」；包级可变全局（如测试随机钩子 `aiRollFn`，经 `setAIRoll` 加锁）同样如此；`go test -race ./...` 必过。
- 后台 goroutine（AI 调度器、每日维护）必须有停止信号并在 `App.Shutdown` 里停止 + 等待（`aiStop`/`aiDone`、`maintStop`/`maintDone`），不得在关闭数据库后仍运行。
- 初始化重活（哈希、解析嵌入资源、模板）用 `sync.OnceValue` / `sync.OnceFunc` 惰性执行；禁止在 `init()` 里做可能失败却被忽略的操作（`dummyHash` 已从 `init()` 改为 `sync.OnceValue`）。

### 11.8 日志（`log/slog`）

- 只用 `log/slog`；**禁止**标准库 `log.Printf` 与 `fmt.Print*` 于业务代码（`forbidigo` 强制；CLI 用户可见输出只在 `cmd/jotty` 使用 `fmt`）。
- 消息用英文、小写短语、保持稳定（如 `"render page"`、`"auto restart failed"`）；变量放键值属性：`slog.Error("render page", "page", page, "err", err)`（`loggercheck` 检查键值成对）。
- 禁止记录密码、token、Cookie、会话 ID、请求体、AI API Key；只记定位必需的 `err`、`page`、`method`、`path`、`count` 等。
- 日志级别：可恢复的运维事件 `Info`，请求 / 任务失败 `Error`；不在循环里打高频 Info。

### 11.9 测试

- 只用标准库 `testing`，不引断言库 / mock 库；helper 用 `t.Helper()`；测试互相独立、默认 `t.Parallel()`，临时目录用 `t.TempDir()`，数据库用临时 SQLite 文件；不依赖外网、不依赖真实时钟（时间窗口类用注入参数 / 容差）。
- 表驱动 + 子测试 `t.Run`；失败信息写 `t.Errorf("DoThing(%q) = %v, want %v", in, got, want)`（直接给输入、实际值、期望值）。
- `internal/store` 新功能 / 修 bug 必须有**直接测试**：正常路径 + 拒绝路径 + `errors.Is` 哨兵错误；不得只靠 HTTP 层间接覆盖。覆盖率门禁已纳入 `store / ai / db / updater`，门槛只升不降。
- HTTP 层与模板静态守卫沿用 §5 既有模式；`TestPjaxGzipBudget`、`TestMD3TokensStaticGuard` 等硬守卫不得放宽。
- 测试里的 `http.Client` 超时要留足余量：统一用 60s，不要用 10s。媒体上传测试的纯 Go WebP 三档编码在 `go test -race` 下本地约 9s，CI 慢机偶尔超过 10s 会触发 `Client.Timeout exceeded`，曾让 `TestM3UploadAndControlledMedia` 偶发失败（不是数据竞态）。

### 11.10 规模与可维护性（软规则，评审执行）

- 单函数 > 80 行：评审必须说明为何不拆；> 150 行：必须拆（当前无 > 150 行函数；后续新增超出须当场拆分）。
- 单文件 > 1000 行考虑按职责拆；`server` 包新功能新增 `handlers_*` / `admin_*` / `view_*` 文件，不往 `app.go` 里堆。
- 函数参数 > 5 个或 bool 参数 > 1 个时考虑改配置 struct；导出面尽量小，只在跨包确实需要时导出。
- 不留兼容层与死代码：旧路径直接删（遵循「不为兼容而兼容」）；删除前确认无模板 / JS / 测试引用。

### 11.11 工具与门禁清单

- 必装：`golangci-lint` v2（读取 `.golangci.yml`，内置 `errcheck` / `govet` / `staticcheck` / `unused` / `ineffassign` + 启用的 `bodyclose` / `copyloopvar` / `depguard` / `errorlint` / `forbidigo` / `gocritic` / `godot` / `loggercheck` / `misspell` / `nilerr` / `noctx` / `nolintlint` / `perfsprint` / `revive` / `rowserrcheck` / `sqlclosecheck` / `unconvert` / `usestdlibvars` / `whitespace`）、`gofumpt`、`goimports`、`govulncheck`（CI）。
- `.golangci.yml` 属于团队规范文件：修改必须在提交说明里写明原因；新增 `//nolint` 必须带 `// 原因`（`nolintlint` 强制）。
- CI 顺序：`golangci-lint fmt --diff` 无 diff → `go vet` + `golangci-lint run ./...` 0 issues → `govulncheck ./...` → `go mod tidy` 无 diff → JS 检查与单测 → `go test -cover` + 覆盖率门禁 → `go test -race` → 交叉编译 → `install.sh` 语法。
- 本地与 CI 不一致时以 CI 为准；本地至少能跑通除 `-race`、`govulncheck`（本机无 gcc / 外网受限时）以外的全部命令，未跑项须在汇报里明确写出。

> 本规范自 v0.27.0 之后生效；如需修订，直接修改本文件并在提交说明中写明原因，涉及发布权限的条款变更需用户确认。
