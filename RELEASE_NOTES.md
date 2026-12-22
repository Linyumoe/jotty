# Jotty v0.38.0（评论区 tonal M3 重做 + 文档结构重构）

本版是一次界面体验更新：评论区在保留圆角卡片与论坛楼层结构的前提下，按 Material Design 3 的 tonal 层次重做——主发表面板带登录者头像与实时字数，楼层号 / 回复引用改成胶囊与带图标 chip，回复楼层成为独立 tonal 子卡片并带锚点高亮，操作按钮改为图标 + 文字，「回复」展开的输入框带 200ms 顶部滑入动效。同时包含一次纯文档重构（`SPEC.md` §3 拆分为 `docs/spec/` 24 个功能域文件、`AGENTS.md` 新增功能 → 文件速查表）。**无数据结构变更、无新增接口、无权限 / 限流 / 配额变化**，可从 v0.37.0 数据直接升级，无需删库。

## 背景
v0.37.0 发布后用户要求「优化一下评论区，去网上看一下别人是怎么使用 MD3 做出精美的评论区的」。调研确认 Material Design 3 / M3 Expressive 官方组件集中没有 Comment 组件，社区案例通常用 `surface-container` 系列色调区分容器层次、`primary-container` 做强调、pill 与 tonal chip 承载辅助信息。据此在不改动数据结构与帖子层级规则（单层回复、全帖连续编号）的前提下做了一轮视觉与微交互优化（v3.64）；同一发版周期内还包含 docs-only 的 SPEC §3 拆分与 AGENTS 速查表（v3.63，只改文档，不改代码）。

## 新增 / 优化

### 评论区 tonal M3 重做（v3.64）
- **主发表面板**：`.comment-form` 改为 tonal 卡片（`--comment-card` 底 + 边框 + 16px 圆角 + 12px / 手机 10px 内边距）；头行「留下评论」+ 提示文案；表单行加入登录者圆形头像（34px / 手机 32px）；底部左侧实时字数 `N/500`（`label-small` 500、`tabular-nums`，超限 `error` 色），右侧内容宽度填充「发表评论」按钮（手机高 ≥40px）。
- **实时字数**：`core.js` 新增纯函数 `commentCharCount(text)`（按 Unicode 码点计数，与服务端 rune 上限一致；CJK / emoji 均计 1）；`app-notes.js` 新增 `syncCommentCounter(form)` / `initCommentForms()` 与文档级 `input` 委托，`app-boot.js` 在首次加载与 `jotty:pjax-after` 后同步（草稿回填与 pjax 换页后计数正确）。
- **楼层视觉**：标题图标收进主色圆形底座（30px / 手机 28px）并用 1px hairline 与计数胶囊隔开；`#N` 楼层号改右对齐 tonal 胶囊（`label-small` 500、`surface-container-high` 70% 底）；回复楼层的引用改 tonal chip（8px 圆角、`surface-container` 78% 底、左侧 14px 主色 reply 图标 mask），文案仍为「回复 @某某」。
- **回复楼层**：`.comment--reply` 为独立 tonal 子卡片（桌面左缩进 46px 对齐正文列、手机不缩进）；`.comment:target` / `.comment--reply:target` 锚点目标加 6% 主色底 + 1px 主色 22% 环高亮。
- **操作区**：`回复 / 删除` 改为 16px 图标 + 文字 pill 按钮（`label-medium` 500、高 40px、图标与正文左边对齐；悬停 8% / 按下 10% + `scale(0.96)`；删除悬停 / 按下转 `error`；`focus-visible` 2px 主色轮廓 + 2px offset），两按钮同行且顺序不变。
- **回复框动效**：展开时 200ms 顶部滑入并淡入（`comment-reply-in`，`--md-dur-short4` + `--md-ease-standard`，只用 `transform` / `opacity`）；`prefers-reduced-motion` 取消按钮过渡、按压位移与入场动画。
- **访客 / 空态**：访客提示条与空态均改为 tonal 卡片 + 圆形图标 + 标题 / 说明两行；访客仍不输出评论表单与操作区。

### 文档结构重构（v3.63，只改文档）
- `SPEC.md` §3「功能规格」按功能域 1:1 拆到 `docs/spec/` 共 24 个文件（编号 §3.1–§3.24 与条款原文原样搬移，未改一字）；`SPEC.md` §3 改为索引表。
- `AGENTS.md` §2 末尾新增「### 2.1 功能 → 文件速查表」（功能域 → 路由 / handler / store / 模板 / JS / app.css 区块）；并把 CI 监控表述统一为推送后不轮询、专节复用 `routes.go` 的 `buildRouter` 说明。

## 规则与边界
- 无数据结构变更、无新增接口、无权限 / 限流 / 配额 / 导出导入格式变化；评论仍只限登录账号、1–500 字符（rune 计）、最多 1 层回复、全帖连续编号；`docs/API.md` 无需更新。
- 评论区仍全部使用 `--md-*` token，无豁免通过 `TestMD3TokensStaticGuard`；操作按钮图标复用既有 `reply` / `delete` / `reaction` / `send` 图标，未新增图标。
- 动效遵守 `jotty-motion`：只动 `transform` / `opacity`，默认克制（200ms），`prefers-reduced-motion` 随动效交付。
- 从 v0.37.0 直接升级无需删库；从 v0.31.x 或更早版本升级仍需先删 `data/app.db`（v0.32.0 删除了 `comments.sticker` 列）。
- 版本号只在发版构建通过 `-X main.Version=v0.38.0` 注入，开发构建仍为 `dev`。

## 文档与测试
- `web/templates/detail.html`：主发表表单改为 tonal 面板结构（`id="comment-content"`、`data-comment-input`、`data-comment-counter`、登录者头像），操作按钮改为图标 + 文字，回复表单补计数槽，访客条 / 空态补图标与标题 / 说明。
- `web/static/css/app.css`：评论区整块重写（tonal 面板 / 楼层胶囊 / 引用 chip / 回复子卡片 / `:target` / 图标按钮 / 200ms 入场 / reduced-motion / ≤599px 适配）。
- `web/static/js/core.js`、`app-notes.js`、`app-boot.js`：码点计数纯函数、实时计数委托与 pjax 后刷新；`tests/js/core.test.js` 新增 `commentCharCount` 用例（14 → 15）。
- `internal/server/comments_floor_test.go`：更新按钮断言，新增 `TestCommentTonalDetailsStaticGuards`（tonal 结构 / 计数 / `:target` / 动效 / reduced-motion / JS 计数器接线），渲染测试补计数槽与头像校验；既有 `TestForumFloorLayoutStaticGuards`、`TestForumFloorRenderingAndThreadID`、`TestMD3TokensStaticGuard`、`TestRoundInputsAndToolbarStaticGuard` 保持通过。
- Playwright 新增 `verify_v0364_ui.py`（工作区）：桌面 1440 + 手机 360 / 390 / 412 + 深色 + 访客 + 空态 + reduced-motion，覆盖计数、动效、布局、无溢出与 `pageerror`；截图见工作区 `shots_v0364_ui/`。
- 文档同步：`docs/spec/comments.md` §3.21 视觉条款、`docs/spec/md3.md` 评论区组件形状说明、`README.md` 功能特性评论区描述 / 当前版本 / 服务器手测清单（v0.38.0）/ 版本历史；`SPEC.md` 标题与版本行升至 v3.65；`docs/CHANGELOG.md` 新增 v3.65 归档条目并把 v3.63 / v3.64 标记随 v0.38.0 发布；`AGENTS.md` 已在 v3.63 同步，本次无需改动；`docs/API.md` 无接口变化未改。

## 验证
- `golangci-lint fmt --diff` 无输出；`go vet ./...` 通过；`golangci-lint run ./...` 0 issues；`go mod tidy` 无 diff；`govulncheck ./...` 代码受影响 0 个漏洞（模块层 9 个未被调用）。
- `go test ./... -count=1 -cover` 全过；覆盖率门禁 11 包通过：cmd/jotty 76.8%、internal/ai 78.9%、auth 67.0%、config 72.6%、db 71.4%、markdown 87.6%、media 73.3%、ops 70.2%、server 75.8%、store 80.8%、updater 68.4%。
- `go test -race ./... -count=1` 本地 MinGW 全包通过（server 84.7s、media 11.7s 等）。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 15/15；`TestPjaxGzipBudget`：pjax.js gzip 8141 B（预算 8192 B，余 51 B）。
- `scripts/e2e/smoke.py` 46/46；Playwright `verify_v0364_ui.py` **101/101**、回归 `verify_v0361_ui.py` **213/213**；截图见工作区 `shots_v0364_ui/`（`desktop_comments_open.png`、`mobile_390_comments_open.png`、`mobile_390_dark_comments.png` 等实拍文件）。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译（注入 `v0.38.0`）通过：amd64 22,073,607 B、arm64 20,447,495 B，二进制内均含版本号 `v0.38.0`；`bash -n install.sh` 通过。

## 获取升级
- 新装：`curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash`
- 已装：`sudo jotty` 选 2 更新（自动备份 / 替换 / 重启 / 健康检查 / 失败回滚），或后台「更新」页一键更新。
- 本版无数据结构变更，升级无需删库；从 v0.31.x 或更早版本升级需先删 `data/app.db` 重建。

---

# Jotty v0.37.0（输入框圆角统一 16px + 移动端编辑器工具栏固定 7 格且「更多」就地展开）

本版是一次界面体验更新：全站文本输入框圆角从 4px 统一放宽到 16px（更圆润）；编辑器工具栏取消横向滚动，手机固定 7 列等宽网格一行排满，桌面 / 平板空间不足时换行；「更多」面板与手机「标题」菜单改为在工具栏正下方就地展开，并修复手机点「更多」时整条工具栏往左跳一下再复原的问题。**无数据结构变更、无新增接口、无权限 / 限流 / 配额变化**，可从 v0.36.0 数据直接升级，无需删库。

## 背景
v0.36.0 发布后用户反馈两点：①「我不是说喜欢圆润吗，后台的输入框还是很方」——之前只把卡片类表面改圆，文本输入框仍按 M3 文本框默认形状取 `--md-shape-xs`（4px）；②「移动端工具栏是可以往上拉的，点『更多』时整个工具栏会往左跳一下然后复原」——手机工具栏原本是横向可滚动 + `scroll-snap` 吸附，点按钮时 `scrollLeft` 被吸附抖动，且「更多」是 `position: fixed` 悬浮弹层。据此做了这一轮改动（v3.61），验收通过后发版。

## 新增 / 优化

### 输入框圆角统一 16px
- `web/static/css/app.css`：`.text-input` 圆角 `--md-shape-xs`（4）→ `--md-shape-lg`（16），覆盖后台站点 / 成员 / AI 角色 / 外观 / 存储 / 系统 / 更新各表单、账户设置、登录 / 注册、导入导出等全部文本输入框；评论 / 回复输入框 `.comment-form .text-area` `--md-shape-md`（12）→ `--md-shape-lg`（16）；编辑器标签输入 `.editor__tag-input` `--md-shape-sm`（8）→ `--md-shape-md`（12）。小号胶囊输入 `.text-input--sm` 与搜索框仍为全圆角胶囊，不受影响。
- 仍全部使用 M3 shape scale token，无散值圆角（`TestMD3TokensStaticGuard` 继续通过）。

### 编辑器工具栏不再横向滚动
- `.toolbar` 去掉 `overflow-x: auto`、`scrollbar-width: none`、`-ms-overflow-style: none`、`scroll-snap-type: x proximity` 与 `::-webkit-scrollbar { display: none }`；`.tool-btn` 去掉 `scroll-snap-align: start`。
- 桌面 / 平板：`.toolbar` 改 `flex-wrap: wrap`，保留全部 15 个按钮，宽度不足时整枚按钮换行堆叠，不出现横向滚动。
- 手机 <600px：`.toolbar` 改为固定 7 列等宽网格 `grid-template-columns: repeat(7, minmax(0, 1fr))`、`gap: 0`、分隔符隐藏，一行 7 个主按钮（加粗 / 斜体 / 标题 / 引用 / 行内代码 / 代码块 / 更多），按钮宽 100%、最大 48px、高 40px 居中；其余 9 个低频格式仍在「更多」菜单里。

### 「更多」与标题面板就地在工具栏下方展开（修复点击跳动）
- 根因：工具栏横向滚动 + scroll-snap 吸附，点「更多」时浏览器把 `scrollLeft` 从 0 吸附到 4px 再复原，看起来就是整条工具栏往左跳一下。
- `.toolbar-more` 由 `position: fixed` 浮层改为文档流内 2 列网格（`display: grid; grid-template-columns: 1fr 1fr; width: auto; padding: 6px; margin-top: 4px; transform-origin: top center; animation: menu-in`），手机上紧贴工具栏下方、与工具栏等宽就地展开，不遮挡正文，再次点击收起。
- `.heading-menu` 桌面仍为 `position: fixed` 锚定工具栏的弹出层（`transform-origin: bottom left`）；手机 <600px 改为 `position: static; width: auto; margin-top: 4px; transform-origin: top center`，同样在工具栏下方整宽展开。
- `web/static/js/app-editor.js` 的 `positionToolbarMenu(menu, anchor)` 开头增加 `if (getComputedStyle(menu).position !== 'fixed') return;`，不再给文档流内的面板写入 fixed 坐标（原本给隐藏元素算出的 left/top 在手机布局下无意义）。

## 规则与边界
- 无数据结构变更、无新增接口、无权限 / 限流 / 配额 / 导出导入格式变化；`docs/API.md` 无需更新。
- 工具栏去掉滚动后仍保留全部格式能力：手机上低频按钮在「更多」里、标题级别在「标题」菜单里；长按 420ms 显示 `.toolbar-tip` 不变。
- 仍遵守 `jotty-motion`：面板出现只用 `transform` / `opacity`（`menu-in` / `menu-up-in`），`prefers-reduced-motion` 降级为瞬间淡入。
- 从 v0.36.0 直接升级无需删库；从 v0.31.x 或更早版本升级仍需先删 `data/app.db`（v0.32.0 删除了 `comments.sticker` 列）。
- 版本号只在发版构建通过 `-X main.Version=v0.37.0` 注入，开发构建仍为 `dev`。

## 文档与测试
- 新增 `internal/server/toolbar_inputs_test.go`（`TestRoundInputsAndToolbarStaticGuard`）：断言 `.text-input` / 评论输入框 `--md-shape-lg`、标签输入 `--md-shape-md`、工具栏相关规则禁止 `overflow-x: auto` / scroll-snap / 隐藏滚动条、桌面 `flex-wrap: wrap`、手机 `repeat(7, minmax(0, 1fr))`、`.toolbar-more` 不设 `position` 且为 2 列 grid、`.heading-menu` 桌面 fixed `bottom left` / 手机 static、`positionToolbarMenu` 保留非 fixed 守卫。
- 新增 Playwright 验证 `verify_v0361_ui.py`（工作区）：桌面 1440 + 手机 360 / 390 / 412（首页编辑器、内联编辑态、评论页、深色主题、`prefers-reduced-motion`），逐帧采样点「更多」时 `scrollLeft` 恒为 0、工具栏位置不变、面板在工具栏下方等宽展开不遮正文、全部输入框 16px、无横向溢出、无 `pageerror`；同步更新旧回归 `verify_v0352_ui.py`（select 圆角 4 → 16px）、`verify_v0354_ui.py`（评论 textarea 12 → 16px）断言。
- `SPEC.md` 同步 §3.3 工具栏布局与弹层、§3.10 输入框圆角、§3.13 断点表、§3.21 评论输入框、§3.24 形状例外与组件形状、§10 MD3 偏离；`README.md` 更新功能特性、当前版本、手测清单（v0.37.0）与版本历史；`docs/CHANGELOG.md` 新增 v3.61 并归档 v3.62；`AGENTS.md` §6 发版版本号改为自动判定（补丁 +0.0.1 / 新功能 +0.1，不再反问用户）。

## 验证
- `golangci-lint fmt --diff` 无输出；`go vet ./...` 通过；`golangci-lint run ./...` 0 issues；`govulncheck ./...` 代码受影响 0 个漏洞；`go mod tidy` 无 diff。
- `go test ./... -count=1 -cover` 全过；覆盖率门禁 11 包通过：cmd/jotty 76.8%、internal/ai 78.9%、auth 67.0%、config 72.6%、db 71.4%、markdown 87.6%、media 73.3%、ops 70.2%、server 75.8%、store 80.8%、updater 68.4%。
- `go test -race ./... -count=1` 本地全包通过（server 54.9s、media 9.8s 等）。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14；`TestPjaxGzipBudget`：pjax.js gzip 8141 B（预算 8192 B，余 51 B）。
- `scripts/e2e/smoke.py` 46/46；Playwright `verify_v0361_ui.py` **213/213**、`verify_v0352_ui.py` **109/109**、`verify_v0354_ui.py` **55/55**；截图见工作区 `shots_v0361_ui/`（桌面标题菜单、后台输入框、手机工具栏「更多」/ 标题菜单 / 内联编辑 / 评论、深色与 reduced-motion）。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译（注入 `v0.37.0`）通过；`bash -n install.sh` 通过。

## 获取升级
- 新装：`curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash`
- 已装：`sudo jotty` 选 2 更新（自动备份 / 替换 / 重启 / 健康检查 / 失败回滚），或后台「更新」页一键更新。
- 本版无数据结构变更，升级无需删库；从 v0.31.x 或更早版本升级需先删 `data/app.db` 重建。

---

# Jotty v0.36.0（Go 工程规范落地 + 大函数拆分 + 测试与并发加固）

本版是**纯工程质量版本**：不改任何用户可见行为、界面、接口、数据结构、权限或限流。落地可执行的 Go 开发规范与 CI 门禁，拆分全部超长函数，补齐 store 直接测试（覆盖率 53.5% → 80.8%），修复 AI 随机钩子与每日维护协程的并发 / 生命周期隐患，并修复测试客户端超时导致的 CI 偶发失败。可从 v0.35.0 数据直接升级，无需删库。

## 背景
用户提出「用 AI 做项目一开始很爽，到后面连 AI 都难维护」，要求对照 Go 官方规范与成熟开源项目（miniflux / Memos / Gotify）给项目立明确的开发规范并自行拍板落地；随后继续拆分超长函数、提高 store 覆盖率，并排查 CI `go test -race` 偶发失败。全部改动只涉及工程质量，功能行为不变。

## 新增 / 优化

### Go 工程规范与可执行门禁（v3.56）
- **格式**：全仓 `gofumpt` + `goimports -local github.com/Linyumoe/jotty`（40 个文件重排 import / 空白）；新增 `.golangci.yml`（v2，启用 bodyclose / copyloopvar / depguard / errorlint / forbidigo / gocritic / godot / loggercheck / misspell / nilerr / noctx / nolintlint / perfsprint / revive / rowserrcheck / sqlclosecheck / unconvert / usestdlibvars / whitespace），`depguard` 锁分层依赖（叶子包不依赖 `server`/`store`/`ops`、`ops` 不依赖 `server`、`store` 不依赖 `net/http`、`db` 不依赖 `store`/`server`），`forbidigo` 禁 `log.*` 与 `fmt.Print*`；首跑 102 issues 全部清零。
- **日志**：12 处 `log.Printf` / `fmt.Printf` 统一迁移到 `log/slog`（英文固定 msg + kv 属性）；`init()` 里的 argon2 dummy 哈希改为 `sync.OnceValue`；`demo.parseNotesFile` 更名 `mustParseNotesFile`。
- **错误与资源**：`defer tx.Rollback()` 统一显式忽略错误；`rows` 读取检查 `rows.Err()`；补齐 `ExecContext` 与 `net.ListenConfig.Listen(ctx, …)`；`errors.Is` 替代 `==`；`fmt.Errorf` 支持多 `%w`；`SetAvatarKey` 对不存在用户返回 `ErrNotFound`。
- **包注释与文档**：新增 `internal/store/doc.go`（数据层不变量）、`internal/server/doc.go`、`internal/ai/doc.go`；`AGENTS.md` 新增 §11「Go 开发规范」（依赖方向 / HTTP 与数据访问 / 命名 / 注释 / 格式 / 错误处理 / 并发与 context / slog / 测试 / 规模软规则 / 工具与门禁），§4、§5、§10 同步。
- **CI 门禁**：新增 `golangci-lint fmt --diff`、`golangci-lint run`、`govulncheck`、`go mod tidy` diff 检查、`go test -race`；`scripts/check-coverage.py` 新增 ai 75% / db 68% / store 50% / updater 65% 门槛；`go mod tidy` 修正 `gen2brain/webp` 与 `golang.org/x/image` 的直接依赖标注。

### 大函数拆分与 store 测试补齐（v3.57）
- 拆分全部 > 150 行函数（现仓库 0 个）：`ApplyImport`（474 行）→ `importRun` + 分步方法；`buildImportPlan` → `importPlanBuilder`；`importExportZip` / `writeExportZip` → `readImportArchive` / `importCopyTracker` / `collectExportSnapshot` 等；`highlightGeneric` → `genericHighlighter` 按 token 拆分；`flashFor` → 84 条 `flashMessages` 查找表；`handleAdminMembersAction` → `memberAction` 每个 action 一个方法。语义保持不变。
- 删除 store 死代码 `SetMemoVisibility` / `scopeOf`（无调用方且会把目录名写入只接受 `public` / `private` 的列，调用即触发 CHECK 约束失败）。
- 新增 `internal/store/store_core_test.go`（6 个测试：用户资料 / 改密 / 会话吊销 / 管理员重置密码、备忘更新删除与列表、图片作用域与配额、头衔徽标统计与佩戴、`ListUsers` / `ListTopicCards`、`ApplyImport` 端到端含幂等与 hooks）；连同 v3.56 的 `store_test.go`（10 个）与 `store_more_test.go`（6 个），store 共 22 个直接测试，覆盖率 **53.5% → 80.8%**，门槛 50% → **75%**。

### 并发与后台生命周期修复（v3.58）
- `internal/server/ai_scheduler.go`：包级随机钩子 `aiRoll` 改为 `aiRollMu` 保护的 `aiRollFn`，统一走 `aiRollInt(n)`，测试换钩子走 `setAIRoll(fn)`，消除测试与调度器并发读写。
- `internal/server/app.go`：每日维护 goroutine（立即跑一次 + 24h ticker）改为 `startDailyMaintenance()` / `stopDailyMaintenance()`，`Shutdown()` 在关闭数据库前停止并等待，避免维护任务在数据库关闭后继续运行；与 AI 调度器生命周期一致。
- CI 竞态步骤失败时通过 `::error` 注解输出失败摘要与 DATA RACE 栈片段（无需日志下载权限即可定位）。

### 测试超时与 CI 偶发失败修复（v3.59）
- 定位到此前 CI `-race` 偶发失败的真正原因**不是数据竞态**，而是 `TestM3UploadAndControlledMedia` 使用 10s 超时的 `http.Client` 上传 1200×800 PNG：纯 Go WebP 三档编码在 `-race` 下本地单跑约 8.7s，CI 慢机偶尔超过 10s 触发 `Client.Timeout exceeded`。
- 测试用 `http.Client` 超时统一放宽为 60s（`newClient` 及 `api_v1_test.go` / `m5_test.go` / `tags_render_test.go` 中的 API 客户端；旧监听器探测的 600ms 保留）；CI 恢复 `-count=1`，失败注解摘要补充 `_test.go:行号`。

## 规则与边界
- 无数据结构变更、无新增接口、无权限 / 限流 / 配额 / 导出导入格式变化、无界面变化。
- 未引入新的运行时依赖（直接依赖仍保持个位数；未换用 chroma 等高亮库）。
- 从 v0.35.0 直接升级无需删库；从 v0.31.x 或更早版本升级仍需先删 `data/app.db`（v0.32.0 删除了 `comments.sticker` 列）。
- 版本号只在发版构建通过 `-X main.Version=v0.36.0` 注入，开发构建仍为 `dev`。

## 文档与测试
- `README.md` 更新当前版本、手测清单（v0.36.0）与版本历史；`RELEASE_NOTES.md` 顶部新增本段；`SPEC.md` 标题与版本行升至 v3.60；`docs/CHANGELOG.md` 新增 v3.60 并把 v3.56–v3.59 标记为随 v0.36.0 发布；`AGENTS.md` 新增 §11 与测试超时约定；`docs/API.md` 无接口变化，未改。

## 验证
- `golangci-lint fmt --diff` 无输出；`go vet ./...` 通过；`golangci-lint run ./...` 0 issues；`govulncheck ./...` 代码受影响 0 个漏洞（模块层 9 个未被调用）；`go mod tidy` 无 diff。
- `go test ./... -count=1 -cover` 全过；覆盖率门禁 11 包通过：cmd/jotty 76.8%、internal/ai 78.9%、auth 67.0%、config 72.6%、db 71.4%、markdown 87.6%、media 73.3%、ops 70.2%、server 75.9%、store 80.8%、updater 68.4%。
- `go test -race ./... -count=1` 本地全包通过（server 50.9s、media 9.7s、store 1.5s 等）。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14；`TestPjaxGzipBudget`：pjax.js gzip 8141 B（预算 8192 B，余 51 B）。
- `scripts/e2e/smoke.py` 46/46；Playwright 实拍回归 `verify_v0354_ui.py` 55/55、`verify_v0352_ui.py` 109/109（界面未改，确认无回归）。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译（注入 `v0.36.0`）通过；`bash -n install.sh` 通过。

---

# Jotty v0.35.0（卡片圆角统一 16px + 评论区圆角卡片重做）

本版只动视觉与评论交互：全站卡片类圆角由 12px 统一放宽到 16px（更圆润），并把评论区重做为圆角卡片——圆形头像、pill 文字按钮、整宽回复框（互斥展开 + 自动聚焦）。**无数据库结构变更、无新增接口、无权限 / 限流 / 配额变化**，可从 v0.34.0 数据直接升级，无需删库。

## 背景
v0.34.0 发布后用户反馈两点：① 卡片 12px 圆角偏硬，「喜欢稍微圆润一点的」，要求全部调圆；② 手机端评论区「好丑」——操作区是蓝色文字链、回复表单展开后挤在操作行里错位、评论裸列表没有容器。据此做了一轮全站圆角调整与评论区重做（v3.54），验收通过后发版本。

## 新增 / 优化

### 全站卡片圆角 16px
- `web/static/css/app.css` 中 `var(--md-shape-md)`（12）全部改为 `var(--md-shape-lg)`（16）（70 处）与 `var(--r-md)`（3 处）；`--r-md` 别名本身仍指向 `--md-shape-md` 不动。
- 覆盖笔记卡片、编辑器、评论区、面板、空状态等所有卡片类表面；`.menu` 外框为 16px，`.menu__item` 保持 12px。
- 保持不变：文本框 `.text-input` 4px、对话框 28px、按钮 / 胶囊 / 头像全圆角、FAB 16px。

### 评论区重做（圆角卡片 + 论坛楼层）
- **卡片容器**：`.comments` 改为与 `.note-card` 同底色（`--note-card-bg`）、同边框、16px 圆角、`--surface-raised-shadow` 的圆角卡片，不再是无容器裸列表。
- **圆形头像**：34px（≤599px 为 32px），全圆角。
- **操作行**：`回复 / 删除` 改为同一行 pill 文字按钮（`min-height` 32px、手机 34px，`label-medium` 500，主色文字）；「删除」静止为中性色，悬停 / 按下才变红；点开的「回复」按钮保持 10% 状态层。不再是一蓝一红的文字链。
- **回复表单**：从操作行内移到其下方整宽展开（浅容器底 + 边框 + 16px 圆角），发送按钮收进底部右对齐，改为填充样式小按钮；主发表按钮在手机端保持内容宽度右对齐、高度 ≥40px。
- **交互**：`detail.html` 的回复按钮改为 `data-reply-toggle`（带 `aria-expanded` / `aria-controls`），回复表单默认 `hidden`；`app-notes.js` 在文档级 click 委托中处理展开 / 收起：同一时刻只开一个、自动聚焦输入框、再点收起、打开另一个时同步关闭旧框的 `aria-expanded`（pjax 后仍生效）。
- **输入框**：主发表框 `min-height: 84px`、12px 圆角、容器底色，聚焦切主 surface；回复框 `min-height: 72px`，深色模式聚焦用 `--md-surface-container-low`（不再变成纯黑 `lowest`）。
- 桌面、手机 360 / 390 / 412px、深色主题与 `prefers-reduced-motion` 同步适配。

### 测试与守卫
- `internal/server/comments_floor_test.go` 的 `TestForumFloorLayoutStaticGuards` 同步新结构：旧 `.comment__actions` / `<details class="comment__reply">` / `link-btn` 等列入消失清单，新增 `.comment__act` / `.comment__act--danger` / `.comment__act[aria-expanded="true"]` / `.comment-form--reply[hidden]` / `.comment-form__send` / 卡片 16px / 圆形头像以及模板 `.comment__foot` / `.comment__acts` / `data-reply-toggle` 等必需断言；楼层号、引用块、`ThreadID` 渲染断言不变。
- `TestMD3TokensStaticGuard`（无豁免）继续通过，`md3_check.py` 全文件 0 违规。

## 规则与边界
- 无数据结构变更、无新增接口、无权限 / 限流 / 配额 / 导出导入格式变化。
- 评论区权限与边界不变：只限登录、1–500 字、最多 1 层回复、30 条/小时、站长可删任意 / 成员删自己的、纯文本无表情包。
- 从 v0.34.0 直接升级无需删库；从 v0.31.x 或更早升级仍需先删 `data/app.db`（v0.32.0 删除了 `comments.sticker` 列）。
- 版本号只在发版构建通过 `-X main.Version=v0.35.0` 注入，开发构建仍为 `dev`。

## 文档与测试
- `README.md` 更新当前版本、评论区功能描述、手测清单（v0.35.0）与版本历史；`SPEC.md` 升至 v3.55（§3.21 视觉重写为圆角卡片 + 论坛楼层、§3.24 形状加卡片 16px 产品偏好例外、§10 偏离说明）；`docs/CHANGELOG.md` 新增 v3.54 与 v3.55；`docs/API.md` 无接口变化，未改。
- 测试：`comments_floor_test.go` 静态守卫同步（见上）；新增工作区 Playwright 脚本 `verify_v0354_ui.py`（桌面 + 手机 360/390/412 + 深色 55 项断言）。

## 验证
- `gofmt -l .` 无输出；`go vet ./...` 与 `staticcheck ./...` 均 0 告警。
- `go test ./... -count=1 -cover` 全过；覆盖率门禁通过：cmd/jotty 76.8%、internal/ai 78.9%、auth 67.0%、config 72.6%、db 70.8%、markdown 87.5%、media 73.3%、ops 70.1%、server 74.8%、updater 68.4%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14；`pjax.js` gzip 8141 B（预算 8192 B，余 51 B）；`scripts/e2e/smoke.py` 46/46。
- Playwright 实拍：`verify_v0354_ui.py` 55/55（桌面：笔记卡片 / 编辑器 / 评论区 16px、评论卡片同底色、圆形头像、回复 / 删除同行、回复框默认隐藏、点开整宽 + 自动聚焦 + 互斥 + 再点收起；手机 360 / 390 / 412：无横向溢出、卡片 16px、按钮同行中线差 ≤1px、正文左对齐、操作按钮高度 ≥32 / 34、发送按钮右对齐、圆形头像、回复框整宽且聚焦；深色：非纯黑、无溢出、无 pageerror）；`verify_v0352_ui.py` 109/109（computed 字号 / 圆角审计）。截图见工作区 `shots_v0354_ui/` 与 `shots_comments/`。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译（注入 `v0.35.0`）通过；`bash -n install.sh` 通过。

---

# Jotty v0.34.0（AI 随机节奏与兼容加固 + 评论区论坛楼层 + MD3 token 全量收敛）

本版把 AI 角色的固定节拍改成区间随机（轮班与发帖都随机）、加固 OpenAI 兼容接口、评论区重做为紧凑论坛楼层，并把全站样式（含评论区）彻底收敛到 Material Design 3 token，同时修复后台 AI 人设表单输入框基线。**无数据库结构变更、无新增接口、无权限 / 限流 / 配额变化**，可从 v0.33.0 数据直接升级，无需删库。

## 背景
v0.33.0 之后用户依次反馈：AI 发笔记 / 评论的频率偏高且节奏固定，希望改成随机时间；检查 OpenAI 兼容接口与人设设置是否有问题；要求视觉严格按 Material Design 3（SPEC 新增 §3.24）；评论区在 v3.48 / v3.49 迭代为紧凑论坛楼层并确认保留；随后做了 MD3 合规清理，并修复桌面端 `/admin/ai` 新建人设「用户名」输入框因标签折行掉出同行基线的问题；最后把评论区也纳入 token 收敛。

## 新增 / 优化

### AI 角色随机节奏与兼容加固
- **随机轮班**：删除 `ai_tick_minutes` 固定节拍，新增设置 `ai_interval_min` / `ai_interval_max`（默认 30–180 分钟）；调度器每轮到点后在区间内随机取下一次轮班时间（`aiNextRound` 取代 `aiLastTick`）；关闭总开关清空待执行时间。
- **站点级随机发帖间隔**：新增 `ai_post_gap_min` / `ai_post_gap_max`（默认 240–720 分钟 = 4–12 小时）；任意角色自动发帖成功后把下次可发帖时间写回 `settings.ai_next_post_at`（跨重启保留），间隔内只评论不强行发帖；手动「发言一次 / 立即运行一轮」不受限；删除 `LastPersonaPostAt` 与 `aiPostCooldown`。
- **后台「节奏与预算」**：改为 4 个区间字段并校验最短 ≤ 最长；旧值不留兼容。
- **OpenAI 兼容客户端加固**：`base_url` 归一化（去末尾 `/` 与误贴的 `/chat/completions`，无路径自动补 `/v1`，保留查询串）；`content` 兼容字符串 / `null` / `[{type,text}]` 分片数组（`reasoning_content` 同）；网络错误 / 429 / 5xx 自动重试 1 次（400ms），400 / 401 不重试；错误信息解析 `error.message` 并按 rune 截断（不再切坏中文）；请求补 `Accept` 与 `User-Agent: jotty`。
- **人设表单修复**：创建 / 编辑人设参数非法时不再静默失败——创建表单补字段级错误位并把已填的用户名 / 显示名 / 数值 / 提示词原样回显、保持面板展开；编辑失败自动展开对应角色编辑区并把首个字段错误镜像到顶部提示；新建角色写库失败时回滚刚建的账号，避免孤儿账号。

### 评论区（紧凑论坛楼层）
- 全帖连续编号 `#1 / #2 / …` 右对齐，每条楼层用细分隔线隔开，无卡片、无阴影、无缩进导轨；回复显示「回复 @某某」引用块且不缩进；「回复 / 删除」为右下角小文字操作，展开回复表单时「删除」不跑位；从任意楼层回复都挂到所在顶层评论，仍只有 1 层回复；桌面 / 手机 360–412px、深色主题与 `prefers-reduced-motion` 同步适配。
- 顺带清理评论块前历史遗留的多余 `}`（Chromium 会因此吞掉紧随其后的规则）。

### MD3 合规清理与表单对齐
- **token 体系**：`web/static/css/app.css` 的 `:root` 定义全套 `--md-*` token——motion easing / duration（short / medium / long / extra-long）、shape scale（0 / 4 / 8 / 12 / 16 / 28 / 9999px）、elevation 0–5（M3 官方 box-shadow，主题无关）、15 级 type scale × size / line / weight / track；语义别名 `--r-*` / `--dur-*` / `--ease-*` 全部指向 `--md-*`。
- **存量清零**：散值圆角、非 M3 字号 / 字重 / 字距、非 token 时长、旧缓动曲线（含内联 `cubic-bezier`）与原始阴影全部替换为 token（状态层统一 hover 8% / pressed 10%），**含评论区**（楼层头像圆角、楼层号 / 时间 / 作者名 / 正文 / 引用 / AI 标签字号与行高）。
- **组件**：`<select>` 改 M3 exposed dropdown（隐藏原生箭头、尾部 `expand_more` 图标）；`/admin/ai` 多列表单改用 CSS subgrid，让「标签 / 输入框 / 错误提示」共享行轨道——桌面端「用户名」标签折成两行时 6 个输入框仍在同一水平线（不支持 subgrid 的浏览器回退标签底对齐）；修复 `.tl-group__head` 未声明字号导致手机端 h2 渲染为 21px 的问题。
- **静态守卫**：新增 `internal/server/md3_tokens_test.go`，非 token 定义区出现散值 / 非 M3 时长 / 原始缓动 / 原始阴影即失败，并断言 token 声明、`.select-field*`、subgrid 规则存在。

## 规则与边界
- 无数据结构变更；新的 AI 节奏设置存 `settings` 键值，旧库直接可用（旧 `ai_tick_minutes` 不再读取）；无新增接口、无权限 / 限流 / 配额 / 导出导入格式变化。
- 评论区权限（只限登录、1–500 字、1 层回复、30 条/小时）与操作边界不变。
- MD3 允许的有意偏离仍只有 4 条：无顶栏、自定义侧栏 / 抽屉、紧凑论坛楼层布局、编辑器底部操作行。
- 版本号只在发版构建通过 `-X main.Version=v0.34.0` 注入，开发构建仍为 `dev`。
- 从 v0.33.0 直接升级无需删库；从 v0.31.x 或更早升级仍需先删 `data/app.db`（v0.32.0 删除了 `comments.sticker` 列）。

## 文档与测试
- `README.md` 更新当前版本、AI / 评论区功能描述、手测清单（v0.34.0，新增 AI 随机节奏、表单与下拉框、MD3 视觉抽检）与版本历史；`SPEC.md` 升至 v3.53（§3.24 存量收敛改为已清零并记录 token / exposed dropdown / subgrid，§10 偏离说明）；`docs/CHANGELOG.md` 新增 v3.48–v3.53；`docs/API.md` 无接口变化，未改。
- 测试：`internal/ai/client_test.go` 扩充（URL 归一化 / 分片 content / 重试 / 401 不重试 / 错误体 / rune 截断）；新增 `ai_frequency_test.go`（随机轮班窗口、发帖间隔窗口、调度器随机排期）、`ai_persona_form_test.go`（失败创建保留输入、失败编辑重新展开）、`comments_floor_test.go`（论坛楼层静态守卫与渲染）、`md3_tokens_test.go`（MD3 token 静态守卫）；`home_pagination_test.go` 的 CSS 守卫随 320ms→300ms（M3 medium2）同步调整。

## 验证
- `gofmt -l .` 无输出；`go vet ./...` 与 `staticcheck ./...` 均 0 告警。
- `go test ./... -count=1 -cover` 全过；覆盖率门禁通过：cmd/jotty 76.8%、internal/ai 78.9%、auth 67.0%、config 72.6%、db 70.8%、markdown 87.5%、media 73.3%、ops 70.1%、server 74.7%、updater 68.4%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14；`pjax.js` gzip 8141 B（预算 8192 B，余 51 B）；`scripts/e2e/smoke.py` 46/46。
- Playwright 实拍：`verify_v0352_ui.py` 109/109（桌面 8 页 + 手机 360 / 390 / 412 × 5 页含评论区的 computed 字号 / 圆角审计；断言每页实际呈现 ≥3 种字号且最大 ≥22px；`/admin/ai` 新建 6 个 / 编辑 4 个输入框基线差 ≤1px、错误可见；`/admin/members` select `appearance: none` / 圆角 4px / 高 ≥44 / 箭头在框内；深色 3 页、无溢出、无 pageerror）；`verify_v0351_ui.py` 23/23（AI 节奏区间字段、保存回显、交叉校验与表单错误可见性）。截图保留在工作区 `shots_v0352_ui/` 与 `shots_v0351_ui/`。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译（注入 `v0.34.0`）通过：21,942,535 B / 20,316,423 B；`bash -n install.sh` 通过。

---

# Jotty v0.33.0（评论区视觉重做）

本版把评论区从「规整」推进到「有层次」：时间线卡片、胶囊操作、清晰嵌套回复。**无数据库结构变更、无新增接口、无权限 / 限流 / 配额变化**，可从 v0.32.1 数据直接升级，无需删库。

## 背景
用户验收 v0.32.1 后指出评论区虽已修好第一版对齐硬伤（发表按钮贴评论、回复 / 删除不对齐），但「还没漂亮」，要求继续打磨到「一下惊艳」。本版在不触碰评论权限、层级、限流与数据结构的前提下，只重做详情页评论区的视觉语言。

## 新增 / 优化
- **时间线卡片布局**：顶层评论成为独立 surface 卡片；评论列表左侧增加一条渐变脊线，每条顶层评论有一个节点，AI 评论节点高亮；嵌套回复 `.comment-replies` 用肘线连接到主脊线，不再像悬浮文本。
- **操作胶囊**：「回复 / 删除」统一为 30px 高图标胶囊，闭合 `<details>` 固定 30px、展开才向下生长；操作行改 grid（回复左列、删除右列），实拍发现并修复了 flex 居中在展开时会把「删除」推到展开框中部的问题，现在闭合 / 展开两态顶边与底边都严格对齐。
- **身份与正文层次**：头像改 MD3 圆角方形；名字、头衔 / 徽标、AI 标签、时间用 `·` 分隔；AI 评论的头像、节点与 `ai-tag` 统一使用主色容器色。
- **输入区与标题区**：评论输入框卡片化，聚焦时显示焦点环；标题下加分隔线，评论数改为主色容器胶囊；评论区顶部加一条轻量品牌色渐变细线。
- **移动端与降级**：360 / 390 / 412px 单独收紧脊线、节点、头像和内边距；`prefers-reduced-motion: reduce` 下取消 hover 位移，只保留静态层次。
- **图标**：`web/templates/partials/icons.html` 新增 `i-reply`；回复 / 删除按钮接入 `icon--xs`，`.btn` 结构未动，不触发 v3.11 按钮规范测试。

## 规则与边界
- 无数据结构变更、无权限 / 限流 / 配额变化、无新增接口、无导出导入格式变化。
- 评论仍是纯文本、1–500 字、最多 1 层回复、30 条/小时；表情包继续保持移除状态。
- 从 v0.32.1 直接升级无需删库；从 v0.31.x 或更早升级仍需先删 `data/app.db`（v0.32.0 删除了 `comments.sticker` 列）。

## 文档与测试
- `README.md` 更新当前版本、评论区功能描述、手测清单（v0.33.0）与版本历史；`SPEC.md` 升至 v3.47，§3.21 增加 v3.47 视觉规范，§11 新增变更记录；`docs/API.md` 无接口变化，未改。
- 新增 `i-reply` 图标定义；静态断言覆盖脊线、节点、卡片、肘线、30px 胶囊、展开态高度、reduced-motion、图标定义与两处删除按钮图标引用（10/10）。

## 验证
- `gofmt -l .` 无输出；`go vet ./...` 与 `staticcheck ./...` 均 0 告警。
- `go test ./... -count=1 -cover` 全过；覆盖率门禁通过：cmd/jotty 76.8%、internal/ai 65.2%、auth 67.0%、config 72.6%、db 70.8%、markdown 87.5%、media 73.3%、ops 70.1%、server 73.6%、updater 68.4%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14；`pjax.js` gzip 8141 B（预算 8192 B，余 51 B）；`scripts/e2e/smoke.py` 46/46。
- Playwright 定向实拍 `verify_v0330_ui.py` 31/31：桌面 1440×900 评论发表 / 单层回复 / 访客登录提示 / 卡片与脊线 / 节点 / 肘线 / 30px 胶囊 / 展开态对齐 / 表单焦点环；手机 360 / 390 / 412px 无横向滚动且回复 / 删除顶底对齐；`prefers-reduced-motion` 下 hover 位移取消；无 pageerror。截图保留在工作区 `shots_v0330_ui/`。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译通过（21,909,767 B / 20,250,887 B，未注入版本号）；`bash -n install.sh` 通过。

---

# Jotty v0.32.1（AI 回复解析兼容加固）

本版修复 AI 角色偶发「模型未返回可用内容」的误判，属纯容错加固。**无数据库结构变更、无新增接口**，可从 v0.32.0 数据直接升级，无需删库。

## 背景
用户后台「最近调用记录」出现 `失败：模型未返回可用内容`，且发笔记 / 评论均有发生。探针复现确认两处兼容性缺陷：模型若返回 `{"content":"..."}`（而非约定的 `{"text":"..."}`），或思考链模型把正文放进 `reasoning_content` 而 `content` 为空，原代码会把有内容的回复判为失败并丢弃。

## 修复
- **client 响应解析**（`internal/ai/client.go`）：`chatResponse.Message` 增加 `reasoning_content` 字段；当 `content` 为空时回退读取 `reasoning_content`，不再丢弃思考链模型的回复。`ChatResult` 新增 `Raw` 字段保留原始返回片段供诊断。
- **回复解析**（`internal/server/ai_scheduler.go`）：`parseAIOutput` 除 `text` 外兼容 `content` / `message` / `reply` 字段（按优先级取第一个非空），`text` 仍优先。
- **失败可诊断**：解析失败时把模型原始返回片段（折叠换行、截 80 字）附在错误文案后，写入 `ai_runs` 并在后台调用记录显示，例如「模型未返回可用内容（原始返回：{"content":""}…）」。以后失败一眼可辨是模型格式问题还是真的空回复。

## 规则与边界
- 无数据结构变更、无权限 / 限流 / 配额变化、无新增接口。
- 不影响正常回复路径：标准 `{"text":"..."}` 与纯文本回复行为不变；`content` 非空时不会被 `reasoning_content` 覆盖。
- 从 v0.32.0 直接升级无需删库；从 v0.31.x 或更早升级仍需先删 `data/app.db`（v0.32.0 删除了 `comments.sticker` 列）。

## 文档与测试
- `README.md` 更新当前版本、手测清单（v0.32.1）与版本历史；`SPEC.md` 升至 v3.46；`docs/API.md` 无接口变化，未改。
- 新增 `TestChatContentAndReasoningFallback`（client 4 例）、`TestAIRunRoundCompatibleReplies`（端到端 2 例：content 别名字段 / reasoning_content-only 均能成功发帖）；`TestParseAIOutputAndClient` 补别名字段、优先级与失败文案断言。

## 验证
- `gofmt -l .` 无输出；`go vet ./...` 与 `staticcheck ./...` 均 0 告警。
- `go test ./... -count=1 -cover` 全部通过；覆盖率门禁通过（internal/ai 65.2%、server 73.6%）。
- `node --check` 通过；`core.test` 14/14；`pjax.js` gzip 8141 B（预算 8192 B）；`smoke.py` 46/46。
- Playwright：`v0342` 42/42、`deep_audit` 38/38、`bugfixes` 11/11，均无 pageerror。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译通过；`bash -n install.sh` 通过。

---

# Jotty v0.32.0（徽标按钮修复 + 跳转评论入口 + 移除表情包）

本版修复成员管理页按钮失效问题，新增笔记菜单的评论区入口，并按用户要求彻底移除评论区表情包。**有数据库结构变更（删除 `comments.sticker` 列），无新增接口**。项目不做数据兼容，升级需删 `data/app.db` 重建。

## 修复
- **成员管理「管理徽标 / 管理头衔」按钮连续 pjax 后点击无反应**：根因是 `initAdminMembers()` 把 dialog 节点存进闭包，pjax 用 DOM morph 替换 dialog（因徽标 / 头衔列表变化）后 `[data-members-root]` 被保留、`bindOnce` 短路，闭包持有已脱离文档的旧节点，`showModal()` 抛 `element is not in a Document`。改为点击时从 document 实时查询 dialog + `isConnected` 兜底，关闭 / 保存按钮改 document 级事件委托。系统性诊断确认只有成员管理页中招，徽标 / 头衔管理页与导出页 dialog 均安全；本修复同时修好了头衔按钮。

## 新增 / 优化
- **笔记 ⋮ 菜单新增「查看评论」**：点击跳转到详情页 `#comments` 评论区。首页 SSR 卡片、详情页卡片、以及刚发布时 JS 动态生成的卡片（发布成功后回填 `/m/{id}#comments`）均已覆盖。

## 移除
- **评论区表情包彻底移除**：删除用户表情选择 UI、`comments.sticker` 列（`db.go` + `schema_test.go`）、`internal/ai/stickers.go`、8 个 `/assets/stickers/*.svg`、`store.Comment.Sticker` 与 `CreateComment` 签名、`handlers_comments` 的 `StickerView` / 校验、`handlers_ai` / `handlers_public` 的 `Stickers` 字段、AI 调度器 `parseAIOutput` 的 sticker 返回值与提示词表情清单、相关 CSS 与测试。评论改为纯文本（1–500 字），AI 评论不再带表情。

## 规则与边界
- **数据结构变更**：`comments` 表删除 `sticker` 列。**升级必须删 `data/app.db` 重建**（SQLite 不自动删列，项目不做数据兼容）；从 v0.29.x 或更早版本升级同样需删库。
- 无权限 / 限流 / 配额变化（评论仍限登录、单层回复、30 条/小时、站长可删任意），无新增接口。
- 安全复核：admin 路由全挂 `mwOwner`、全局 `mwCSRF`；头像用随机 media key（无路径穿越）；评论正文模板自动转义（无 XSS）；`CreateComment` 校验父评论同笔记且单层；一键更新资产名代码写死 + SHA256 强制校验 + 超时 + 大小限制 + 原子替换。未发现安全漏洞。

## 深度体检（针对 v0.30.0 新增代码的专项复查）
- 用户担忧上次会话一次写入 5032 行 / 46 文件可能藏 bug，故做四维体检：① 真实浏览器深度交互（连续 2 轮 pjax 遍历 14 页签后逐页点 dialog、评论发表→回复→删除、AI 角色预设→创建→编辑→头像→话题卡、移动端 360px 六页无溢出、pageerror 监控）全部通过；② 安全边界审查未发现漏洞；③ 静态检查 0 告警；④ 并发代码审查（调度器 stop channel 幂等关闭 + done 超时 + 各 mutex 齐备）无静态可辨问题。**未发现上次会话的新运行时 bug。**
- 覆盖限制（如实记录）：本机无 gcc，`go test -race` 未能执行，并发维度仅做代码审查，无动态竞态验证。

## 文档与测试
- `README.md` 更新当前版本、手测清单（v0.32.0，标注需删库）与版本历史；`SPEC.md` 功能描述同步（表情包移除、菜单入口）并升至 v3.45；`docs/API.md` 无接口变化，未改。
- 新增 `verify_deep_audit.py`（四维体检综合脚本，38/38）与 `verify_bugfixes_ui.py`（三处改动定向验证，11/11）；更新 `verify_v0342_ui.py`（删 5 项表情包断言，47→42）。

## 验证
- `gofmt -l .` 无输出；`go vet ./...` 与 `staticcheck ./...` 均 0 告警。
- `go test ./... -count=1 -cover` 全部通过；覆盖率门禁通过（server 73.5%）。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14；`pjax.js` gzip 8141 B（预算 8192 B，余 51 B）；`smoke.py` 46/46。
- Playwright：`verify_deep_audit.py` 38/38、`verify_bugfixes_ui.py` 11/11、`verify_handoff_fixes_ui.py` 11/11、`verify_v0342_ui.py` 42/42，均无 pageerror。
- `CGO_ENABLED=0` linux amd64 / arm64 交叉编译通过；`bash -n install.sh` 通过。

---

# Jotty v0.31.0（后台页签重排 + AI 头像按钮 MD 化 + 文案修正）

本版是 v0.30.0 之后的 UI 优化与文案修复版本，按 0.x 语义升 minor。**无数据库结构变更、无新增接口**，可直接在 v0.30.0 的数据上升级，无需删库。

## 新增 / 优化

### 后台导航
- 14 个后台页签按功能分组重排：概览 → 站点 → 外观 → 存储 → 系统 → 更新（设置类）→ 成员 → 头衔 → 徽标（用户类）→ 内容 → 回收站 → AI 角色（内容类）→ 导出 → 日志（运维类）。
- 导航指示条跟随当前页签重新定位，切换交互与 pjax 行为不变。

### AI 角色头像
- 「更换头像」从原生文件选择框改为全站一致的 MD 风格：点「选择图片」按钮弹出系统文件选择框，选中后回显文件名，再点「上传头像」提交。
- 上传 / 重置的 CSRF、multipart 与闪信链路完全不变；按钮为真实 `<button>`，键盘可访问。

## 修复
- `install.sh` 更新成功提示去掉过时的「数据库迁移已在启动时自动完成」（当前实现无迁移），改为提示表结构有变更时需按发版说明删 `data/app.db` 重建。
- `.gitignore` 纳入 `coverage.txt`（覆盖率生成物，避免误提交）。

## 规则与边界
- 无数据结构变更、无权限 / 限流 / 配额变化、无新增接口；从 v0.30.0 升级不会丢数据。
- 从 v0.29.x 或更早版本升级仍需先删 `data/app.db` 重建：v0.30.0 新增的 5 张表不会自动迁移。

## 文档与测试
- `README.md` 更新当前版本、手测清单（v0.31.0）与版本历史；`SPEC.md` 版本行与 §11 变更记录升至 v3.44；`docs/API.md` 无接口变化，未改。
- 新增定向 Playwright 脚本 `verify_handoff_fixes_ui.py`（页签顺序、隐藏原生 input、MD 按钮触发文件选择、文件名回显、双端无横向滚动、无 pageerror）。

## 验证
- `gofmt -l .` 无输出；`go vet ./...` 与 `staticcheck ./...` 均 0 告警。
- `go test ./... -count=1 -cover` 全部通过；覆盖率门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 87.5%、media 73.3%、ops 70.1%、server 73.6%、updater 68.4%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8141 B（预算 8192 B，余量 51 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍（桌面 1440×900 + 手机 390）：v0.30.0 回归 `verify_v0342_ui.py` 47/47（含头像上传 / 重置全流程）；本次定向 `verify_handoff_fixes_ui.py` 11/11，均无横向滚动、无 pageerror。
- linux/amd64 与 linux/arm64 交叉编译通过；`bash -n install.sh` 通过。

## 获取 / 升级
- 已有站点（v0.30.0）：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.31.0`，无需删库。
- 新安装：使用 Release 资产 `install.sh`，或用对应架构二进制与 `jotty.service` 手动部署。

---

# Jotty v0.30.0（评论区 + AI 角色 + 后台一键更新）

本版是 v0.29.1 之后的功能版本，按 0.x 语义升 minor。一次性带来评论区、AI 角色体系和后台一键更新：**新增 5 张表、7 个设置项，旧库不会自动迁移**（项目不需要数据兼容），需删除 `data/app.db` 重建或全新安装。

## 新增

### 评论区
- 笔记详情页 `/m/{id}` 正文下方新增评论区：只限登录账号发表，访客看到登录提示；评论 1–500 字符，最多 1 层回复。
- 8 个内置原创 SVG 表情包（大哭 / 开心 / 沉思 / 摊手 / 龙娘兴奋 / 困了 / 点赞 / 流汗）走白名单校验，评论中的 AI 角色账号自动带「AI」小标签。
- 站长可删任意评论，成员只能删自己的；删除顶层评论时回复级联删除；每用户 30 条/小时限流，全部表单走 CSRF。

### AI 角色
- 后台新增「AI 角色」页 `/admin/ai`：共享一套 OpenAI 兼容模型配置（接口地址 / API Key / 模型），API Key 只写不读、留空保持、可勾选清除。
- 角色 1:1 绑定普通账号，可设人设、温度、`max_tokens`、每日主动发言上限、每日回复真人上限与启用状态；3 张预设人格卡（大肥鱼 / 小克 / 龙娘）一键填表，角色可上传自定义头像。
- 定时轮班 + 手动「立即运行一轮」+ 单角色「发言一次」；真人互动优先回复，AI 评论不触发其他 AI（防循环），自由行动会去站内公开笔记串门；带话题卡池、每日总调用上限（含失败请求）与最近 20 条调用记录。

### 后台一键更新
- 后台新增「更新」页 `/admin/update`（站长专属）：显示当前版本与最新 Release，支持「检查更新」和「一键更新到最新版」。
- 一键更新下载匹配平台的二进制、按 `SHA256SUMS` 校验、原子替换旧程序（保留 `jotty.bak`）并自动重启服务；页面轮询 `/__health`，恢复后自动回跳显示「更新完成」。
- `install.sh` 安装 / 更新把 `/opt/jotty` 设为 `root:jotty 0775`，使服务用户以后可自行替换程序文件，不必再进 SSH。

## 规则与边界

- 评论区：只限登录账号；最多 1 层回复；访客不能评论；表情包仅评论 / 回复可用，AI 笔记仍为纯文本。
- AI 角色：徽标由站长在后台发放；角色之间的评论不会互相触发，只有真人评论 / 回复会进入优先队列；模型调用失败时真人触发置为 `expired`，不会无限重试烧钱。
- 一键更新：仅 Linux / macOS 服务端支持原地重启（`syscall.Exec`）；Windows 构建可编译但按钮禁用并说明原因；`dev` / `ci-*` 开发版本不提供按钮。并发更新返回 409，更新失败时旧二进制不动。
- 已装机用户需先执行一次新版 `sudo jotty update`，或按页面提示执行 `sudo chown root:jotty /opt/jotty && sudo chmod 775 /opt/jotty`，否则后台按钮会提示目录不可写。
- 数据结构：新增 `comments`、`ai_personas`、`ai_topic_cards`、`ai_triggers`、`ai_runs` 五张表与 `ai_*` 设置；不做迁移，旧库删 `data/app.db` 重建。

## 文档与测试

- `SPEC.md` 升至 v3.43：新增 §3.21 评论区、§3.22 AI 角色、§3.23 后台一键更新，同步权限矩阵、数据模型与 §11。
- `README.md` 更新当前版本、功能特性、服务器手测清单（v0.30.0）与版本历史；`docs/API.md` 未改（评论与更新仅表单，未新增 `/api/v1` 端点）。
- 新增测试：`ai_comments_test.go`、`ai_presets_avatar_test.go`、`updater_test.go`、`update_test.go`、`update_page_test.go`、`update_apply_test.go`；`schema_test.go` 覆盖新表；Playwright 脚本 `verify_v0342_ui.py`、`verify_update_ui.py`。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 与 `staticcheck ./...` 均 0 告警。
- `go test ./... -count=1 -cover` 全部通过；覆盖率门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 87.5%、media 73.3%、ops 70.1%、server 73.6%、updater 68.4%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8141 B（预算 8192 B，余量 51 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍（桌面 1440×900 + 手机 390/360，无横向滚动、无 pageerror）：新功能 47/47、更新页 15/15，回归 v0.29.1 69/69、代码块 84/84、界面打磨 83/83。
- linux/amd64 与 linux/arm64 交叉编译通过；`bash -n install.sh` 通过。
- 本地为 Windows，一键更新的 Linux 原地重启闭环未做实机验证：流程通过注入重启钩子 + 假 Release 服务测试，Linux 二进制交叉编译通过。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.30.0`；按本版新增表结构删除 `data/app.db` 重建（项目不需要数据兼容）。更新后先在后台「更新」页检查当前版本，再按页面提示决定是否修复 `/opt/jotty` 目录权限以启用后台一键更新。
- 新安装：使用 Release 资产 `install.sh`，或用对应架构二进制与 `jotty.service` 手动部署。

---

# Jotty v0.29.1（审查问题修复：API 校验与文案 + 侧栏日历未来日期 + boot/next 加固）

本版是 v0.29.0 之后的修复版本：**无数据库结构变更、无页面结构重做**。逐条核对审查清单后修复了 5 项代码问题并补回归测试；其余 2 条（页脚备案号占位、注册开放无验证码）属于站点配置 / 策略，无需改代码，已在下方说明。

## 修复

### API v1
- **401 文案不再误导**：`GET /api/v1/*` 鉴权失败统一带 `WWW-Authenticate: Bearer realm="jotty"`，`message` 区分三种情况——未带 `Authorization` 头（`缺少 Authorization: Bearer 令牌`）、带了但不是 `Bearer ` 前缀（`Authorization 头格式应为 Bearer <令牌>`）、Bearer 为空 / 查库失败 / 令牌已吊销 / 账号被禁用（`令牌无效或已吊销`）。
- **`tag` 空值不再静默放行**：`GET /api/v1/memos` 传了 `tag` 但去掉 `#` 并去空白后为空或超过 30 字符时返回 `400 invalid_tag`（`tag 需为 1–30 个字符`）；未传 `tag` 仍不过滤。
- **`mine` 只认白名单**：`1` / `true` 只看自己，`0` / `false` / 留空不过滤，其他值（如 `yes`、`2`）返回 `400 invalid_mine`（`mine 只能是 1 / true / 0 / false`）。

### 界面与安全
- **侧栏月历未来日期不可点**：晚于今天的日期置灰为 `<span>`（无 `href`、`aria-disabled="true"`、`pointer-events: none`，透明度 0.38），不再渲染为 `/?date=…` 链接；当前月位于未来时「下个月」箭头渲染为禁用 `<span>`（无 `data-sidebar-cal-nav`），切到过去月份后恢复可点。
- **boot JSON `demo` 跟随安装状态**：原 `newBase` 硬编码 `DemoMode: true`，已安装站点的 `#jotty-boot` 也带 `"demo":true`；改为 `DemoMode: !a.Installed()`，已安装为 `false`，仅未安装预览为 `true`。
- **登录 `next` 加固**：`safeNext` 除拒绝 `//`、`/\`、换行外，逐字节拒绝 `< 0x20` 控制字符、`0x7f` 与反斜杠（防止 `/	/evil.example` 被浏览器剥掉制表符后退化成 `//evil.example`），不合法一律回落 `/`。

## 审查清单其余条目结论（非代码问题）
- **页脚备案号显示「123」**：`icp_number` / `police_number` 来自站点设置（后台「站点设置 → 备案信息」），代码无默认值；属于站点配置数据，站长自行修改或清空即可。
- **注册开放且无图形验证码**：注册由 `registration_open` 设置开关控制，已有每 IP 每小时 3 次的限流；属于站点策略，保持现状。

## 文档与测试
- `docs/API.md` 升至 v0.29.1：补充 401 三种文案说明、`tag` / `mine` 参数校验与 `invalid_mine` 错误码。
- `SPEC.md` 升至 **v3.41**：§3.1 月历补未来日期与下月箭头禁用规则；§3.18 补 401 文案区分与 `tag` / `mine` 参数校验；§11 新增 v3.41 条目。
- README 更新当前版本、手测清单（v0.29.1）与版本历史；RELEASE_NOTES 新增本段。
- 新增回归测试：`TestAPIReviewFixesAuthAndQueryParams`（`api_v1_test.go`）、`TestSafeNextRejectsOpenRedirects` / `TestLoginNextCannotRedirectOffSite` / `TestBootDemoFlagFollowsInstallState`（`server_test.go`）、`TestSidebarCalendarFutureDatesDisabled`（`render_shell_test.go`）。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、db 70.8%、markdown 87.5%、media 73.3%、ops 70.1%、server 75.2%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8141 B（预算 8192 B，余量 51 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍复核（桌面 1440×900 + 手机 390×844 / 360×800，浅色与深色）：v0.29.1 界面脚本 69/69（未来日期为 `<span>` 无 href / `pointer-events:none` / 透明度 0.38、数量 = 当月天数 − 今日、锁定的下月箭头不可点且点击不跳转、切上月后下月恢复可点再返回当前月、boot `demo:false`、无横向滚动、无 pageerror）；v0.29 代码块脚本 84/84、界面打磨脚本 83/83 回归通过。
- linux amd64 / arm64 交叉编译通过；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.29.1）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.29.1`（本版无数据库结构变更；如仍停留在 v0.28.0 及更早版本，请先看 v0.29.0 说明：旧库不再自动迁移，需删除 `data/app.db` 重建）。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.29.0（代码块语言标签与语法高亮 + 去兼容层与结构重构）

本版是 v0.28.0 之后的版本：**包含破坏性变更（不为兼容而兼容）**——数据库迁移历史与旧格式兼容层全部删除，导入只接受 `jotty-export-v2`，旧库不再自动迁移（需删除 `data/app.db` 重建，保留数据请先用 v0.28.0 导出再导入）。功能上，代码块升级为「顶栏（语言标签 + 右上角复制按钮）+ 代码区」并内置轻量语法高亮（无新增依赖）；同批清理死样式与死代码、收敛 23 个版本守卫测试、拆分 Go 与前端大文件。

## 新功能

### 代码块语言标签、复制按钮与语法高亮
- 渲染器重构代码块包裹：`.code-block__head`（左上角语言标签 `.code-block__lang` + 右上角复制按钮 `margin-left:auto`，两者同一行）+ `.code-block__body > pre`；未写语言不显示标签，复制按钮不再占用代码上方独立一行、不压住代码。
- 新增 `internal/markdown/highlight.go`（按语言拆分 `highlight_generic.go` / `highlight_markup.go` / `highlight_data.go`）：语言标签映射（JS / TS / GO / PYTHON 等短标签）+ 轻量词法器，覆盖 JS / TS / Go / Python / Bash / JSON / HTML / CSS / SQL / YAML / Diff / C 系 / Rust / Ruby / Lua / INI；未知语言仅转义；高亮前先反转义再逐 token 转义，防 XSS。
- `app.css` 新增顶栏 / 代码区布局、`--code-*` 浅色与深色语法 token 配色与 `.tok-*` 规则、手机 32px 复制按钮、打印隐藏顶栏；复制逻辑保持读取 `pre code` 的 `textContent`。

## 破坏性变更（移除数据兼容层）
- **数据库取消迁移历史**：`internal/db` 去掉 5 个迁移版本与 `schema_migrations`，压成单份最终 `schemaDDL`；`ensureSchema` 见 `titles` 表即跳过，新库首次启动在单事务内一次建全表；已有旧库不做结构迁移、不做运行时兜底，结构不符时请删除 `data/app.db` 重建（早期阶段）。删除 `migrationV2Run` / `migrationV5Run` 及迁移测试，新增 `schema_test.go`。
- **导入只接受 v2**：删除 `exportFormatV1` 与 v1 派生分支，`manifest.format` 非 `jotty-export-v2` 整体拒绝（`TestImportRejectsV1Archive` 断言 v1 旧包被拒且无副作用）。
- **标签不再兼容旧格式**：`store` 的 `decodeTags` 只解析 JSON、标签筛选只查 `memos.tags`（删 `legacyLike`）。
- **令牌作用域**：`api_tokens.scopes` 去掉 `DEFAULT 'memos:write'` 列默认值；创建令牌始终显式写入作用域。
- **死样式与死代码清理**：删除 `app.css` 中 v3.21 / v3.22 / v3.12 / v3.18 移除功能后残留、模板与 JS 已无引用的 `.topbar*`、`.brand` / `.brand__name`、`.avatar-chip*`、`.discover*`、`.search-page*`、`.field-search*`、`.tag-cloud*`、`.tag-filter*`、`.search-results`、`.tag-bar*` 规则及 `!important` 隐藏；`initTopbar` 更名为 `initBackToTop`（仅保留返回顶部 FAB 滚动显隐）；`RIPPLE_SELECTOR` 去掉 `.tag-filter`；`pjax.js` 容器守卫与打印隐藏列表去掉 `.topbar`。

## 结构重构（行为不变）
- **收敛版本守卫测试**：删除 `internal/server` 下 23 个 `v0*_test.go` / `v3*_test.go` 版本守卫文件（纯历史字面量 grep 守卫直接移除），行为 / 渲染断言迁入按功能命名的 `api_v1_test.go`、`badges_test.go`、`badges_system_test.go`、`export_import_test.go`、`render_ui_test.go`、`render_shell_test.go`、`tags_render_test.go`、`codeblock_test.go`、`test_helpers_test.go`；`internal/server` 测试文件 42 → 28。
- **Go 大文件拆分**：`server` 拆出 `middleware.go` / `render.go` / `routes.go` / `handlers_admin_site.go` / `handlers_admin_members.go` / `view_notes.go` / `view_demo.go` / `view_boot.go` / `admin_import_plan.go` / `handlers_settings.go` / `handlers_api_memos.go` / `handlers_media_ops.go` / `handlers_feed.go`；`store` 拆出 `titles.go` / `badges.go` / `sessions.go` / `import_plan.go` / `admin_export.go`；`markdown` 拆出 `highlight_generic.go` / `highlight_markup.go` / `highlight_data.go`。
- **前端 JS 拆分**：`app-editor.js` → `app-editor-format.js` / `app-editor-card.js` / `app-editor-images.js` / `app-editor-events.js`；`app-notes.js` → `app-reactions.js` / `app-dialogs.js`；`app-pages.js` → `app-pages-admin.js` / `app-pages-tools.js`。`layout.html` 脚本顺序与 `buttons_test.go` 的 `appJSParts`（16 项）同步；`pjax.js` 保持单 IIFE 不拆（gzip 8141 B，预算 8192 B）。

## 规则与边界
- 路由、权限、可见性、API 端点与导入导出 v2 格式本身均无变化；不可见资源仍一律 404。
- 本版无自动数据库迁移：旧库不自动改写；升级前 `jotty update` 仍会自动备份 `data/`。

## 文档与测试
- `SPEC.md` 升至 **v3.40**：同步 §1 数据库行与安装 / 更新措辞、§3.18–§3.20 的测试文件名与迁移 / v1 兼容表述、§7、§10 与 §11 变更记录（v3.39 条目标注 v0.29.0 已发布并追加上下文）。
- README 更新当前版本、仓库结构、手测清单（v0.29.0）与版本历史；`docs/API.md` 标题升至 v0.29.0 并删除旧令牌迁移兼容说明；RELEASE_NOTES 新增本段。
- 新增 `internal/markdown/highlight_test.go`（语言标签、各语言 token、未知语言仅转义、XSS 转义）与 `internal/db/schema_test.go`（全新库一次建全表、已有库不改动）；更新 `markdown_test.go`、`mobile_ui_test.go`、`api_v1_test.go`、`buttons_test.go` 等。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、db 70.8%、markdown 87.5%、media 73.3%、ops 70.1%、server 75.1%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8141 B（预算 8192 B，余量 51 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 双端实拍复核（桌面 1440×900 + 手机 390×844，含 reduced-motion）：v0.29 代码块脚本 84/84、界面打磨脚本 83/83、v0.28 回归脚本 193/193 全部通过；全程无 pageerror。
- linux amd64 / arm64 交叉编译通过；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.29.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.29.0`。**本版不再自动迁移旧库**：需要保留数据请先用 v0.28.0 在 `/admin/export` 导出，更新后停服务删除 `data/app.db` 再启动，按安装向导重建站长账号，再于 `/admin/import` 导入导出包（成员需在成员管理重置密码）；不需要旧数据时直接删除旧库重建即可。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.28.0（设置与后台无刷新保存 + 编辑器工具栏优化 + 代码块按钮）

本版是 v0.27.1 之后的体验版本：**无数据库迁移（仍为 v5）、无接口 / 路由 / 权限变更**。三块内容：① 账户设置与后台操作表单改为无刷新保存，保存后壳层身份区、站点名、页脚与主题即时同步；② 编辑器工具栏重构——新增「代码块」按钮、标题按钮显示当前级别并可直选 正文 / H1–H3、桌面保留全部按钮、手机低频按钮收进「更多」菜单、手机长按显示名称提示；③ 后台错误提示改为红色 alert 样式，并修复 pjax 连续删除笔记后卡片 ⋮ 菜单打不开的问题。

## 新功能

### 设置与后台无刷新保存
- 账户设置 5 个表单（显示名、用户名、密码、创建令牌、吊销令牌）与后台操作表单（头衔新建 / 编辑 / 删除 / 授予全体、徽标新建 / 编辑 / 删除 / 授予全体、成员配额 / 重置密码 / 禁用启用 / 删除、后台笔记删除、回收站恢复 / 彻底删除）加 `data-pjax-form`，走 pjax 表单模式：普通 POST 提交（CSRF 规则不变），成功后 303 回当前页并带 `ok` 参数，失败 400/422 原页渲染字段错误。
- 提交中提交按钮进入 busy 态（`data-jotty-submitting` / `is-busy` / `aria-busy` / `disabled`）防重复提交；替换后按 `name` 把服务端值回写到表单控件（密码框清空、复选框 / 单选 / 下拉同步、清理客户端临时 hidden 字段）；成功由 `.form-alert--success` 派发 Toast，失败保留输入并以错误 Toast 提示第一条字段错误；同页保存保持滚动位置。
- 壳层实时同步：侧栏显示名 / 头像 / 头衔 / 徽标、身份菜单、站点名、页脚说明与主题色在替换后立即更新；`/admin/site` 保存站点名 / 页脚后无需刷新即生效。
- 错误 Flash 样式：`PageBase.FlashKind` 区分 `success` / `error`，`title_taken`、`badge_taken`、`member_quota_invalid`、`token_limit` 等错误码渲染为红色 `form-alert--error`（`role="alert"`），其余为绿色 `form-alert--success`（`role="status"`）。
- 仍整页提交（有意保留）：登录 / 注册 / 登出、安装向导、导出下载、导入（multipart）、系统监听端口、头像上传与重置等带文件或跳转外部页面的表单。

### 编辑器工具栏
- 新增「代码块」按钮（`data-fmt="codeblock"`）：插入围栏代码块；有选区时以选区内容为块内代码、选区前后内容保留；无选区插入空代码块并把光标置于块内。行内代码按钮保留，`sup` / `sub`（上标 / 下标）纳入格式表。
- 标题按钮显示当前行级别（H1 / H2 / H3 徽标，正文时只显示图标），点击弹出菜单直选「正文 / 标题 1 / 标题 2 / 标题 3」；对当前行或选区各行去 `#{1,6} ` 前缀后按级别加前缀。
- 桌面 / 平板保留全部工具栏按钮；手机（<600px）一行只显示 7 个按钮——加粗、斜体、标题、引用、行内代码、代码块、「更多」——其余低频按钮（删除线、上标、下标、链接、无序 / 有序 / 任务清单、分割线、表格）收进「更多」弹出的 2 列 9 项菜单，每项带图标与文字，选择后生效并关闭；外部点击关闭菜单。
- 手机长按任意工具栏按钮 420ms 在其上方显示名称提示（`.toolbar-tip`），松开 / 滑动 / 滚动即隐藏；pjax 切换前自动清理。
- 修正 `.toolbar .tool-btn.toolbar__more-btn` 特异性，避免被通用 `.tool-btn { display: inline-flex }` 覆盖。

## 修复
- **pjax 后卡片 ⋮ 菜单打不开**：`portalNoteMenus` 在同一次遍历中同时遇到新 morph 进卡片的菜单与 body 下旧的同 id 门户副本，处理旧副本时 `remove()` 误删新节点，随后对已断连节点取 `parentElement` 为 `null` 抛错导致 `pjax-after` 中断。现在跳过已断连节点并在取父节点前判空。
- 菜单关闭逻辑统一由 `app-boot.js` 在 `jotty:pjax-before-swap` 调用 `hideToolbarTip()`，避免重复监听与截断问题。

## 规则与边界
- 权限、路由、API、数据库与导入导出格式均无变化；不可见资源仍一律 404。
- 本版无数据库迁移（仍为 v5），升级无需额外操作。

## 文档与测试
- `SPEC.md` 升至 **v3.38**：同步 §1 决策表（导航、首页发布）、§3.3 编辑器工具栏（代码块按钮、标题直选、手机「更多」菜单与长按提示）、§3.17 无刷新条款（表单模式、错误 Flash、仍整页提交的边界、门户修复）与 §11 变更记录。
- README 更新当前版本、功能特性、手测清单（v0.28.0）与版本历史；RELEASE_NOTES 新增本段。
- 新增 `internal/server/v038_test.go`：工具栏静态守卫（图标 symbol、模板标记、9 个更多菜单项、4 个标题直选、JS 函数与 CSS 规则）、pjax 表单守卫（各模板 `data-pjax-form` 计数、`data-jotty-submitting`、`pjaxSubmitForm`、`portalNoteMenus` 断连检查）、Flash 样式与错误码映射（含重复创建头衔的 303 → 红色 alert 实测）。
- 更新 `internal/server/v0205_test.go` 的 flash partial 断言（条件类与 `FlashKind`）。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、server 74.9%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8150 B（预算 8192 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 双端实拍复核（桌面 1440×900 + 手机 390×844，含 reduced-motion）：193/193 检查通过，覆盖设置与后台无刷新保存、字段错误与红色 Toast、壳层同步、滚动保持、前进后退仍为 pjax、桌面 15 按钮与标题直选 / 代码块、手机 7 按钮 + 「更多」9 项 + 长按提示；v3.37 移动端回归脚本 83/83 通过；全程无 pageerror。
- linux amd64 / arm64 交叉编译通过；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.28.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.28.0`；本版无数据库迁移，升级前仍会自动备份，笔记 / 成员 / 头像 / 头衔 / 徽标 / 令牌保持不变。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.27.1（移动端修复 + 可见性文案与全站文案精简）

本版是 v0.27.0 之后的修复版本：**无新功能、无数据库迁移（仍为 v5）、无接口变更**。包含三处实机问题修复与一轮全站文案精简：手机端点击表情反应不再出现溢出的浅色方块 / 光斑；手机端编辑器「可见性」菜单不再超出屏幕；后台「回到首页」按钮与账户设置页对齐；可见性菜单三项标签精简为「公开 / 登录可见 / 仅自己可见」并去掉副标题说明，同时精简模板、前端提示、错误页、README、SPEC 与 API 文档中的冗长文案。

## 修复

### 手机端表情反应溢出光斑
- 根因：`web/static/js/app.js` 的 `RIPPLE_SELECTOR` 包含 `.reaction-pill`，点击时把 `.ripple` 涟漪节点（直径约胶囊高度 ×1.15、动画放大到 2.6 倍）插入没有裁剪的小胶囊，溢出成大片淡色圆斑 / 方块。
- 修复：`RIPPLE_SELECTOR` 移除 `.reaction-pill`（胶囊保留自身的 pill-pop 与 emoji-bounce 动效）；`.reaction-pill` 增加 `overflow: hidden` 与 `-webkit-tap-highlight-color: transparent`；普通按钮 / 菜单 / 卡片 ⋮ 等涟漪效果保持不变。

### 手机端可见性菜单超出屏幕
- 根因：`.vis-menu` 相对编辑器底栏右侧的 `.vis-picker` 左对齐定位，窄屏下向右溢出视口，且 JS 打开时未做视口钳制。
- 修复：`web/static/js/app-editor.js` 新增 `positionVisMenu(editor)`——按 `menu.offsetWidth` 与 `[data-vis-picker]` 视口左缘计算，把菜单钳制在左右各 ≥12px 内（打开时调用，`resize` 时对所有打开的菜单重算）；桌面保持与按钮左对齐；主编辑器与行内编辑器均生效；打开动画的 `scale()` 不影响测量（使用 `offsetWidth` 而非 `getBoundingClientRect` 宽度）。

### 后台「回到首页」按钮对齐
- 后台页头改为「标题行 + 右侧操作区」两行结构（`admin-head__top`），「回到首页」按钮标记与账户设置页完全一致（`.page-head__actions` 内 tonal 小按钮），桌面与设置页右缩进、高度、垂直居中一致，手机全宽；删除旧的 `.admin-head__row` / `.admin-head__home` 样式。

## 文案精简

### 可见性标签
- 编辑器可见性菜单三项统一为「公开 / 登录可见 / 仅自己可见」，**移除每项下方的副标题说明**；`VisibilityOption` 删除 `Desc` 字段，模板只渲染 `.menu__title`，`app.css` 删除不再使用的 `.menu__desc`，`app-editor.js` 的 `visMeta`、`visibilityMeta`（卡片标签 / `aria-label`）、演示笔记、后台说明与 SPEC / API 文档全部同步。
- 编辑器底栏胶囊按钮在选中后显示新标签；卡片上「登录可见 / 仅自己可见」小标签文案同步，权限与 404 行为完全不变。

### 全站去啰嗦
- 模板（登录 / 注册 / 找回 / 安装向导 / 首页 / 回收站 / 账户设置 / 后台概览、日志、内容、回收站、徽标、头衔、成员、导出、存储、站点、外观、系统）的页头副标题、提示条、规则列表、空态与规则说明全面收紧；徽标 / 头衔规则各从 5–6 条合并为 3 条，导出页去掉重复说明与冗余提示。
- 前端确认对话框与提示（成员管理、令牌、回收站、笔记、配额、授予全体、吊销令牌等）缩短；演示模式提示缩短；`app.go` 错误页说明、`handlers_auth.go` 注册限制、`admin_m4.go` 导出说明、`handlers_admin.go` 统计卡提示精简。
- 首页空态区分访客与已登录：已登录显示「还没有笔记，写点什么吧。」，访客显示「登录后即可在顶部记录想法。」。
- 侧栏搜索占位改为「搜索笔记、标签或作者」。
- `README.md` 整体收紧（简介、功能特性、安装 / 日常管理 / 配置 / 安全提示 / 已知限制 / FAQ / 手测清单 / 版本历史），保留全部命令、配置与安全提示；`SPEC.md` 同步术语并升版。

## 规则与边界
- 权限、路由、API、数据库与导入导出格式均无变化；不可见资源仍一律 404，站长仍不能查看或删除他人「仅自己可见」笔记。
- 本版无数据库迁移（仍为 v5），升级无需额外操作。

## 文档与测试
- `SPEC.md` 升至 **v3.36**：记录 v0.27.1 的移动端修复、后台页头对齐与 v3.35 文案精简；同步 §3.3 可见性菜单描述与 §11 变更记录。
- README 更新当前版本、手测清单（v0.27.1）与版本历史；RELEASE_NOTES 新增本段；`docs/API.md` 术语同步；新增仓库根 `AGENTS.md` 开发规范。
- 新增 `internal/server/mobile_ui_test.go`：静态守卫 `RIPPLE_SELECTOR` 不含 `.reaction-pill`、`.reaction-pill` 裁剪与点击高亮关闭、`positionVisMenu` 的钳制调用与 resize 重算。
- 新增 `internal/server/copy_ui_test.go`：静态守卫 `VisibilityOptions` 三项值与标签、菜单无 `menu__desc`、占位符与文档新术语。
- `internal/server/v0200_test.go` 更新后台页头「回到首页」的静态与页面断言。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、server 74.9%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8135 B（预算 8192 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍复核桌面 1440×900 + 手机 390×844：手机表情胶囊不注入 `.ripple` 且裁剪、visibility 菜单四边在视口内（含 320px resize、行内编辑器）、可见性菜单三项标签为「公开 / 登录可见 / 仅自己可见」且无副标题、12 个后台页面与设置页文案 / 无横向滚动 / 无 pageerror、访客与已登录首页空态、reduced-motion；三项专项脚本分别 62/62（移动端修复）、88/88（文案精简）、27/27（后台回到首页）全部通过。
- linux amd64 / arm64 交叉编译通过；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.27.1）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.27.1`；本版无数据库迁移，升级前仍会自动备份，笔记 / 成员 / 头像 / 头衔 / 徽标 / 令牌保持不变。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.27.0（「站长」并入徽标库成为系统徽标 + 图标扩充）

本版把站长的「站长」标识从角色固定标签改为徽标库中的**系统内置徽标**：它像普通徽标一样展示、摘下与重戴，但自动内置、仅站长持有与佩戴、不可删除 / 改名 / 授予他人（颜色与图标可在后台调整）。同时站长也严格只佩戴 1 枚徽标——佩戴自定义徽标或选择「不显示徽标」时不再显示「站长」。头衔 / 徽标共用的内置图标由 27 个扩充到 59 个（含「无图标」共 60 项）。本版新增**数据库迁移 v5**（`badges.system` 列 + 老站数据迁移），并移除 v0.26.1 的独立站长身份标识开关、`POST /settings/owner-badge` 接口与 `owner_badge_hidden` 设置 / 导出字段。

## 新增

### 系统徽标「站长」
- 徽标库新增 `system` 标记（迁移 v5：`ALTER TABLE badges ADD COLUMN system INTEGER NOT NULL DEFAULT 0` + 数据迁移）。
- 默认系统徽标：名称「站长」、颜色 `amber`（金色）、图标 `admin_panel_settings`（管理员）；不计入可新建普通徽标数量之外的「额外项」——与普通徽标共用 50 个上限，始终存在。
- 初始建站（网页安装向导 / `jotty init` 的 `CreateOwnerTx`）自动创建系统徽标、授予站长并默认佩戴。
- 老站升级迁移（v5）：已有名为「站长」的普通徽标提升为系统徽标（保留原颜色 / 图标，撤销其他成员的授予）；否则新建系统徽标并授予站长；老站 `owner_badge_hidden=1` 时保留授予但不自动佩戴；站长原本佩戴自定义徽标时保留自定义徽标并强制授予系统徽标；无 owner 的库暂不创建（建出 owner 时自动补建）；旧 `owner_badge_hidden` 设置行删除。
- 系统徽标规则（store 层 + HTTP 层双重拦截）：不可删除、不可改名（`UpdateBadge` 仅允许调整颜色与内置图标）、不可「授予全体」；仅站长可持有与佩戴；`SaveUserBadges` 对站长强制保留系统徽标授予、对普通成员授予 / 佩戴系统徽标返回 `ErrBadgeSystem`；`SetUserWornBadge` 同样拒绝非站长佩戴。错误码 `badge_system`，页面提示「系统徽标「站长」仅站长可佩戴，不可改名、删除或授予他人（可调整颜色与图标）」。
- 全站展示统一走普通徽标 chip（`badge-chip badge-chip--amber` / `title="徽标：站长"`），删除 `owner-badge` 独立标记、模板 `ShowOwnerBadge` / `OwnerBadgeVisible`、`data-owner-mark-*` 与 `.owner-badge` / `.owner-mark-pref*` 样式。

### 站长单徽标规则
- 站长与普通成员一样严格只佩戴 1 枚徽标：在账户设置「我的徽标」从全库徽标中点选「站长」/ 自定义徽标 / 「不显示徽标」即保存；佩戴自定义徽标或「不显示徽标」时全站不再显示「站长」。
- 后台成员管理「管理徽标」对话框仅站长自身行显示系统徽标行（授予锁定不可取消，可勾选 / 取消佩戴）；普通成员行不显示系统徽标行。
- 移除 v0.26.1 的「站长身份标识」区、`POST /settings/owner-badge`、`showOwnerBadge` / `ownerBadgeHidden`、`owner_badge_visible` 表单字段与审计 `owner_badge.toggle`。

### 后台徽标管理
- 系统徽标卡片显示「系统内置 · 不可删除 / 改名 / 授予他人」说明，不渲染「授予全体」「删除」按钮，保留「编辑」；编辑对话框名称只读并提示「系统徽标不可改名，仅可调整颜色与内置图标」。
- 规则说明更新：系统徽标自动内置、仅站长持有 / 佩戴、不可删除改名或授予全体、可改颜色与图标；严格 1 枚；普通徽标授予全体与删除清理。

### 头衔 / 徽标图标扩充
- `BadgeIconOptions` 由 28 项（无图标 + 27 个）扩充为 60 项（无图标 + 59 个），头衔与徽标共用。
- 新增 32 个 stroke 图标 symbol（sprite 共 107 个 `<symbol>`）：`admin_panel_settings`（管理员）、皇冠、奖杯、奖章、钻石、火箭、火焰、云朵、月亮、太阳、咖啡、音乐、耳机、书本、学校、画笔、相机、电影、游戏、宠物、花朵、指南针、定位、礼物、铃铛、灯泡、科学、终端、蛋糕、羽毛、叶子、虫子。

### 导出 / 导入
- 导出 `badges.json` 的系统徽标带 `"system": true`，`users_public.json` 的当前 / 已授予徽标同样带 `"system": true`；`manifest.json` 移除 `owner_badge_hidden`。
- 导入（`POST /admin/import`）：`system: true` 或名为「站长」的条目映射到本地系统徽标（`ImportCatalog.System`），不占徽标上限、不产生第二个系统徽标；普通成员的该系统徽标授予与佩戴一律剥离，仅当前 owner 持有；站长在包中显式佩戴自定义徽标时恢复该徽标（覆盖默认系统徽标），否则保持默认系统徽标。

## 文档与测试
- `SPEC.md` 升至 **v3.34**：§3.19 改写「站长」为系统徽标并补充单徽标、图标 60 项与迁移 v5；§3.20 补充系统徽标导出导入；同步 §3.1、§3.2、§3.7、§3.10、§3.12、§4.1、§4.2、§9、§10 与 §11 变更记录。
- README 更新当前版本、功能特性、导出说明、限流、成员管理、操作日志、「服务器手测清单（v0.27.0）」9 条与版本历史。
- 新增 `internal/db/migration_v5_test.go`（5 个测试：老站建系统徽标、保留旧隐藏偏好、保留自定义佩戴、提升同名普通徽标、无 owner 库不创建）。
- 新增 `internal/server/v0270_test.go`：系统徽标内建与全站渲染、站长单徽标摘下 / 重戴、系统徽标规则（删除 / 改名 / 授予全体 / 非站长授予与佩戴的 store 与 HTTP 双层拒绝）、改色改图标、图标目录 60 项与 sprite 完整性、导出导入往返与伪造包剥离、静态 / 文档守卫。
- 更新 `internal/server/v0250_test.go`、`v0260_test.go` 中因系统徽标占位 / 新文案变化的断言；删除已过时的 `v0261_test.go`。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、**server 75.0%**。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8135 B（预算 8192 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍复核桌面 1440×900 + 手机 390×844：系统徽标默认金色「站长」渲染与图标、后台徽标库系统卡片（无删除 / 授予全体、编辑标题「编辑系统徽标」、名称只读、图标选择器 60 项）、改色改图标（紫色皇冠）全站生效、新建普通徽标、头衔图标选择器 60 项、账户设置摘下 / 改戴自定义 / 不显示 / 重戴且刷新保持、首页「站长」随佩戴状态显示 / 隐藏、成员管理站长行对话框显示锁定系统徽标行而普通成员行隐藏、`?ok=badge_system` 提示；两端合计 92 项检查全部通过，无横向滚动（桌面 1425/1440、手机 375/390）、无页面错误。
- linux amd64 / arm64 交叉编译通过（本地产物 21,537,031 / 19,923,207 B）；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.27.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.27.0`；本版自动执行数据库迁移 v5（升级前自动备份），笔记 / 成员 / 头衔 / 徽标 / 令牌保持不变。
- 摘下 / 重戴「站长」：站长登录 → 账户设置「我的徽标」→ 点选「不显示徽标」或任意其他徽标；重新点选「站长」即恢复。也可在后台成员管理 → 站长自身行「管理徽标」操作。
- 修改「站长」颜色 / 图标：后台「徽标管理」→ 系统徽标卡片「编辑」→ 选择颜色与内置图标保存。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.26.1（站长身份标识可摘下 / 可重新显示）

本版补齐一个展示偏好：名字旁固定的金色「站长」标签（`owner-badge`）由站长角色渲染，不在徽标库中——这也是为什么账户设置「我的徽标」和后台「管理徽标」对话框（徽标库为空时提示先创建徽标）此前都找不到摘下它的入口。v0.26.1 起站长本人可在两处摘下或重新显示该标签：**摘下后全站名字旁不再出现「站长」，但角色、后台访问与一切权限保持不变，已佩戴的自定义徽标 / 头衔不受影响**。本版**无数据库迁移**（仍为 v4），偏好存于 `settings.owner_badge_hidden`，并随导出 / 导入保留。

## 新增

### 摘 / 显示「站长」身份标识
- 账户设置页「我的徽标」卡片下方新增「站长身份标识」区（仅站长可见）：显示金色「站长」标签预览、当前状态（显示中 / 已摘下）与切换按钮「摘下站长标识 / 显示站长标识」；点击后原地更新状态、按钮文字、`aria-pressed`、设置页顶部身份行与侧栏头像菜单头部的标签，并弹出 Toast。
- 新接口 `POST /settings/owner-badge`：仅站长、需 CSRF；参数 `hidden=0|1`（其他值 400「参数无效」）；限流 20 次/小时/用户，超限 429 + `Retry-After`「站长标识切换过于频繁，请稍后再试」；写 `owner_badge.toggle` 审计日志（`摘下站长身份标识` / `显示站长身份标识`）。未登录 401（JSON）/ 跳转登录页，非站长 403「仅站长可设置站长身份标识」。
- 后台成员管理「管理徽标」对话框（仅站长自身行出现）新增「显示『站长』身份标识（摘下后全站不显示，站长权限不变）」勾选；保存仍走 `member.badges`，并在审计明细追加「站长身份标识：已摘下 / 显示」。普通成员行的对话框不变；自定义徽标的授予 / 佩戴逻辑完全不动。
- 全站渲染统一由显示偏好控制：首页 / 搜索 / 标签 / 详情笔记卡片、用户主页、账户设置页顶部身份行、侧栏头像菜单、后台成员管理桌面表格与手机卡片；`boot.viewer.showOwnerBadge` 同步为布尔值供前端乐观卡片预览使用；访客视角同步无「站长」标签。
- 展示与权限解耦：`IsOwner` 角色判断不变（后台、成员管理、导出导入、API 等一切权限照旧）；新增 `ShowOwnerBadge` / `OwnerBadgeVisible` 仅控制标签显示。设置项 `owner_badge_hidden`（`"1"` / `"0"`，默认 `"0"`）不进入后台站点设置表单。

### 导出 / 导入保留偏好
- 站长为已摘下状态时，导出 `manifest.json` 追加 `"owner_badge_hidden": true`（仅在隐藏时输出；不写入 `users_public.json`）。
- 导入（`POST /admin/import`）成功后若 `manifest.owner_badge_hidden=true` 则在新站点应用隐藏偏好；导出为显示状态（无该字段）的包**不会**取消当前站点已摘下的状态。偏好写入失败只给出导入警告，不影响数据恢复结果。

## 文档与测试
- `SPEC.md` 升至 **v3.33**：新增 §3.19 站长身份标识可摘下条目与 §3.20 导出导入保留偏好条目；同步 §3.1、§3.2、§3.7、§3.10、§3.12、§4.1、§4.2、§9、§10 与 §11 变更记录。
- README 更新当前版本、功能特性、导出说明、限流、成员管理、操作日志、「服务器手测清单（v0.26.1）」9 条与版本历史。
- 新增 `internal/server/v0261_test.go`：覆盖默认全站显示、设置页摘下 / 重新显示（全站隐藏点逐一断言 + 自定义徽标不受影响 + 权限不变 + 审计）、后台对话框切换、守卫（CSRF / 非站长 403 / 非法参数 400 / 非站长设置页无入口）、限流 20 次/小时触发 429、导出 manifest 字段与导入恢复（隐藏包恢复、可见包不清除隐藏）、静态模板 / JS / 文档守卫。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、**server 74.8%**（新增 `v0261_test.go` 覆盖设置页与后台对话框切换、全站隐藏点、守卫与限流、导出 / 导入偏好恢复、静态与文档守卫）。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8175 B（预算 8192 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍复核桌面 1440×900 + 手机 390×844：源码站创建并佩戴自定义徽标、默认首页卡片 / 侧栏菜单显示「站长」标签、设置页「站长身份标识」区状态与切换（无刷新更新按钮文字 / 状态 / 设置页身份行 / 侧栏菜单 / 自定义徽标预览）、刷新保持、首页 / 主页 / 成员管理桌面与手机卡片隐藏且自定义徽标仍在、成员管理对话框勾选切换（隐藏 → 显示 → 再隐藏）、导出隐藏包 `manifest.json` 含 `owner_badge_hidden: true` 且 `users_public.json` 不含、新站导入后全站隐藏且后台可访问、可见导出（无该字段）导入已隐藏新站不会取消隐藏；两端各 71 项检查通过（合计 142 项），无横向滚动（桌面 1425/1440、手机 375/390）、无页面错误
- linux amd64 / arm64 交叉编译通过（本地产物 21,528,839 / 19,923,207 B）；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.26.1）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.26.1`；本版无新数据库迁移，升级后笔记 / 成员 / 头衔 / 徽标 / 令牌与既有偏好保持不变。
- 摘下「站长」标识：站长登录 → 账户设置「我的徽标」→「站长身份标识」点「摘下站长标识」，或后台成员管理 → 站长自身行「管理徽标」→ 取消勾选「显示『站长』身份标识」保存；随时可重新显示。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.26.0（站长徽标 / 头衔可摘下 + 导出 ZIP 导入恢复）

本版补齐两处使用闭环：站长可在账户设置与后台成员管理摘下自己佩戴的徽标 / 头衔（不再被「不可修改站长自身」禁用）；后台「全站导出」页新增「导入恢复」，把此前导出的 ZIP 合并恢复到重装后的站点或新站。导出格式升级为 `jotty-export-v2`（新增 `avatar_key`、`titles.json`、`badges.json`），并兼容导入 v1 旧包。导入仅站长可操作、需 CSRF 与二次确认，单事务写入、失败回滚，重复导入幂等。本版**无数据库迁移**（仍为 v4）。

## 新增

### 站长可摘下自身徽标 / 头衔
- 后台成员管理页移除站长自身行「管理徽标 / 管理头衔」按钮的禁用与「不可修改站长自身」提示，tooltip 改为「管理徽标（站长可摘下）」「管理头衔（站长可摘下）」；站长可在对话框中取消佩戴（`badge_id=0` / `title_id=0`）而保留授予勾选，也可重新佩戴。
- 账户设置页站长同样可选择「不显示徽标」或摘下头衔；站长佩戴列表仍取全库徽标，普通成员仍只能从已授予中选择。
- 摘下写审计日志（`badge.wear`「取消佩戴徽标」、`member.badges` 中的「不佩戴」等），不影响角色、令牌或任何权限判断。
- 移动端成员卡片保持 chip 展示，摘下后行内不再渲染徽标 chip；桌面表格显示「未佩戴」占位。

### 导出格式 v2
- `manifest.format = "jotty-export-v2"`；`users_public[]` 新增 `avatar_key`，新增 `titles.json` 与 `badges.json`（名称、颜色、可选图标），`manifest.counts` 同步记录 `titles` / `badges`。
- 修复导出结果中 `avatar_key` 因赋值晚于切片追加而丢失的问题；现在 v2 包可完整恢复成员自定义头像。
- 导出边界不变：**不包含密码哈希、会话令牌或 API 令牌**。

### 后台「导入恢复」（`POST /admin/import`）
- `/admin/export` 页面新增「导入恢复」表单：选择 ZIP + 勾选确认后按钮启用 → 二次确认对话框显示文件名 → 提交导入；成功后 303 回到 `/admin/export?ok=imported`。
- 仅站长（owner）+ CSRF 可提交；multipart 表单支持隐藏 `_csrf` 字段与 `X-CSRF-Token` 请求头，临时上传文件在请求结束时清理。
- 一次性「导入结果」摘要（`id="import-result"` 语义落在 `<section>` 上，标题 `#import-result-title`）：导入笔记 / 导入图片 / 恢复头像 / 新建成员 4 个数字，成员匹配 / 新建 / 合并授予、笔记导入 / 跳过、表情反应、媒体与身份库明细、新建成员名单（提示需重置密码）与被跳过条目警告；刷新后不再显示。
- 写审计日志 `export.import`（含导入条数摘要）。

## 导入策略与安全边界

### 合并规则
- **合并而非覆盖**：按用户名（不区分大小写）匹配当前站点账号；保留原有密码、角色与状态；头衔 / 徽标授予取并集；仅当当前未佩戴 / 无头像时才恢复佩戴与头像；当前站点的 owner 不会被导出包里的 owner 覆盖。
- 导出包内当前站点缺失的账号会新建为**普通成员**（`must_change_password=1`，随机密码只保留不可逆哈希、明文丢弃），导入后需站长到成员管理重置密码才能登录。
- 同名头衔 / 徽标复用不重建；已存在的头像、图片文件与同作者 + 同创建时间 + 同内容的笔记跳过，因此重复导入幂等（第二次导入结果为 0 新增、全部跳过）。
- 表情反应按导出计数以 `import:<memo>:<emoji>:<n>` 合成行恢复；v1 旧包（v0.25.0 及更早）自动兼容：从头衔 / 徽标佩戴与授予数据派生目录，因不含 `avatar_key` 不恢复自定义头像并在摘要中提示。

### 校验与上限
- ZIP 条目名白名单：拒绝绝对路径、`..`、`.`、反斜杠、冒号、空段与重复条目；未知条目忽略；上传 ≤ 512 MB、总解压 ≤ 2 GB、条目 ≤ 20000、单个 JSON ≤ 64 MB、图片变体 ≤ 64 MB、头像 ≤ 8 MB，超限分别返回 `import_too_large` / `import_invalid`。
- 媒体 key 校验 32 位十六进制，MIME 限 `image/webp|png|jpeg|gif` 且所需变体文件必须齐全；每条笔记最多 4 张图；表情仅接受内置白名单；非法或少见的条目跳过并在摘要中给出警告，不影响其余数据。
- 数据库写入在**单事务**内完成：失败整体回滚，并只清理本次导入新写入的媒体目录（不删除既有目录）；错误码 `import_missing` / `import_too_large` / `import_invalid` / `import_failed` 对应页面提示。

## 文档与测试
- `SPEC.md` 升至 **v3.32**：§3.10 成员管理补充站长自身可摘下头衔 / 徽标、全站导出升级 v2；新增 **§3.20 导出 ZIP 导入恢复**；同步 §4.1 权限矩阵、§4.2 安全基线与 §11 变更记录。
- README 更新当前版本、功能特性、操作日志与「服务器手测清单（v0.26.0）」9 条（升级回归、站长摘徽标 / 头衔、导出 v2、重装导入恢复、v1 兼容、幂等、非法包与权限、历史回归、数据边界）及版本历史。
- 新增 `internal/server/v0260_test.go`：站长徽标 / 头衔摘下与授予保留、v2 导出字段与敏感字段排除、新站真实导入全链路（成员 / 笔记 / 图片 / 反应 / 头衔 / 徽标 / 头像 / 审计）、重复导入幂等、v1 包兼容、9 类非法 ZIP 拒绝、警告跳过摘要与静态模板守卫。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、**server 74.8%**。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8180 B（预算 8192 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍复核桌面 1440×900 + 手机 390×844（两个真实站点：源站 → 新站）：设置页佩戴 / 摘下徽标、后台成员页摘下并保留授予再重新佩戴、导出页下载 ZIP、新站选择文件 + 勾选确认 + 确认框 + 导入结果一次性摘要、恢复笔记与佩戴徽标展示；两端各 31 项检查通过，无横向滚动（桌面 1425/1440、手机 375/390）、无页面错误。
- linux amd64 / arm64 交叉编译通过（本地产物 21,516,551 / 19,923,207 B）；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.26.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.26.0`；本版无新数据库迁移，升级后笔记 / 成员 / 头衔 / 徽标 / 令牌保持不变。
- 重装或新站恢复：新站初始化并登录站长 → 后台「全站导出与导入」→「导入恢复」上传旧站导出 ZIP → 确认导入 → 按摘要为新建成员重置密码；v0.25.0 及更早导出的 v1 包可导入，但不恢复自定义头像。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.25.0（自定义徽标 + 头衔/徽标内置图标）

本版按已确认需求补齐身份标识：新增仅站长可管理的「徽标库」，与头衔同构（名称、9 色、可选内置图标、授予 / 撤销）；头衔与徽标各最多佩戴 1 枚，普通成员只能从「已授予」中佩戴或摘下，站长可从全库佩戴。图标只从内置图标集选择、不提供上传；**未选图标时模板不输出任何 icon 节点**，只有颜色文字 chip。徽标用于账号的身份展示，不新增角色或 `kind` 列、不参与任何权限判断。含数据库迁移 v4。

## 新增

### 徽标库与授予
- 新后台页 `/admin/badges`（仅 owner + CSRF）：新建 / 编辑 / 删除徽标、9 色选择、内置图标选择、命名去重（不区分大小写）、全站上限 50 个；「授予全体」只新增授予，不改动任何人的当前佩戴。
- 徽标数据：`badges`（名称唯一、颜色白名单、可选 `icon`）、`user_badges`（授予关系，含授予人）、`users.badge_id`（当前佩戴，删除徽标时置空）；删除徽标在同一事务内清理授予与佩戴。
- 成员管理新增「管理徽标」：勾选已授予徽标、指定当前佩戴，写 `member.badges` 审计日志；全站导出 ZIP 同步包含徽标库与授予状态。

### 头衔与徽标内置图标
- 头衔新增 `titles.icon`，头衔与徽标共用内置图标白名单（sprite `<symbol id="i-…">`，新增机器人 / 星星 / 闪电 / 爱心 / 书签 / 旗帜 6 枚）；非白名单图标在写入前拒绝，不产生空 `<svg>` 占位。
- 统一的 `title_chip` / `badge_chip` 模板：仅 `.Icon` 非空时输出 `<svg>`，无图标时不留空 span、占位方块或默认圆点；卡片、详情、用户主页、账户设置、头像菜单、后台成员管理全部复用。
- 动效复用 `chip-pop`，只动 transform / opacity、可中断；`prefers-reduced-motion: reduce` 下关闭弹跳；手机端 chip 防溢出，不破坏既有单行 / 两行身份布局。

### 佩戴规则与权限
- `POST /settings/badge`（登录 + CSRF，20 次/小时/用户）：普通用户只能佩戴已授予徽标，未授予 403；站长可佩戴任意徽标；失效 / 已删除徽标自动回退为不显示；每次变更写 `badge.wear` 审计日志。
- 徽标不参与鉴权：角色、令牌作用域、笔记可见性与成员管理权限完全不变；RSS 与搜索不索引徽标名称。

### 文档与测试
- `SPEC.md` 升至 **v3.31**：§3.19 从「待实现」改为「已实现」，同步 §4.1 权限矩阵与 §4.2 限流。
- README 更新功能特性、安全提示、v0.25.0 手测清单与版本历史；新增 `internal/server/v0250_test.go` 覆盖徽标 CRUD / 上限 / 重名 / 授予 / 佩戴 / 权限 / 审计 / 图标白名单 / 静态守卫。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、**server 74.7%**（新增 `v0250_test.go` 覆盖徽标库 / 权限 / 佩戴 / 图标 / 静态守卫，新增 `migration_v4_test.go` 覆盖 v3 → v4 升级保留数据）。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8175 B（预算 8192 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍复核桌面 1440×900 + 手机 390×844：徽标库新建（有 / 无图标预览）、设置页佩戴、卡片 / 主页 chip、后台成员页与 reduced-motion；两端各 20 项检查通过，无横向滚动（桌面 1425/1440、手机 375/390）、无页面错误，**无图标徽标全站 0 个 icon 节点**，有图标徽标恰好 1 个。
- linux amd64 / arm64 交叉编译通过（本地产物 21,397,767 / 19,792,135 B）；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.25.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.25.0`；首次启动自动应用数据库迁移 v4（新增 `titles.icon`、`badges`、`user_badges`、`users.badge_id`），旧头衔佩戴与 API 令牌不变。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.24.0（完整 API v1 + 令牌作用域 + 后台为成员签发令牌 + API 文档）

本版把个人 API 从「只能发一条笔记」补齐为可完整读写自己笔记的 `/api/v1`，并引入显式令牌作用域与后台成员令牌签发：普通用户与站长创建令牌时都只能勾选基础作用域（`memos:read` / `memos:write` / `tags:read`），权限 = 令牌作用域 ∩ 账号权限，管理 / 设置类能力永不开放。这样可以为自动发布单独建普通账号并由站长签发最小权限令牌，外部 Agent 通过 API 自主发日记、读上下文与整理笔记。限流保持 **60 次/小时/令牌** 不变。含数据库迁移 v3（`api_tokens.scopes`）。

## 新增

### 完整 `/api/v1`
- `GET /api/v1/me`：当前账号、令牌、作用域与限流上限。
- `GET /api/v1/memos`：读取可见笔记（自己的全部 + 他人公开 / 仅登录），返回完整 `content`；支持 `q` / `tag` / `visibility` / `from` / `to` / `mine` / `limit`（1–100）/ `cursor` 不透明分页。
- `GET /api/v1/memos/{id}`：单条详情；不存在或不可见统一 `404 not_found`。
- `POST /api/v1/memos`：保留原字段与校验，默认 `visibility: public`。
- `PATCH /api/v1/memos/{id}`：局部更新 `content` / `visibility` / `tags`；公开 ↔ 受限切换时同步迁移图片目录；返回完整 `memo`。
- `DELETE /api/v1/memos/{id}`：自己的笔记软删除进回收站（保留 7 天）。
- `POST /api/v1/memos/{id}/restore`、`DELETE /api/v1/memos/{id}/purge`：恢复 / 彻底删除并清理图片文件。
- `POST /api/v1/memos/{id}/pin`：`{"pinned":true/false}` 明确设置，省略则切换。
- `PUT /api/v1/memos/{id}/reactions`：白名单表情切换（以账号用户身份）。
- `GET /api/v1/tags`：可见范围内的标签与计数。
- 所有写操作记审计日志（`api.memo.create/update/delete/restore/purge/pin`，含令牌前缀与 ID）；未知 `/api/v1/*` 路径返回 JSON 404；`/api/v1/*` 仍只认 Bearer、不读 Cookie、不走 Cookie CSRF。

### 令牌作用域与权限边界
- 数据库迁移 v3：`api_tokens.scopes` 新增，默认 `memos:write`（旧令牌行为不变，只能继续发布笔记）。
- 新令牌显式保存作用域，规范顺序 `memos:read`、`memos:write`、`tags:read`；所有账号可选上限均为基础集合，客户端提交未知 / 越权作用域直接拒绝（设置页 `token_scope_invalid`，API `403 insufficient_scope`）。
- 设置页创建令牌新增作用域勾选项（默认全选）；令牌列表每个条目展示作用域徽标。
- 数据层继续强制 `visibleTo` + 归属：他人 `private` 一律 404；写操作仅自己的笔记（他人的公开笔记同样不可改 / 删 / 置顶）；账号禁用、令牌吊销或删除立即 401。

### 后台为成员签发 API 令牌
- 成员管理页新增「为成员签发 API 令牌」表单（`POST /admin/members/token`，仅 owner + CSRF）：选择成员、名称与作用域；明文只在提交后的成员页显示一次并提供复制按钮，刷新不再展示；按目标成员账号的作用域上限校验；记 `member.token` 审计日志。

### 文档与规范
- 新增 `docs/API.md`：鉴权、作用域、全部端点与示例、错误码、60 次/小时限流，以及可直接用于 DeepSeek（OpenAI 兼容 function calling）的工具声明。
- `SPEC.md` 升至 **v3.30**：新增 §3.18（API v1 与令牌作用域，已实现）与 §3.19（自定义徽标与头衔图标，已确认待 v0.25.0 实现：徽标库、头衔与徽标各限佩戴 1 枚、图标仅内置可选、无图标不渲染节点、AI 身份用徽标不用新角色），同步 §3.16、§4.1 权限矩阵。
- README 更新功能特性、安全提示、已知限制、v0.24.0 手测清单与版本历史。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；覆盖率门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、**server 74.5%**（新增 `internal/server/v0240_test.go` 覆盖作用域校验/越权、成员签发令牌、完整读写流程、筛选与分页、图片目录迁移、跨用户 404、回收站恢复/彻底删除、限流与禁用账号、文档与 SPEC 静态守卫）。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过；`pjax.js` gzip 8175 B（预算 8192 B）。
- `python scripts/e2e/smoke.py` 真实 Chromium 通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 本版实拍复核（桌面 1440×900 + 手机 390×844）：设置页 3 个作用域勾选框、只勾 `memos:read` 创建后令牌行仅显示对应作用域徽标；后台成员页签发令牌表单与一次性明文展示；两页均无横向滚动、无页面错误。
- linux amd64 / arm64 交叉编译通过；`bash -n install.sh` 通过。
- 真机手测见 README「服务器手测清单（v0.24.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.24.0`；首次启动自动应用数据库迁移 v3（新增 `api_tokens.scopes`，旧令牌默认 `memos:write`）。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.23.2（README 重整 + 移动端编辑防遮挡 + 「修改」按钮 + 公开 chip 一致性 + 取消置顶归位）

本版处理反馈的五个问题：重整过长的 README、修复移动端编辑时「回到顶部」与发布按钮重叠、编辑模式按钮改为「修改」、统一公开笔记的可见性 chip、修复取消置顶后不归位。无需数据库迁移。

## 改进

### README 重整
- 原 README 541 行、约 119 KB，夹杂历史版本长段落与 v0.19–v0.23.1 的旧手测清单；现精简为以「当前状态」为核心的文档：目录、功能特性、三种安装方式、日常管理、配置与数据目录、安全与隐私、开发与测试、已知限制、常见问题、最新 v0.23.2 手测清单与版本历史索引。
- 历史版本的详细改动、验证记录与手测清单统一归档在 `RELEASE_NOTES.md`；README 只保留当前有效信息，体积由 119 KB 降至约 23 KB（319 行）。

### 移动端编辑时隐藏「回到顶部」
- 根因：v0.23.1 去掉写笔记 FAB 后，`.fab--top` 下移到右下角 18px；移动端编辑卡片或展开顶部编辑器时，它恰好浮在编辑器右下角「发布 / 修改」按钮上方，可能误触。
- 修复：新增移动端规则（`@media (max-width: 599px)`）：
  `body:has(.note-card.is-editing) .fab--top` 与 `body:has(#editor .editor:not(.is-collapsed)) .fab--top` 设为 `opacity: 0; transform: scale(0.7) translateY(8px); pointer-events: none`；任何编辑器处于编辑 / 展开状态时按钮完全不可点，取消编辑或收起后自动恢复。
- 实测 390×844：编辑前 `.fab--top` `opacity: 1 / pointer: auto`；内联编辑与展开顶部编辑器时均为 `opacity: 0 / pointer: none`，编辑按钮「修改」位于 `x=263..351, y≈626`，无重叠；取消编辑后恢复可见可点。

### 编辑模式按钮改为「修改」
- `setPublishState` 根据按钮所在编辑器 `data-mode="inline"` 区分文案：编辑态「修改 / 修改中 / 已修改」，新笔记态保持「发布 / 发布中 / 已发布」。
- `openInlineEditor` 打开编辑时立即将按钮初始化为「修改」；发布（新笔记）与内联编辑共用同一套状态恢复逻辑。

### 公开笔记不显示可见性 chip（与刷新后一致）
- 根因：SSR 模板只为「仅登录 / 仅自己」渲染 `.vis-tag`（`visibilityMeta` 对 public 返回空），但前端乐观卡片 `buildLocalCard` 无条件插入了「公开」chip，刷新后消失；编辑时 `setCardVisibility` 也只改现有 chip，切换到公开或从公开改到受限时不同步。
- 修复：`buildLocalCard` 仅在 `visibility !== 'public'` 时插入 chip；`setCardVisibility` 在公开时移除已有 chip，在受限时按需在时间行与置顶标记之间创建 chip 并更新图标 / 文案；同时给乐观卡片补 `data-created` 供排序使用。
- 实测：公开笔记乐观卡片与刷新后均 0 个 vis-tag；改为「仅自己」即时出现且刷新后仍在；改回公开即时消失。

### 取消置顶后恢复时间顺序
- 根因：`togglePin` 置顶时把卡片移到分组顶部，取消置顶时没有移动回原位，只有刷新后才按服务端 `pinned DESC, created_at DESC, id DESC` 恢复。
- 修复：新增 `placeCardChronologically(list, card)`，在同日期分组内跳过已置顶卡片，按 `data-created` 降序、相同时间按数字 `data-note-id` 降序（与服务端排序一致）找到插入点；取消置顶时在 `flipReorder` 动画中调用。
- 实测：同一天 3 条笔记顺序 `['3','2','1']`，置顶中间卡片后 `['2','3','1']`，取消置顶立即恢复 `['3','2','1']`，刷新后保持一致。

### 测试与文档
- 新增 `internal/server/v0232_test.go` 静态守卫（移动端隐藏回到顶部 CSS、编辑态「修改」文案、公开 chip 条件渲染与移除、`placeCardChronologically` 排序规则）。
- `scripts/e2e/smoke.py` 扩充到 **46 项断言**：新增公开乐观卡片无可见性 chip、刷新后仍无、内联编辑按钮显示「修改」、编辑公开笔记后仍无 chip。
- README 重写精简；本文件新增 v0.23.2 章节。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；覆盖率门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、server 73.2%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过。
- `python scripts/e2e/smoke.py` 真实 Chromium（1440×900）通过：`E2E SMOKE PASSED (46 checks)`。
- Playwright 实拍复核（桌面 1440×900 + 手机 390×844）：公开 chip / 私密切换、编辑按钮「修改」、取消置顶归位、移动端编辑时 `.fab--top` 隐藏与恢复均符合预期，无未捕获页面错误、无横向滚动。
- `bash -n install.sh` 通过；linux amd64 / arm64 交叉编译通过；`pjax.js` gzip 8135 B（预算 8192 B）。
- 真机手测见 README「服务器手测清单（v0.23.2）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.23.2`；本版无数据库迁移。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.23.1（外链 logo 间距微调 + 移除移动端写笔记 FAB）

本版是针对 v0.23.0 的两处界面微调：给外链品牌 Logo 与前置文字之间补一点间距，并去掉移动端右下角的「写笔记」悬浮按钮。无需数据库迁移。

## 改进

### 外链品牌 Logo 左侧留白
- `.link-logo` 原先只有 `margin-right: 0.32em`，当链接紧跟在普通文字后（例如 `这是[GitHub](https://github.com)`）时，Logo 与前面的「这是」贴在一起。
- 现改为 `margin: 0 0.32em 0 0.3em`（16px 正文下左约 4.5px、右约 4.8px），前置文字与 Logo、Logo 与链接文字两侧留白均衡；卡片、详情、编辑器预览共用同一规则，深色主题白底 tile 不受影响。

### 移除移动端「写笔记」悬浮按钮
- 删除 `layout.html` 中的 `[data-fab-editor]` 按钮、`app-boot.js` 中对应的点击展开编辑器并滚动聚焦事件块，以及 `app.css` 全部 `.fab--editor` 规则（含两处 `@media (max-width: 599px)` 覆盖）。
- 仅保留 `.fab--top`「回到顶部」按钮；手机端不再需要给写笔记按钮让位，其底部位置从 `max(74px, calc(env(safe-area-inset-bottom) + 66px))` 改为 `max(18px, env(safe-area-inset-bottom))`，右侧仍为 `16px`。

### 测试与文档
- 新增 `internal/server/v0231_test.go` 静态守卫：`.link-logo` 左右 margin、CSS / 模板 / JS 不再包含 `.fab--editor` / `data-fab-editor` / `fabEditor`、两处手机断点 `.fab--top` 底距为 18px 且无 74px 偏移、`layout.html` 仍保留 `data-back-to-top`。
- README 更新当前版本、功能特性、状态段与「服务器手测清单（v0.23.1）」。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；覆盖率门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 93.0%、media 73.3%、ops 70.1%、server 73.2%。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` 14/14 通过。
- `python scripts/e2e/smoke.py` 真实 Chromium（1440×900）通过：`E2E SMOKE PASSED (42 checks)`。
- Playwright 实拍复核：桌面 1440×900 外链 logo 计算样式 `margin-left: 4.5px / margin-right: 4.8px`，卡片「这是 ⬡ GitHub 和 ▣ B站链接」间距正常；手机 390×844 页面不存在 `[data-fab-editor]`，滚动后仅 `.fab--top` 可见（`bottom: 18, right: 16`），横向溢出 0，无未捕获页面错误。
- `bash -n install.sh` 通过；linux amd64 / arm64 交叉编译通过；`pjax.js` gzip 8135 B（预算 8192 B）。
- 真机手测见 README「服务器手测清单（v0.23.1）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.23.1`；本版无数据库迁移。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.23.0（标签浮层、外链品牌 Logo、发布按钮修复）

本版把标签入口从正文下方移到底部操作栏的图标按钮 + 浮层，为 Markdown 外链加上常见站点品牌色 Logo，并修复桌面端发布按钮点击后变成「发布发布」且换行增高的问题。无需数据库迁移。

## 改进

### 标签入口改为底部操作栏浮层（方案 A）
- 删除正文下方的标签条与独立输入框；编辑器底部操作栏图片按钮右侧新增 tonal 圆形「标签」图标按钮（`data-tag-toggle`），有标签时右上角显示数量徽标（`data-tag-count`）。
- 点击按钮在上方打开浮层（`role="dialog"`）：标题「标签」+「最多 10 个」、已选胶囊（带 `×` 移除）、输入框「输入标签，按 Enter 或逗号添加…」与标签建议列表。
- 保留全部输入能力：Enter / 空格 / 逗号 / 分号确认、逗号类字符自动拆条、空输入退格删除最后一个、失焦 / 点外部 / Esc / 发布收下残余文本、点击建议补全、最多 10 个与非法格式 Toast；草稿与内联编辑仍回填 tags。
- 删除正文 `#标签` 自动补全旧代码（`updateTagSuggest` / `insertTag` / `data-tag-insert`）；卡片与详情标签胶囊不变。
- 浮层定位：默认锚定按钮上方；打开时 `positionTagPop` 按视口宽度水平钳制（左右至少 16px），`resize` 时重算；一次只开一个编辑器浮层。390×844 实测浮层 `x=54, width=320`，完整在视口内，无横向滚动。

### 外链常见站点品牌 Logo
- 新增 `internal/markdown/linkicons.go` 与 `linkicons_data.go`（数据来自 Simple Icons v13，CC0），内置 27 个站点：GitHub、GitLab、YouTube、Bilibili、X、微博、知乎、小红书、微信、Telegram、Discord、Wikipedia、Stack Overflow、Reddit、Google、Gmail、Notion、Figma、Medium、V2EX、掘金、豆瓣、百度、Instagram、LinkedIn、OpenAI（含 `twitter.com`、`youtu.be`、`b23.tv`、`x.com`、`t.me`、`chatgpt.com` 等常见别名）。
- 仅处理 `http://` / `https://` 外链：解析 host、去尾点、转小写，逐级去前缀匹配主域（`gist.github.com` → `github.com`），不匹配 `github.com.evil.example`、`evilgithub.com`、`gitlab.example.com` 等伪造域；相对 URL / `mailto:` / `javascript:` 不加。
- 在链接文字前插入常量生成的 `<svg class="link-logo link-logo--<id>" aria-hidden="true" focusable="false">`，使用品牌原色 `fill`；接近黑色的品牌（GitHub / X / Notion / Medium / V2EX / 百度 / LinkedIn / OpenAI / Wikipedia）加 `link-logo--tile` 白底圆角方块，深色主题下仍清晰。
- 未收录域名、未知链接保持原样；不联网抓取 favicon，不回显任何用户输入。
- 编辑预览、卡片、详情共用 `markdown.Render`，统一生效；`PlainText` / 搜索摘要 / RSS / 折叠文本不含 SVG 与 Logo 文本。

### 发布按钮「发布发布」修复
- 根因：`setBtnText` 只改 `btn.lastChild`（若为文本节点）否则追加；首次点击后涟漪效果在按钮末尾追加 `<span class="ripple">`，后续 `setBtnText` 便把文本追加到 ripple 之后，发布结束 `setPublishState(btn, 'idle')` 时按钮出现两个文本节点「发布」「发布」，按钮被 `max-width:120px` 压窄并换行增高。
- 修复：从后向前找第一个非空文本节点更新；找不到时新建文本节点并 `insertBefore` 到 `:scope > .ripple` 之前（无 ripple 则 append）；`.editor__publish` 增加 `white-space: nowrap`。
- 实测（Chromium 1440×900）：发布前按钮 94×38，发布后仍 94×38，仅单个文本节点「发布」；手机 390×844 折叠后重新展开为 88×40、文本「发布」；发布后浮层自动关闭。

### 测试与文档
- 新增 `internal/markdown/linkicons_test.go`：`LinkIconID`（子域 / 大小写 / 端口 / 伪造域 / 非 http / 相对 URL / 空）、渲染 logo 数量与未知域名、`PlainText` 纯文本、恶意 title 转义与属性注入不成立。
- 新增 `internal/server/v0230_test.go`：发布带多站点外链的笔记后卡片 / 详情 / `/api/preview` / `/feed.xml` 行为，以及标签浮层模板、CSS、JS 静态守卫与发布按钮修复接线。
- `internal/server/v0220_test.go` 同步新标签输入 placeholder 与浮层 CSS 选择器；`tests/js/core.test.js` 保持 14/14。
- `scripts/e2e/smoke.py` 适配方案 A 并扩充到 **42 项断言**（浮层初始关闭、徽标计数、发布后单「发布」、浮层关闭、预览 / 卡片 GitHub logo 且未知域名不加、编辑与刷新后标签与 logo 均持久）。
- README 更新当前版本、功能特性、开发测试命令（42 项）及「服务器手测清单（v0.23.0）」。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown **93.0%**、media 73.3%、ops 70.1%、server **73.2%**。
- `node --check` 遍历 `web/static/js/*.js` 通过；`node --test tests/js/core.test.js` **14/14** 通过。
- `python scripts/e2e/smoke.py` 真实 Chromium（1440×900）通过：`E2E SMOKE PASSED (42 checks)`，无未捕获页面错误。
- 额外 Playwright 实拍复核：桌面 1440×900（浮层、徽标、发布按钮 94×38 单文本、预览 / 卡片 / 详情 logo、深色主题白底 tile）；手机 390×844（浮层在视口内、徽标、发布按钮重新展开 88×40、无横向滚动）。
- `bash -n install.sh` 通过；linux amd64 / arm64 交叉编译通过；`pjax.js` gzip 8135 B（预算 8192 B）。
- 真机手测见 README「服务器手测清单（v0.23.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.23.0`；本版无数据库迁移，升级自动备份与回滚机制照常。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.22.0（标签独立字段 + 编辑器独立标签输入区 + 移动端 8 处图标化）

本版把标签从正文中彻底拆出，改为独立字段存储，并顺手把移动端一批「文字按钮」改成小图标。旧笔记在升级时由数据库迁移 v2 自动搬迁标签并清理正文，无需手工操作。

## 改进

### 标签独立字段与迁移
- **数据库迁移 v2**：`ALTER TABLE memos ADD COLUMN tags TEXT NOT NULL DEFAULT '[]'`，同一事务内用 Go 数据迁移扫描旧正文中的 `#标签`，搬到 `tags` JSON 并清理正文（压缩多余空格、空行，去掉只剩标签的空行）；围栏代码块（``` / ~~~）与行内代码里的 `#xxx` 原样保留；迁移失败整事务回滚，重复启动幂等。
- **标签规则**：`internal/markdown/tags.go` 统一 `ScanTagsAndClean` / `NormalizeTag` / `NormalizeTags` / `CleanContentAndMergeTags`；标签 1–30 个字符（文字、数字、`_ - /`），自动去掉前导 `#`，不区分大小写去重，每条笔记最多 10 个；显式标签优先，正文中残留的 `#标签` 仍会并入并清理。
- **存储与查询**：`memos.tags` 为 JSON 数组；`store.CreateMemo` / `UpdateMemo` / `UpdateMemoWithScope` 全部改收显式标签；首页 / 搜索 / 标签筛选 / 详情 / 用户主页 / RSS 标签、热力图、侧栏标签计数、回收站、后台笔记与导出、演示数据渲染全部改读 `memos.tags`（搜索与标签过滤同时匹配 `tags` 列与旧 `#` 正文兼容）；写接口（表单 `tags` / `tag` 字段、JSON `tags`）逐项校验并返回明确中文提示「标签格式无效：…」「每条笔记最多添加 10 个标签」；`POST /api/v1/memos` 新增 `tags` 字符串数组，非法或超过 10 个返回 400 `invalid_tags`，响应返回合并后实际存储的标签。

### 编辑器独立标签输入区
- 正文下方新增标签区：左侧 `tag` 图标 + 可换行胶囊列表（每枚带 `×` 移除按钮）+「添加标签…」输入框；正文 placeholder 改为「写点什么… 支持 Markdown」，不再引导在正文里写 `#标签`。
- 输入 `工作` 按 Enter / 空格 / 逗号 / 分号确认；粘贴或输入 `生活,旅行` 自动按逗号、中文逗号、顿号、空格、分号拆成多条；空输入按退格删除最后一个标签；失焦自动收下残余文本；输入时展示标签建议（排除已添加），点建议直接添加。
- 非法标签与超限分别 Toast 提示；内联编辑回填卡片 `data-tags` 中的已有标签；本地草稿（`localStorage`）同时保存 / 恢复 `tags`（只填标签不写正文也算草稿）；发布 / 编辑成功后清空标签区并隐藏草稿图标。
- 卡片 `data-tags` 同步标签（`card.dataset.tags`），发布 / 编辑后立即刷新卡片底部标签胶囊（只显示标签名，不带 `#`）。

### 移动端图标化（8 处）
1. 编辑器草稿状态：文字改为小图标（在线 `check_circle`、离线红色 `warning`，完整文案保留在 `title` / `aria-label`，并通过 `role="status" aria-live="polite"` 通知读屏）；空草稿时隐藏。
2. 内联编辑「取消编辑」：文字改为 `×` 圆形图标按钮（`aria-label` / `title`「取消编辑」）。
3. 编辑器「图片」按钮：文字改为 tonal 圆形纯图标（保留「添加图片」提示）。
4. 可见性胶囊：`<600px` 只显示图标与箭头，隐藏文字标签（`aria-label` 仍为「可见范围：公开 / 仅登录 / 仅自己」）。
5. 卡片「展开全文」：改为 36px（手机 40px）圆形图标按钮，箭头随 `aria-expanded` 旋转，展开后 `aria-label` / `title` 切为「收起全文」。
6. 详情页「返回时间线」：桌面保留文字链接，手机改为纯返回箭头图标按钮（按宽度二选一显示）。
7. 回收站「恢复 / 彻底删除」：改为圆形图标按钮（刷新 / 垃圾桶图标，彻底删除为危险色，`aria-label`「恢复笔记」「彻底删除」）。
8. 设置页 API 令牌「复制 / 吊销」：改为圆形图标按钮（复制 / 垃圾桶图标，吊销为危险色，`aria-label`「复制令牌」「吊销令牌」）。
- 所有纯图标按钮均保留 `aria-label` 与 `title`，触控尺寸 ≥40px（手机 `.icon-btn--sm` 40px、`.icon-btn` 44px）。
- 顺带修正响应式显示优先级：`.detail__bar .detail__back-desktop/.detail__back-mobile` 与 `.editor__top-right .editor__collapse` 改用双类选择器，避免被后文 `.btn, .icon-btn { display: inline-flex }` 聚合规则覆盖，导致桌面 / 手机同时显示返回按钮以及桌面误显折叠按钮。

### 测试与文档
- 新增 `internal/db/migration_v2_test.go`：构造 v1 旧库（带 `#标签` 正文、代码块、普通文本）→ 升级 v2 → 校验正文清理、标签 JSON、代码块保留、`schema_migrations` 记录与重复打开幂等。
- 新增 `internal/markdown/tags_test.go`：标签扫描与清理、代码块 / 行内代码保护、显式标签规范化 / 去重 / 上限 / 合并顺序。
- 新增 `internal/server/v0220_test.go`：表单创建带标签笔记（合并 / 去重 / 清理正文）、卡片 `data-tags` 与无 `#` 胶囊、非法 / 超限拒绝、JSON 编辑替换与清空标签、API 标签创建 / 空标签 / 非法 / 超限与响应标签、图标按钮与 CSS / JS 静态守卫。
- `tests/js/core.test.js` 从 9 例扩充到 **14 例**：`splitTagInput`、`normalizeTag`、`mergeTags`、`parseTagsAttr`。
- `scripts/e2e/smoke.py` 适配独立标签输入（正文不再写 `#quality`，改在标签输入框添加），断言扩充为 **34 项**：标签自动拆条生成胶囊、发布后 `data-tags` 与胶囊、正文无 `#`、刷新后标签保留、内联编辑回填旧标签、新增标签并保留已有标签、编辑后刷新标签持久化。
- README 更新当前版本、功能特性、API 文档（`tags` 字段）、开发与测试命令及「服务器手测清单（v0.22.0）」。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`scripts/check-coverage.py` 门禁通过：cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown **92.9%**、media 73.3%、ops 70.1%、server **73.2%**；`internal/db` 63.5%（新增迁移测试）。
- `node --check` 覆盖 `web/static/js/*.js` 全部分片通过；`node --test tests/js/core.test.js` **14/14** 通过。
- `python scripts/e2e/smoke.py` 真实 Chromium（1440×900）通过：`E2E SMOKE PASSED (34 checks)`，无未捕获页面错误。
- 额外以 Playwright（390×844 触屏视口）实拍复核：编辑器标签区与草稿对勾图标、可见性图标化、卡片圆形展开按钮、无 `#` 标签胶囊、详情页仅显示返回箭头、设置页令牌复制 / 吊销圆形图标；设置页横向溢出为 0。
- `bash -n install.sh` 通过；linux amd64 / arm64 交叉编译通过；`pjax.js` gzip 8135 B（预算 8192 B）。
- 真机手测见 README「服务器手测清单（v0.22.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.22.0`；升级会自动备份并运行数据库迁移 v2（旧 `#标签` 搬到 `memos.tags` 并清理正文），建议升级后抽查几条旧笔记与代码块内容。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.21.0（代码质量批次 2：前端按功能分片、模板 partial 与 CSS 去重）

本版是「代码质量提升 + 逻辑审查」阶段的第二批（等价结构重构），只调整代码组织方式，不改变页面交互、后端接口或数据库结构，升级无需手动迁移。

## 改进

- **前端按功能分片**：原 `web/static/js/app.js`（约 4047 行）拆成 8 个经典脚本，在 `layout.html` 中按序 `defer`，共享同一全局作用域，执行时机与行为等价：
  - `app.js`（132 行，入口：全局状态、`JottyCore` 委托、公共小工具）
  - `app-theme.js`（主题与动态取色）
  - `app-shell.js`（头像菜单 / 笔记 ⋮ 菜单 / 侧栏搜索与抽屉 / 顶栏）
  - `app-editor.js`（编辑器、发布、内联编辑、图片上传）
  - `app-notes.js`（卡片、时间线分页、表情反应与持久化）
  - `app-lightbox.js`（灯箱、媒体缩放）
  - `app-pages.js`（设置 / 后台各页 / 回收站 / 热力图等页面级初始化）
  - `app-boot.js`（启动与事件绑定）
  - 测试侧新增 `appJSParts` 清单，原有 20 个静态测试仍读取「拼接后的完整脚本」，行为断言不变；`v0204_test.go` 同步改为断言 `core.js` 与 8 个分片的加载顺序；CI 的 `node --check` 改为遍历 `web/static/js/*.js` 覆盖全部分片。
- **模板 partial 去重**：新增 `web/templates/partials/csrf.html`（`{{define "csrf_field"}}`），替换 19 处重复的 `_csrf` 隐藏输入（`install` 页单独解析模板时补上该 partial）；新增 `web/templates/partials/flash.html`（`{{define "flash_success"}}`），替换 11 个后台 / 回收站页面里逐字相同的成功提示片段（`settings.html` 带 `FlashKind` 错误分支，保持原样）。
- **CSS 去重**：扫描 `app.css` 全部 1335 条规则，删除 5 处同上下文完全相同的重复规则（`[data-pjax-leaving]`、`.sidebar.is-open`、`.editor__bar-mid` 两条、移动端 `.avatar-chip .avatar`），均保留生效位置正确的一条，不改变层叠顺序与选择器语义。
- **静态守卫**：新增 `internal/server/v0205_test.go`，断言分片清单 / 顺序 / 每片自带 `'use strict'`、模板不再内联 `_csrf`、成功 Flash 走 partial、被清理的 CSS 重复不会回归。
- **文档**：README 更新当前版本、开发与测试命令、仓库结构、路线图与 v0.21.0 手测清单。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1` 全部通过；覆盖率门禁余量与 v0.20.4 一致（cmd/jotty 76.8%、auth 67.0%、config 72.6%、markdown 87.5%、media 73.3%、ops 70.1%、server 72.9%）。
- `node --check` 遍历 `web/static/js/*.js`（core / pjax / app 入口 + 7 个分片）通过；`node --test tests/js/core.test.js` 9/9 通过。
- `python scripts/e2e/smoke.py` 真实 Chromium（1440×900）冒烟通过：`E2E SMOKE PASSED (25 checks)`，无未捕获页面错误。
- `bash -n install.sh` 通过；linux amd64 / arm64 交叉编译通过。
- 真机手测见 README「服务器手测清单（v0.21.0）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.21.0`。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.20.4（代码质量批次 3：CLI/JS 单测、仓库内 e2e 冒烟与 CI 门禁）

本版是「代码质量提升 + 逻辑审查」阶段的第三批（测试与 CI 护栏），不改变页面交互、后端接口或数据库结构，升级无需手动迁移。

## 改进

- **CLI 测试**：`cmd/jotty` 入口支持注入输出流（`runWithIO`，`main` 行为不变），新增 `cmd/jotty/main_test.go` 覆盖 `version` / `--version` / `-v`、`help`、未知命令、各子命令 flag 错误与 `-h`、`init`（自动推导站点地址、重复安装、非法 listen / site-url / 用户名 / 密码）、`passwd`（未知用户失败、改密后校验存储哈希）、`backup`（缺失 `--out`、输出在数据目录内被拒、真实备份）、`restore`（缺失 `--from`、坏压缩包、恢复后配置与 owner 可读）；`cmd/jotty` 覆盖率 **0% → 76.8%**。
- **前端纯函数单测**：新增 `web/static/js/core.js`（`layout.html` 中先于 `app.js` 模块加载，挂载 `window.JottyCore`，同时支持 CommonJS 供 Node 测试），抽出 `extractTags`、`isRealNoteCard`、`reconcileReactionResponse` 三个无 DOM 依赖的纯函数；`app.js` 保留同名函数并委托给 `JottyCore`，行为不变（含 `node:test` 的 9 个用例，覆盖标签提取/去重/8 个上限、真实/演示卡片判定、反应响应校准与异常回退）。
- **仓库内 e2e 冒烟脚本**：新增 `scripts/e2e/smoke.py`，自动构建临时二进制、初始化随机端口的临时实例并用 Playwright 真实 Chromium（1440×900）走完：登录 → 发布真实笔记 → 添加表情反应 → 取消失败回滚 → 新增失败回滚 → 三连点仅 1 次请求 → 置顶 / 刷新持久化 → 内联编辑与标签同步 → 取消置顶，共 **25 项断言**；失败时保留临时目录、截图与 `server.log`。脚本不放进默认 CI，作为发版前本地补充验证。
- **CI 门禁**：`.github/workflows/ci.yml` 增加 `gofmt -l` 零输出检查、`staticcheck@v0.8.2`、前端 `node --check` 与 `node --test tests/js/core.test.js`、`scripts/check-coverage.py` 逐包覆盖率下限（cmd/jotty 70%、auth 65%、config 70%、markdown 85%、media 70%、ops 68%、server 70%，基于当前基线留余量并检测包缺失）。
- **清理 staticcheck 存量告警（13 处）**：删除 7 个未使用函数（`(*App).demoMode`、`dbNow`、`bindRequestKeys`、`errIsNotFound`、`randomHexOrEmpty`、`allVisibleTags`、`visibleTagNames`）及随之无用的导入；修复 3 处测试里赋值后未使用的变量（`m2_test.go`、`m4_test.go`、`server_test.go`）；3 处「Jotty 已安装」品牌名大写错误文案（ST1005）以 `//lint:ignore ST1005` 保留原文案不改用户提示。新增 `internal/server/v0204_test.go` 静态守卫（`core.js` 加载顺序与委托、CI 门禁与批次 3 文件存在）。
- **文档**：README 更新当前版本、开发与测试命令（gofmt / staticcheck / 覆盖率门禁 / node:test / e2e 脚本）、仓库结构、CI 说明、路线图与 v0.20.4 手测清单。

## 验证

- `gofmt -l .` 无输出；`go vet ./...` 通过；`staticcheck ./...` 0 告警。
- `go test ./... -count=1 -cover` 全部通过；`python scripts/check-coverage.py coverage.txt` 通过：cmd/jotty 76.8%（≥70）、auth 67.0%（≥65）、config 72.6%（≥70）、markdown 87.5%（≥85）、media 73.3%（≥70）、ops 70.1%（≥68）、server 72.9%（≥70）。
- `node --check` 检查 `core.js` / `app.js` / `pjax.js` 通过；`node --test tests/js/core.test.js` 9/9 通过。
- `python scripts/e2e/smoke.py` 真实 Chromium 冒烟通过：`E2E SMOKE PASSED (25 checks)`。
- `bash -n install.sh` 通过；linux amd64 / arm64 交叉编译通过。
- 真机手测见 README「服务器手测清单（v0.20.4）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.20.4`。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.20.3（代码质量批次 1：清理死代码、统一真实/演示判定、表情反应失败回滚）

本版是「代码质量提升 + 逻辑审查」阶段的第一批，只做低风险清理与表情反应失败路径修正；数据库结构、后端接口与页面结构均无变化，升级无需手动迁移。

## 改进与修复

- **清理 `app.js` 死代码**：移除从未写入的 `pendingReactions` Map（及其在 `cancelInlineEditor` 里的空分支）、空壳 `triggerPillInCard()` 与置顶路径对它的调用、`persistReaction` 里的 `void active`，以及从未被读取的 `demoFlashShown` / `showFlashForDemo()`；`handlePickReaction` 两个完全相同的分支合并。
- **统一真实 / 演示判定口径**：发布与编辑的成功 Toast 不再用 `saved` 响应对象判空，统一改为 `isRealNote(card)` / `isRealNote(st.editingCard)`，与置顶、删除、反应提示保持一致；编辑路径移除未使用的 `saved` 变量。
- **表情反应失败回滚 + 错误提示**：`persistReaction` 不再 `.catch(() => {})` 静默吞错。请求失败时把胶囊恢复到点击前的 `aria-pressed` / 计数 / 样式并弹出错误 Toast（离线时提示「当前离线：表情反应未保存，请稍后重试」）；取消最后一个反应时真实笔记的胶囊在服务端确认前保持不可见但留在原位，失败可原位恢复；新增反应失败则移除乐观创建的新胶囊。
- **并发与状态校准**：同一胶囊请求进行中或退出中忽略重复点击，避免连点与 toggle 接口产生竞态；成功后以服务端返回的 `active` / `count` 校准 UI，并同步更新 `aria-label`。
- **代码卫生**：`gofmt` 统一了 5 个原本未格式化的 Go 文件（`internal/demo/demo.go`、`internal/server/server_test.go`、`internal/server/v328_test.go`、`internal/store/settings.go`、`internal/store/store.go`），仅格式调整、无逻辑变化；新增 `internal/server/v0203_test.go` 静态守卫。

## 验证

- 真实 Chromium（Playwright，1440×900，本地实例）：发布新笔记 → Toast「笔记已发布」、真实 ID 回填，无「演示模式」字样；从选择器添加 👍 → 胶囊计数 1 / `aria-pressed="true"` / 无演示提示，刷新后仍在；拦截 `/memo/*/react` 返回 500 后点取消 → 胶囊原位恢复、错误 Toast「服务器开小差了」、刷新后仍为选中（服务端未被误改）；失败新增反应 → 新胶囊被移除并提示错误；请求延迟期间三连点 → 仅发出 1 次请求且最终移除持久化；置顶 → Toast「已置顶」、刷新后保持；编辑内容与标签 → Toast「已保存」、标签 chips 即时同步、刷新后保持；全程无未捕获页面错误。
- `go vet ./...`、`go test ./... -count=1`、`gofmt -l .`（无输出）、`node --check web/static/js/app.js web/static/js/pjax.js`、`bash -n install.sh`、linux amd64 / arm64 交叉编译全部通过。
- 真机手测见 README「服务器手测清单（v0.20.3）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.20.3`。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.20.2（表情反应修复：不再误报演示模式、取消反应即时持久化）

本版只修复真机反馈的两个表情反应问题；数据库结构无变化，升级无需手动迁移。

## 修复

- **误报「演示模式」**：给真实笔记添加或取消表情反应时仍弹出「演示模式：表情反应仅在本页预览，不会写入数据库」，但实际后端早已通过 `POST /memo/{id}/react` 持久化。现在 `reactionToastOnce(card)` 先调用 `isRealNote(card)` 判断，真实笔记直接跳过提示；演示提示只会出现在未安装预览 / 本地演示卡片上。
- **取消最后一个反应刷新后「复活」**：`toggleReactionPill()` 把计数减到 0 时先移除胶囊并 `return`，漏掉了 `persistReaction(pill, false)`，服务端记录未删除，刷新后该反应又出现。现在在分支判断前先调用 `persistReaction(pill, false)`（此时胶囊仍挂在卡片上，`closest('.note-card')` 可定位真实笔记），再执行 180ms 缩退 / 移除。
- 影响范围：仅 `web/static/js/app.js` 表情反应前端逻辑；后端接口、CSRF、限流与数据表不变。

## 验证

- 真实 Chromium（Playwright，1440×900，本地实例）：取消 👍 → 胶囊立即消失且无任何 Toast；刷新后仍不存在。从选择器添加 ❤️ → 无 Toast，胶囊计数 1、`aria-pressed="true"`；刷新后仍在。再次取消并刷新后消失。全程无「演示模式」提示。
- `go vet ./...`、`go test ./...`（新增 `internal/server/v0202_test.go`）、`node --check web/static/js/app.js web/static/js/pjax.js`、`bash -n install.sh`、linux amd64 / arm64 交叉编译全部通过。
- 真机手测见 README「服务器手测清单（v0.20.2）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.20.2`。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.20.1（灯箱滚动锁修复：桌面侧边栏不再被顶出屏幕）

本版只修复一个真机反馈的灯箱问题；数据库结构无变化，升级无需手动迁移。

## 修复

- **现象**：桌面端（≥1024px）把页面滚动到下方后点击图片打开灯箱，左侧栏会被「往上顶」——logo、搜索框、日历滑出屏幕，底部头像 + 用户名飞到屏幕中间。
- **根因**：`openLightbox()` 通过 `document.body.style.overflow = 'hidden'` 锁背景滚动；本站 `html` 设有 `overflow-x: clip`，该声明不会传播到视口，而是把 `<body>` 变成独立滚动容器，桌面端 `position: sticky; top: 0; height: 100dvh` 的侧边栏改为相对 `<body>`（文档顶部）停靠；文档已经滚动后，整个侧边栏随之上移出屏。
- **修复**：新增 `setLightboxScrollLock()`，把滚动锁挂到根滚动容器 `<html>`（`html.is-scroll-locked { overflow: hidden; }`），不再改动 `<body>` 的 `overflow`；打开时记录 `scrollY`，关闭时还原（还原前临时设 `scroll-behavior: auto`，避免 `html { scroll-behavior: smooth }` 触发滚动动画）；`html.js { scrollbar-gutter: stable; }` 保证滚动条隐藏时宽度不跳。
- **影响范围**：仅灯箱打开 / 关闭时的滚动锁定方式；不动媒体请求、缩放 / 拖拽、布局与数据库，手机端抽屉式侧栏不受影响。

## 验证

- 真实 Chromium（Playwright，1440×900）实测：登录 → 首页滚动到底（`scrollY = 716`）→ 打开灯箱：侧边栏 `top = 0 / bottom = 900`、身份区 `top = 840 / bottom = 900` 保持不变；关闭后 `scrollY` 仍为 716，`is-scroll-locked` 已移除。
- 对照复现旧行为（把 `overflow: hidden` 放回 `<body>`）：侧边栏 `top = -716 / bottom = 184`、身份区 `top = 124`（落在屏幕中部），与反馈截图一致。
- `go vet ./...`、`go test ./...`（新增 `internal/server/v0201_test.go`）、`node --check web/static/js/app.js web/static/js/pjax.js`、`bash -n install.sh`、linux amd64 / arm64 交叉编译全部通过。
- 升级后真机手测见 README「服务器手测清单（v0.20.1）」。

## 获取 / 升级

- 已有站点：VPS 上执行 `sudo jotty` 选 2 更新到 `v0.20.1`。
- 新安装：使用 Release 资产 `install.sh`（或下载对应架构二进制与 `jotty.service`）。

---

# Jotty v0.20.0（首个生产版：交互细节与实时更新修复）

本版起进入生产版本线，**版本号不再带 `-m1` 后缀**。M1–M5 功能保持可用，数据库结构无变化，升级无需手动迁移。

## 修复与改进

- **后台「回到首页」**：全部后台页签的「管理后台」标题右侧新增「回到首页」按钮；概览页移除原先的「回到前台」，全站文案统一为「回到首页」。
- **API 令牌**：
  - 名称为空时点击「创建令牌」不再只是刷新：前端即时在输入框下方提示「请填写令牌名称（1–40 个字符）」并阻止提交；服务端仍校验并返回 `token_name_invalid`。
  - 设置页现在会渲染全部操作结果提示（成功为绿色、令牌校验类错误为红色），此前 `SettingsPage.Flash` 未输出导致提示不可见。
  - 吊销后的令牌立即从列表移除，不再越积越多（`ListAPITokens` 仅返回有效令牌）；10 个有效令牌上限不变，吊销后可继续创建。
- **实时更新（无需刷新）**：
  - 新发布笔记的卡片立即使用当前自定义头像、头衔胶囊与「站长」标识，不再显示首字头像（`BootViewer` 新增 `titleName` / `titleColor`）。
  - 置顶标识 `pin-tag--marker` 常驻卡片 DOM（未置顶 `hidden`），点 ⋮ 置顶 / 取消置顶时即时显示 / 隐藏。
  - 编辑保存后立即同步卡片的可见性标签与标签 chips。
  - 新发布卡片在服务端返回真实 ID 后，时间链接、复制链接与置顶标记链接即时更新为 `/m/{id}`。
- **手机端卡片身份区**：`≤599px` 时昵称行与时间行允许换行，取消 `@用户名` 的 76px 截断；昵称、头衔、站长徽章与完整用户名均可读，且不产生横向滚动。
- **文档**：README 更新到 v0.20.0（当前版本、功能特性、路线图、已知限制与「服务器手测清单（v0.20.0）」）。

## 验证

`go vet ./...`、`go test ./...`（新增 `v0200_test.go` 覆盖：管理后台头部「回到首页」位置与全后台无「回到前台」、设置页 Flash 渲染 / 空令牌名提示 / 吊销后列表移除、`boot.viewer` 头像与头衔字段、置顶标识显隐、乐观卡片与编辑同步静态接线、手机端换行 CSS）、`node --check web/static/js/app.js web/static/js/pjax.js`、`bash -n install.sh`、linux amd64 / arm64 交叉编译全部通过。真机核对项见 README「服务器手测清单（v0.20.0）」。

---

# Jotty v0.19.0-m1（时间线滚动到底加载更多、正式前台仅真实数据）

本版补齐 M2 遗留的「时间线滚动到底按需加载更多」，并让已安装的正式站点彻底只渲染真实数据库数据（M1 演示数据不再混入前台）。M1–M5 全部功能保持可用；数据库结构无变化，升级无需手动迁移。

## 新功能与修复

- **时间线滚动到底加载更多**：
  - 首页时间线每批约 20 条（`data-initial-batch="20"`），滚动接近底部自动拉取下一批，也可点击「加载更多」按钮。
  - 服务端新增 `GET /timeline?q=&tag=&date=&before=` 返回下一批日期分组 HTML 片段；游标为 **keyset**（`pinned DESC, created_at DESC, id DESC` 的 `pinned|created_at|id` Base64URL），筛选后的可见集合上续页不重复、不遗漏，分页期间新发布笔记不会打乱已加载批次，非法游标安全回退首批。
  - 只有当前批次的约 20 条会展开为卡片视图（表情 / 图片查询不再为全部笔记执行）；`q` / `tag` / `date` 筛选语义、可见性（访客只看公开、登录可见仅登录、他人「仅自己」永远不可见）与原先一致。
  - 前端：`app.js` 新增 `initTimeline` / `loadMoreTimeline` / `appendTimelineBatch`——`IntersectionObserver` 提前 400px 触发、同一时间只允许一个请求、同一日期分组自动并入已有 `.tl-group`、新卡片重新 portal ⋮ 菜单；新追加卡片仅对本次新增的 **≤6 张** 做轻量错峰入场（320ms、28ms 阶梯，仅 `transform` / `opacity`；已有卡片与分组不重绘），`prefers-reduced-motion` 降级为淡入；加载中禁用重复触发、失败保留当前内容并显示重试；加载完显示「已经看完了全部 N 条笔记」。
  - pjax 导航切换时由 `jotty:pjax-before-swap` 与 `initTimeline()` 递增 generation 并用 `AbortController` 取消在途批次、断开旧观察器，过期响应不会追加到新筛选页面。
  - 无 JS 回退：「加载更多」是真实链接（`/?...&before=` 整页加载较早一页，带 `data-pjax-skip`），并提供「回到最新」；`/timeline` 片段不计入 PV/UV。
- **正式前台仅真实数据（演示数据清理）**：
  - `visibleNotes` / `findNoteByID` / 用户主页 / 后台操作日志在站点已安装（存在 owner）后不再合并 `internal/demo` 的演示便签、演示作者、演示配色作者主页与演示日志；演示数据只在未安装预览路径可用。
  - 因此正式站点访问 `/m/1001` 等演示 ID 或 `/u/linyu` 等演示作者一律 404；首页、搜索、标签 / 日历计数、RSS 只由真实 SQLite 行生成。演示数据是代码生成的虚拟内容，**不在数据库里**，删除数据库行并不能去掉它（本版已从代码路径隔离）。
  - 侧栏标签 / 月历计数改为直接基于真实 memo 行计算，不再为侧栏构建全部卡片视图。
- **文档**：README 更新当前版本、功能说明、已知限制、路线图与「服务器手测清单（v0.19.0-m1）」。

## 验证

`go vet ./...`、`go test ./...`（新增 `home_pagination_test.go`：45 条笔记的三批游标分页顺序与不重不漏、page 间新发布笔记不重复、`q+tag+date` 筛选组合分页、非法游标回退、无 JS `?before=` 整页回退、访客 / 成员 / 他人私密笔记可见性隔离、`/timeline` 不计 PV、安装后演示数据在首页 / 搜索 / 详情 / 主页 / RSS / 后台日志全部消失、真实笔记与标签正常渲染、模板 / JS / CSS 静态接线；并调整旧测试改为播种真实笔记而非依赖演示数据）、`node --check web/static/js/app.js web/static/js/pjax.js`、`bash -n install.sh`、linux amd64 / arm64 交叉编译全部通过。真机手测项见 README「服务器手测清单（v0.19.0-m1）」。

## 线上需要怎么做

在服务器任意目录执行 `sudo jotty`，选菜单 **2「更新」**：自动备份 → 下载并校验新二进制 → 替换 → 重启 → 健康检查，失败自动回滚。数据库无迁移；升级后首页会只显示真实笔记（若此前只看到演示便签，说明站点还没有真实内容），请先发布至少 25 条笔记再按 README 清单验证滚动分页。

## 已知限制（v0.19.0-m1）

- 时间线每次请求仍需扫描全部可见真实行以完成关键词 / 标签 / 日期精确过滤与侧栏计数（个人站点规模下无碍；超大笔记量未做 SQL 层全文索引）。
- 详情页 / 用户主页 / RSS / 后台概览仍沿用 200 条有界窗口（本次只把首页时间线与侧栏计数改为全量读取）。
- 其他限制同 v0.18.0-m1（回收站 7 天磁盘占用、离线草稿仅本机、API Token 仅 `POST /api/v1/memos`、SW 仅缓存静态资源、统计口径等）。

---

# Jotty v0.18.0-m1（M5：回收站、统计与无 Cookie PV/UV、PWA、个人 API Token）

本版完成 **M5 里程碑**（SPEC §3.16 / §9 #26）。M1–M4 全部功能保持可用；数据库沿用 v1 结构（`memos.deleted_at`、`api_tokens`、`stats_daily`、`stats_uv_hashes` 已在既有迁移中预建），升级无需手动迁移数据。

## M5 新功能

- **回收站（7 天软删除）**：删除笔记改为写入 `memos.deleted_at` 移入回收站并保留 7 天；期间笔记从时间线、详情（`/m/{id}` 404）、搜索、用户主页、热力图与 RSS 全部消失，图片、表情反应与置顶状态保留。
  - 作者在账户设置 →「回收站」（`/recycle`）查看自己的已删除笔记（可见性、作者、删除时间、剩余天数〔≤1 天标「即将清理」〕、摘要、图片数），可「恢复」或「彻底删除」（二次确认）；恢复后原置顶与可见性保持不变。
  - 站长在后台「回收站」（`/admin/recycle`，新页签）管理全站可见的已删除笔记（自己 + 他人的公开 / 仅登录），可恢复或彻底删除；**始终不列出、不可恢复或彻底删除他人「仅自己」笔记**。普通成员访问 `/admin/recycle*` 一律 403。
  - 彻底删除在事务内删除笔记 / 图片 / 表情反应记录，并立即删除 `data/uploads/` 或 `data/private_uploads/` 对应图片目录；超过 7 天的条目由每日维护任务自动清理并删除文件。
  - 所有删除 / 恢复 / 彻底删除写入 `admin_logs`（`note.delete` / `note.restore` / `note.purge`）；写接口校验登录、归属、CSRF 与可见性，越权返回 404 / 403。
- **后台轻量统计 + 无 Cookie PV/UV**：后台概览新增「回收站 / 今日 PV / 今日 UV」统计卡，近 7 天访问行图（PV / UV 双条并标出今天），近 90 天累计 PV / UV、成功登录累计、当前有效会话与回收站条数及管理入口；「笔记」统计卡排除回收站内笔记。
  - 访问统计**不设置任何统计 Cookie、不保存原始 IP 或 User-Agent**：`stats_uv_hashes` 只存 `HMAC-SHA256(当日盐, IP + UA)` 的 64 位十六进制哈希用于当日 UV 去重（当日盐由 `session_secret` 与日期派生），`stats_daily` 只存 `date / pv / uv`；UV 哈希行次日清理，日统计保留 90 天后自动裁剪。
  - 只记录成功的 GET 页面响应：跳过 `/assets/`、`/media/`、`/avatar/`、`/api/`、`/__health`、`/feed.xml`、`/manifest.webmanifest`、`/sw.js`、`/favicon*`、4xx/5xx 响应、`Purpose` / `Sec-Purpose: prefetch` 预取请求与非 GET 请求；统计写入失败不影响页面响应。
- **PWA（manifest + 仅缓存静态资源的 Service Worker + 离线草稿）**：
  - `/manifest.webmanifest` 动态输出站点名、截断到 12 字符的 `short_name`、副标题、`lang=zh-CN`、`start_url=/`、`scope=/`、`display=standalone`、主题色（取后台外观默认种子色并小写化，非法值回退 `#6750a4`）与两个带哈希的 `favicon.svg` 图标（`any` / `maskable`），响应 `no-cache`。
  - `/sw.js` 为不含密钥的静态 Service Worker（根作用域 `Service-Worker-Allowed: /`，HTTP `no-cache`）：安装即 `skipWaiting`、激活清理旧缓存并 `clients.claim`，**只对同源 GET `/assets/` 下的带哈希静态资源做 cache-first**；HTML、`/api/*`、`/admin*`、`/media/*`、`/avatar/*`、`/sw.js`、`/manifest.webmanifest` 与所有非 GET 请求一律直连网络、绝不拦截或缓存。
  - 编辑器草稿保存在浏览器 `localStorage`（`jotty_draft_v2:` 前缀，新笔记按用户 / 访客区分、编辑按笔记 ID 区分，含正文与可见性）：离线或保存 / 发布失败时提示「当前离线：草稿已保存在本机，联网后再发布 / 保存」，重新打开或刷新自动恢复（含可见性），取消编辑、发布成功或删除笔记后清除；草稿不经过 Service Worker、不发送到远端。
- **个人 API Token + `POST /api/v1/memos`**：
  - 账户设置「API 令牌」真实可用（原「M5 开放」占位移除）：创建令牌（名称 1–40 字符、拒绝控制字符与零宽字符）、列表显示前缀 / 创建时间 / 最近使用 / 有效或已吊销、可吊销；每人最多 10 个有效令牌，吊销后可再创建。
  - 明文令牌只在创建后的下一次设置页渲染**显示一次**（带复制按钮与一次性提示），刷新或离开后不再显示；数据库只保存 SHA-256 哈希与 `jotty_pat_` + 8 位前缀。
  - `POST /api/v1/memos`（`Authorization: Bearer <token>`，JSON：`content`、可选 `visibility=public|login|private`〔默认 `public`〕、可选 `imageKeys` 最多 4 张）以令牌所属用户身份发布笔记，返回 201 与笔记 ID / 可见性 / 作者；非法正文、超长（>10000 字符，413）、非法 visibility、无效 / 他人 / 已绑定 / 超过 4 张的图片返回 4xx JSON 错误且不残留笔记。
  - 每个令牌限流 60 次/小时（超限 429 + `Retry-After`）；缺失 / 错误 / 已吊销令牌或已被禁用用户的令牌返回 401（带 `WWW-Authenticate: Bearer`）；`/api/v1/*` 完全不读取 Cookie 会话、不参与 Cookie CSRF，也不会下发匿名 CSRF Cookie。
  - 创建 / 吊销令牌写入 `admin_logs`（`token.create` / `token.revoke`）；令牌只能操作自己的数据，无法吊销他人的令牌（`token_missing`）。
- **附带修复（图片作用域一致性）**：此前 `/memo/new`、`/memo/{id}/edit` 在「图片上传时的可见性与笔记可见性不一致」时只改数据库作用域而不移动磁盘目录，导致图片 404 且彻底删除时漏删。现在统一由 `bindImagesWithScope` 在绑定待发布图片前把图片目录迁移到 `uploads/` 或 `private_uploads/`，绑定失败则回滚迁移；`/api/v1/memos` 同样走这一逻辑。
- **文档**：README 更新 M5 功能说明、统计隐私口径、回收站磁盘占用、API Token 使用示例（`curl`）、已知限制（M5）与「服务器手测清单（M5）」。

## 验证

`go vet ./...`、`go test ./...`（新增 `m5_test.go`：回收站作者 / 站长流程与越权隔离、他人私密笔记保护、7 天过期自动清理与图片文件删除、PV/UV 去重与跳过规则、统计表无原始 IP/UA、90 天裁剪与次日 UV 哈希清理、后台概览数字与行图、manifest 动态字段 / 主题色回退、SW 静态与作用域断言、令牌创建 / 一次性显示 / 仅存哈希 / 上限 10 / 吊销 / 禁用用户、API 发布校验 / 图片作用域迁移 / 限流 429 / 无 Cookie 无 CSRF、静态接线与模板 / JS / CSS 断言）、`node --check web/static/js/app.js web/static/js/pjax.js web/sw.js`、`bash -n install.sh`、linux amd64 / arm64 交叉编译全部通过。真机手测项见 README「服务器手测清单（M5）」。

## 线上需要怎么做

在服务器任意目录执行 `sudo jotty`，选菜单 **2「更新」**：自动备份 → 下载并校验新二进制 → 替换 → 重启 → 健康检查，失败自动回滚。数据库无需手动迁移（v1 结构已含全部所需表与列）；`config.json`、数据库与全部图片 / 头像 / 设置保留。更新后建议按 README「服务器手测清单（M5）」确认回收站、统计、PWA 与 API 令牌。

## 已知限制（M5）

- 回收站 7 天内图片仍占磁盘与配额（彻底删除或到期后才释放）；回收站不是备份，备份请用 `jotty backup`。
- 个人 API Token 目前仅提供 `POST /api/v1/memos`（不支持读取 / 编辑 / 删除 / 上传媒体），60 次/小时；令牌明文丢失只能吊销重建。
- Service Worker 只缓存 `/assets/` 静态资源，不提供离线页面或离线阅读；离线草稿只在当前浏览器 `localStorage`，不跨设备同步。
- 访问统计为服务端页面计数（禁用 JS 的访问也计入 PV），UV 基于 IP+UA 哈希去重；统计保留 90 天，UV 哈希次日删除。
- 时间线仍为一次加载上限 200 条；邀请码注册、TOTP、ZIP 导入、编辑历史、用户简介等候选功能按 SPEC §3.16 未实现；随机漫游 / 那年今日按 v3.21 已取消。

---

# Jotty v0.17.0-m1（M4：后台完整、头衔、导出与上线条）

本版完成 **M4 里程碑**，并附带修复真机反馈的「站点信息保存后 pjax 不实时更新」问题。M1–M3 全部功能保持可用。

## 小修复：站点信息保存即时同步外壳

- 后台「站点设置」走 pjax 保存时只替换主内容区，左侧站点名、全站页脚与浏览器标题不会立即变化。现在 `jotty:pjax-after` 会检测 `#jotty-boot` 中站点字段变化，**仅在站点名 / 副标题 / 页脚说明 / 备案号变化时**即时同步侧栏品牌名、`aria-label`、页脚各项（空值自动隐藏分隔符）、`<title>` 与 meta description；普通 pjax 导航不触碰外壳。

## M4 新功能

- **成员管理（真实写库）**：启用 / 禁用（禁用立即吊销全部会话并阻止登录）、重置密码（一次性随机临时密码只显示一次 + 强制改密 + 吊销会话）、删除成员（二次确认，级联删除笔记 / 图片文件 / 头像目录 / 表情反应 / 授予记录 / 会话 / API 令牌）、单人配额覆盖与恢复默认、管理头衔授予与佩戴；禁止对 owner 自身执行保护动作；所有操作记 `admin_logs`。
- **头衔库 `/admin/titles`**：真实新建 / 编辑 / 删除（名称 1–12 字符、禁止 `<` `>` 与控制 / 零宽字符、全站唯一不区分大小写、9 色白名单、上限 50）；删除同事务清理 `user_titles` 与佩戴者 `title_id`；「授予全体」二次确认，跳过已持有者且不改当前佩戴；实时胶囊预览与持有 / 佩戴人数统计。
- **账户设置「我的头衔」**：普通用户只看到被授予的头衔，点选即保存并 Toast；owner 无需授予即可佩戴任意头衔；撤销佩戴自动置空；失效头衔自动回退不显示；切换限流 20 次/小时；普通用户越权调用后台写接口一律 403；所有佩戴写入记 `admin_logs`。
- **全站头衔胶囊**：卡片、详情、用户主页、侧栏身份菜单、账户设置预览、后台成员列表与对话框全部由真实数据渲染；RSS 与搜索不包含头衔。
- **内容管理**：列出真实可见笔记（不含他人「仅自己」），支持关键词 / 用户名筛选，删除即时永久生效、清理关联图片文件并记日志；owner 仍无法查看或删除他人「仅自己」。
- **全站导出 `/admin/export`**：仅 owner、二次确认、CSRF；服务端流式写入系统临时 ZIP 文件后下载、下载完成立即删除；包含 `manifest.json`、`notes.json`（全部笔记含非公开、标签、反应统计与图片映射）、`users_public.json`（含 `current_title` / `granted_titles`）、`images/`（全部变体，公开与私有）、`avatars/`；**不含密码哈希、会话令牌与 API 令牌**。
- **后台真实统计**：概览页与成员列表改用真实成员 / 笔记 / 图片 / 表情反应 / 配额用量数据。
- **文档**：README 更新备份恢复、后台管理、导出隐私、反代与安全头说明，并新增「服务器手测清单（M4）」。

## 验证

`go vet ./...`、`go test ./...`（新增 `m4_test.go` 与 `site_live_test.go`，覆盖头衔 CRUD / 校验 / 上限 / 授予全体 / 删除清理、佩戴权限与限流、成员全动作与 owner 保护、导出 ZIP 结构与隐私、内容管理与私密隔离、越权 403、站点信息 boot 与实时同步）、`node --check web/static/js/app.js`、`bash -n install.sh`、linux amd64 / arm64 交叉编译全部通过。真机手测项见 README「服务器手测清单（M4）」。

## 线上需要怎么做

在服务器任意目录执行 `sudo jotty`，选菜单 **2「更新」**：自动备份 → 下载并校验新二进制 → 替换 → 重启 → 健康检查，失败自动回滚。数据库无需手动迁移（v1 结构已含全部所需表与列）；`config.json`、数据库与全部图片 / 头像保留。

---

# Jotty v0.16.4-m1（暗色主题色修复）

这是 v0.16.3-m1 之后的纯修复版，按真机手测反馈修复「暗色模式下切换主题色无效」的问题，不涉及需求、数据格式或 M3 功能范围。M3（图片与自定义头像）全部功能保持可用。

## 修复了什么

- **暗色下切换主题色即时生效**：`tokens.css` 将暗色整套配色定义在 `:root[data-theme="dark"]`（CSS 特异性 0,2,0），而动态换肤的 `<style id="jotty-dynamic-theme">` 之前注入在裸 `:root`（0,1,0）。亮色模式没有同级竞争规则所以正常生效；暗色模式下更高特异性的默认色始终盖过注入色，表现为「切换主题色没变化」。现在运行时换肤（`app.js` 的 `applyTheme`）与首屏缓存回放（`layout.html`）都改用 `:root[data-theme]{...}`（0,2,0），与暗色块同级、并因源码顺序靠后而胜出。亮色 / 暗色下切换种子色均即时生效，无需刷新。
- **不影响已有配色**：只改变注入规则的选择器，配色算法、缓存、明暗切换与访客手动主题逻辑全部不变。

## 保持一致的部分

v0.16.3-m1 的外观设置保存即时生效、v0.16.2-m1 的 6 项交互修复、v0.16.1-m1 的灯箱性能修复，以及 M3 全部图片 / 头像功能（上传、三档 WebP + GIF、受控路由、配额、灯箱、全站头像同步）——行为全部保持。

## 线上需要怎么做

在服务器任意目录执行 `sudo jotty`，选菜单 **2「更新」**：自动备份 → 下载并校验新二进制 → 替换 → 重启 → 健康检查，失败自动回滚。`config.json`、数据库、`data/uploads/`、`data/private_uploads/`、`data/avatars/` 与已有图片 / 头像全部保留。

## 验证

`go vet ./...`、`go test ./...`（新增 `theme_seed_dark_test.go` 静态断言锁定两处注入均使用 `:root[data-theme]{...}`）、`node --check web/static/js/app.js`、`bash -n install.sh`，以及 linux amd64/arm64 交叉编译，全部通过。

---

# Jotty v0.16.3-m1（外观设置实时生效修复）

这是 v0.16.2-m1 之后的纯修复版，按真机手测反馈修复后台「外观设置」保存后不实时生效的问题，不涉及需求、数据格式或 M3 功能范围。M3（图片与自定义头像）全部功能保持可用。

## 修复了什么

- **明暗色保存后立即生效**：后台外观设置页通过 pjax 保存，原先只刷新了页面内的配置对象、却没有重新应用主题（负责换肤的脚本只在整页加载时运行），导致改了亮 / 暗模式要手动刷新网页才看得到效果。现在保存后即时换肤，无需刷新。
- **主题色（种子色）保存后确实变化**：原先即使刷新，之前在主题面板里手动选过的种子色仍会盖住新保存的站点默认色，看起来「改了没变化」。现在保存站点默认色会清掉本机的旧覆盖并立即按新色重新计算整套配色，保存即变。
- **不影响访客手动主题**：只有站点默认外观真的发生变化时才强制应用；日常页面切换（pjax）仍完整保留访客自己选择的明暗与配色。

## 保持一致的部分

图片上传（三来源 + 前端压缩）、WebP 三档 + GIF、受控媒体 / 头像路由、配额与可见性迁移、自定义头像全站同步，以及 v0.16.1-m1 灯箱性能修复、v0.16.2-m1 的 6 项交互修复——行为全部保持。

## 线上需要怎么做

在服务器任意目录执行 `sudo jotty`，选菜单 **2「更新」**：自动备份 → 下载并校验新二进制 → 替换 → 重启 → 健康检查，失败自动回滚。`config.json`、数据库、`data/uploads/`、`data/private_uploads/`、`data/avatars/` 与已有图片 / 头像全部保留。

## 验证

`go vet ./...`、`go test ./...`（含外观实时生效的静态回归断言）、`node --check`、`bash -n install.sh`、linux amd64/arm64 交叉编译，全部通过。CI 与 Release 资产校验见 GitHub。

完整说明见仓库 `README.md`。

---

# Jotty v0.16.2-m1（M3 交互细节修复）

这是 v0.16.1-m1 之后的纯修复版，按真机手测反馈修 6 处交互细节，不涉及需求、数据格式或 M3 功能范围。M3（图片与自定义头像）全部功能保持可用。

## 修复了什么

- **账户设置加「回到首页」按钮**：页头新增与后台「回到前台」同款的操作按钮，登录后不必再绕侧栏才能回时间线。
- **手机抽屉点导航后自动关闭**：点侧栏里任意链接（筛选 / 标签 / 日期，以及身份菜单里的账户设置 / 后台 / 主题）后抽屉自动关掉；pjax 换页完成后也会关闭，不再出现「跳到账户设置但抽屉盖着、还关不掉」。
- **身份菜单不再悬停误弹**：侧栏底部头像 + 名字那一行只有点击 / 键盘才打开菜单，鼠标移过去不会自动弹出（符合 SPEC §3.2「点击或键盘聚焦打开」）。
- **打开抽屉不再呼出输入法**：焦点改为进入抽屉容器本身，不再自动落到搜索框；需要搜索时仍可用专用快捷键直接聚焦搜索框。
- **发布带图笔记立即看到图**：新卡片现在会按服务端返回宽高 / 主色渲染与 SSR 同构的图片网格（含灯箱所需 data 属性），发布后立刻可见，不必刷新页面。
- **账户设置 vs 后台的刷新差异保持不变**：账户设置等前台页面走 pjax 无刷新、进入后台走整页跳转，这是 SPEC §3.17 与第 34 条「禁止串壳」的硬性要求，不是缺陷，未改动。

## 保持一致的部分

图片上传（三来源 + 前端压缩）、WebP 三档 + GIF、受控媒体 / 头像路由、配额与可见性迁移、自定义头像全站同步、灯箱放大性能修复（v0.16.1-m1）——行为全部保持。

## 线上需要怎么做

在服务器任意目录执行 `sudo jotty`，选菜单 **2「更新」**：自动备份 → 下载并校验新二进制 → 替换 → 重启 → 健康检查，失败自动回滚。`config.json`、数据库、`data/uploads/`、`data/private_uploads/`、`data/avatars/` 与已有图片 / 头像全部保留。

## 验证

`go vet ./...`、`go test ./...`（含灯箱动效与本轮交互细节的静态回归断言）、`node --check`、`bash -n install.sh`、linux amd64/arm64 交叉编译，全部通过。CI 与 Release 资产校验见 GitHub。

完整说明见仓库 `README.md`。
