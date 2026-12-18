# Jotty（小记）· 碎片笔记站

Jotty 是一个可以自己托管的碎片笔记站：Go 单二进制、内嵌 SQLite（纯 Go，WAL，无 cgo）、服务端渲染 + 原生 JS 的 Material Design 3 界面，支持动态取色与完整的浅色 / 深色主题。

> 当前版本：**v0.23.1（生产版，版本号不带 `-m1` 后缀）**（外链 logo 左侧留白、移除移动端右下角写笔记 FAB） · 当前里程碑：**M5（功能已完成，进入生产版本线）**。M1 已交付全站 UI、演示数据集、安装向导、`jotty init`、登录会话、账户设置、后台系统页运行时改端口、`install.sh` 一键脚本与 CI/Release。M2 已把笔记发布 / 编辑 / 删除 / 置顶、三档可见性、Markdown 安全渲染、标签 / 搜索、表情反应、用户主页热力图与 RSS 接上真实 SQLite 数据，并补齐 CSRF 与限流。M3 已接上真实图片上传管线（WebP 三档 + GIF + 配额 + 受控媒体路由 + 灯箱按需取图）与自定义头像（上传 / 更换 / 恢复默认 + 全站即时更新）。M4 已交付后台完整管理（成员 / 头衔 / 内容 / 导出 / 日志 / 系统）、全站头衔展示与一键修复站点信息 pjax 实时同步。M5 已交付回收站（软删除 7 天 / 恢复 / 彻底删除清文件）、后台轻量统计 + 无 Cookie 日 PV/UV（每日盐哈希 IP+UA、保留 90 天）、PWA（manifest + 仅缓存 `/assets/` 的 Service Worker + 离线草稿）与个人 API Token（仅存哈希、只显示一次、`POST /api/v1/memos` 60 次/小时）。**v0.19.0-m1** 补全 M2 遗留的「时间线滚动到底按需加载更多」（keyset 游标分页 + 新卡片 ≤6 错峰 + 无 JS 回退链接），并让**已安装的正式前台只读取真实数据库数据**——M1 演示数据不再混入首页 / 搜索 / 详情 / 主页 / RSS / 后台日志；**v0.20.0** 起进入生产版本线（版本号不再带 `-m1`）：后台「管理后台」右侧新增「回到首页」、令牌空名校验提示且吊销后移出列表、新卡片即时使用当前头像 / 头衔 / 置顶标识、编辑后标签与可见性同步、手机卡片身份行换行不再截断昵称与 `@用户名`；**v0.20.1** 修复桌面端滚动到底部后点开灯箱时 sticky 侧边栏被顶出屏幕（滚动锁由 `<body>` 移到 `<html>`，关闭灯箱后还原滚动位置）；**v0.20.2** 修复真实笔记上加 / 取消表情反应误弹「演示模式」提示，以及取消最后一个反应未写入数据库、刷新后复现的问题；**v0.20.3** 进入代码质量提升阶段（批次 1）：清理 `app.js` 死代码，发布 / 编辑 Toast 统一以 `isRealNote(card)` 判断真实笔记与演示卡片，表情反应持久化失败时回滚乐观 UI 并提示错误、请求期间忽略快速连点并以服务端返回的 `active/count` 校准；**v0.20.4** 完成代码质量批次 3：`cmd/jotty` CLI 测试（覆盖率 0% → 76.8%）、`core.js` 纯函数 `node:test` 单测、仓库内 `scripts/e2e/smoke.py` 真实浏览器冒烟脚本，CI 新增 `gofmt` / `staticcheck` / 覆盖率下限门禁，并清理 13 处 `staticcheck` 存量告警（7 个未使用函数、3 处测试无效赋值、3 处品牌名大写文案改为 lint 注释保留原样）；**v0.21.0** 完成代码质量批次 2（等价结构重构）：`app.js` 按功能拆为 8 个按序 `defer` 的同作用域分片、模板抽出共用的 CSRF 与成功 Flash partial、删除 `app.css` 中 5 处完全重复的规则；**v0.22.0** 标签改为独立字段：数据库迁移 v2 新增 `memos.tags` 并把旧正文中的 `#标签` 搬到该列、清理正文，编辑器新增独立标签输入区（输入 1–30 字符、每条最多 10 个、逐条添加/移除、支持标签建议、正文不再写 `#标签`），卡片以 `data-tags` 渲染不带 `#` 的标签胶囊，API `POST /api/v1/memos` 支持 `tags` 数组；同时按移动端图标化清单把草稿状态、取消编辑、图片按钮、可见性胶囊、卡片展开全文、详情返回、回收站恢复/彻底删除、令牌复制/吊销 8 处文字改为小图标；**v0.23.0** 标签入口从正文下方移到底部操作栏「标签」图标按钮（带已选数量徽标），点开浮层输入 / 建议 / 胶囊，窄屏自动贴合视口；Markdown 外链识别 27 个常见站点并前置内置品牌原色 SVG logo（近黑色品牌用白底 tile，未收录域名不加，RSS 与搜索摘要仍纯文本）；修复桌面发布 / 编辑按钮点击后因涟漪 span 成为末尾节点导致文字重复「发布发布」并换行增高的问题；**v0.23.1** 外链品牌 logo 增加左侧间距（`margin: 0 0.32em 0 0.3em`，与前置文字分开约 4.5px），并移除移动端右下角「写笔记」FAB（模板按钮、CSS、JS 事件一并删除；「回到顶部」按钮在手机端下移到右下角 18px）；候选功能见文末 [里程碑范围与路线图](#里程碑范围与路线图)。

---

## 功能特性

- **v0.23.1 外链 logo 间距与移除移动端写笔记 FAB**：① 外链品牌 logo `.link-logo` 原仅设置 `margin-right: 0.32em`，图标与前面紧邻的中文 / 文字贴在一起；现改为 `margin: 0 0.32em 0 0.3em`（16px 正文下左右约 4.5px / 4.8px），前置文字与图标、图标与链接文字两侧留白均衡。② 移除移动端右下角「写笔记」悬浮按钮（`.fab--editor` / `[data-fab-editor]`）：删除 `layout.html` 中的按钮、`app-boot.js` 中对应的展开编辑器并滚动聚焦事件块，以及 `app.css` 全部 `.fab--editor` 规则；仅保留 `.fab--top` 回到顶部按钮，手机端底部位置由 `74px` 调整为 `max(18px, env(safe-area-inset-bottom))`（拆掉原上下堆叠偏移）。③ 新增 `internal/server/v0231_test.go` 静态守卫（`.link-logo` 左侧间距、`.fab--editor` / `data-fab-editor` 不再出现、两处 `@media (max-width:599px)` 的 `.fab--top` 底距、`layout.html` 保留 `data-back-to-top`）。
- **v0.23.0 标签浮层、外链品牌 logo 与发布按钮修复**：① **标签入口改为底部操作栏（方案 A）**：删除正文下方的独立标签条，改在编辑器底部操作栏图片按钮右侧新增「标签」tonal 圆形图标按钮（选中标签时显示右上角数量徽标，`aria-label` / `title` 同步「标签：已选 N 个」）；点击打开锚定在按钮上方的浮层（`role="dialog"`，标题「标签」+「最多 10 个」，已选胶囊 + 输入框 + 建议列表），外部点击 / Esc / 发布自动收下未确认的残余文本并关闭；浮层在 390px 窄屏自动水平钳制在视口内（`positionTagPop` + `resize` 重算），多个编辑器同时只开一个浮层；正文 `#标签` 补全与 `updateTagSuggest` / `insertTag` 旧代码删除。② **外链常见站点 logo**：`internal/markdown/linkicons.go` + `linkicons_data.go` 内置 27 个站点的 Simple Icons（CC0）SVG path 与品牌原色（GitHub、GitLab、YouTube、Bilibili、X、微博、知乎、小红书、微信、Telegram、Discord、Wikipedia、Stack Overflow、Reddit、Google、Gmail、Notion、Figma、Medium、V2EX、掘金、豆瓣、百度、Instagram、LinkedIn、OpenAI 等）；渲染时仅对 `http(s)` 外链解析域名并逐级匹配主子域（`gist.github.com`、`www.bilibili.com` 等），在链接文字前插入 `aria-hidden` 的 `link-logo` SVG，不联网抓取、未收录域名不加；近黑色品牌（GitHub / X / Notion / Medium / V2EX / 百度 / LinkedIn / OpenAI / Wikipedia）使用白底圆角 `link-logo--tile`，深色主题仍清晰；预览 / 卡片 / 详情共用渲染，`PlainText` / 搜索摘要 / RSS 仍为纯文本无 logo；SVG 为常量生成，不回显用户输入。③ **发布按钮修复**：`setBtnText` 此前只改 `lastChild`（文本节点）否则追加，首次点击后涟漪 `<span class="ripple">` 成为末尾子节点，导致后续更新再追加一个文本节点，发布结束按钮显示「发布发布」且按钮被压到 120px 宽换行增高（94×38 → 120×49）；现从后向前找第一个非空文本节点更新，否则插到 ripple 前（`:scope > .ripple`），并为 `.editor__publish` 加 `white-space: nowrap`，实测发布前后按钮保持 94×38、仅一个文本节点「发布」。④ **测试**：新增 `internal/markdown/linkicons_test.go`（域名匹配 / 子域 / 伪造域 / 非 http / 相对 URL 不加、logo 渲染、纯文本无 logo、恶意 title 与属性注入不可绕过）、`internal/server/v0230_test.go`（卡片 / 详情 / 预览外链 logo、未知域名不加、RSS 纯文本、方案 A 模板与 CSS / JS 静态守卫、发布按钮修复接线），`v0220_test.go` 同步，`smoke.py` 扩充到 42 项断言（浮层初始关闭、徽标计数、发布后单「发布」与浮层关闭、预览 / 卡片 logo 与未知域名、编辑与刷新持久化）。
- **v0.22.0 标签独立字段与移动端图标化**：① **标签不再写进正文**：编辑器正文关闭 `#标签` 自动补全提取入口，正文下方新增独立标签输入区（`tag` 图标 + 可换行胶囊列表 + 输入框「添加标签…」），支持逗号 / 中文逗号 / 空格 / 分号分隔自动拆条、Enter / 空格 / 逗号确认、退格删除最后一个、失焦自动收下残余输入、点击建议项补全；标签 1–30 字符（文字、数字、`_ - /`）、每条最多 10 个、不区分大小写去重，非法或超限时 Toast 提示；内联编辑自动回填已有标签，草稿（`localStorage`）与离线草稿一并保存 / 恢复 tags。② **后端独立存储与迁移**：数据库迁移 **v2** 在同一事务中 `ALTER TABLE memos ADD COLUMN tags TEXT NOT NULL DEFAULT '[]'`，并用 Go 数据迁移把旧笔记正文里的 `#标签`（跳过围栏代码块与行内代码）搬到 `tags` JSON、清理正文多余空格与空行；`markdown.ScanTagsAndClean` / `NormalizeTags` / `CleanContentAndMergeTags` 统一处理；`store.CreateMemo` / `UpdateMemo` / `UpdateMemoWithScope` 直接接收显式标签并与正文中残留 `#标签` 合并（显式优先、大小写去重、上限 10），搜索与标签筛选同时匹配 `memos.tags` 列，回收站读取同步携带标签；表单 `/memo/new`、`/memo/{id}/edit` 与 JSON 均支持 `tags`/`tag` 字段，`POST /api/v1/memos` 新增 `tags` 数组并校验（非法或超 10 个返回 400 `invalid_tags`，响应返回合并后实际存储的标签）。③ **卡片渲染**：`NoteView` 新增 `TagsAttr`（`data-tags` 供前端同步），卡片 / 详情 / 导出 / 侧栏标签与筛选均改读独立标签字段，标签胶囊只显示标签名、不再带正文 `#` 前缀，旧笔记经迁移后同样立即显示为独立胶囊。④ **移动端图标化（8 处）**：① 编辑器草稿状态改为小图标（在线 `check_circle`、离线 `warning` 红色，完整文案保留在 `title` / `aria-label`），② 内联编辑「取消编辑」改纯 `×` 图标按钮，③ 编辑器图片按钮改纯图标（tonal 圆形），④ 可见性胶囊在 `<600px` 隐藏文字标签只留图标（`aria-label` 仍完整），⑤ 卡片「展开全文」改 36px / 手机 40px 圆形图标按钮（`aria-expanded` 旋转箭头，文案在 `aria-label` / `title` 随展开切为「收起全文」），⑥ 详情页「返回时间线」桌面保留文字、手机改为纯箭头图标按钮，⑦ 回收站「恢复 / 彻底删除」改圆形图标按钮（危险操作红色），⑧ 设置页令牌「复制 / 吊销」改圆形图标按钮（吊销危险红色）；所有纯图标按钮均保留 `aria-label` 与 `title`，`e2e`/静态守卫同步。⑤ **测试**：新增 `internal/db/migration_v2_test.go`（旧库 v1 → v2 迁移、代码块保留、重复打开幂等）、`internal/markdown/tags_test.go`（标签扫描 / 清理 / 校验 / 合并上限）、`internal/server/v0220_test.go`（表单与 API 标签创建 / 编辑合并 / 清空 / 非法与超限、卡片 `data-tags` 与无 `#` 胶囊、图标按钮与 CSS / JS 静态守卫），`tests/js/core.test.js` 扩充到 14 例（`splitTagInput` / `normalizeTag` / `mergeTags` / `parseTagsAttr`），`scripts/e2e/smoke.py` 适配独立标签输入并扩充到 34 项断言。
- **v0.21.0 等价结构重构（批次 2）**：① **前端按功能分片**：原 `web/static/js/app.js`（约 4047 行）拆为 8 个经典脚本，按序 `defer` 共享同一全局作用域，行为与执行时机等价——`app.js`（入口：全局状态、`JottyCore` 委托、公共小工具，132 行）、`app-theme.js`（主题与动态取色）、`app-shell.js`（外壳：头像菜单 / 笔记 ⋮ 菜单 / 侧栏搜索与抽屉 / 顶栏）、`app-editor.js`（编辑器 / 发布 / 内联编辑 / 图片与上传）、`app-notes.js`（卡片、时间线分页、表情反应与持久化）、`app-lightbox.js`（灯箱 / 媒体缩放）、`app-pages.js`（设置 / 后台各页 / 回收站 / 热力图等页面级初始化）、`app-boot.js`（启动与事件绑定）；`layout.html` 按该顺序加载（`core.js` 与 `vendor/mcu.js`、`pjax.js` 关系不变）；测试侧 `appJSParts` 让原静态测试仍按拼接后的完整脚本检查。② **模板 partial 去重**：新增 `partials/csrf.html`（`{{define "csrf_field"}}`）替换 19 处重复的 `_csrf` 隐藏输入；新增 `partials/flash.html`（`{{define "flash_success"}}`）替换 11 个后台 / 回收站页面的成功 Flash 片段（`settings.html` 带 `FlashKind` 错误分支，保留原样）；`install` 页单独解析模板时补上 `partials/csrf.html`。③ **CSS 去重**：结构化扫描 `app.css` 全部 1335 条规则，删除 5 处同上下文完全相同的重复规则（`[data-pjax-leaving]`、`.sidebar.is-open`、`.editor__bar-mid`、移动端 `.avatar-chip .avatar` 各保留生效位置正确的一条），不改变层叠顺序与选择器语义。④ 新增 `v0205_test.go` 静态守卫（分片清单与加载顺序、partial 接线、模板不再内联 `_csrf`、CSS 重复不再出现）；CI 的 JS 语法检查改为覆盖 `web/static/js/*.js` 全部分片。
- **v0.20.4 测试与 CI 护栏（批次 3）**：① **CLI 测试**：`cmd/jotty/main_test.go` 覆盖 `version` / `help` / 未知命令 / 各子命令 flag 错误与 `-h`、`init`（含自动推导站点地址、重复安装与非法参数）、`passwd`、`backup`（缺失 `--out`、输出在数据目录内、正常备份）、`restore`（缺失 `--from`、坏压缩包、恢复后可读），`runWithIO` 让 stdout/stderr 与退出码可在无子进程下断言；`cmd/jotty` 覆盖率 0% → **76.8%**。② **前端纯函数单测**：新增 `web/static/js/core.js`（在 `layout.html` 里先于 `app.js` 模块加载，`window.JottyCore`；同时支持 CommonJS），抽出 `extractTags`、`isRealNoteCard`、`reconcileReactionResponse`，`app.js` 保留同名包装并委托给 core；`tests/js/core.test.js` 用 Node 自带 `node:test` 写 9 个用例（标签提取/去重/上限、真实卡片判定、反应响应校准与回退）。③ **仓库内 e2e 冒烟**：`scripts/e2e/smoke.py` 自动构建临时二进制、初始化随机端口临时实例、用 Playwright 真实 Chromium（1440×900）走完登录 → 发布 → 加反应 → 失败回滚（取消/新增）→ 三连点仅 1 次请求 → 置顶 → 内联编辑与标签同步 → 取消置顶，共 25 项断言，失败保留截图与日志。④ **CI 门禁**：`ci.yml` 增加 `gofmt -l`、`staticcheck@v0.8.2`、JS 语法检查、`node --test tests/js/core.test.js`、`scripts/check-coverage.py` 逐包覆盖率下限（cmd/jotty 70%、auth 65%、config 70%、markdown 85%、media 70%、ops 68%、server 70%，留有小幅余量并防止包缺失）。⑤ **清理 staticcheck 存量告警**：删除 7 个未使用的函数（`demoMode`、`dbNow`、`bindRequestKeys`、`errIsNotFound`、`randomHexOrEmpty`、`allVisibleTags`、`visibleTagNames`）、3 处测试里赋值后未使用的变量、对 3 处「Jotty 已安装」品牌名大写错误文案加 `//lint:ignore ST1005` 保留原提示；新增 `v0204_test.go` 静态守卫。
- **v0.20.3 质量清理（死代码 · 单一真实/演示判定 · 反应失败回滚）**：清理 `web/static/js/app.js` 中无实际作用的 `pendingReactions` Map、空壳 `triggerPillInCard()`、`void active` 与从未被读取的 `demoFlashShown` / `showFlashForDemo()`，并简化 `handlePickReaction()` 的重复分支；发布 / 编辑 Toast 不再用 `saved` 响应对象判空，而是统一调用 `isRealNote(card)`（真实笔记有数字 `data-note-id` 且非 demo/local 卡片）区分「已发布 / 已保存」与演示提示；表情反应持久化（`persistReaction`）失败时不再静默吞错——乐观 UI 回滚到点击前状态（取消最后一个反应时胶囊在服务端确认前保持不可见但留在原位，失败可原位恢复；新增反应失败则移除新胶囊），并弹出错误 Toast；同一胶囊请求进行中忽略重复点击，成功响应以服务端 `active` / `count` 为准校准，`aria-label` 同步更新。另外用 `gofmt` 统一了 5 个 Go 文件的格式。新增 `v0203_test.go` 静态守卫，并用真实 Chromium（Playwright，1440×900）复验发布、加 / 取消反应、失败回滚、快速连点、置顶与编辑持久化。
- **v0.20.2 修复（表情反应提示与持久化）**：真实笔记（`data-demo="0"` 且有数字 `data-note-id`）上添加或取消表情反应不再弹出「演示模式：表情反应仅在本页预览」——`reactionToastOnce(card)` 先用 `isRealNote(card)` 判断，真实笔记直接返回，只有未安装预览 / 本地演示卡片才提示；取消最后一个反应时先调用 `persistReaction(pill, false)` 再执行缩退移除并提前返回（此前先移除后 `return`，没有发出 `POST /memo/{id}/react`，导致刷新后该反应「复活」）。真实笔记的反应仍通过 `POST /memo/{id}/react` 写入 SQLite，刷新 / 换设备后保持。新增 `v0202_test.go` 守卫。
- **v0.20.1 修复（灯箱滚动锁 · 桌面侧边栏不再飞出）**：打开灯箱时不再给 `<body>` 设 `overflow:hidden`（本站 `html{overflow-x:clip}`，给 `body` 加 `overflow:hidden` 会把 `<body>` 变成独立滚动容器，`position:sticky; top:0; height:100dvh` 的桌面侧边栏随之改为相对文档顶部定位——页面滚动到底部后打开灯箱，logo / 搜索 / 日历被顶出屏幕、底部身份行飞到屏幕中间）。现改为在根滚动容器 `<html>` 上加 `is-scroll-locked`（`overflow:hidden`，配合 `scrollbar-gutter:stable` 不产生宽度跳动），记录并还原 `scrollY`，还原时临时关闭 `scroll-behavior:smooth` 避免滚动动画；`html` 滚动位置保持时 sticky 侧边栏始终贴住视口顶部、身份行留在底部，关闭灯箱 / Esc 后回到原滚动位置。新增 `v0201_test.go` 守卫。
- **v0.20.0 交互打磨（生产版）**：
  - **后台页头**：「管理后台」标题右侧新增「回到首页」按钮（全部后台页签一致），概览页移除原来的「回到前台」；全站文案统一为「回到首页」。
  - **API 令牌**：名称为空时前端即时提示「请填写令牌名称（1–40 个字符）」并聚焦输入框、阻止提交；服务端仍校验并返回提示。设置页现在渲染全部操作 Flash 提示（含错误样式）；吊销后的令牌立即从列表移除，不再堆积。
  - **实时更新**：新发布笔记的乐观卡片直接使用当前自定义头像、头衔胶囊与「站长」标识（`boot.viewer` 增加 `titleName` / `titleColor`），不再回退首字头像；置顶标识 `pin-tag--marker` 常驻 DOM 并随置顶 / 取消置顶即时显隐；编辑保存后卡片可见性标签与标签 chips 同步刷新；新卡片的时间 / 复制链接 / 置顶链接在拿到真实 ID 后即时回填。
  - **手机端卡片身份区（≤599px）**：昵称行与时间行允许换行，取消 `@用户名` 的 76px 截断，昵称 + 头衔 + 站长徽章与完整用户名均可读，不产生横向滚动。
- **时间线滚动到底加载更多（v0.19.0-m1）**：首页时间线每批约 20 条（`data-initial-batch="20"`），滚动接近底部自动加载下一批；也可点击「加载更多」按钮（兼作无 JS 回退链接）。服务端使用 **keyset 游标**（`pinned DESC, created_at DESC, id DESC` 编码为 `?before=`）切片，后续批次由 `GET /timeline?q=&tag=&date=&before=` 返回 HTML 片段；`?q=` / `?tag=` / `?date=` 任意组合下仍在**筛选后的可见集合**上正确续页，不重复、不漏条，分页期间新发布笔记不会打乱已加载批次。卡片仅展开当前批次（表情 / 图片查询只为该批 20 条执行）。新追加卡片只对**本次新增的 ≤6 张**做轻量错峰入场（320ms、28ms 阶梯，仅 `transform` / `opacity`；其余不动、已有卡片不重绘），`prefers-reduced-motion` 降级为淡入；加载进行中再次导航由 `jotty:pjax-before-swap` 取消旧请求，`AbortController` 保证过期批次不会追加到新页面；失败时保留当前内容并给出重试提示；全部加载完后显示「已经看完了全部 N 条笔记」。禁用 JS 时点击「加载更多」按 `/?...&before=` 整页加载较早一页（提供「回到最新」）。`/timeline` 片段不计入 PV/UV。
- **正式前台仅真实数据（v0.19.0-m1）**：站点安装完成（存在 owner）后，首页、搜索、标签 / 日历、详情 `/m/{id}`、用户主页 `/u/{username}`、热力图、RSS、后台日志全部只读取 SQLite 真实行；M1 演示数据仅在**未安装预览**路径合并，不再出现在正式前台（删数据库行无效——演示数据本来就不在数据库里）。
- **时间线 / 归档**：按日期分组的卡片流、置顶、当日新笔记、折叠展开、图片网格、表情反应、标签，桌面 / 平板 / 手机三端响应式适配。**卡片操作（v3.27）**：三端卡片头部为**两行身份区**（第一行 头像 + 名字单行省略 + 头衔 / 站长徽章 + `@用户名`；第二行 时间〔小字弱色、点进详情〕+ 可见性标签 + 常显置顶标记），右侧**单独一枚 ⋮ 垂直居中、不与时间同行**；v3.26 的「单行头部」已作废，右上角不再平铺图标组。点 ⋮ 打开 MD3 菜单，按权限列「复制链接 / 编辑 / 置顶 · 取消置顶 / 删除」（访客 1 项、作者 4 项、owner 对他人 2 项），已置顶笔记保留常显 pin 标记（可点进详情）；⋮ 36–40px 视觉 / ≥40px 热区，**默认向下、下方空间不足才向上翻转**（与侧栏底部身份菜单默认向上不矛盾，锚点不同），视口钳制四边 ≥12px，150–200ms 缩放淡入 + 菜单项 20ms 错峰，点外部 / Esc / 选中项关闭，可打断、reduced-motion 降级。360 / 390 / 412px 两行身份区、时间不换行、⋮ 完整可点、无横向滚动（**v0.20.0**：≤599px 昵称 + 头衔 / 站长徽章与 `@用户名` 允许换行完整显示，不再同时被省略）。**v3.28 修正 ⋮ 菜单三个实机 bug（M1 阻断）**：菜单 DOM 在运行时 **portal 到 `<body>`**，脱离卡片的 `contain: layout style` 与 hover `transform` 造成的包含块 / 层叠上下文陷阱——否则 `position:fixed` 的视口坐标被当成卡片内偏移（菜单飘到正文中间）、z-index 被卡片困住（被后续笔记盖住）；菜单按 ⋮ 按钮 `getBoundingClientRect()` 锚定、右缘对齐、四边钳制 ≥12px、滚动时跟随 trigger、桌面鼠标 click 与键盘 Enter/Space 均真实打开（document 级事件委托，pjax 与本地新卡片自动重新挂载）。
- **无刷新站内导航（pjax，v3.4 / v3.5 / v3.9 / v3.10 / v3.11）**：自写轻量脚本（gzip ≈ 8KB 硬预算，无第三方 pjax/SPA 库）。站内 GET 链接与搜索/筛选表单只替换主内容容器（前台 `#app-main`，后台 `#admin-content`），外壳、主题、后台页签栏与脚本只加载一次；后台 10 个页签切换、列表筛选分页、首页 → 详情 → 用户主页均不整页重载。同步 URL / 标题 / 选中态与 `history.pushState`，支持浏览器前进后退并恢复滚动位置；请求超过 **250ms** 才显示 2px 进度条（v3.11 起；v3.22 起挂在**主内容区顶部**，因三端已无顶栏，v3.15 已与 SPEC §9 第 28 条、§3.13「加载反馈」统一；慢请求期间保留旧内容，不清空主内容区）。**v3.10 最小重绘（DOM morph）**：替换主内容区时按 `data-morph-key` / `id` / 标签+位置对齐做**节点级 morph**，只更新真正变化的节点；页面头部（标题、副标题、右侧主操作按钮）、后台页签栏、导航侧栏、卡片外框与未变数据行保留原 DOM 节点与内部状态（输入值、焦点、滚动位置、展开折叠态、进行中的 CSS 动画），不重绘、不重播入场动画；进入/退出动画只施加在本次真正新增或移除的区块上；先用 `planMorph` 干跑判定结构差异，差异过大（新增+移除 ≥ 60% 节点）才退回整块叠放交叉淡化。**v3.11 默认过渡降级为克制版**：页面切换默认只做轻量交叉淡化（旧内容淡出 60ms → 新内容淡入 140ms，总 ≤ 200ms），**不带任何位移或缩放**；方向滑动仅保留为可选模式（`data-nav-transition="axis"`，默认关闭）；过渡期间不给主内容区加 `will-change`、滤镜、阴影或 `mix-blend-mode`，切换后直接定位到顶部、不触发滚动动画；`prefers-reduced-motion` 下瞬时替换。**v3.9 无空白帧 / 不串壳**：旧内容与新内容始终叠放交叉过渡，任何一帧主内容区都不会完全空白；响应必须与当前页面同一套外壳（`body[data-shell]` = `app` / `admin`），前后台互跳一律整页跳转，替换后校验 DOM 中只有一套外壳，发现不一致立即整页重载。焦点移到主内容 `h1`；失败 / 超时 8s / 禁用 JS 自动回退整页。退出登录、安装提交、`/admin/export` 下载、`/feed.xml`、媒体/头像地址与跨域外链始终整页跳转。
- **侧栏底部身份区与身份菜单（v3.22，顶栏整体移除）**：三端**不再渲染顶栏**（站点名、主题按钮、登录/注册、头像芯片全部迁移或删除）。站点标识并入左侧导航侧栏顶部的 logo（J 标识 + 站点名，点击回首页），侧栏底部为「头像 + 名字（显示名，缺省用户名）」身份行，只显示头像与名字、不显示头衔 / 站长；点击弹出身份菜单：头部两行（第一行头像 + 显示名 + 头衔胶囊 + 「站长」标识仅 owner，第二行 `@用户名`），其下为账户设置 / 后台（仅 owner）/ 主题 · 外观（仅 owner，进后台外观页）/ 退出登录，版本号小字置于底部。未登录时侧栏底部显示「登录」与「注册」（注册仅开放注册时渲染）。**方向三端统一（v3.13 定 / v3.22 改向）**：因锚点在侧栏底部，默认**向上**展开、仅上方视口空间不足才向下翻转，按统一可用空间判断、不按端写死；浮层按视口钳制、四边 ≥12px，360 / 390 / 412px 与桌面均不裁切、无横向滚动。**主题色入口随顶栏删除**：访客端不再提供手动换色，取色统一在后台「外观」设置（亮/暗/跟随系统 + 12 预设 + 自定义 HEX），全站生效并持久化，不留任何点了没反应的死按钮；平板/桌面 Rail 底部仍不放头像。手机端主内容区左上角保留唯一一个菜单按钮打开侧栏抽屉（不算顶栏）。
- **后台表单与站点地址（v3.6）**：各设置页保存按钮只出现在本页表单底部，操作区为无卡片背景的按钮行，长表单使用紧凑粘性底栏（仅一行按钮高度、半透明 `surface` + 顶部 1px 分隔线，手机端主按钮全宽）。站点设置顶部显示「当前访问地址」，检测顺序为受信代理头（`X-Forwarded-Proto` + `X-Forwarded-Host`，仅 `trusted_proxies` 来源）→ 请求 Host + TLS；当 `app_url` 为 IP / 内网地址 / localhost / `http://` 或与当前访问域名不一致时显示黄色提示与「改为 `https://当前域名`」一键按钮。**v3.9：一键按钮真实生效**——点击后按钮进入 loading（禁用 + 转圈，防重复点击）→ `POST /admin/site/app-url`（带 CSRF）写库 → 输入框立即更新为新地址、黄色提示条消失并显示「站点地址已与当前访问地址一致」、弹出 Toast「站点地址已更新」；失败时弹出错误 Toast 且不改动原值；刷新页面仍是新地址，不会反弹。安装向导预填旁标注「自动探测，可修改；反代部署请填 https 域名」；复制链接、RSS 等绝对链接统一读取 `app_url`，不用请求 Host 兜底。**v3.6 补充**：桌面 / 平板保存按钮按内容宽度右对齐（不通栏全宽），只有手机 `<600px` 主按钮占满可用宽度；输入框统一使用 MD3 token（`surface-container-highest` 底、1px `outline` 边框、`on-surface` 文字、聚焦 `primary` 2px 边框 + 轻状态层、圆角 12px、最小高度 48px），禁止纯黑 `#000` 或浏览器默认白底，`autofill` 用主题色 `box-shadow` 覆盖。
- **账户设置细节（v3.6）与间距 / 按钮对齐（v3.7 / v3.8）**：个人资料预览身份行按「显示名 → 头衔胶囊 → 「站长」标识（仅 owner）→ @用户名」渲染，显示名与用户名相同时不再重复 `@用户名`；owner「不限」时只显示文案、不渲染配额进度条，普通用户填充宽 = min(已用 / 上限, 100%)、0 字节为 0，填充用 `primary`、轨道用 `surface-container-highest`；字段 label 只写一次「显示名」，帮助文字不再前置重复。**v3.7**：表单操作按钮行与其下方的提示 / 信息框之间固定留 18px（≥16px，三端一致），字段 → 操作行、操作行 → 提示框均为 16–24px，提示框内边距 ≥14px、图标与文字间距 ≥8px（系统页「修改监听地址」保存按钮与其下反代提示为验收点）。**v3.8**：全站按钮（filled / tonal / outlined / text / 图标按钮，含「新建头衔」、弹窗确认取消、筛选 chip）内容水平 + 垂直居中，图标 + 文字作为整体居中、左右 padding 对称，多行文案换行时仍保持对称内边距（「新建头衔」为验收点）。**v3.9 隐藏占位排查**：按钮内不再存在「透明 / 零宽 / 隐藏但仍参与 flex 布局」的占位——未选中的菜单对勾与头衔对勾改为 `display: none`（选中时才进入布局），按钮内的空节点统一移出布局（涟漪层除外），「展开全文」「可见范围」等此前左右不对称的 padding 已改为对称，保证 DevTools 量得左右可见留白差 ≤ 2px。**v3.10 页面级主操作按钮位置固定**：页面级主操作（「新建头衔」「生成并下载 ZIP 导出包」等）固定放在页面头部标题行右侧（与标题同一行、垂直居中、整体右对齐，按钮 40px、标题区最小高度 ≥ 56px、`flex-shrink: 0` 不被长标题挤压），手机 `<600px` 移到标题下方并占满可用宽度；全站一致，不得在标题行与卡片底部按钮行之间跳变——属于某个卡片或表单的操作（如「保存并立即生效」）才放该卡片底部。**v3.11 按钮居中的量化实现约束**：按钮内部只允许「可选图标 + 单一文本节点」两个直接子元素，文本不得被 `<span>` 包裹后再加偏移、文本前后不留空格/换行/零宽字符；按钮自身 `inline-flex` + `align-items: center` + `justify-content: center` + `text-align: center`，左右内边距用同一个 `padding-inline`，按钮内部子元素禁用 `margin-inline: auto` / `flex: 1` / 固定 `width` / `text-indent`，宽度按内容自适应；验收标准为可见内容（图标 + 文字）水平中心与按钮中心偏差 **≤ 1px**。**v3.12 图标 symbol 缺失不得占位**：模板与脚本引用的每个 `#i-*` 必须在 `partials/icons.html` 的 sprite 中定义，缺失的 `<svg>` 仍会按 `.icon--sm` 宽高参与布局、把文字整体挤偏（实机「新建头衔」即此根因）；因此加了 CI 校验（`go test` 扫描全部模板 `{{icon "x"}}`、`href="#i-…"` 与 `web/static/js/*.js` 的 `svgIcon('x')`，缺失即失败），运行时 `icon` 模板函数与 `svgIcon()` 对未知 symbol 直接输出空、不输出 `<svg>`，`.icon.is-missing` 亦被移出布局，绝不用透明或零宽 svg 凑间距。
- **表单不留大片空白（v3.13）**：账户设置各表单（个人资料 / 密码 / 头像 / 头衔）与后台各表单的页面高度由内容决定，保存按钮行**紧跟最后一个字段**（间距 16–24px）；禁止用 `margin-top: auto`、`justify-content: space-between`、`min-height: 100dvh` 或 `flex: 1` 空隙把按钮顶到视口底部；页面底部只保留页脚与 `env(safe-area-inset-bottom)` 间距。手机 360 / 390 / 412px 下最后一个字段与保存按钮之间空白 ≤ 24px。
- **手机端防溢出与后台适配（v3.3）**：360 / 390 / 412px 下任何页面与弹窗无文档级横向滚动、无半屏留白；后台成员管理与操作日志在 `< 600px` 改为卡片列表；后台页签为单行横向滚动的 chip 条（热区 ≥ 40px）；弹窗 `min(100vw - 24px, 420px)` 宽、`calc(100dvh - 48px)` 内高、内容内部滚动、底部按钮固定且 ≥ 44px；「管理头衔」弹窗手机端两行布局（勾选框 + 头衔胶囊 + 当前佩戴徽章 / 颜色圆点 + 中文颜色名 + 右侧「设为当前佩戴」单选）；首页 FAB 仅在时间线显示。
- **发现功能已移除（v3.21）**：`/discover` 路由、模板与导航入口全部删除（原 M5 候选的随机漫游 / 那年今日一并取消），访问 `/discover` 返回 404。
- **内联编辑器**：首页顶部直接写笔记；Markdown（粗体、斜体、删除线、上标 `^x^`、下标 `~x~`、代码、引用、列表、任务列表、表格、链接）；格式工具栏 + 快捷键（`N` 新笔记、`/` 搜索、`Ctrl/Cmd+B/I/Enter`）；实时预览（`POST /api/preview`，服务端渲染 + 白名单清洗）。
- **三档可见性**：公开 / 仅登录 / 仅自己；不可见内容在时间线、详情、搜索、用户主页、热力图、RSS 中一律按不可见处理，访问返回 404 不泄露存在性。
- **详情页、用户主页与热力图**：近 12 个月发帖热力图、`?date=YYYY-MM-DD` 筛选、头像与头衔展示。
- **图片与自定义头像（M3，v0.16.0-m1；体验修复 v0.16.1-m1 / v0.16.2-m1 / v0.16.3-m1 / v0.16.4-m1）**：编辑器底栏左侧图片按钮（选图 / 粘贴 / 拖拽三来源）前端压缩（长边 ≤ 2048、WebP q≈82、目标 ≤ 1.5MB，GIF 保留动画 ≤ 5MB）后真实上传，每条笔记最多 4 张，作为附件按网格展示、不写入 Markdown 正文，每张可删除（120ms 缩退 + 释放名额 / 配额）；服务端校验真实格式（JPEG/PNG/WebP/GIF，拒 SVG/AVIF）、≤10MB / ≤4000 万像素，`x/image/draw` 高质量缩放 + 纯 Go WebP 编码产出 thumb 480 / medium 1080 / full ≤2048 三档并提取主色占位，GIF 保留动态原图 + 静态 thumb，重编码剥离 EXIF。公开图存 `data/uploads/`、私有图存 `data/private_uploads/`，唯一出口 `/media/{base_key}/{variant}` 与头像出口 `/avatar/{avatar_key}/{variant}`：强制同源图片加载上下文（`Sec-Fetch` 或同源 `Referer`，地址栏直开 / 跨站嵌入 / 无来源抓取 403）、`Cross-Origin-Resource-Policy: same-origin`、公开图 immutable 强 ETag/304、私有图 `no-store`、`http.ServeContent` 流式输出、媒体与头像共用 60 次/分 + 600 次/10 分 IP 限流（超限 429 + `Retry-After`）。配额按全部变体字节之和计（含待发布、不含头像），普通用户默认 200MB、owner 不限，上传前预检 + 事务内 `BEGIN IMMEDIATE` 复核、超额拒绝且纯文字仍可发布；删除图片 / 笔记立即删变体文件并释放配额；改可见性在同事务内迁移变体目录与 `storage_scope`，失败回滚文件；待发布图片 24 小时后由程序内每日任务清理。卡片用 `thumb`、灯箱初始 `medium`、放大按需 `full`（预加载避免闪图），GIF 列表只显静态缩略图、点「播放动图」才加载原图；全部 `loading=lazy` / `decoding=async` + 宽高 + 主色占位。自定义头像在账户设置上传 / 更换 / 恢复默认，居中裁切生成 96 / 256 WebP（不保留原图），换新 key 后旧 key 立即 404 且旧目录删除、全站头像（侧栏身份区、卡片 / 详情作者、用户主页、账户设置、后台成员）即时更新，加载失败回退显示名首字 + 稳定色；头像不计入图片配额，修改限流 10 次/小时。
- **回收站（M5，v0.18.0-m1）**：删除笔记不再立即永久删除，而是写入 `memos.deleted_at` 移入回收站并保留 **7 天**；期间笔记从时间线、详情（`/m/{id}` 404）、搜索、用户主页、热力图与 RSS 全部消失，但图片、反应与置顶状态保留。作者可在账户设置 →「回收站」（`/recycle`）恢复或彻底删除自己的笔记；owner 可在后台「回收站」（`/admin/recycle`）恢复或彻底删除全站可见的已删除笔记（自己 + 他人的公开 / 仅登录，**永远不包含、不可恢复或彻底删除他人「仅自己」**）。恢复会还原原可见性与置顶状态；彻底删除在事务内移除笔记 / 图片 / 反应记录并立即删除 `data/uploads/` 或 `data/private_uploads/` 下的图片目录；超过 7 天的条目由每日维护任务自动彻底清理并释放磁盘。所有删除 / 恢复 / 彻底删除写入 `admin_logs`（`note.delete` / `note.restore` / `note.purge`），写操作均校验归属与 CSRF，越权返回 404 / 403（不泄露存在性）。
- **后台轻量统计与无 Cookie PV/UV（M5）**：后台概览新增「回收站 / 今日 PV / 今日 UV」统计卡、近 7 天访问行图（PV / UV 双条）、近 90 天累计 PV/UV、成功登录累计、当前有效会话与回收站条数入口。访问统计**不设置任何统计 Cookie、不保存原始 IP 或 User-Agent**：`stats_uv_hashes` 仅保存 `HMAC-SHA256(当日盐, IP + UA)` 的 64 位十六进制哈希（当日去重），`stats_daily` 仅保存 `date / pv / uv`；当日盐由 `session_secret` 与日期派生，UV 哈希行次日清理，日统计保留 **90 天**后自动裁剪。仅记录成功的 GET 页面响应（跳过 `/assets/`、`/media/`、`/avatar/`、`/api/`、`/__health`、`/feed.xml`、`/manifest.webmanifest`、`/sw.js`、`/timeline`、`/favicon*`、4xx/5xx、`Purpose`/`Sec-Purpose` 预取与非 GET 请求）。
- **PWA 与离线草稿（M5）**：`/manifest.webmanifest` 动态输出站点名、截断到 12 字符的 `short_name`、副标题、`lang=zh-CN`、`start_url=/`、`scope=/`、`standalone`、主题色（取后台外观默认种子色，非法值回退 `#6750a4`）与两个 `favicon.svg` 图标（`any` / `maskable`）。`/sw.js` 为不含密钥的静态 Service Worker（根作用域，HTTP 不缓存），**只缓存同源 GET `/assets/` 下带哈希的 CSS / JS / SVG**，HTML、`/api/*`、`/admin*`、`/media/*`、`/avatar/*`、`/sw.js`、`/manifest.webmanifest` 与所有非 GET 请求一律直连网络、绝不拦截或缓存。编辑器草稿保存在浏览器 `localStorage`（`jotty_draft_v2:` 前缀，按用户 / 访客或按笔记 ID 区分，含正文、可见性与独立标签数组），离线或保存失败时提示「当前离线：草稿已保存在本机，联网后再发布」，重新打开编辑器自动恢复；草稿不会发送给 Service Worker 或任何远端。
- **个人 API Token（M5）**：账户设置「API 令牌」可创建（名称 1–40 字符、拒绝控制字符与零宽字符）、查看与吊销（每人最多 10 个有效令牌，吊销后可再创建；v0.20.0：名称为空即时提示，吊销后的令牌立即从设置列表移除、不再显示）；明文只在创建后的下一次设置页渲染**显示一次**（复制按钮 + 一次性提示），数据库仅保存 SHA-256 哈希与 `jotty_pat_` + 8 位前缀，刷新后只能看到前缀、状态与「最近使用」。`POST /api/v1/memos` 使用 `Authorization: Bearer <token>` 以令牌所属用户身份发布笔记（支持 `content`、`visibility=public|login|private`（默认 `public`）、`tags` 字符串数组（每个 1–30 字符、最多 10 个，非法或超限返回 400 `invalid_tags`）、`imageKeys` 最多 4 张且必须为同一用户上传的待发布图片；上传可见性与笔记不一致时自动迁移图片目录与作用域），每个令牌限流 **60 次/小时**（超限 429 + `Retry-After`），令牌被吊销或所属用户被禁用后立即 401（带 `WWW-Authenticate: Bearer`）。`/api/v1/*` 完全不读取 Cookie 会话、不参与 Cookie CSRF，也不会下发匿名 CSRF Cookie；创建 / 吊销令牌写入 `admin_logs`（`token.create` / `token.revoke`）。

**左侧导航侧栏承载检索 / 日期 / 标签（v3.18–v3.22，借鉴 Memos 信息架构）**：搜索框、月历、标签 chips **统一收进左侧导航侧栏**，编辑器下方的 v3.17 单行筛选条作废——主内容区只留干净的编辑器与时间线，筛选生效时显示一行轻量状态胶囊 + 「清除筛选」。v3.22 侧栏加宽至 **288–320px**（桌面 304px）、滚动条细窄（`scrollbar-width: thin`、半透明、hover 才加深），顶部为站点 logo、底部为身份区（见上），删除原「首页 / 写笔记」两个导航项。**全站滚动条统一（v3.27 #54）**：侧栏 / 抽屉 / 用户主页热力图横拉条及其它滚动区一律 4–6px、`scrollbar-width: thin`、半透明、hover 才加深、轨道与页面表面同色，禁止浏览器默认粗亮白条。侧栏自上而下：①**常驻搜索输入框**（v3.20，高 40–44px、撑满侧栏，左放大镜 + 有值清除按钮，Enter 提交 `/?q=`，Esc 清空失焦，无「点击展开」二级交互）；②**月历**（周一 7 列、上/下月箭头只切月 `?month=YYYY-MM` 不过滤、有笔记日期带圆点、今天标记、点某日 `?date=YYYY-MM-DD` 筛选再点取消，与用户主页热力图语义一致）；③**标签 chips**（v3.19，Jotty 自己的胶囊语言——「全部」+ `#标签名 + 数量` 自动换行 gap 8px，选中 tonal / 未选中 outlined，按数量降序，侧栏内滚动，带 `/` 的标签原样展示，不照搬 Memos 纯文本列表）。三档：桌面 ≥1024px 常驻侧栏 288–320px（替代窄 Rail）；平板 600–1023px 保留 Rail + 「筛选」入口开抽屉；手机 <600px 主内容区左上角**唯一**菜单按钮开 `min(85vw,320px)` 左侧抽屉（遮罩 / Esc / 选中项后关闭，焦点管理与动效按 jotty-motion）。三端**无顶栏**（v3.22）；`/search` 仅 303 兼容跳转；`/?q=…&tag=…&date=…` 三者可组合、可分享、可刷新、走 pjax 且后退回到上一筛选状态。侧栏为**外壳级**组件（在 pjax 区域外），切换页面不重绘、不丢状态。结果严格按三档可见性过滤。
- **编辑器底部操作行（v3.22 重排）**：整行铺满卡片全宽——**左侧**为图片按钮（占原可见性位置，icon +「图片」文字，点击拉起文件选择、本地预览 + 「演示模式，图片将在 M3 真实上传」Toast，最多 4 张，M3 接真实上传管线）；**每张预览图可删除（v3.25/3.26，v3.27 收紧视觉）**：缩略图右上角有 ≥40px **透明热区**的删除按钮（键盘 Tab + Enter/Space 可达），可见部分为 26px 半透明低调小圆 + 22px 图标（24–28px 底色、20–24px 图标），仅 hover / 聚焦才加深，不再是高饱和实心大圆盖住图片；点击后该图 120ms `transform`/`opacity` 缩退、网格重排、释放名额可再加，最多 4 张在删除后立即腾出空位（选图改为追加模式），reduced-motion 下瞬时移除，M1 演示模式的本地预览同样可删；**右侧**为「可见性胶囊 → 发布」成组紧贴右内边距、顺序固定（间距 8px），中间留空。**去掉字数统计、删除「丢弃草稿」与 ⋮ 更多菜单**（草稿自动存 localStorage，不再提供手动丢弃入口）；草稿保存状态与「取消编辑」（仅编辑态）移到编辑器顶部标题行。发布按钮按内容自适应（88–120px、高 40px，`flex:0 0 auto`），禁止 `flex:1` / 全宽 / 超过可见性胶囊 1.4 倍；卡片左右内边距对称 16px，正文域 / 工具栏 / 操作行间距各 12px，卡片高度由内容决定、无 `min-height` 撑白。360 / 390 / 412px 下右侧贴边、中间无字数、无 ⋮、无横向滚动。**工具栏不再显示图片图标**（v3.22）。
- **动态取色（Material Color Utilities）**：基于种子色生成完整 MD3 色板，支持 12 个预设色与自定义种子色、浅色 / 深色 / 跟随系统、圆形揭幕过渡动画（支持 `prefers-reduced-motion` 降级）。按 SPEC 采用 `SchemeExpressive`（2025 spec）生成配色。
- **账户与安全**：argon2id 密码哈希；随机会话令牌（库内存 SHA-256）、`HttpOnly` + `SameSite=Lax` Cookie；CSRF 防护（会话 HMAC 令牌 + 匿名双提交 Cookie + `Origin`/`Sec-Fetch-Site` 校验）；CSP nonce 与安全响应头；登录失败限流与锁定；注册 / 限流记录。
- **安装向导与 CLI**：未安装时访问任意页面进入 `/install` 创建站长账号；`jotty init` 等价无头初始化；`jotty passwd / backup / restore / version`。
- **后台管理**：概览、站点设置、外观设置（默认主题 / 种子色）、存储与限流设置、成员管理、头衔库、内容管理、全站导出、操作日志、系统信息与**运行时修改监听端口**（新端口绑定成功并持久化后才切换，失败回滚）；**v0.20.0**：「管理后台」标题右侧常驻「回到首页」按钮，概览页不再重复放置。
- **一键脚本 `install.sh`**：随机端口（20000–29999）、随机用户名（`jotty_xxxx`）、随机 16 位密码；systemd 托管；彩色菜单完成更新 / 卸载 / 状态 / 重置密码 / 启停 / 备份恢复 / 改端口 / 防火墙 / 更新脚本 / 关于。

---

## 快速开始

### 方式一：一键脚本安装（推荐，Linux + systemd）

要求：Linux（amd64 / arm64）、root、systemd、`curl` 或 `wget`、`sha256sum`。

```bash
curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash
```

脚本会：

1. 从 GitHub Releases 下载对应架构的 `jotty-linux-<arch>`，用 `SHA256SUMS` 校验；
2. 创建 `jotty` 系统用户（nologin）；
3. 随机生成端口、`jotty_xxxx` 用户名与 16 位密码，执行 `jotty init` 写入 `/opt/jotty/data`（目录权限 `0700`）；
4. 写入并启动 `/etc/systemd/system/jotty.service`，等待 `/__health` 返回 `jotty-health-ok`；
5. 如检测到活跃的 ufw / firewalld，自动放行对应端口；
6. 将自身安装为 `/usr/local/bin/jotty`，并打印访问地址、用户名与密码（同时写入 `/opt/jotty/install-info.txt`，权限 `0600`）；
7. 提示按云厂商安全组放行端口。

安装完成后，在任意目录执行：

```bash
sudo jotty        # 打开管理菜单
```

菜单项：

| 编号 | 功能 |
| --- | --- |
| 1 | 安装 / 初始化 |
| 2 | 更新（自动备份 → 替换 → 健康检查，失败自动回滚） |
| 3 | 卸载（需手动输入 `delete` 才执行，删除 `/opt/jotty` 全部数据与命令） |
| 4 | 查看运行状态 |
| 5 | 查看登录信息 / 重置密码（按 `r`） |
| 6 / 7 / 8 | 启动 / 停止 / 重启 |
| 9 | 备份（`jotty backup`，默认输出到 `/opt/jotty/backups/`） |
| 10 | 恢复（`jotty restore`，停服务 → 校验还原 → 启动 → 健康检查） |
| 11 | 修改端口（更新 `config.json` → 重启 → 失败回滚） |
| 12 | 防火墙放行提示 / 操作 |
| 13 | 更新管理脚本本身 |
| 14 | 修复 systemd 服务 |
| 15 | 关于 |
| 0 | 退出 |

也可直接使用子命令（无需交互）：

```bash
sudo jotty install | update | uninstall | status | info | start | stop | restart \
     | port | backup | restore | firewall | update-script | repair | about | menu | help
```

### 方式二：手动二进制 + systemd + 反向代理

适合已有 Nginx / Caddy 的主机或希望自己控制目录结构的场景。

```bash
# 1. 下载并校验（以 amd64 为例，arm64 替换为 jotty-linux-arm64）
sudo mkdir -p /opt/jotty/data
cd /tmp
curl -fLO https://github.com/Linyumoe/jotty/releases/latest/download/jotty-linux-amd64
curl -fLO https://github.com/Linyumoe/jotty/releases/latest/download/SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
sudo install -m 0755 jotty-linux-amd64 /opt/jotty/jotty

# 2. 创建运行用户并初始化（示例：公网地址 https://notes.example.com）
sudo useradd --system --no-create-home --shell /usr/sbin/nologin jotty
sudo chown -R jotty:jotty /opt/jotty
sudo -u jotty /opt/jotty/jotty init \
  --data-dir /opt/jotty/data \
  --listen 127.0.0.1:28080 \
  --site-url https://notes.example.com \
  --username yourname --password 'your-strong-password' --display-name '站长'
```

> `jotty init` 会写入 `data/config.json`（`0600`）、创建 SQLite 数据库与全部表、建立 owner 账号。若不加 `--site-url`，默认使用 `http://127.0.0.1:8080` 风格的本机地址；监听默认 `127.0.0.1:8080`。可通过 `jotty init --help` 查看参数。

使用仓库附带的 `jotty.service`（按需修改 `ExecStart` 中的 `--data-dir`：

```ini
[Service]
User=jotty
Group=jotty
WorkingDirectory=/opt/jotty
ExecStart=/opt/jotty/jotty serve --data-dir /opt/jotty/data
```

```bash
sudo cp jotty.service /etc/systemd/system/jotty.service
sudo systemctl daemon-reload
sudo systemctl enable --now jotty
curl http://127.0.0.1:28080/__health   # => jotty-health-ok
```

#### Caddy 反代示例

```caddyfile
notes.example.com {
    encode zstd gzip
    reverse_proxy 127.0.0.1:28080
    request_body {
        max_size 16MB
    }
}
```

#### Nginx 反代示例

```nginx
server {
    listen 443 ssl http2;
    server_name notes.example.com;
    # ssl_certificate / ssl_certificate_key ...
    client_max_body_size 16m;

    location / {
        proxy_pass http://127.0.0.1:28080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $host;
        proxy_http_version 1.1;
    }
}
```

反代后请把 `data/config.json` 中的 `app_url` 改为对外 `https://` 地址，或登录后在后台「站点设置」顶部点击黄色提示里的「改为 `https://当前域名`」一键填入并保存，并确认 `trusted_proxies` 包含反代所在地址（默认含 `127.0.0.1`、`::1`）；反代需透传 `X-Forwarded-Proto` 与 `X-Forwarded-Host`。

### 方式三：1Panel / 宝塔面板

1. 在面板中创建站点或「进程守护」项目：
   - 启动命令：`/opt/jotty/jotty serve --data-dir /opt/jotty/data`
   - 运行目录：`/opt/jotty`
2. 先执行一次初始化（例如 `sudo -u jotty /opt/jotty/jotty init --data-dir /opt/jotty/data --listen 127.0.0.1:28080 --site-url https://notes.example.com --username yourname --password '...'`），或启动后打开站点按安装向导创建 owner。
3. 在站点配置反向代理到 `127.0.0.1:28080`，上传限制设为 `≥ 16m`，透传 `Host` / `X-Forwarded-For` / `X-Forwarded-Proto`。
4. 申请 Let's Encrypt 证书并开启强制 HTTPS。

> **安装抢注警告**：网页安装向导没有额外口令保护。若以公网可达方式启动且尚未初始化，请第一时间打开站点完成安装，或直接使用 `jotty init` / 一键脚本初始化。若被他人抢注，可停止服务并删除 `data/` 后重新初始化。

---

## 日常管理

### 命令行

```text
jotty serve   [--data-dir ./data] [--listen 127.0.0.1:8080]   启动站点（默认子命令）
jotty init    --data-dir <dir> --username <name> --password <pw> \
              [--listen 0.0.0.0:28080] [--site-url http://host:port] [--display-name <name>]
jotty passwd  --data-dir <dir> --username <name> --password <new-pw>
jotty backup  --data-dir <dir> --out /path/outside/data.zip
jotty restore --data-dir <dir> --from /path/backup.zip
jotty version
```

- `passwd` 会重置指定用户密码、要求下次登录强制改密，并吊销其全部会话。
- `backup` 使用 SQLite `VACUUM INTO` 生成一致性快照，连同 `config.json`、`uploads/`、`private_uploads/`、`avatars/` 打包为 ZIP；输出路径**必须位于数据目录之外**。
- `restore` 会校验 ZIP 条目（拒绝路径穿越与非法条目）与 SQLite 文件头，原子替换数据目录内容，失败自动回滚；**请先停止服务再执行**。

### 所有者忘记密码

在 `data/config.json` 中把 `recovery_token` 填为一个 ≥ 24 位的自定口令（默认空 = 禁用该入口），然后访问 `/owner/recover`，凭口令重置 owner 密码（限流 5 次/小时）。**用完后请立即清空 `recovery_token`。**

服务器本机可用 `jotty passwd --username <owner> --password <新密码>` 直接重置，或在管理菜单选 5 后按 `r`。

### 备份与恢复

- 后台导出：`/admin/export`（仅站长）生成全站数据 ZIP：`manifest.json`、`notes.json`（全部笔记内容、可见性、作者、标签与反应统计）、`users_public.json`（公开资料，含 `current_title` / `granted_titles`）、`images/`（全部图片变体，含公开与私有）、`avatars/`（全部头像文件）。导出包含非公开笔记，**不含密码哈希、会话令牌与 API 令牌**；需二次确认，服务端写入系统临时 ZIP 文件后流式下载，下载完成立即删除临时文件，并写入操作日志。
- 服务器整站备份：`sudo jotty backup`（或菜单 9）使用 SQLite `VACUUM INTO` 生成一致性快照，连同 `config.json`、`uploads/`、`private_uploads/`、`avatars/` 打包为 ZIP，输出路径必须在数据目录之外（脚本默认 `/opt/jotty/backups/`）。
- 恢复：先 `sudo systemctl stop jotty`，再执行 `sudo jotty restore --data-dir /opt/jotty/data --from <备份.zip>`（或菜单 10），完成后启动服务。恢复会校验 ZIP 条目白名单、拒绝路径穿越与非法 SQLite 文件头，原子替换并失败自动回滚。
- 更新与回滚：`sudo jotty update`（菜单 2）自动备份 → 下载并校验 `SHA256SUMS` → 替换二进制 → 重启 → 健康检查，失败自动回滚旧二进制；手动回滚：停止服务 → 换回旧二进制 / 还原备份 → 启动。`config.json`、数据库与 `data/uploads/`、`data/private_uploads/`、`data/avatars/` 在更新中全部保留。

### 配额与限流（默认值）

- 普通用户存储配额 200 MB（全部变体字节之和，不含头像）；owner 不限。后台成员管理可覆盖单人配额或恢复默认。
- 发帖 ≤ 20 条/小时/用户，上传 ≤ 40 张/小时/用户，头像 ≤ 10 次/小时，头衔切换 ≤ 20 次/小时。
- 媒体与头像请求共用 60 次/分、600 次/10 分/IP 的限流。
- 登录失败 5 次/IP 锁定 15 分钟；注册 3 次/小时/IP；反应 30 次/分。
- 所有阈值均可在后台「存储与限流」页调整。

### 后台管理（`/admin`，仅 owner）

- **成员管理**：启用 / 禁用（禁用立即吊销全部会话并阻止登录）、重置密码（生成一次性随机临时密码，仅在成员页显示一次并强制首次登录改密）、删除成员（二次确认，级联删除其笔记、图片文件、头像目录、表情反应、授予记录、会话与 API 令牌）、单人配额覆盖 / 恢复默认、管理头衔（勾选已授予头衔 + 单选当前佩戴，同事务保存）。禁止对 owner 自身执行禁用 / 重置 / 删除 / 配额操作；非 owner 访问任何 `/admin*` 页面与写接口一律 403。
- **头衔管理**：名称 1–12 字符（禁止 `<` `>`、换行、控制字符与零宽字符，自动 trim 折叠空白，全站唯一不区分大小写）、9 种预设颜色（`auto` / `primary` / `secondary` / `tertiary` / `rose` / `amber` / `emerald` / `sky` / `violet`）、全站上限 50 个；支持新建 / 编辑 / 删除（同事务清理 `user_titles` 与佩戴者的 `title_id`）与「授予全体」（二次确认，已持有者跳过，不改变当前佩戴）。头衔纯装饰、不改变任何权限；RSS 与搜索不包含头衔。
- **内容管理**：列出当前可见范围内的真实笔记（不含他人「仅自己」），可按用户名 / 关键词筛选并删除；**M5 起删除会把笔记移入回收站**（软删除，保留 7 天，可恢复或彻底删除，彻底删除时清理笔记 / 图片 / 反应记录与图片文件），删除交给 `/admin/recycle` 处理并写入操作日志；owner 始终无法查看、删除、恢复或彻底删除他人「仅自己」笔记。
- **回收站（`/admin/recycle`，v0.18.0-m1）**：列出站长可见范围内的全部已删除笔记（自己的 + 他人的公开 / 仅登录，不显示他人「仅自己」），显示可见性、作者、删除时间、剩余天数（≤1 天标「即将清理」）、摘要与图片数；可「恢复」或「彻底删除」（二次确认；彻底删除立即清图片文件），操作记 `note.restore` / `note.purge`。普通成员无法访问 `/admin/recycle*`（403），只能在自己的 `/recycle` 管理自己的已删除笔记。超过 7 天的回收站笔记（含图片文件）由每日维护任务自动清理。
- **概览统计（v0.18.0-m1）**：概览展示成员 / 笔记 / 图片 / 回收站 / 今日 PV / 今日 UV 六张统计卡（笔记卡排除回收站内笔记），近 7 天发布柱图，近 7 天 PV / UV 访问行图（标出今天），以及近 90 天累计 PV / UV、成功登录累计、当前有效会话、回收站条数与管理入口；统计口径见上文「后台轻量统计与无 Cookie PV/UV」。
- **账户设置 → 我的头衔**：普通用户只看到被授予的头衔，点选即保存并显示 Toast（切换限流 20 次/小时）；owner 无需授予即可佩戴头衔库任意头衔；失效头衔自动回退为「不显示」。
- **操作日志**：站点 / 外观 / 存储 / 成员 / 头衔 / 笔记删除 / 导出等敏感操作均写入 `admin_logs`（操作者、动作、摘要、IP、时间）。

---

## 配置与数据目录

默认数据目录为 `./data`（脚本安装为 `/opt/jotty/data`）：

```text
data/
├── config.json          # 0600：监听地址、app_url、session_secret、recovery_token、trusted_proxies、timezone 等
├── app.db               # SQLite（WAL）：users / tokens(会话) / api_tokens / titles / user_titles / sessions / memos(含 deleted_at) /
│                        # memo_images / reactions / settings / login_attempts / rate_limits / admin_logs /
│                        # stats_daily(date,pv,uv) / stats_uv_hashes(date,hash) 等
├── uploads/             # 公开图片
├── private_uploads/     # 非公开图片
└── avatars/             # 自定义头像
```

- 备份数据目录时请连同 `config.json` 一起保存；不要把数据目录提交到版本库（`.gitignore` 已忽略 `data/`、`*.db`、`*.zip` 等）。
- `session_secret` 泄露等同于会话伪造风险，`config.json` 权限必须保持 `0600`。

---

## 安全与隐私提示

- **公开笔记与图片对所有访客可见，请勿发布敏感信息。**「仅登录」对任何已登录用户可见；「仅自己」只有作者本人可见（owner 也无权查看或删除他人的「仅自己」笔记）。
- **头像、显示名、用户名、头衔**属于公开资料；头衔纯装饰、不代表任何权限，请勿创建「官方 / 管理员 / 站长」等易混淆头衔。
- 媒体与头像通过受控路由提供，不可站外直链；私有媒体未授权一律 404。
- 请通过 HTTPS 对外提供服务（Caddy 自动证书或面板 SSL），并在云厂商安全组中仅放行 80/443 或你的自定义端口。
- 若使用网页安装向导，请参考上文「安装抢注」提示尽快完成初始化。
- **动态取色能力边界**：网页无法读取手机壁纸或系统的 Material You 调色板，只能自动跟随系统明暗模式；如需壁纸取色，请在「外观设置」中选择种子色（12 个预设或自定义）。
- 默认输出 `robots: noindex`，可在后台「站点设置」开启索引；页脚可配置备案号与说明。
- **全站导出 ZIP** 包含「仅登录」与「仅自己」等非公开内容以及全部图片 / 头像，请仅保存在可信位置，不要上传公共网盘或公开发布；导出完成后临时文件会在服务端立即删除。
- **回收站与磁盘占用（M5）**：删除的笔记默认在回收站保留 7 天，期间其图片仍计入配额并占用 `data/` 磁盘；彻底删除或到期自动清理后才会删除图片文件并释放配额。请勿把回收站当作长期备份——备份请使用 `jotty backup`。
- **访问统计隐私（M5）**：页面访问统计不设置统计 Cookie、不记录原始 IP 或 User-Agent，只保存「当日盐 + IP + UA」的 HMAC 哈希用于当日 UV 去重，该哈希行次日删除，日 PV/UV 汇总保留 90 天；`session_secret` 更换后旧盐失效（仅影响历史 UV 去重，不影响 PV 汇总）。
- **API 令牌安全（M5）**：令牌明文只在创建后显示一次，服务器仅存 SHA-256 哈希与短前缀；请把令牌当作密码保管，不要写进前端代码、公开仓库或日志。每个令牌 60 次/小时，泄露后请立即在账户设置中吊销（吊销后立即 401）；令牌只能以所属用户身份发布笔记，无法读取或修改其他数据，也无法突破该用户自身的可见性与配额限制。
- **PWA 与离线草稿（M5）**：Service Worker 只缓存 `/assets/` 下带哈希的静态资源，不缓存 HTML、`/api/*`、`/admin*` 与媒体文件；离线草稿保存在当前浏览器的 `localStorage`，清理浏览器站点数据或换设备不会同步，请勿把离线草稿当唯一副本。
- 所有非公开图片与头像通过受控路由提供，私有文件为 `private, no-store`；响应头包含 CSP（nonce 脚本白名单、无外网资源）、`X-Content-Type-Options: nosniff`、`Referrer-Policy`、`Permissions-Policy`、`X-Frame-Options`，HTTPS 下附加 HSTS。
- 反代部署请只做纯反代，**不要**把 `/opt/jotty` 或 `data/` 配成 `root` / `alias`；请求体上限建议 `client_max_body_size ≥ 16m`，并透传 `Host`、`X-Forwarded-For`、`X-Forwarded-Proto`（`trusted_proxies` 默认仅信任 `127.0.0.1` 与 `::1`）。

---

## 开发与测试

要求 Go ≥ 1.22（`go.mod` 中使用当前工具链版本）。前端无需构建步骤即可运行；只有修改动态取色 vendor 或全量色板 token 时才需要 Node 脚本：

```bash
# 格式 / 静态检查 / 测试（CI 同款门禁）
gofmt -l .                              # 必须无输出
go vet ./...
staticcheck ./...                       # go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
go test ./... -count=1 -cover > coverage.txt
python3 scripts/check-coverage.py coverage.txt   # 逐包覆盖率下限

# 前端语法与纯函数单测（Node 自带 node:test，无需 npm install）
for f in web/static/js/*.js; do node --check "$f"; done   # core / pjax / app 入口与 7 个功能分片
node --test tests/js/core.test.js

# 真实浏览器 e2e 冒烟（可选，本地发版前跑；需要 Go + Python playwright + Chromium）
python scripts/e2e/smoke.py             # 自动构建临时二进制、起临时实例、42 项断言
# 若浏览器未安装：pip install playwright && python -m playwright install chromium

# pjax.js 体积预算检查：原始文件 gzip 后必须 ≤ 8192 B（SPEC §288 / 第 28 条硬红线）。
# 口径以 CI 的 Go compress/gzip(BestCompression) 为准，由 TestPjaxGzipBudget 强制守卫；
# 该测试曾在 v0.9–v0.10 因侧栏同步代码回归到 8300 B 而缺守卫未被发现，v0.11 已修复并加守卫。
node -e "const z=require('zlib'),f=require('fs');console.log(z.gzipSync(f.readFileSync('web/static/js/pjax.js'),{level:9}).length)"

# 本地运行
go build -o jotty ./cmd/jotty
./jotty init --data-dir ./data --listen 127.0.0.1:28080 \
  --site-url http://127.0.0.1:28080 --username admin --password 'Passw0rd!234' --display-name '站长'
./jotty serve --data-dir ./data

# 重新生成动态取色色板（可选）
# npm i --no-save @material/material-color-utilities esbuild
# node scripts/gen-tokens.mjs    # 更新 web/static/css/tokens.css
# esbuild scripts/mcu-entry.js --bundle --format=iife --global-name=JottyMCU \
#   --minify --outfile=web/static/js/vendor/mcu.js
```

### 动效规范（v3.14 / v3.16 / v3.17 / v3.21 / v3.22 / v3.26 / v3.27 / v3.28）

**手机抽屉开合（v3.25/3.26 #55）**：打开时侧栏从左侧 `translateX` 滑入 + 遮罩 `opacity` 淡入，关闭时反向滑出 + 淡出，**220ms 减速缓动**（`--dur-medium` + `--ease-decel`，落在 SPEC 的 200–240ms 窗口），只动 `transform` / `opacity`；遮罩用 `visibility` + `opacity` 双向过渡（不再用 `hidden` 触发 `display:none`），连点可打断、不卡半开；打开后焦点进抽屉搜索框、关闭后回到菜单按钮；`prefers-reduced-motion` 降为 90ms 淡入淡出。此前 `--dur-short` / `--dur-medium` 未定义导致 transition 失效（瞬开瞬关），v3.26 已补齐。

所有动效（页面切换、pjax、菜单 / 弹窗 / Toast、列表编排）与动效验收统一走 `jotty-motion` 技能（用户级 `~/.workbuddy/skills/jotty-motion/`，项目级 `.workbuddy/skills/jotty-motion/`，两份内容一致），**动手前必须先加载**。该技能把 SPEC §3.13、§3.17 与 v3.9–v3.16 的动效硬性条款、MD3 token 与验收流程合成可执行手册；需要严格审查、全局审计或删掉多余动画时，再叠加 `review-animations` / `improve-animations` / `remove-animations`。红线摘要：只用 `transform` / `opacity`、不出现空白帧、最小重绘、动画只作用于变化区块、默认克制版过渡、`prefers-reduced-motion` 随动画交付、不引第三方动效库。

**验收方式（SPEC §3.16 #44 为历史条款）**：当前项目仍以 **代码审查 + `go test`/httptest + 静态回归断言 + 真机手测** 为主；自 v0.20.4 起仓库内提供可选的 `scripts/e2e/smoke.py`（Playwright 驱动真实 Chromium）作为发版前的自动化补充，不引入运行时依赖，也不替代部署后的真机手测。未手测的项仍须在交付说明里如实列为「待真机验收」。

仓库结构：

```text
cmd/jotty/             CLI 入口（serve / init / passwd / backup / restore / version）
internal/auth/         argon2id、输入校验、会话与 CSRF 令牌
internal/config/       data/config.json 读写与校验
internal/db/           SQLite 打开、PRAGMA、迁移建表
internal/store/        用户、会话、设置、限流、日志等数据访问
internal/ops/          安装、改密、备份、恢复
internal/markdown/     Markdown 渲染与 XSS 清洗
internal/demo/         内置演示数据集与演示图片/笔记（v0.19.0-m1 起仅未安装预览可用，正式前台不读取）
internal/server/       HTTP 路由、页面模型、后台与 API 处理
web/                   embed 的模板（含 partials/ 共用片段）、CSS、JS（core.js 纯函数 / 自写 pjax.js / app.js 入口 + app-theme/shell/editor/notes/lightbox/pages/boot 7 个按序 defer 分片 / vendor mcu.js）、演示资源
tests/js/              Node 自带 node:test 前端纯函数单测（core.test.js）
scripts/               动态取色构建脚本、check-coverage.py 覆盖率门禁、e2e/smoke.py 真实浏览器冒烟
.workbuddy/skills/     项目级 jotty-motion 动效技能（与用户级 ~/.workbuddy/skills/jotty-motion 一致）
install.sh             一键安装 / 管理脚本
jotty.service          systemd 单元示例
.github/workflows/     CI（gofmt / vet / staticcheck / JS 检查与单测 / 覆盖率门禁 / 交叉编译）与 Release（双架构产物）
```

### CI / Release

- 推送到 `main` 或提交 PR：`gofmt -l` 零输出、`go vet ./...`、`staticcheck ./...`、JS `node --check` 与 `node --test tests/js/core.test.js`、`go test ./... -cover` + `scripts/check-coverage.py` 逐包覆盖率下限、交叉编译 linux amd64/arm64，并检查 `install.sh` 语法。
- 推送 `v*` 标签：构建并发布 GitHub Release，产物包含 `jotty-linux-amd64`、`jotty-linux-arm64`、`SHA256SUMS`、`jotty.service`、`install.sh`。
- 真实浏览器 e2e（`scripts/e2e/smoke.py`）不放进默认 CI：它需要下载 Chromium、耗时更长；发版前本地运行，失败时保留临时目录内的截图与 `server.log`。

---

## 里程碑范围与路线图

**M1 已真实可用**：网页安装向导、`jotty init` / `passwd` / `backup` / `restore` / `version`、安装脚本、登录 / 登出 / 会话、注册、账户设置修改显示名 / 用户名 / 密码、后台系统页运行时改监听端口（失败回滚）、站点 / 外观 / 存储设置落库生效、全站 UI 与演示数据。

**M2 已真实可用（v0.15.0-m1）**：笔记发布 / 编辑 / 删除 / 置顶立即反映在时间线并持久化；三档可见性（公开 / 仅登录 / 仅自己）在时间线、详情、标签、搜索、用户主页、热力图、RSS 及写接口全面生效，不可见内容一律 404 不泄露存在性（owner 也无权查看 / 删除他人「仅自己」笔记）；Markdown 服务端安全渲染与预览共用、XSS 清洗；标签解析 / 筛选 / 编辑器补全；关键词与标签搜索；表情反应（匿名签名 Cookie + 登录、白名单、开关、限流）；用户主页近 12 个月热力图真实 SQL（`date(created_at,'+8 hours')`、`?date=` 筛选）；Atom RSS 只含公开笔记且为纯文字；写接口 CSRF 校验 + 发帖 20 条/小时与反应 30 次/分限流。已通过 `go vet` / `go test`（httptest 覆盖 CRUD / 可见性 / 越权 / XSS / CSRF / 限流 / 搜索 / RSS / 热力图）与 linux amd64 / arm64 交叉编译。

**M3 已真实可用（v0.16.4-m1）**：图片上传（选图 / 粘贴 / 拖拽 + 前端压缩）、WebP 三档（thumb/medium/full）+ GIF 静态缩略图 / 动态原图 + 主色、服务端格式 / 大小 / 像素校验与 EXIF 剥离；受控路由 `/media/{key}/{variant}` 与 `/avatar/{key}/{variant}`（可见性 404、防盗链 403、CORP、immutable + ETag/304、私有 no-store、流式、60/分 + 600/10 分限流）；配额预检 + 事务复核、待发布图片 24h 清理、删除即释放、改可见性同事务迁移变体与回滚；灯箱 medium → full 按需取图、GIF 点播放；自定义头像上传 / 更换 / 恢复默认、旧 key 404 + 删目录、全站即时更新、不计入配额。**v0.16.1-m1 修复真机反馈的两处灯箱问题**：放大卡顿与侧边栏在开灯箱时变半高——移除开灯箱时的整页 View Transition 快照（改为局部淡入，不再重绘整页 / 不再破坏 sticky 侧栏高度）、入场动画只保留 opacity（不再用 `filter`/`transform` 关键帧压制缩放）、去掉全屏 `backdrop-filter` 模糊、`will-change` 仅在放大期间挂在图片本身、缩放过渡 220→160ms。**v0.16.2-m1 修复 6 项真机反馈**：账户设置页加「回到首页」按钮（与后台对齐）；手机抽屉点任意导航链接（含身份菜单里的账户设置 / 后台 / 主题）与 pjax 换页后自动关闭、不再卡住；身份菜单改为仅点击 / 键盘打开，移除悬停误弹；抽屉打开时焦点进容器而非搜索框，不再每次呼出输入法；发布带图笔记后新卡片立即渲染 thumb 网格、灯箱可用，无需刷新（编辑保存复用同构媒体结构）。账户设置走 pjax 无刷新、进入后台整页刷新是 SPEC §3.17 / 第 34 条硬性规定（禁止串壳），保持原样。**v0.16.3-m1 修复真机反馈的外观保存不实时生效**：后台「外观设置」走 pjax 保存，原先只更新了 `boot` 配置却没重跑主题应用（head 内联脚本与 `initTheme()` 只在整页加载运行），且本地手动选过的种子色会盖住新默认值；现在检测到站点默认明暗 / 种子色 / 访客切换变化后会即时重新应用（清掉本机覆盖、同步内存状态并立即换肤），明暗与主题色保存即变、无需刷新，普通 pjax 导航仍保留访客手动主题。**v0.16.4-m1 修复暗色下切换主题色无效**：`tokens.css` 把暗色配色定义在 `:root[data-theme="dark"]`（特异性 0,2,0），而动态换肤样式注入在裸 `:root`（0,1,0），亮色能生效但暗色被更高特异性的默认色盖住；现在运行时注入与首屏缓存回放都改用 `:root[data-theme]{...}`（0,2,0，靠源码顺序胜出），暗色下切换种子色即时生效。已通过 `go vet` / `go test`（新增 httptest 覆盖上传 / 受控路由 / 防盗链 / 304 / 可见性 / 配额 / 迁移 / GIF / 头像 / 绑定，及灯箱动效静态回归断言）与 linux amd64/arm64 交叉编译。

**待真机手测（M3，本机无自动化浏览器，按 SPEC §9 第 44 条）**：图片前端压缩与三来源（选图 / 粘贴 / 拖拽）在真机浏览器的实际上传进度与预览；灯箱 medium→full 切换无闪、共享元素放大、手势缩放 / 拖拽 / 下滑关闭；GIF 列表静态、点播放后动画；头像更换后侧栏 / 卡片 / 详情 / 主页 / 后台成员全站同步、旧图不裂、回退首字；360 / 390 / 412px 下图片网格与灯箱工具按钮不溢出。上述按静态断言 + httptest 覆盖可自动化部分，其余须真机确认。

**M4 已真实可用（v0.17.0-m1）**：站点 / 外观 / 存储设置落库生效；后台成员管理全量真实写库（启用 / 禁用并吊销会话、重置为一次性随机临时密码并强制改密、删除成员级联清理笔记 / 图片文件 / 头像目录 / 反应 / 授予 / 会话 / API 令牌、单人配额覆盖与恢复默认、管理头衔授予与佩戴、owner 自身保护、全部写操作记 `admin_logs`）；头衔库 `/admin/titles` 真实 CRUD（1–12 字符校验、9 色白名单、全站唯一不区分大小写、上限 50、删除同事务清理授予与佩戴、「授予全体」二次确认）；账户设置「我的头衔」真实保存（普通用户仅限已授予、owner 任意佩戴、撤销佩戴自动置空、失效回退不显示、切换限流 20 次/小时、越权 403）；全站头衔胶囊由真实数据渲染（卡片 / 详情 / 主页 / 侧栏身份菜单 / 设置预览 / 成员列表与对话框），RSS 与搜索不含头衔；内容管理列出真实可见笔记（不含他人「仅自己」）并真实删除 + 清文件 + 记日志；`/admin/export` 真实流式 ZIP（仅 owner、二次确认、CSRF、系统临时文件下载后即删，含 `manifest.json`、`notes.json`、`users_public.json`（含 `current_title` / `granted_titles`）、`images/` 全部变体、`avatars/`，不含密码哈希与 token）；后台概览与成员列表使用真实统计与配额用量；**v0.17.0-m1 同时修复真机反馈「站点信息保存后 pjax 不实时更新侧栏站点名 / 页脚 / 标题」**：`BootConfig` 增加站点字段，`jotty:pjax-after` 仅在站点字段变化时同步侧栏品牌名、页脚（含备案号与说明）与 `<title>` / 描述，普通 pjax 导航不触碰外壳。已通过 `go vet` / `go test`（新增 `m4_test.go` 覆盖头衔 CRUD / 校验 / 上限 / 授予全体 / 删除清理 / 佩戴权限 / 限流 / 成员全动作 / owner 保护 / 导出 ZIP 结构与隐私 / 内容管理与他人私密笔记隔离 / 权限矩阵 403，`site_live_test.go` 覆盖站点信息 boot 与实时同步断言）与 linux amd64/arm64 交叉编译；安全头 / CSP / 反代与数据隔离复核通过（无外网资源）。

**待真机手测（M4，本机无自动化浏览器，按 SPEC §9 第 44 条）**：360 / 390 / 412px 下全部后台页面与弹窗（成员头衔对话框、头衔新建 / 编辑 / 删除、导出确认）无横向滚动、无半屏空白、弹窗可滚到底；「授予全体」/ 成员动作 / 重置密码一次性提示 / 导出下载在真机浏览器的交互与 Toast；`prefers-reduced-motion` 全量降级与手机真机无明显掉帧；`/admin/export` 在真机下载大文件时的进度与文件完整性（结构与隐私已由 httptest 断言）。上述按静态断言 + httptest 覆盖可自动化部分，其余须真机确认。

**M5 已真实可用（v0.18.0-m1）**：回收站（`memos.deleted_at` 软删除保留 7 天；作者 `/recycle` 与 owner `/admin/recycle` 可恢复或彻底删除，彻底删除同事务清理笔记 / 图片 / 反应并删除图片目录；恢复保留置顶与可见性；他人「仅自己」对 owner 也不可见、不可恢复或彻底删除；每日维护任务自动清理过期条目与文件；操作记 `note.delete` / `note.restore` / `note.purge`）。后台轻量统计（概览 6 张统计卡、近 7 天发布柱图、近 7 天 PV/UV 行图、近 90 天累计 PV/UV、登录累计、有效会话、回收站条数）与无 Cookie PV/UV（不设统计 Cookie、不存原始 IP/UA，`HMAC-SHA256(当日盐, IP+UA)` 当日去重，UV 哈希次日清理、日统计保留 90 天，跳过静态 / 媒体 / API / 错误 / 预取 / 非 GET）。PWA（`/manifest.webmanifest` 动态字段与主题色；`/sw.js` 仅缓存同源 GET `/assets/`，绝不缓存 HTML / 私有接口；编辑器离线草稿存 `localStorage`，离线提示并自动恢复）。个人 API Token（设置页创建 / 列表 / 吊销，明文仅显示一次，库中仅 SHA-256 哈希与前缀，每人最多 10 个有效令牌，`POST /api/v1/memos` 支持 visibility 与最多 4 张待发布图片并自动对齐图片作用域，60 次/小时/令牌，吊销或禁用用户立即 401，`/api/v1/*` 不读 Cookie 会话、不参与 Cookie CSRF）。另修复 M3 图片作用域不一致问题：`/memo/new`、`/memo/{id}/edit` 与 `/api/v1/memos` 绑定待发布图片时会先把图片目录迁移到与笔记可见性一致的 `uploads/` 或 `private_uploads/`，绑定失败则回滚迁移。已通过 `go vet` / `go test`（新增 `m5_test.go` 覆盖上述全部路径与越权隔离、限流、过期清理、统计去重与保留、PWA 输出、令牌生命周期与 API 校验）与 linux amd64 / arm64 交叉编译。

**v0.19.0-m1 已真实可用（M5 补全，v0.18.0-m1 之后）**：时间线滚动到底加载更多（首页首批 20 条；`GET /timeline` 返回下一批日期分组 HTML 片段；keyset 游标 `?before=` 按 `pinned DESC, created_at DESC, id DESC` 定位；`q/tag/date` 筛选组合分页不重不漏，分页期间新发布笔记不打断已加载批次；非法游标回退首批；只展开当前批次卡片；前端 `IntersectionObserver` + 可点击「加载更多」+ 无 JS 整页 `?before=` 回退与「回到最新」；新追加卡片仅新增的 ≤6 张错峰 320ms / 28ms，reduced-motion 淡入降级；pjax 切换用 `AbortController` 取消在途批次并重置观察器；失败保留内容可重试；`/timeline` 不计入 PV/UV）。正式前台仅真实数据：站点安装后 `visibleNotes` / `findNoteByID` / 用户主页 / 后台日志不再合并 M1 演示便签、演示作者或演示日志，演示数据仅未安装预览可用；`/m/1001`、`/u/linyu` 等在正式站返回 404。新增 `home_pagination_test.go` 覆盖上述分页、筛选、游标稳定性、无 JS 回退、可见性隔离、演示数据隔离与静态接线。

**v0.20.0 生产版已可用（v0.19.0-m1 之后）**：版本号去掉 `-m1` 后缀，进入生产版本线。修复真机反馈的五项交互问题：① 后台「管理后台」标题右侧新增「回到首页」（概览页移除「回到前台」）；② 设置页渲染全部 Flash 提示（此前 `SettingsPage.Flash` 未输出，空令牌名只刷新无提示），令牌名为空时前端即时提示 + 服务端校验，吊销后的令牌从列表移除（`ListAPITokens` 仅返回有效令牌）；③ 发布新笔记的乐观卡片使用当前自定义头像 / 头衔 / 站长标识（`BootViewer` 增加 `titleName` / `titleColor`），不再回退首字头像；④ 置顶标识 `pin-tag--marker` 常驻模板（未置顶 `hidden`），置顶 / 取消置顶即时显隐；编辑后同步可见性标签与标签 chips；真实 ID 回填时间 / 复制 / 置顶链接；⑤ 手机端卡片身份行允许换行并取消 `@用户名` 76px 截断。新增 `v0200_test.go` 覆盖后台头、令牌空名提示 / 吊销隐藏、`boot.viewer` 头像与头衔、置顶标识显隐、实时同步静态接线与手机端换行 CSS。已通过 `go vet` / `go test ./...`、`node --check`、`bash -n install.sh` 与 linux amd64 / arm64 交叉编译。

**v0.20.1 修复已可用（v0.20.0 之后）**：修复「页面滚到底部后点开图片灯箱，桌面侧边栏被往上顶、logo / 搜索 / 日历超出屏幕、底部用户名飞到屏幕中间」。根因：灯箱打开时执行 `document.body.style.overflow='hidden'`；由于 `html` 设有 `overflow-x:clip`，该样式不会传播到视口，而是把 `<body>` 变成独立滚动容器，桌面端 `position:sticky; top:0; height:100dvh` 的侧边栏便相对 `<body>` 顶部（文档顶部）停靠，页面滚到下方后整个侧边栏上移出屏，底部身份区落在视口中间。修复：`setLightboxScrollLock()` 改为在 `<html>` 上切换 `is-scroll-locked`（`html.is-scroll-locked{overflow:hidden}`），保存 `scrollY` 并在关闭时还原（还原前临时 `scroll-behavior:auto`，避免 `html{scroll-behavior:smooth}` 触发滚动动画）；`html.js` 的 `scrollbar-gutter:stable` 避免滚动条消失造成宽度跳动。已用真实 Chromium（Playwright 1440×900）实测：滚动到底 `scrollY=716`，灯箱打开前后侧边栏 `top=0 / bottom=900`、身份区 `top=840 / bottom=900` 不变，关闭后滚动位置仍为 716；对照把 `overflow:hidden` 放到 `body` 时侧边栏 `top=-716 / bottom=184`、身份区 `top=124`（复现原 bug）。新增 `v0201_test.go` 静态守卫（根滚动容器加锁、禁止 `document.body.style.overflow`、CSS 规则与执行顺序）。

**v0.20.2 修复已可用（v0.20.1 之后）**：修复表情反应两处问题：① 真实笔记上添加 / 取消表情反应仍弹出「演示模式：表情反应仅在本页预览，不会写入数据库」——`reactionToastOnce()` 现在接收 `card`，`isRealNote(card)` 为真直接跳过，演示提示只留给未安装预览 / 本地演示卡片；② 取消某个表情的最后一个反应时（计数减到 0）代码在删除胶囊后提前 `return`，没有调用 `persistReaction(pill, false)`，服务端仍保留该反应、刷新后「复活」——现先持久化再执行 180ms 缩退 / 移除。已用真实 Chromium（Playwright 1440×900）端到端验证：点击 👍 取消后无任何演示提示，刷新后不再出现；从选择器添加 ❤️ 无演示提示、刷新后仍存在（`aria-pressed="true"`、计数 1）；再次点击取消并刷新后消失。新增 `v0202_test.go` 静态守卫（真实卡片早退、所有调用点传卡、取消先持久化再提前返回、`persistReaction` 仍打 `/memo/{id}/react`）。

**v0.20.3 质量批次 1 已可用（v0.20.2 之后）**：代码质量提升阶段第一批，只做低风险清理与表情反应失败路径修正，不改数据库与后端接口。① 清理 `app.js` 死代码：移除只读不写的 `pendingReactions` Map（及其在 `cancelInlineEditor` 的空分支）、空壳 `triggerPillInCard()` 及置顶路径调用、`persistReaction` 里的 `void active`、从未被读取的 `demoFlashShown` / `showFlashForDemo()`；`handlePickReaction` 两个完全相同分支合并。② 统一真实 / 演示判定入口：发布与编辑的成功 Toast 由 `saved ? ... : ...` 改为 `isRealNote(card)` / `isRealNote(st.editingCard)`，与置顶、删除、反应提示保持同一口径；编辑路径不再保留未使用的 `saved` 变量。③ 表情反应失败回滚：`persistReaction` 失败时恢复点击前 `aria-pressed` / 计数 / 样式并弹出错误 Toast（离线文案单独提示），新增反应失败则移除新建胶囊；取消最后一个反应时真实笔记胶囊在服务端确认前保持不可见但留在原位，失败可原位恢复；成功时以服务端返回的 `active` / `count` 校准并同步 `aria-label`。④ 并发保护：同一胶囊请求进行中（`data-pending="1"`）或退出中忽略重复点击，避免连点与 toggle 接口竞态。⑤ 修复 `gofmt -l` 报告的 5 个 Go 文件格式。新增 `v0203_test.go` 静态守卫；真实 Chromium（Playwright 1440×900）实测发布 → 加反应 → 失败回滚 → 新增失败回滚 → 三连点仅 1 次请求 → 置顶 → 编辑 → 取消置顶全部通过，刷新后状态持久且无未捕获页面错误。

**v0.20.4 质量批次 3 已可用（v0.20.3 之后）**：补齐测试护栏与 CI 门禁，不改变任何页面交互或后端接口。① `cmd/jotty` 新增 `main_test.go`，CLI 入口支持注入 `io.Writer`（`runWithIO`），覆盖版本 / 帮助 / 未知命令 / flag 错误 / init 推导站点地址与非法参数 / passwd 改密并校验哈希 / backup 输出限制与真实备份 / restore 缺失参数与坏包 / 恢复后可读；`cmd/jotty` 覆盖率 **0% → 76.8%**。② 前端抽出 `web/static/js/core.js`（先于 `app.js` 加载，`window.JottyCore` + CommonJS 导出），承载 `extractTags` / `isRealNoteCard` / `reconcileReactionResponse`，`tests/js/core.test.js` 用 `node:test` 写 9 个单测并全部通过。③ 新增 `scripts/e2e/smoke.py` 真实 Chromium e2e 冒烟脚本（25 项断言全部通过）。④ CI 增加 `gofmt`、`staticcheck@v0.8.2`、JS 语法与单测、`scripts/check-coverage.py` 逐包覆盖率门禁（当前余量：cmd/jotty +6.8%、auth +2.0%、config +2.6%、markdown +2.5%、media +3.3%、ops +2.1%、server +2.9%）。⑤ 清理 staticcheck 13 处存量告警：删除 7 个未使用函数、3 处测试无效赋值、3 处品牌名大写文案用 `//lint:ignore ST1005` 保留原样；新增 `v0204_test.go` 静态守卫。`go vet` / `go test ./... -count=1` / `staticcheck ./...` / `gofmt -l .` / `node --check` / `node --test` / `bash -n install.sh` 全部通过。

**v0.23.1 已可用（v0.23.0 之后）**：两处界面微调。① 外链品牌 logo 与前置文字之间新增左侧间距（`.link-logo { margin: 0 0.32em 0 0.3em; }`），实测 Chromium 1440×900 下左右外边距分别为 4.5px / 4.8px，「这是[GitHub](…) 和[B站](…)链接」不再贴字。② 移除移动端右下角「写笔记」FAB：删除模板 `data-fab-editor` 按钮、`app-boot.js` 点击事件与全部 `.fab--editor` CSS；手机端仅保留「回到顶部」按钮并下移至 `bottom: max(18px, env(safe-area-inset-bottom)); right: 16px`；390×844 实测页面无 `[data-fab-editor]`、仅一个 `.fab--top`（滚动后 bottom 18 / right 16）、横向溢出 0、无页面错误。③ 新增 `v0231_test.go` 静态守卫；`go test ./...` / `staticcheck` / `gofmt` / `node --test` / 交叉编译全部通过。

**v0.23.0 已可用（v0.22.0 之后）**：标签入口改版、外链常见站点品牌 logo 与桌面发布按钮修复。① 方案 A 标签浮层：正文下方标签条移除，改在编辑器底部操作栏图片按钮右侧放「标签」圆形图标按钮（有标签时右上角数量徽标）；点开浮层可查看 / 移除已选胶囊、输入并自动拆条（Enter / 逗号 / 空格 / 分号 / 失焦收下）、点建议补全，外部点击 / Esc / 发布关闭并收下残余输入；浮层窄屏自动钳制在视口内，桌面与 390px 手机实测均不裁切、无横向滚动。② 外链 logo：`internal/markdown/linkicons.go` / `linkicons_data.go` 内置 27 个常见站点 Simple Icons（CC0）SVG 与品牌 hex，仅对 `http(s)` 链接按域名（含 `www.` / `gist.` 等子域）匹配，在链接文字前插入 `aria-hidden` 的 `link-logo`；近黑色品牌加 `link-logo--tile` 白底圆角；预览 / 卡片 / 详情统一生效，未知域名不加 logo，RSS / 搜索摘要 / 折叠纯文本不受影响。③ 修复发布按钮：`setBtnText` 改为从后向前更新第一个非空文本节点（否则插到 `.ripple` 前），`.editor__publish` 加 `white-space: nowrap`；桌面实测发布前后按钮 94×38、仅一个「发布」文本节点，手机重新展开后 88×40、单个「发布」。④ 新增 `linkicons_test.go` / `v0230_test.go`，`smoke.py` 42 项断言通过；`go test ./...` / `staticcheck` / `gofmt` / `node --test` / 交叉编译全部通过。

**v0.22.0 已可用（v0.21.0 之后）**：标签改为独立字段并完成移动端图标化。① 数据库迁移 v2 新增 `memos.tags TEXT NOT NULL DEFAULT '[]'`，同事务内把旧正文中的 `#标签`（跳过 ``` / ~~~ 围栏代码块与行内代码）搬到 `tags` JSON 并清理正文，旧库升级自动执行、重复启动幂等。② `internal/markdown/tags.go` 新增 `ScanTagsAndClean` / `NormalizeTag` / `NormalizeTags` / `CleanContentAndMergeTags`（标签 1–30 字符，文字 / 数字 / `_ - /`，大小写不敏感去重，每条上限 10）；`store` 各读写路径、搜索 / 标签筛选、回收站与后台导出均改用独立标签；表单与 JSON `tags` 字段、`POST /api/v1/memos` `tags` 数组全部校验并返回实际存储标签。③ 编辑器新增独立标签输入区（自动拆分、Enter / 空格 / 逗号确认、退格删除、失焦收下、建议补全、点击移除、Toast 提示非法 / 超限），内联编辑与草稿保存恢复标签，正文 placeholder 不再提 `#标签`；卡片 `data-tags` 同步标签胶囊（无 `#` 前缀）。④ 移动端 8 处文字按钮改纯图标（草稿状态、取消编辑、图片按钮、可见性胶囊、卡片展开全文、详情返回、回收站恢复 / 彻底删除、令牌复制 / 吊销），均保留 `aria-label` / `title`，`<600px` 响应式规则同步。⑤ 新增迁移 / 标签 / 服务端 / 前端测试，e2e 冒烟扩充到 34 项断言。`go test ./...` / `staticcheck` / `gofmt` / `node --test` / `bash -n install.sh` / 交叉编译全部通过。

**v0.21.0 质量批次 2 已可用（v0.20.4 之后）**：等价的代码结构重构，不改变任何页面交互、接口或数据库结构。① 前端 `app.js` 按功能拆为 8 个按序 `defer` 的经典脚本（共享全局作用域）：`app.js`（入口 132 行）、`app-theme.js`、`app-shell.js`、`app-editor.js`、`app-notes.js`、`app-lightbox.js`、`app-pages.js`、`app-boot.js`；`layout.html` 按该顺序加载，`core.js` 仍先于业务脚本，`pjax.js` 与 `vendor/mcu.js` 不变；原有静态测试通过 `appJSParts` 拼接完整脚本来检查，`v0204_test.go` 同步断言分片顺序。② 模板去重：`partials/csrf.html` 的 `csrf_field` 替换 19 处 `_csrf` 隐藏输入（`install` 页解析列表补上该 partial），`partials/flash.html` 的 `flash_success` 替换 11 处后台 / 回收站成功 Flash 片段，`settings.html` 带错误分支保持原样。③ CSS 去重：扫描 `app.css`（1335 条规则）后删除 5 行完全重复的规则（保留各自生效位置）。④ 新增 `v0205_test.go` 守卫分片清单 / 加载顺序 / partial 接线 / CSS 不重复；CI 的 `node --check` 覆盖 `web/static/js/*.js` 全部脚本。`go test ./...`、`scripts/e2e/smoke.py`（25 项浏览器断言）全部通过。

**待真机手测（v0.19.0-m1，本机无自动化浏览器，按 SPEC §9 第 44 条）**：按 README「服务器手测清单（v0.19.0-m1）」在真机浏览器逐项确认——滚动到底自动加载与「加载更多」按钮、加载失败重试、筛选 / 搜索 / 日期组合下续页、无 JS 回退与「回到最新」、新卡片 ≤6 错峰观感与 reduced-motion 降级、手机 360 / 390 / 412px 无横向滚动；以及确认正式站点首页 / 搜索 / 详情 / 主页 / RSS / 后台日志不再出现演示数据。上述分页逻辑、可见性隔离、演示数据隔离与静态接线已由 httptest + 静态断言覆盖，其余须真机确认。

**待真机手测（M5，本机无自动化浏览器，按 SPEC §9 第 44 条）**：真机浏览器中 Service Worker 的注册 / 更新 / 激活（DevTools → Application → Service Workers）、断网后静态资源命中缓存而 HTML 仍显示网络错误、`/assets/` 命中缓存后线上发布新版本可自动更新；360 / 390 / 412px 下 `/settings` 的 API 令牌区（一次性明文提示 + 复制按钮）、`/recycle` 与 `/admin/recycle` 的卡片、按钮与确认弹窗无横向滚动、无溢出；`/recycle` 行图与 `admin_dashboard` 访问统计在窄屏下的单列降级；离线草稿在真机浏览器的输入、刷新恢复、切换可见性后的恢复与取消编辑清除草稿；PWA「添加到主屏幕」后的图标与主题色表现。上述按静态断言 + httptest 覆盖可自动化部分，其余须真机确认。

**v0.19.0-m1 补全（v0.18.0-m1 之后）**：① 时间线滚动到底加载更多——首页每批 20 条，`GET /timeline?before=<keyset 游标>` 返回下一批日期分组 HTML 片段，`IntersectionObserver` 接近底部自动拉取 + 「加载更多」按钮；游标按 `(pinned, created_at, id)` 定位，筛选 `q/tag/date` 组合下不重不漏、新发布笔记不打断已加载批次；非法游标回退首批；只展开当前批次卡片；新卡片仅新增的 ≤6 张错峰（320ms / 28ms），`prefers-reduced-motion` 淡入降级；pjax 切换会中止在途请求与旧观察器；无 JS 时链接整页加载 `?before=` 并给「回到最新」；`/timeline` 不计入 PV/UV。② 正式前台只渲染真实数据——已安装站点不再合并 M1 演示便签 / 演示作者 / 演示日志；demo 数据仅未安装预览可用。新增 `home_pagination_test.go` 覆盖游标分页顺序与续页、筛选组合分页、插入新笔记不重复、非法游标退化、无 JS 回退、可见性隔离（访客 / 成员 / 他人仅自己）、演示数据隔离与模板 / JS / CSS 接线。已通过 `go vet` / `go test ./...`、`node --check`、`bash -n install.sh` 与 linux amd64 / arm64 交叉编译。
**已知限制（v0.19.0-m1）**：① 回收站条目保留 7 天期间图片仍占磁盘与配额（见「回收站与磁盘占用」）；② 离线草稿只存在当前浏览器 `localStorage`，不跨设备同步，清理站点数据即丢失；③ 个人 API Token 目前只有 `POST /api/v1/memos` 一个接口（不含读取 / 编辑 / 删除 / 媒体上传），每个令牌 60 次/小时；④ Service Worker 仅缓存带哈希的 `/assets/` 静态资源，不提供离线页面 / 离线读笔记（离线仅保证已加载静态资源与草稿输入）；⑤ 访问统计为服务端页面级计数，无客户端 JS 埋点（禁用 JS 的访问也计入 PV），UV 依赖 IP+UA 哈希，同一 NAT 不同设备可被区分为不同 UV、同一设备换 UA 会被计为新 UV；⑥ 邀请码注册、TOTP、ZIP 导入、编辑历史、用户简介等候选功能按 SPEC §3.16 属可选，未在本版实现；随机漫游 / 那年今日按 v3.21 已取消；⑦ 图片上传的前端压缩依赖浏览器 `createImageBitmap` / WebP 编码能力，老旧浏览器回退原始文件由服务端校验兜底；⑧ 每日维护任务随进程运行（启动后执行一次，此后每 24 小时执行），进程长期停止期间到期的回收站笔记与统计裁剪会在下次启动后补跑；⑨ 时间线分页在每批内精确计数与过滤，超大笔记量（数千条以上）每次首页请求仍需扫描全部可见真实行的正文 / 标签以完成筛选与侧栏计数，个人站点规模下无碍；⑩ 详情 / 用户主页 / RSS / 后台概览仍使用原有 200 条上限的有界窗口（本次只把首页时间线与侧栏计数改为全量读取）。

---

## 服务器手测清单（v0.23.1，上线前逐项确认）

1. **升级**：`sudo jotty` 选 2 更新到 `v0.23.1`，确认自动备份、健康检查与回滚机制正常；本版无数据库迁移。
2. **外链 logo 间距**：发布一条含「这是`[GitHub](https://github.com)` 和`[B站](https://www.bilibili.com)`链接」的笔记，确认卡片 / 详情 / 编辑器预览中图标与前面的文字有明显但不突兀的间距，图标与链接文字之间也有同样留白，不再贴字。
3. **移动端去掉写笔记 FAB**：手机（360 / 390 / 412px）打开首页，滚到底部与回到顶部：右下角不再出现紫色铅笔「写笔记」悬浮按钮；向下滚动超过一屏后只出现「回到顶部」箭头按钮，位于右下角贴底（约 18px，避让安全区），点击可回到顶部；无横向滚动。
4. **回归**：桌面 / 手机发布、编辑、标签浮层、外链 logo、表情反应、置顶与主题切换正常；控制台无未捕获错误。

---

## 服务器手测清单（v0.23.0，上线前逐项确认）

1. **升级**：`sudo jotty` 选 2 更新到 `v0.23.0`，确认自动备份、健康检查与回滚机制正常；本版无数据库迁移。
2. **桌面发布按钮**：桌面浏览器打开首页，点击发布按钮发布一条简短笔记，再输入内容发布一次；确认按钮始终只显示一个「发布」、不换行、高度不变（约 38px），不再出现「发布发布」；编辑保存后按钮文字同样正常。
3. **标签浮层（桌面 + 手机）**：底部操作栏图片按钮右侧可见 tag 图标按钮；点开浮层输入 `工作` 按 Enter、输入 `生活,旅行` 自动拆条、点建议补全、点 `×` 移除、空输入退格删除，按钮右上角徽标计数同步；点浮层外 / Esc / 再次点按钮关闭且残余输入自动收下；发布后浮层关闭、标签写入卡片；手机上浮层完整显示在屏幕内（左右不裁切），编辑器折叠后再展开按钮仍显示单个「发布」。
4. **外链品牌 logo**：发布一条含 `[GitHub](https://github.com)`、`[B站](https://www.bilibili.com)`、`[微博](https://weibo.com)`、`[知乎](https://zhihu.com)`、`[未知](https://example.com)`、`[子域](https://gist.github.com)` 的笔记，确认预览 / 卡片 / 详情中已收录站点在链接文字前显示品牌原色小 logo（GitHub 为白底圆角方块），example.com 无 logo；切换深色主题确认白底 tile 清晰；`/feed.xml` 与搜索摘要仍为纯文本无 SVG。
5. **回归**：发布 / 编辑 / 删除 / 置顶 / 表情反应 / 标签筛选 / 后台笔记管理与导出 / RSS 各走一遍；刷新后标签与外链 logo 保持；三端无横向滚动、控制台无未捕获错误。

---

## 服务器手测清单（v0.22.0，上线前逐项确认）

1. **升级与迁移**：`sudo jotty` 选 2 更新到 `v0.22.0`，确认自动备份、健康检查与回滚机制正常。升级前先记录几条带 `#标签` 的旧笔记；升级后打开首页确认这些笔记正文里的 `#标签` 已消失、改为卡片底部的独立标签胶囊（不带 `#`），侧栏标签计数与按标签筛选正常；`sqlite3 data/app.db "SELECT version FROM schema_migrations; SELECT id, content, tags FROM memos LIMIT 5;"` 确认 `schema_migrations` 出现 2、`tags` 为 JSON 数组、代码块里的 `#xxx` 未被清理。
2. **发布新笔记（桌面 + 手机）**：正文只写文字，不在正文里输入 `#标签`；在编辑器下方标签输入区分别尝试：输入 `工作` 按 Enter、输入 `生活,旅行` 自动拆成两条、输入 `Go` 与 `go` 只保留一条、输入 `bad!tag` 弹出格式提示、连续加满 10 个后再加提示上限、点标签上的 `×` 移除、退格删除最后一个；发布后确认卡片标签胶囊与内容一致，刷新后仍在，正文中没有 `#`。
3. **编辑与内联编辑**：点 ⋮ → 编辑，确认原有标签以胶囊回填；删掉一个旧标签、新增一个标签并改正文后保存，确认 Toast「已保存」、卡片标签即时更新且刷新后保留；把标签全部删掉再保存，确认卡片不再显示标签胶囊。
4. **草稿图标**：在编辑器输入文字（含只加标签不写正文）后，标题行右侧出现小图标（在线为对勾图标、断网为红色警示图标，悬浮 / 读屏 `title` 为「草稿已保存在本机」或「离线：草稿已保存在本机」）；刷新页面确认正文与标签一起恢复、图标仍在；取消编辑后草稿与图标消失。
5. **移动端图标（360 / 390 / 412px）**：确认编辑器取消编辑为 `×` 圆形按钮、图片按钮为纯图标、可见性胶囊只显示图标（点开仍能切换公开 / 仅登录 / 仅自己）；卡片折叠按钮为圆形箭头、点击后箭头旋转且 `aria-label` 变为「收起全文」；详情页左上角为返回箭头图标；回收站「恢复 / 彻底删除」、设置页令牌「复制 / 吊销」均为圆形图标按钮且可点；各页无横向滚动、图标不挤压标题、读屏 / 长按可见完整中文提示。
6. **API 与后台**：`curl -X POST https://你的域名/api/v1/memos -H "Authorization: Bearer <令牌>" -H "Content-Type: application/json" -d '{"content":"来自 API 的标签笔记","tags":["api","测试"]}'` 返回 201 且 `tags` 为 `["api","测试"]`（若正文含 `#行内` 也会并入返回）；传 `bad!tag` 或 11 个标签返回 400 `invalid_tags`；后台笔记管理 / 导出 ZIP 中标签正确显示。

---

## 服务器手测清单（v0.21.0，上线前逐项确认）

1. **升级**：`sudo jotty` 选 2 更新到 `v0.21.0`，自动备份、健康检查与回滚机制正常；数据库无需迁移。
2. **页面加载与回归**：打开首页 → 浏览器控制台（Console / Network）确认 `app.js`、`app-theme.js`、`app-shell.js`、`app-editor.js`、`app-notes.js`、`app-lightbox.js`、`app-pages.js`、`app-boot.js` 8 个脚本全部 200、无未捕获错误；发布 / 编辑 / 置顶 / 表情反应 / 灯箱 / 后台页面切换 / 主题切换各走一遍应与 v0.20.4 一致；后台保存后成功提示条正常显示。
3. **缓存刷新**：因静态资源 URL 带版本哈希，升级后强制刷新一次（Ctrl+F5）确认没有旧 `app.js` 混用导致的报错。

---

## 服务器手测清单（v0.20.4，上线前逐项确认）

1. **升级**：`sudo jotty` 选 2 更新到 `v0.20.4`，自动备份、健康检查与回滚机制正常；数据库无需迁移。
2. **页面加载与回归**：打开首页 → 浏览器控制台（Console / Network）无 `core.js` 404 或未捕获错误；发布一条新笔记、添加/取消表情反应、置顶、编辑各走一遍，Toast 与刷新持久化正常（与 v0.20.3 一致）。
3. **CLI 冒烟**：服务器上执行 `jotty version` 显示 `jotty v0.20.4`；`jotty --help` 正常；`jotty backup --data-dir <数据目录> --out /tmp/jotty-test.zip` 成功生成备份并删除临时文件（不要在生产 `data/` 上跑 restore）。
4. **发版脚本（可选）**：如在部署机或开发机运行 `python scripts/e2e/smoke.py`，确认输出 `E2E SMOKE PASSED (25 checks)`。

---

## 服务器手测清单（v0.20.3，上线前逐项确认）

1. **升级**：`sudo jotty` 选 2 更新到 `v0.20.3`，自动备份、健康检查与回滚机制正常；数据库无需迁移。
2. **真实笔记正常路径**：登录后在首页发布一条新笔记，确认 Toast 为「笔记已发布」且无「演示模式」字样；在卡片上添加一个表情反应 → 胶囊计数 +1、无演示提示、刷新后仍在；再次点该胶囊取消 → 胶囊消失、刷新后不再出现；点 ⋮ 置顶 → Toast「已置顶」、置顶标记出现且刷新后仍在；编辑该笔记改内容与标签 → Toast「已保存」、标签 chips 即时更新、刷新后保留。
3. **反应失败回滚**：在浏览器 DevTools 里把网络设为 Offline（或临时阻断 `/memo/*/react` 请求），点击一个已选中的反应胶囊 → 胶囊恢复为选中状态并保持原位，同时弹出错误 Toast（离线为「当前离线：表情反应未保存，请稍后重试」）；恢复网络后再次点击可正常取消。快速连点同一个反应胶囊只应发送一次请求，不出现计数错乱。
4. **回归**：未登录访客的公开笔记反应、置顶、编辑演示分支（未安装预览 / 本地演示卡片）文案仍为演示提示，不影响真实站点数据。

---

## 服务器手测清单（v0.20.2，上线前逐项确认）

1. **升级**：`sudo jotty` 选 2 更新到 `v0.20.2`，自动备份、健康检查与回滚机制正常；数据库无需迁移。
2. **表情反应（真实笔记）**：在自己或他人的真实笔记上点「添加表情反应」选一个表情 → 不应出现「演示模式」提示，胶囊出现并显示计数；刷新页面后仍在；再次点该胶囊取消 → 胶囊消失、无演示提示；**再刷新页面确认不会再出现**（之前取消最后一个反应刷新后会复活）。
3. **回归**：未登录访客在公开笔记上的反应仍可用（若站长未关闭匿名反应）；多条反应同存时取消其中一个只减该表情计数；登录用户 / 访客各计一次，切换后可正常取消。

---

## 服务器手测清单（v0.20.1，上线前逐项确认）

1. **升级**：`sudo jotty` 选 2 更新到 `v0.20.1`，自动备份、健康检查与回滚机制正常；数据库无需迁移。
2. **灯箱与桌面侧边栏**：桌面浏览器（≥1024px）打开首页并滚动到最底部 → 点击带图笔记的图片打开灯箱，确认左侧栏 logo / 搜索 / 日历仍从顶部开始、底部头像与用户名仍在左下角（不再被顶出屏幕或飞到中间）；关闭灯箱（× / Esc / 点遮罩）后回到原来的滚动位置；多图笔记切换上一张 / 下一张时侧边栏保持不动。
3. **回归**：灯箱打开时页面背景不可滚动，关闭后恢复可滚动；灯箱内缩放 / 拖拽 / 双击仍正常；手机上抽屉式侧栏开合与灯箱互不影响。

---

## 服务器手测清单（v0.20.0，上线前逐项确认）

> 本机交付不依赖自动化浏览器（SPEC §9 第 44 条）；以下为部署到服务器后的真机核对项。

1. **升级**：`sudo jotty` 选 2 更新到 `v0.20.0`，自动备份、健康检查与回滚机制正常；数据库无需迁移，原有数据保留。
2. **后台返回首页**：打开 `/admin` 及任一台签，确认「管理后台」标题右侧有「回到首页」按钮，点击回到首页；全后台不再出现「回到前台」。
3. **API 令牌**：设置页不填名称直接点「创建令牌」→ 输入框下方即时出现「请填写令牌名称（1–40 个字符）」且不会提交；创建后吊销一个令牌 → 该行立即从列表消失并提示「API 令牌已吊销」，刷新后也不再出现。
4. **实时头像 / 头衔 / 置顶 / 编辑**：先自定义头像（可再佩戴头衔）→ 在首页发布一条新笔记，确认新卡片立即显示自定义头像、头衔与站长徽章；点 ⋮ 置顶 → 卡片头部立刻出现「置顶」标记，取消置顶立即隐藏；编辑一条真实笔记修改可见性与标签 → 卡片可见性标签与标签 chips 即时变化。
5. **手机端身份区**：360 / 390 / 412px 打开首页，确认昵称、头衔、站长徽章与完整 `@用户名` 均可读（可换行），无横向滚动。

---

## 服务器手测清单（v0.19.0-m1，上线前逐项确认）

> 本机交付不依赖自动化浏览器（SPEC §9 第 44 条）；以下为部署到服务器后的真机核对项，配合 M5 / M4 清单一起执行。

1. **升级与数据**：`sudo jotty` 选 2 更新到 `v0.19.0-m1`，确认自动备份、健康检查与回滚正常；升级后原有真实笔记 / 图片 / 头像 / 设置 / 会话 / 令牌完整保留，数据库无需手动迁移。
2. **演示数据已从正式前台消失**：打开首页与搜索，确认不再出现 M1 演示便签（`data-demo="1"` 为 0）、演示标签与演示作者；直接访问 `/m/1001`、`/u/linyu` 应返回 404；`/feed.xml` 不含演示条目；`/admin/logs` 不再出现「演示」徽标行；同时确认自己的真实笔记、标签 chips、月历圆点、RSS 与回收站都正常。**注意：不要去删数据库行，演示数据本来就不在数据库里。**
3. **滚动到底加载更多（桌面 + 手机）**：用账号发布 **25 条以上**公开笔记（部分置顶、跨 2 个以上日期、带可搜索关键词与标签）后打开首页：首屏只渲染约 20 条；向下滚动接近底部自动加载下一批（或点「加载更多」），新卡片逐张轻错峰出现，已有卡片不闪不重排；加载完最后一批显示「已经看完了全部 N 条笔记」，「加载更多」隐藏；滚动过程中无横向滚动、无大片空白。
4. **筛选 / 搜索 / 日期组合分页**：在侧栏选中标签 / 日期或输入关键词后，确认结果集同样可以滚动加载更多，加载出的卡片全部符合筛选条件、与首页组合无重复；清空筛选或前进后退回到上一筛选状态正常；直接访问带 `?before=` 的链接能打开较早一页并显示「回到最新」。
5. **无 JS 回退与异常**：临时禁用 JavaScript 后点击「加载更多」能整页加载下一批并可「回到最新」；恢复 JS 后在浏览器 DevTools 将网络限速为 Offline 再滚动到底，应保留已加载内容并显示「加载失败，请稍后重试」/「重试」，恢复网络后点「重试」成功续页。
6. **动效与降级**：开启系统「减少动态效果」后滚动加载的新卡片只做极短淡入、无位移；普通模式下新增卡片最多 6 张错峰、不出现整页闪动或空白帧；连续快速切换侧栏筛选时旧请求被取消，不会把旧筛选的卡片追加到新列表。
7. **分页期间新发布笔记**：在已加载第一批后另开标签页发布一条新笔记，再回到原页面继续向下加载：新笔记不会重复出现在后续批次、已看过的卡片不重复；刷新首页后新笔记出现在顶部。
8. **清理**：手测完成后删除测试笔记（或移入回收站后彻底删除）。

---

## 服务器手测清单（M5，上线前逐项确认）

> 本机交付不依赖自动化浏览器（SPEC §9 第 44 条）；以下为部署到服务器后的真机核对项，配合 M4 清单一起执行。

1. **升级与健康检查**：`sudo jotty` 选 2 更新到 `v0.18.0-m1`，确认自动备份、健康检查与回滚机制正常；升级后旧数据（笔记 / 图片 / 头像 / 设置 / 会话 / 令牌）全部保留，数据库无需手动迁移。
2. **回收站（作者）**：用普通成员登录 → 发布一条带图公开笔记并置顶 → 点删除，确认提示变为「移入回收站」、笔记从首页 / 搜索 / 主页 / RSS 消失，直接访问 `/m/{id}` 返回 404；打开账户设置 →「回收站」（或直接访问 `/recycle`），确认卡片显示可见性、作者、删除时间、剩余天数与图片数；点「恢复」确认笔记回到时间线且仍置顶、图片正常；再次删除后点「彻底删除」确认二次确认弹窗、笔记永久消失且 `data/uploads/<key>` 目录已删除；检查后台操作日志出现对应 `note.restore` / `note.purge`。
3. **回收站（站长与越权）**：发布或删除一条成员公开笔记与一条成员「仅自己」笔记（由该成员自己删除）→ 站长打开 `/admin/recycle`，确认只出现公开笔记、不出现「仅自己」；点「恢复」/「彻底删除」生效；用普通成员账号访问 `/admin/recycle` 应返回 403；确认站长即使构造请求也无法恢复或彻底删除成员的「仅自己」笔记。
4. **7 天过期自动清理**：在测试环境手动把某条回收站笔记的 `deleted_at` 改到 8 天前（或等待 7 天），重启服务确认该笔记及其图片目录被每日维护任务自动清理；检查磁盘与配额已释放。
5. **统计与隐私**：分别用两台设备 / 两个浏览器（或隐身窗口）访问首页数次 → 后台概览确认「今日 PV / 今日 UV」与近 7 天行图随之变化，同一设备刷新只增 PV 不增 UV；检查响应 `Set-Cookie` 中没有任何统计 Cookie，`stats_uv_hashes` 只有 64 位哈希、`stats_daily` 只有 `date/pv/uv`，无原始 IP / UA；确认访问 `/assets/...`、`/media/...`、`/feed.xml`、`/manifest.webmanifest`、`/sw.js` 与 404 页面不会增加 PV。
6. **PWA 与离线草稿**：Chrome / Edge DevTools → Application → Manifest 无报错、图标与主题色正确；Service Workers 显示 `/sw.js` 已激活；Network 面板确认仅 `/assets/` 来自 Service Worker、HTML 与 `/api/*` 始终走网络；在编辑器输入内容后刷新页面确认草稿自动恢复、断网后提示「当前离线：草稿已保存在本机，联网后再发布」、取消编辑后草稿被清除；「添加到主屏幕」后独立窗口打开站点正常。
7. **API 令牌**：账户设置创建令牌 → 确认明文只显示一次并复制下来 → 刷新页面只剩前缀 / 状态 / 最近使用；执行 `curl -X POST https://你的域名/api/v1/memos -H "Authorization: Bearer <令牌>" -H "Content-Type: application/json" -d '{"content":"来自 API 的笔记","visibility":"public"}'` 确认返回 201 且首页出现该笔记；分别测试 `visibility=private/login`、带 `imageKeys`（先用编辑器上传一张待发布图测试作用域迁移）、令牌名称非法、超过 60 次/小时返回 429 + `Retry-After`；吊销令牌后同一请求立即返回 401；确认创建 / 吊销写入操作日志且数据库 `api_tokens` 中只有哈希与前缀。
8. **手机端**：真机 360 / 390 / 412px 打开 `/settings`（API 令牌区）与 `/recycle`、`/admin/recycle`、后台概览访问统计，确认无横向滚动、无半屏空白、弹窗可滚到底；开启「减少动态效果」后无多余动画。
9. **清理与回滚**：手测完成后在后台吊销测试令牌、删除测试笔记 / 回收站条目并清理测试成员；如需回滚，按 `jotty` 更新失败自动回滚或恢复更新前自动备份。

---

## 服务器手测清单（M4，上线前逐项确认）

> 本机交付不依赖自动化浏览器（SPEC §9 第 44 条）；以下为部署到服务器后的真机核对项。

1. **更新与回滚**：`sudo jotty` 选 2 更新到新版本，确认备份生成、健康检查通过、`/__health` 返回 `jotty-health-ok`；再手动还原一次备份确认数据完整。
2. **后台权限**：用普通成员账号直接访问 `/admin`、`/admin/members`、`/admin/titles`、`/admin/export`，均应 403；用未登录浏览器访问应跳转登录。
3. **站点设置实时生效**：后台改站点名 / 页脚说明 / 备案号并保存，观察左侧站点名、全站页脚与浏览器标题立即更新（无需刷新）；再普通切换页面确认不会重置。
4. **成员管理**：新建测试成员并登录 → 后台禁用，确认其立即被踢出登录且无法再登录；重新启用 → 重置密码，确认页面只显示一次临时密码，用旧密码登录失败、临时密码登录后进入强制改密；设置 50 MB 配额并上传少量图片，确认成员列表用量与百分比变化，再恢复默认；最后删除该成员，确认其笔记、图片、头像目录与授予全部消失。
5. **头衔全流程**：新建头衔（含非法名称 / 重复名称 / 第 51 个应被拒绝）→ 编辑改名与颜色 → 成员管理中授予并设为佩戴 → 该成员卡片 / 详情 / 主页 / 侧栏身份菜单 / 账户设置预览均显示胶囊 → 成员在账户设置切换 / 取消佩戴即时生效 → 头衔页「授予全体」二次确认后每个成员均已授予且佩戴不变 → 删除头衔后成员不再显示且无法再佩戴。
6. **内容管理**：普通成员发布公开笔记与「仅自己」笔记各一条；后台内容管理只出现公开笔记，删除它后前台消失、图片文件从磁盘移除，日志页出现对应记录；他人「仅自己」始终不出现、直接访问或删除均 404。
7. **全站导出**：后台 `/admin/export` 二次确认后下载 ZIP，检查 `manifest.json`、`notes.json`、`users_public.json`、`images/`、`avatars/` 结构与数量；搜索 ZIP 内文本确认不含密码哈希与 token；下载完成后系统临时目录不残留 `jotty-export-*.zip`。
8. **安全头与反代**：浏览器 DevTools 检查页面响应含 CSP / `X-Content-Type-Options` / `Referrer-Policy` / `Permissions-Policy`，控制台无 CSP 违规且网络面板无任何外网资源请求；反代部署时确认 `app_url` 正确、HTTPS 下 Secure Cookie 与 HSTS 生效。
9. **移动端**：真机 360 / 390 / 412px 依次打开后台 10 个页签与成员头衔 / 新建头衔 / 删除 / 导出确认弹窗，确认无横向滚动、无半屏空白、弹窗可滚到底；系统开启「减少动态效果」后所有过渡降级且无空白帧。

---

## 常见问题

- **访问显示安装向导 / 想重新安装**：停止服务后删除 `data/` 目录再启动即可重新初始化。
- **后台改了端口后连不上**：新地址已即时生效并写入 `config.json`；请确认云安全组 / 防火墙放行新端口。若新端口绑定失败，旧端口会保持可用并在页面提示。
- **执行 `jotty` 没反应 / command not found**：`install.sh` 会安装到 `/usr/local/bin/jotty`；若使用手动部署，请用绝对路径运行或自行创建软链接。
- **备份失败提示路径在数据目录内**：请把 `--out` 指向数据目录之外的位置，例如 `/opt/jotty/backups/backup-$(date +%Y%m%d-%H%M%S).zip`。
- **从旧版本更新**：`sudo jotty update`（或菜单 2）会自动备份、替换二进制、重启并做健康检查，失败自动回滚到旧二进制。
