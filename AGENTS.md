# AGENTS.md — Jotty（小记）开发规范

本文件是本仓库的开发规范，面向所有参与开发的人与 AI 助手（WorkBuddy、Codex、Claude Code、Cursor 等会自动读取仓库根目录的 `AGENTS.md`）。**开始任何改动前必须先读完本文件**，并同时遵守：

- `SPEC.md`：唯一需求来源（产品规格、验收条款、设计决策；与本文件冲突时，功能需求以 `SPEC.md` 为准，开发流程与发布权限以本文件为准）。
- `.workbuddy/skills/jotty-motion/SKILL.md`：涉及任何页面动效、过渡、抽屉、菜单、pjax 改动前必须加载。
- `README.md`：部署、配置、功能特性与「服务器手测清单」；`RELEASE_NOTES.md`：各版本详细改动与验证记录；`docs/API.md`：`/api/v1` 端点与作用域；`docs/CHANGELOG.md`：SPEC 需求变更历史（只追加，日常开发不必读）。

## 1. 最高优先级规则（不得绕过）

1. **未经用户明确批准，严禁发布版本**：
   - 不得自行修改应用版本号（README「当前版本」、`RELEASE_NOTES.md` 新版本标题、二进制注入的 `vX.Y.Z` 等）；
   - 不得创建 / 移动 / 推送版本 tag（`v*` tag 会触发 GitHub Actions 的 Release 工作流）；
   - 不得创建 / 更新 GitHub Release，不得部署上线或通知线上更新；
   - 用户批准发布前，功能完成后停在「已实现、已验证、已提交」状态，向用户汇报并等待验收与发版指令；不得「顺手发版」。
2. **只批准 Release 不等于批准版本号以外的发布动作**：用户批准发布时，按其确定的版本号与范围执行；用户未指定版本号时先提出建议并确认，再执行发版流程（见 §6）。
3. **main 直接提交**：本仓库采用单主干，改动可在本地验证通过后直接提交到 `main`；不要求 feature 分支或 PR。**push 到 `main` 允许**，但推送后要主动查看并汇报 CI 结果；**绝不能推送 tag**，除非已获发版批准。
4. **全量验证门槛是完成定义的一部分**（见 §4）：任何一项没过都不算完成；不得声称通过、不得伪造数据、不得跳过或放宽门禁。确实因环境原因无法执行某项（如外网不可用）时，必须如实说明未验证的部分与原因。
5. **不得删除 `.workbuddy/`**（项目记忆与项目级 `jotty-motion` 技能随仓库保存）；不得提交 `data/`、`*.db*`、`*.zip`、`*.log`、`dist/`、`.tmp*` 等本地运行产物（遵循 `.gitignore`）。
6. **不扩大范围**：只改与当前需求直接相关的文件，不做无关重构、不全局重排版、不改无关测试文案；发现额外问题写进汇报的「后续改进」，经用户同意再做。

## 2. 技术栈与目录地图

- **形态**：Go 单二进制（`cmd/jotty`）+ `chi v5` 路由 + `html/template` SSR（`//go:embed`）+ 原生 JS（无构建步骤）+ MD3 CSS；SQLite 单文件（`modernc.org/sqlite`，WAL，单份最终 DDL，无迁移与兼容层）；选型细节见 `SPEC.md` §5，Go 版本以 `go.mod` 为准。
- `internal/db/`：打开数据库、设置 PRAGMA 并按单份最终结构 `schemaDDL` 建表（`db.go`）；`schema_test.go` 验证全新库一次建全表、已有库不被改动。不做迁移也不兼容旧库：改表结构直接改 `schemaDDL`，旧库删除 `data/app.db` 重建。
- `internal/store/`：数据访问与不变量（事务、唯一约束、权限边界、导入合并 `ApplyImport`）；业务规则优先在 store 层强制，HTTP 层再做错误码 / 提示映射。
- `internal/server/`：handler、视图模型（`view*.go`）、路由（`app.go` / `routes.go`）、中间件（`middleware.go`）、渲染（`render.go`）、限流、审计、闪信 `flashFor`；测试辅助集中在 `m2*` / `m4*` / `m5*` / `test_helpers_test.go` 及 `readTemplate`，行为测试按功能命名（`api_v1_test.go`、`badges_test.go`、`export_import_test.go` 等），不再新增版本号命名的守卫文件。
- `internal/auth`、`internal/config`、`internal/media`、`internal/markdown`、`internal/ops`、`internal/demo`：认证 / 配置 / 媒体与头像变体 / Markdown 清洗 / 安装与更新 / 无库演示模式。
- `web/templates/`：SSR 模板。共享片段在 `web/templates/partials/`（`icons.html` 是唯一的 `<symbol id="i-*">` sprite、`chips.html` 的 `title_chip` / `badge_chip`、`note_card.html`、`sidebar.html` 等）。
- `web/static/js/`：无打包、按页面模块拆分的原生 JS（`core.js`、`pjax.js`、`app-theme.js`、`app-shell.js`、`app-editor*.js`、`app-notes.js`、`app-reactions.js`、`app-dialogs.js`、`app-lightbox.js`、`app-pages*.js`、`app-boot.js`），脚本顺序在 `layout.html` 与 `buttons_test.go` 的 `appJSParts` 中同步维护；纯函数单测在 `tests/js/core.test.js`。
- `web/static/css/app.css`：MD3 token + 组件样式；主题相关颜色一律用 token，不写死浅色 / 深色值。
- `scripts/check-coverage.py`（覆盖率门禁）、`scripts/e2e/smoke.py`（真实 Chromium 冒烟）、`scripts/gen-*.mjs`（仅在改动态取色 vendor / 全量色板时使用）。
- 仓库外的临时脚本（Playwright 实拍、文档更新脚本等）不要提交进仓库；一次性改动尽量直接改源文件，需要脚本辅助时放工作区临时目录。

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
# 1) 格式与静态检查（必须 0 输出 / 0 告警）
gofmt -l .
go vet ./...
staticcheck ./...        # go install honnef.co/go/tools/cmd/staticcheck@v0.8.2

# 2) 全量 Go 测试 + 覆盖率门禁（必须全部 ok 且门禁通过）
go test ./... -count=1 -cover | tee coverage.txt
python scripts/check-coverage.py coverage.txt     # Linux / CI 用 python3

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
- **CI 必须通过**：push 到 `main` 后查看 GitHub Actions（CI 与 Release 仅在已批准发版时才有）结论并写进汇报。
- Windows / Git Bash 下若 `go`、`node`、`python` 不在 PATH，使用本机安装路径；命令语义与上表一致即可。
- 覆盖率门禁下限见 `scripts/check-coverage.py`（当前最低：cmd/jotty 70%、auth 65%、config 70%、markdown 85%、media 70%、ops 68%、server 70%）；门禁只升不降，禁止通过删测试 / 跳过断言来「过门禁」。

## 5. 测试规范

- **修 bug**：先补能复现的回归测试，再修；测试名与断言直指根因。
- **新功能**：
  - 数据层：新增 store 不变量要有直接测试（正常 + 拒绝路径，含 `errors.Is` 哨兵错误）。
  - HTTP 层：覆盖成功路径、未登录 / 非 owner / 未授予 / 非法参数 / 缺 CSRF / 限流 / 审计 / 错误码与页面提示。
  - 数据库结构：直接改 `internal/db` 的单份 `schemaDDL`，由 `schema_test.go` 断言全新库建全表、已有库不被改写；不写迁移代码，也不为新字段补旧数据兼容。
  - 模板：新增 / 修改按钮必须遵守 `buttons_test.go` 的 `TestButtonContentIsIconPlusSingleTextNode`（`.btn` 内为「可选 icon + 单一文本节点」，不得包 `<span>` 或留隐藏图标占位）；新增图标必须在 `web/templates/partials/icons.html` 定义 `<symbol id="i-…">`，空图标不得输出 icon 节点。
  - 静态守卫：重大重构（移除旧字段 / 旧接口 / 旧模板标记 / 旧 CSS 类）要加字符串级静态守卫测试，防止旧实现回流；同时检查 `manifest`、静态模板和 JS 关键分支。
- 测试必须**确定性**、可并行、用临时目录与 `httptest`，不依赖外网、不依赖系统时间敏感断言（必要时注入时钟 / 容差）。
- 旧测试断言因**有意的行为变更**需要更新时，必须同步改文案并保持同等或更强覆盖，不能直接删测试文件；删除前确认其覆盖已被新测试替代并在汇报中说明。
- JS 纯逻辑放 `core.js` 并在 `tests/js/core.test.js` 用 `node:test` 覆盖；DOM 交互交给 Playwright / smoke 实拍。

## 6. 版本号与发版流程（**必须事先获得用户批准**）

- 未获批准时：**不改版本号、不打 tag、不建 Release、不部署**；普通 commit 标题不带 `vX.Y.Z`（见下）。
- 获得「发布 vX.Y.Z」明确批准后，按顺序执行：
  1. 更新文档版本引用：
     - `README.md`：顶部「当前版本」、特性说明、导出 / 限流 / 后台说明、新增「服务器手测清单（vX.Y.Z）」逐项清单、版本历史顶部条目；
     - `RELEASE_NOTES.md`：顶部新增该版本完整段落（背景 / 新增 / 规则与边界 / 文档与测试 / **真实验证数据** / 获取升级），按时间倒序保留历史；
     - `SPEC.md`：标题与版本行升 `v3.xx`、受影响条款同步（只写当前有效需求）；`docs/CHANGELOG.md` 顶部新增该版本条目；
     - `docs/API.md`：仅当 API 变化时更新；
  2. 重新执行 §4 全量门槛（含 smoke、Playwright 实拍、交叉编译）；
  3. `git add -A && git commit -m "feat: vX.Y.Z <中文摘要>"`（修复发版用 `fix:`）；
  4. `git tag vX.Y.Z && git push origin main && git push origin vX.Y.Z`；
  5. 等待并核实 GitHub Actions「CI」与「Release」都 success；
  6. 核验 Release 资产：`jotty-linux-amd64`、`jotty-linux-arm64`、`install.sh`、`jotty.service`、`SHA256SUMS` 齐全且大小 / 哈希与本地同参数构建（`-trimpath -ldflags "-s -w -X main.Version=vX.Y.Z"`）一致；特征字符串（新路由、新错误码、新文案、版本号等）在二进制中存在。若外网下载受限，如实说明「哪些项通过 API / SHA256SUMS / 本地同参数构建核验、哪些未能逐字节核验」，不得含糊；
  7. 汇报发布结果（commit、tag、run 链接、资产大小 / SHA256），并更新工作区记忆日志。
- 版本语义（0.x 系列）：新功能升 minor（如 v0.27.0 → v0.28.0），纯修复升 patch（v0.27.0 → v0.27.1）；最终版本号以用户指定为准。

## 7. 文档同步矩阵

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

# 提交（未获批发版时不要带 vX.Y.Z）
git add -A && git commit -m "feat: <摘要>"
```

> 本规范自 v0.27.0 之后生效；如需修订，直接修改本文件并在提交说明中写明原因，涉及发布权限的条款变更需用户确认。
