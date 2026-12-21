# Jotty（小记）· 碎片笔记站 — 需求规格（SPEC v3.60）

> **版本**：v3.60（2026-12-22，随 v0.36.0 发布）｜**线上试看**：https://www.malaoer.top/
> **唯一需求来源**：本文件（功能需求）。与聊天记忆、旧摘要冲突时以本文件为准；**开发流程 / 验证门槛 / 发版权限**以 `AGENTS.md` 为准（流程冲突按 AGENTS.md，功能冲突按本文件）。
> **视觉权威**：所有界面**严格遵循 Material Design 3**，见 §3.24；本文其它条款与 M3 冲突时以 M3 为准。
> **本文件只写「当前有效需求」**：历史演变归档在 `docs/CHANGELOG.md`（除追溯外不必读）；没用的内容一律不留。
> **按需阅读**：改界面读 §3.1–§3.13 与 §3.24；后台 §3.10；评论 §3.21；AI §3.22；pjax §3.17；字段 §6；发版读 `AGENTS.md`。不要整篇通读对齐上下文。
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

### 3.1 首页、时间线与卡片

- **结构**：登录用户的内联编辑器（未登录为「登录后即可发布笔记」提示条 + 登录按钮）→（筛选生效时）一行筛选状态胶囊 +「清除筛选」→ 日期分组时间线（今天 / 昨天 / M月D日 / 跨年带年份；分组头吸顶）→ 页脚。每页约 20 条，滚动到底加载更多；空状态「写下第一条想法吧」并聚焦编辑器。**主内容区不放搜索框 / 标签 chips / 筛选条**。
- **长文折叠**：正文超过约 12 行或 600 字折叠显示「展开全文」；详情页始终全文。
- **卡片结构**：头像（自定义 `thumb`，否则首字 + 稳定色圆形）→ 显示名 → 头衔胶囊 → 徽标胶囊 → `@用户名` → 时间 → 可见性小标签（仅「登录可见 / 仅自己可见」显示）→ 右上角 ⋮；Markdown 正文；图片网格（`thumb` + 主色占位，`loading=lazy`）；标签；表情反应条；详情页 `/m/{id}` 另有全文、灯箱、评论区。
- **卡片头部两行（硬性）**：三端统一——第一行「头像 + 显示名（单行省略）+ 头衔 + 徽标（若有）」；第二行「时间」（弱色小字，链到详情，键盘可达）。右侧只放一枚 ⋮（视觉 36–40px、热区 ≥44px、`flex-shrink:0`），不与时间同行。已置顶笔记保留常显 pin 标识。360px 下无横向滚动、不重叠。
- **⋮ 菜单（硬性）**：MD3 Menu，按权限过滤：`复制链接`（复制 `app_url/m/{id}` + Toast）、`编辑`（卡片原地切内联编辑器，编辑态隐藏 ⋮）、`置顶 / 取消置顶`、`删除`（error 色，二次确认 Dialog → 收缩淡出 + FLIP）。权限：访客 / 他人仅「复制链接」；作者 4 项；owner 对他人可见笔记「复制链接」+「删除」。
  - 锚定：按 `btn.getBoundingClientRect()` 定位（下 `rect.bottom+8`，不足上翻 `rect.top−h−8`，右缘对齐，四边 ≥12px 钳制）；**禁止**按卡片 / 正文 / 鼠标坐标或写死 top、left。
  - 层级：挂 `<body>` 或顶层 portal，`position: fixed`，`z-index` ≥1000；祖先不得 `overflow` 裁剪、hover 的 `transform` 不得成为 containing block。
  - 点击：click 与 Enter/Space 都真实打开（事件委托，pjax 后仍有效）；外部点击 / Esc / 选中项关闭；可打断；reduced-motion 降级。
- **无顶栏（硬性）**：三端不渲染顶部应用栏；站点标识并入侧栏顶部 logo；身份与账户入口在侧栏底部身份区；手机主内容区左上角保留**唯一一个**菜单按钮开抽屉。
- **左侧导航侧栏（硬性）**：桌面 ≥1024px 常驻宽 288–320px；平板 600–1023px 为 Rail +「筛选」开抽屉；手机 <600px 由左上角菜单按钮开左侧抽屉（宽 `min(85vw, 320px)` + 遮罩，点遮罩 / Esc / 选中项关闭；动画 `translateX(-100%→0)` + 遮罩淡入 200–240ms，只动 transform / opacity，reduced-motion ≤90ms 或瞬时；焦点进抽屉、关闭回按钮）。
  - 内容自上而下：① logo + 站点名（无「首页 / 写笔记」导航项）；② 常驻搜索框（40–44px 撑满、左放大镜、占位「搜索笔记、标签或作者」、有值右端清除；Enter → `/?q=…`，Esc 清空失焦）；③ 月历（周一起始 + 上下月箭头；今天标记 / 有笔记圆点 / 选中高亮；点击 `/?date=`，再点取消；晚于今天的日期为不可点 `<span>` + `aria-disabled="true"`，未来月下月箭头禁用）；④ 标签 chips（「全部」+ `#标签` + 数量，按数量降序，选中 tonal / 未选中 outlined，点击 `/?tag=`）；⑤ 底部身份区（头像 + 名字，点击弹身份菜单；未登录显示登录 + 注册，仅 `registration_open=1` 显示注册）。
  - 滚动条：所有滚动区宽 4–6px、`scrollbar-width: thin`、半透明、轨道同表面色，禁止默认粗灰滚动条。
- **身份菜单**：锚在侧栏底部身份区；头部两行（头像 + 显示名 + 头衔 + 徽标 / `@用户名`），条目「账户设置」「后台」（仅 owner）「主题 / 外观」（仅 owner）「退出登录」，版本 / 备案号小字置底。**三端默认向上展开**，仅上方空间不足才下翻（统一判断，不按端写死）；宽 272px / 手机 252px，四边 ≥12px；侧栏底部身份行只显示头像 + 名字。
- **Rail**：平板 / 桌面 Rail 底部不放头像；账户入口只在侧栏底部身份区。
- **其它页面**：详情 / 用户主页提供「写笔记」回首页聚焦编辑器；手机右下角小 FAB 仅首页出现、作回到编辑器；滚动超一屏出现「回到顶部」。
- **页脚**：紧凑单行纯文字居中，上下内边距 12–16px，禁止固定 `min-height` 或卡片容器；备案号链到 `https://beian.miit.gov.cn/`（新窗口 + `noopener`）。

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

### 3.3 编辑器、Markdown 与发布

- **首页内联编辑器**：桌面 / 平板常驻展开；手机默认折叠为一行（头像 +「写点什么…」），点击原地展开、可收起，草稿保留。结构自上而下：写 / 预览分段切换 → 正文文本域（自动增高最高约 40vh；上限 10,000 字符；`#标签` 解析；标签补全弹出已有标签，键盘上下 + 回车选择）→ 格式工具栏（**不含图片按钮**）→ 操作行（左：图片按钮；右：可见性胶囊 →「发布」）。草稿按用户（编辑时按 memo id）存 localStorage。
- **底部操作行（硬性）**：整行铺满卡片全宽；左图片按钮；右「可见性」胶囊 + 「发布」成组紧贴右内边距（顺序固定，间距 8–12px）；中间留空，**不显示字数、无更多 ⋮、无丢弃草稿**（草稿自动存）；草稿保存状态在编辑器顶部标题行。发布按钮自适应 88–120px、高 40px，**禁止 `flex:1` / `width:100%` / 宽度超可见性胶囊 1.4 倍**；编辑器发布按钮属卡片内操作，不受「页面级主操作手机全宽」约束。文本域手机最小高 88–120px；卡片高度由内容决定。360 / 390 / 412px 下按钮右侧贴边、无横向滚动。
- **格式工具栏**：图标按钮；点击后文本域保持焦点；有选区则包裹 / 再点取消，无选区插入成对标记并光标置中；行级按钮作用于当前行或选中各行；支持 `Ctrl/Cmd+B`、`Ctrl/Cmd+I` 与原生撤销。
  - 布局：工具栏**不横向滚动**（无 `overflow-x: auto` / 滚动条隐藏 / scroll-snap）；桌面 / 平板保留全部按钮，空间不足时换行（`flex-wrap: wrap`）；手机 <600px 固定 7 列等宽网格（`repeat(7, minmax(0, 1fr))`）一行 7 个（加粗、斜体、标题、引用、行内代码、代码块、「更多」），其余收进「更多」2 列 9 项菜单（图标 + 文字）；手机长按工具栏按钮 420ms 显示 `.toolbar-tip`（v3.61）。
  - 弹层：「更多」面板始终在文档流内、紧贴工具栏下方就地展开（与工具栏等宽、`position: static`）；标题级别菜单桌面为 `position: fixed` 锚定工具栏的弹出层（空间不足翻到下方），手机 <600px 同样回到文档流内在工具栏下方整宽展开；定位脚本 `positionToolbarMenu` 只对 `position: fixed` 的菜单写入坐标。点「更多」/「标题」不得让工具栏位移或横向跳动（v3.61）。
  - 标题按钮：显示当前行级别（H1/H2/H3），点开直选 正文 / H1 / H2 / H3；对选区各行去 `#{1,6} ` 前缀后按级别加前缀。
  - 代码块按钮 `data-fmt="codeblock"`：有选区以选区为块内代码，无选区插入空块并把光标置入。
  - 语法：B/I/S = `**t**` / `*t*` / `~~t~~`；上 / 下标 = `^t^` / `~t~`（单个 `~`，先匹配 `~~`）；引用 `> `；行内代码 `` `t` ``；代码块 ```` ```…``` ````；链接 `[文字](https://…)`；无序 / 有序 / 任务 `- ` / `1. ` / `- [ ] `；分割线 `---`；表格 2 行 × 3 列 GFM。**无下划线 U**。
- **Markdown 支持**：标题、粗 / 斜 / 删除线、列表、引用、代码、链接、任务清单、分割线、GFM 表格、上标、下标；不支持原始 HTML、LaTeX、外链图片与 Markdown 图片语法（图片只作附件）；`goldmark` + `bluemonday` 白名单；预览与发布共用同一管线。
- **代码块（硬性）**：渲染器把每个 `<pre><code>` 包入 `.code-block`（`fit-content; max-width:100%`），结构「顶栏 `.code-block__head` + `.code-block__body > pre`」；顶栏左语言标签（围栏语言短标签 `JS`/`TS`/`GO`/`PYTHON`/`BASH`/`JSON`/`HTML`/`CSS`/`SQL`/`YAML` 等，未知语言显示大写原始标记 ≤16 字符，未写语言不显示标签）+ 右上角「复制代码」按钮（`data-copy-code`、`aria-label="复制代码"`）；复制读 `pre code` 的 `textContent`，成功切 `is-copied`（√ + 成功色）并 Toast「代码已复制」，1500ms 恢复；失败提示「复制失败，请手动选择代码复制」；行内代码不包裹；按钮不进 `PlainText`（RSS / 搜索），打印隐藏顶栏。服务端高亮 token `tok-kw/str/num/com/fn/attr/tag/ins/del`，浅深各一套 `--code-*`；覆盖 JS/TS/Go/Python/Bash/JSON/HTML/CSS/SQL/YAML/Diff 及 C 系 / Java / C# / Kotlin / Swift / Dart / PHP / Rust / Ruby / Lua / INI，未知语言仅转义；在 `internal/markdown` 内完成，无新增依赖。
- **可见性选择**：操作行右侧胶囊（公开 = 地球「公开」/ 登录可见 = 人像「登录可见」/ 仅自己可见 = 锁「仅自己可见」），点开 Menu 三项（仅标签、无副标题）；默认公开；选择后图标与标签切换；菜单按视口左右 ≥12px 钳制，宽约 212px。
- **发布**：`Ctrl/Cmd+Enter` 或「发布」（提交中禁用）；成功清空草稿、手机收起、新卡片插入顶部带入场动画 + Toast；编辑已有笔记时卡片原地切编辑器，保存或取消恢复。
- **图片添加**：按钮固定在操作行左侧；拉起 `input[type=file][accept="image/*"]`；选图 / 粘贴 / 拖拽同一管线；每条最多 4 张；按附件网格展示，不写入正文。
- **删除已添加图片（硬性）**：每张预览图右上角一枚删除按钮——图标 20–24px、底色 24–28px、热区 ≥44px，默认低调、hover / 聚焦才加深，不得高饱和实心大圆盖住图片；图标 symbol 须在 sprite 定义；点击即移除 + 120ms 缩退 + 网格重排；键盘可达；已上传时同步删变体并释放配额。
- **归属**：发布 / 编辑 / 删除（二次确认）/ 置顶自己的笔记；归属校验仅本人（owner 仅可删）；删除笔记同步删除图片变体并释放配额。

### 3.4 可见性与访问控制

| 级别 | 谁能看 | 出现在 |
|---|---|---|
| 公开（默认） | 所有人 | 时间线、用户主页、搜索、标签、永久链接、RSS |
| 登录可见 | 所有已登录用户 | 登录后同上；访客 404 |
| 仅自己可见 | 仅作者本人（**owner 也不能看他人该级别**） | 仅作者本人登录后 |

- 统一 `visibleTo(viewer)` 作用域：时间线、搜索、标签、用户主页、热力图、详情、媒体、反应、评论、RSS、导出全部复用；不可见一律 404，不返回计数、不泄露标签或热力图条数。
- 公开图存 `data/uploads/`，非公开图存 `data/private_uploads/`；改可见性时同事务迁移全部变体并更新 `storage_scope`，失败回滚。

### 3.5 表情反应

- 反应条在卡片底部：表情 + 计数，自己点过的描边高亮；「+」展开选择器（缩放弹出、逐项错峰），点选即生效、再点取消。
- 白名单固定 24 个表情，只接受白名单值；单条最多 20 种不同表情；超限提示。
- `actor_key`：登录 `u:{user_id}`；匿名用签名 HttpOnly Cookie `jotty_visitor`（随机 ID，1 年）。
- 匿名仅能对公开笔记点（且 `allow_anon_reactions=1`）；登录用户仅对可见笔记点；不可见 404；关闭匿名反应后访客仍见计数。

### 3.6 图片、媒体路由、头像与配额

- **输入**：JPEG / PNG / WebP / GIF（不支持 SVG、AVIF）；原图 ≤10MB；总像素 ≤4000 万；反代 `client_max_body_size ≥ 16m`。前端优先压缩（长边 ≤2048、WebP、目标 ≤1.5MB；GIF ≤5MB）。
- **服务端**：`image.DecodeConfig` + 解码校验真实格式 → `x/image/draw` 缩放 → `gen2brain/webp`（纯 Go，q≈80，剥离 EXIF）；产出 `thumb` 480（q≈72）、`medium` 1080（q≈78）、`full` ≤2048 并提取主色；GIF 保留动态原图（≤5MB）+ 静态 `thumb`。
- **存储**：`base_key` 随机 32 hex；`data/uploads/{base_key}/{variant}.webp` 或 `data/private_uploads/…`；路径只由数据库解析。
- **受控路由** `GET /media/{base_key}/{variant}`：按 `base_key` 查图套 `visibleTo`（不可见 404）；仅接受站内图片上下文（`Sec-Fetch-Dest: image` 且同源，旧浏览器回退同源 `Referer`），地址栏直开 / 跨站嵌入 / 无来源抓取 403；响应头 `Cross-Origin-Resource-Policy: same-origin`、`nosniff`、正确 `Content-Type` / `Content-Length`；公开 `private, max-age=31536000, immutable` + ETag/304，非公开 `private, no-store`；`http.ServeContent` 流式；限流见 §9。
- **自定义头像**：账户设置上传 / 更换 / 恢复默认；输入 ≤5MB、≤4000 万像素（GIF 仅首帧）；居中裁切正方形 → WebP `thumb` 96×96、`medium` 256×256（不留原图），存 `data/avatars/{avatar_key}/`；换头像换新 key 并删旧目录；出口 `GET /avatar/{avatar_key}/{variant}` 同源校验 / CORP / `immutable` + ETag/304，共用媒体限流；**不计入图片配额**，修改 ≤10 次/小时。未设置 / 失败回退显示名首字 + 稳定色，不裂图。全站统一生效（卡片、详情、主页、设置、后台成员、评论、AI 角色卡）。
- **配额**：普通用户默认 200MB/人（`default_user_quota_bytes = 209715200`），按该作者全部变体实际字节之和计（含待发布、不含头像）；owner 不限；owner 可改默认或按人覆盖。上传前预检 + 写入后 `BEGIN IMMEDIATE` 内复核，超额拒绝并回滚文件；删除即释放；配额用完仍可发纯文字。
- **待发布图片**：`memo_id=NULL` 计入配额，24 小时后每日 goroutine 清理并释放；保存笔记时绑定。
- **加载策略**：卡片 `thumb`；单图大卡与灯箱初始 `medium`，放大按需 `full`；GIF 列表只显静帧，灯箱点「播放动图」才加载原图；全部 `loading="lazy"` `decoding="async"` + 宽高 + 主色占位，加载完成淡入。
- **灯箱**：共享元素放大、滚轮 / 双指缩放、双击放大、拖拽平移、多图左右切换、Esc / 下滑关闭、方向键；Markdown 外链图片不渲染为图片（CSP `img-src` 仅本站），显示为文字链接。

### 3.7 用户主页与热力图

- `/u/{username}`：用户信息头部（头像、显示名、头衔、徽标、`@用户名`、可见笔记数、注册时间）→ 热力图卡片 → 该用户对当前访客可见的笔记列表（可 `?date=` 筛选）。
- 热力图：GitHub 贡献图风格，近 12 个月 = 53 周 × 7 天，周一起始；顶部标月份，左侧标「一 / 三 / 五」。
- 口径：严格走 `visibleTo`；按 `Asia/Shanghai` 自然日聚合（`date(created_at, '+8 hours')`），单条 `GROUP BY` 复用索引，SSR，不建表不缓存；已删除不计。
- 5 级色阶 `0` / `1–2` / `3–4` / `5–7` / `≥8`，从主题色板派生、明暗可区分；摘要「近一年 N 条 · 最长连续 M 天 · 当前连续 K 天」。
- 交互：悬停 / 键盘聚焦 tooltip「YYYY-MM-DD · N 条笔记」；点击有笔记日期 → `?date=…`，列表上方胶囊「正在查看 YYYY-MM-DD · 查看全部」；空日期不可点；方向键遍历 + Enter；`date` 非法或超 12 个月忽略。
- 无可见笔记仍渲染全灰网格 +「还没有发布笔记」。手机：卡片全宽，网格区横向滚动（格 ≥10px、间距 3px、边缘淡出），不压格子；不放首页。

### 3.8 搜索与标签

- **唯一搜索入口 = 导航侧栏顶部常驻搜索框**（桌面侧栏、手机 / 平板抽屉内）；顶栏与主内容区都没有搜索框 / 搜索图标 / 筛选条。
- 提交后不跳独立页：结果在首页时间线区域展示 `/?q=关键词`，可与标签、日期组合 `/?q=…&tag=…&date=…`。
- 标签 chips 在侧栏（见 3.1）；点击即筛选首页时间线（pjax，URL 可分享可刷新）；选中后手机自动关抽屉；月历、标签、搜索可叠加；点击已选 chip / 日期或「清除筛选」取消。
- **筛选状态提示**：时间线上方一行轻量提示（如「共找到 1 条结果 · 标签：山野 · 关键词：xxx」）+「清除筛选」；无结果空状态 +「清除筛选」；有筛选时编辑器仍常驻。
- `/search?q=…` 仅兼容入口 303 → `/?q=…`。
- 匹配正文、标签、作者用户名 / 显示名；严格 `visibleTo`；标签从正文 `#tag` 解析（不建表）；搜索用 `LIKE`（转义 `%` `_` `\`，`ESCAPE '\'`，`COLLATE NOCASE`），不用 FTS。
- 验收：首页一页完成搜索 + 标签 + 日期；全站只有一个搜索入口；筛选 / 分页走 pjax 且后退恢复；360px 抽屉不撑宽。

### 3.9 头衔

- 独立于角色与「站长」标识的纯装饰标签，**不改变任何权限**；与徽标库同构（徽标见 3.19）。
- **头衔库（仅 owner）**：`/admin/titles` 新建 / 编辑 / 删除；名称 1–12 码点、全站唯一不分大小写、trim + 空白折叠，禁止 `<` `>`、换行、控制字符、零宽字符；颜色 9 选 1（`auto` + `primary / secondary / tertiary / rose / amber / emerald / sky / violet`，亮暗各一套）；表单实时胶囊预览；全站上限 50；删除二次确认并同事务清理 `user_titles` 与佩戴者 `users.title_id`；「授予全体现有用户」二次确认（不改当前佩戴）。
- **授予（仅 owner）**：成员管理每行按钮开「管理头衔」对话框：勾选可用头衔 + 单选当前佩戴，同一事务保存；撤销正在佩戴的头衔自动置空。
- **佩戴**：普通用户在账户设置「我的头衔」只看到已授予项，chip 单选佩戴或「不显示头衔」，点选即保存 + Toast；无可用显示「暂未获得头衔，等待站长授予」；失效自动回退；服务端校验 `user_titles` 归属；切换 ≤20 次/小时；普通用户调写接口 403；owner 无需授予即可佩戴任意头衔。
- **显示**：纯文本 MD3 胶囊（高 20–22px、全圆角、`label-small`、容器底 + 容器前景）；顺序 **显示名 → 头衔 → 徽标 → `@用户名`**（无则不留占位）；出现于卡片 / 详情作者行、主页头部、身份菜单、账户设置预览、后台成员列表与对话框；不换行、超宽省略并保留 `title` / `aria-label`；纯文本转义；颜色只映射服务端白名单类。
- **审计与导出**：写操作记 `admin_logs`；导出 `users_public.json` 含 `current_title`、`granted_titles`；RSS 与搜索不含头衔。

### 3.10 管理后台（仅 owner，`/admin`）

- 入口仅 owner；未登录跳登录，非 owner 403。敏感操作记 `admin_logs`，POST 走 CSRF + owner 中间件。**页签顺序**：概览 → 站点 → 外观 → 存储 → 系统 → 更新 → 成员 → 头衔 → 徽标 → 内容 → 回收站 → AI 角色 → 导出 → 日志（指示条随 active 定位）。
- **页头**：两行——标题行（图标 + 标题 + 副标题）+ 右侧 `page-head__actions`（「回到首页」tonal 小按钮，桌面右对齐，手机全宽）。
- **全局 UI 硬性约束**（全站通用，逐条验收）：
  1. **按钮内容居中**：所有按钮（filled / tonal / outlined / text / 图标按钮，含弹窗、分页、chip）`inline-flex` 居中，padding 对称，高度由统一 `min-height`（40/48px）约束。
  2. **按钮内部结构**：仅「可选图标 + 单一文本节点」两个直接子元素；文本不得包 `<span>` 或加偏移，前后不得留空白 / 零宽字符；禁止子元素 `margin:auto`、`flex:1`、固定宽、`text-indent`；宽度自适应。量化：内容水平中心与按钮中心偏差 ≤1px、左右留白差 ≤2px。
  3. **无隐藏占位**：不留透明 / `width:0` / `visibility:hidden` 图标、空字形或伪元素占位；不需要就不渲染。`buttons_test.go` 守卫 `.btn` 结构。
  4. **图标 symbol 必须存在**：模板 `#i-*` 引用必须在 `partials/icons.html` 定义并由 `go test` 校验。
  5. **页面级主操作位置**：固定页面头部标题行右侧（手机 <600px 移到标题下方占满宽），全站一致；卡片 / 表单内操作才放卡片底部按钮行。标题行按钮 40px、标题区最小高 ≥56px。
  6. **后台表单操作区**：保存 / 重置 / 删除按钮不得包在整宽空卡片里；操作区为无卡片按钮行，桌面右对齐（主按钮最右，间距 8–12px），与上方 16–24px 或 1px 分隔线；桌面保存按钮不得通栏（宽度按内容或 160–240px），仅手机允许主按钮占满；可选粘性底栏只包一行按钮（`padding:12px 16px + 安全区`）+ 顶部 1px 分隔线；每个表单只提交本表单字段。
  7. **操作行与下方提示框间距 ≥16px**（三端一致）；字段 → 操作行 16–24px；提示框 `padding ≥14px`、图标与文字间距 ≥8px。验收点：系统页「修改监听地址」。
  8. **输入框 MD3 token**：背景 `surface-container-highest`（或 `surface-container`）、1px `outline` 边框、`on-surface` 文字、聚焦 `primary` 2px + 状态层、圆角取 `--md-shape-lg`（16px，v3.61 起按产品偏好更圆润，替代 M3 文本框默认 `extra-small 4`；`.text-input--sm` 仍为胶囊 `full`）、最小高 48px；禁止纯黑或默认白底；`autofill` 背景用 `box-shadow` 覆盖。
- **站点设置**：站点名称、副标题 / 简介、页脚说明、ICP 备案号、公安备案号、开放注册、允许匿名表情、允许搜索引擎收录（默认 `noindex`）、站点地址 `app_url`。
  - `app_url` 用于 RSS / 复制链接 / 分享等全部绝对链接，**不读请求 Host 兜底**；探测顺序：受信代理头（`X-Forwarded-Proto` + `X-Forwarded-Host`，仅 `trusted_proxies` 来源）→ Host + TLS；不得无提示把 IP:端口写入 `app_url`。
  - 顶部显示「当前访问地址」；`app_url` 为 IP / 内网 / `localhost` / `http://` 或与当前 Host 不一致时显示黄色提示 +「改为 `https://当前域名`」一键按钮（需点击，不自动改）；点击必须真实提交落库：按钮 disabled + loading → 写库 → 输入框更新 + 提示消失 + Toast「站点地址已更新」；失败错误 Toast 且不改原值；刷新不反弹。
- **外观设置**：默认主题模式（亮 / 暗 / 跟随系统）、默认种子色（12 预设 + 自定义 HEX）、是否允许访客手动切换。
- **存储设置**：普通用户默认配额、`media_rate_per_min`（60）、`media_rate_per_10min`（600）。
- **系统页**：查看版本、数据目录、监听地址、运行时间；**修改监听端口**（写回 `config.json` 并运行时重新监听；绑定失败回滚报错；提示反代需同步改目标）。
- **成员管理**：列表（头像、ID、用户名、显示名、角色、状态、当前头衔 / 徽标、已授予数、注册时间、需改密标记、已用 / 配额；搜索分页；手机改卡片见 3.12）；启用 / 禁用、重置密码（随机临时密码一次性展示 + 强制改密）、删除普通用户（二次确认，级联删笔记、图片、头像、反应、评论、授予与令牌）、单人配额覆盖 / 恢复默认、管理头衔、管理徽标、签发 API 令牌（`POST /admin/members/token`）。禁用 / 重置 / 删除 / 配额覆盖**禁止操作 owner 自身**；站长自身行的「管理头衔 / 管理徽标」可用。
- **头衔管理**：见 3.9；**徽标管理**：见 3.19。
- **内容管理**：笔记简版列表（按用户名 / 关键词），仅当前可见范围；可删除任意可见笔记。
- **回收站**：软删除列表，可恢复或彻底删除（彻底删除清图片文件）；保留 7 天。
- **全站导出** `/admin/export`（`jotty-export-v2`）：仅 owner、二次确认；ZIP：`manifest.json`、`notes.json`、`users_public.json`（含 `avatar_key`、当前 / 已授予头衔与徽标、状态）、`titles.json`、`badges.json`（系统徽标带 `"system": true`）、`images/`、`avatars/`；不含密码哈希、会话、令牌；含非公开内容提示；流式写系统临时文件，下载后即删；`manifest.json` 不写 `owner_badge_hidden`。
- **导入恢复**：`/admin/export` 页面内（`POST /admin/import`），见 §3.20。**完整备份**：`jotty backup`（一致性 SQLite 备份 + `config.json` + 上传文件），文件不放数据目录内。

### 3.11 外观与动态取色

- 完整 M3 color roles（primary / on-primary / primary-container / … / surface / surface-container-lowest…highest / surface-variant / outline / outline-variant / error 等）、M3 字阶、M3 shape scale、M3 elevation、状态层——全部按 §3.24 执行；暗色对比度 ≥ WCAG AA。
- 动态取色：种子色经 Material Color Utilities（`@material/material-color-utilities` 本地打包）生成亮 / 暗两套 role 变量；优先级：后台默认（站点种子色 / 明暗）> 系统 `prefers-color-scheme` > `#6750A4`；预设 ≥12 色 + 自定义 HEX +「恢复站点默认」在后台外观设置；seed / 明暗存 localStorage；首屏内联轻量脚本避免闪烁（CSP nonce / 哈希）；`<meta name="theme-color">` 随主色更新。
- **取色入口**：访客侧无手动换色入口（顶栏已移除）；配置统一在后台「外观」；身份菜单「主题 / 外观」仅 owner 见并跳后台外观页；**禁止任何点了没反应的死按钮**。
- 能力边界（README 说明）：网页无法读取手机壁纸 / 系统 Material You 调色板，只跟随系统明暗。
- 图标用本地内联 SVG sprite / Material Symbols 本地化，无外网字体 / 图标 / CDN 请求。

### 3.12 多端布局

| 断点 | 布局要点 |
|---|---|
| 手机 < 600px | 单列全宽；无顶栏；左上角唯一菜单按钮开抽屉（logo、搜索、月历、标签 chips、底部身份区都在抽屉内）；未登录抽屉底部显示登录 / 注册；编辑器折叠原地展开；手机工具栏固定 7 格一行（不横向滚动）+「更多」面板在工具栏下方就地展开；图片网格 2 列；触控目标 ≥48px；小 FAB 仅作回到编辑器；适配安全区；热力图横向滚动；页脚紧凑单行 |
| 平板 600–1023px | 无顶栏；左侧 Navigation Rail（首页 / 发布 +「筛选」开 288–320px 抽屉）+ 内容区 ≈720px；编辑器常驻展开；身份入口只在抽屉底部；工具栏全按钮、不横向滚动（空间不足换行） |
| 桌面 ≥ 1024px | 无顶栏；左侧常驻侧栏 288–320px + 内容区 ≈760–800px；编辑器常驻顶部；无 FAB；快捷键 `N` 聚焦编辑器、`/` 聚焦搜索、`Ctrl/Cmd+B`、`Ctrl/Cmd+I`、`Ctrl/Cmd+Enter` 发布、`Esc` 关浮层、灯箱方向键；回到顶部按钮 |

- 通用：系统字号缩放不破版、无横向溢出；头衔胶囊最先省略；三端页脚一致。
- **手机防溢出（硬性验收）**：`<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">`；`html, body` 宽 100%；**任何页面禁止文档级横向滚动**（`scrollWidth > innerWidth` 即不合格）；禁止 `zoom` / `transform: scale()` / 固定 `width:760px` 硬塞桌面布局。
  - 外壳与后台在 `<600px` 单列满宽（左右 padding 12–16px）；flex / grid 子项 `min-width:0`；图片 / 卡片 / 表单 / 按钮组 `max-width:100%`；长文本 `overflow-wrap:anywhere`。
  - **宽表改卡片**：成员管理、内容管理、日志等 `<600px` 不渲染多列并排表格，改为每条一张卡（「标签 + 值」分行）；必须保留的表格（Markdown 正文、桌面数据表）包在 `overflow-x:auto` 容器内。
  - **后台成员卡（手机）**：行 1 头像 + 显示名 + 头衔 + 徽标 + 角色 / 状态徽章；行 2 `@用户名` · `#ID` · 注册时间；行 3 配额进度条 + 已授予头衔数；行 4 操作图标按钮可换行、热区 ≥44px、删除 error 色。
  - **后台标签导航（手机）**：单行横向滚动 chip 条（热区 ≥44px、隐藏滚动条、当前项高亮），不缩成小图标、不挤成多行方块。
  - **弹窗（手机）**：`width: min(100vw - 24px, 420px)`、`max-height: calc(100dvh - 48px)`、`box-sizing:border-box`，内容区 `overflow-y:auto`，遮罩 `fixed; inset:0`；底部按钮区固定、≥44px 高；禁止半屏宽小弹窗或内容截断。
  - **「管理头衔」弹窗手机重排**：每项两行——① 勾选框 + 头衔胶囊 +（当前佩戴时）「当前佩戴」徽章；② 颜色圆点 + 中文颜色名（自动 / 主题色 / 次主题 / 第三主题 / 玫红 / 琥珀 / 翠绿 / 天蓝 / 紫罗兰）+ 右侧单选「设为当前佩戴」；整项最小高 48px；保存 / 取消底部固定、窄屏占满。
  - **FAB**：仅首页时间线出现；底部预留 `env(safe-area-inset-bottom)`。
  - **验收矩阵**：360×640、390×844、412×915 三档逐一检查全部前台页 + 后台页 + 弹窗：无横向滚动、无半屏空白、无重叠挤压、热区达标、弹窗不超视口且能滚到底。

### 3.13 视觉与动效（核心验收项）

- **动效参数一律取 M3 motion tokens**（§3.24）：M3 Expressive 组件动效为 spring（spatial / effects × fast / default / slow）；转场用 M3 easing / duration tokens（emphasized 组、standard 组；short 50–200 / medium 250–400 / long 450–600 / extra-long 700–1000ms）；**禁止自造曲线**（如 MD2 的 `0.4,0,0.2,1`、无 spec 依据的弹跳曲线）。
- **约束**：可被操作打断、不阻塞点击；只动 `transform` / `opacity` / `filter`（FLIP 测距）；`prefers-reduced-motion: reduce` 取消位移 / 缩放 / 共享元素 / 视差，仅保留极短淡入或直接切换；动效细节遵循 `jotty-motion` 技能（与本条冲突以 §3.24 的 M3 token 为准）。
- **清单（逐项验收）**：
  1. 首屏列表编排（fade + `translateY(14px)` + `scale 0.98→1`，40ms 阶梯最多 8 项）；骨架 shimmer → 内容 crossfade；无限滚动新卡片 ≤6 项编排。
  2. 跨页 MPA View Transitions 渐进增强：缩略图 ↔ 详情大图、卡片 ↔ 详情共享元素；不支持则普通跳转。
  3. 侧栏随滚动固定、内容区大标题可收起与表面层级加深（scroll-driven + JS 回退）；身份菜单从侧栏底部向上展开。
  4. 首页内联编辑器：手机折叠条原地展开（高度平滑、工具栏 / 操作栏淡入上移、自动聚焦），收起反向；发布后清空收起、新卡片顶部入场；编辑切换交叉过渡；FAB 缩放淡入。
  5. 编辑器与工具栏：分段指示条滑动 + 交叉淡入；按钮状态层 / 涟漪 / 轻缩放；可见性菜单缩放展开；上传占位 / 进度环 / 删除收缩；抽屉滑入 + 遮罩淡入；头像更换后全站交叉淡入；标签建议逐项弹入；发布按钮加载 → 成功勾形。
  6. 卡片：悬停抬升 + 阴影；按下水波；展开全文平滑；⋮ 菜单缩放淡入（默认向下、不足上翻）、菜单项 20ms 错峰；复制链接 Toast、置顶切换 + FLIP、编辑时 ⋮ 淡出、删除后收缩淡出 + FLIP 补位。
  7. 表情反应：选择器缩放弹出、逐项错峰；选中弹跳、计数滚动；取消反向。
  8. 灯箱：共享元素放大、遮罩淡入模糊、medium→full 淡入不闪、手势缩放平移跟手、下滑关闭、边界回弹、关闭回缩略图。
  9. 主题与取色：后台换色用 View Transitions 圆形揭示或交叉淡入；`theme-color` 与占位色同步。
  10. 导航与浮层：Rail 指示胶囊滑动；身份菜单向上缩放淡入（空间不足下翻）；站内切换按 §3.17 克制版淡化；Dialog / Menu 按 M3 展开；Switch 滑块；Snackbar 滑入；回到顶部淡入。
  11. 状态反馈：MD3 状态层与水波；表单校验错误淡入 + 轻抖；进度与成功 / 失败反馈；标签与热力图日期筛选 FLIP。
  12. 热力图：进入视口按周列 8ms 阶梯淡入 + 0.92→1 缩放（仅一次）；悬停放大 + tooltip；选中描边 + 涟漪；换色随变量过渡。
  13. 头衔 / 徽标：切换佩戴时新胶囊弹性缩放、旧预览淡出；「管理头衔」对话框缩放淡入、行 20ms 错峰、保存后列表胶囊交叉淡入。
  14. 无动画场景：RSS / 打印不加载动画脚本；打印样式展开全文并隐藏 FAB / 浮层。
- **技术**：CSS 变量 + Transitions / Animations + WAAPI + 自写 FLIP + View Transitions；不引重型动画库与外部 CDN；`will-change` 仅动画期间添加；中端手机 60fps。

### 3.14 RSS 与导出

- `GET /feed.xml`：Atom 1.0，`Content-Type: application/atom+xml; charset=utf-8`；最新 20 条**公开**笔记；纯文字 HTML（不内嵌图片，图片以「〔图片〕」占位）；作者显示名 / 用户名、`updated`、链接 `/m/{id}`；`?tag=` 可选；`Cache-Control: public, max-age=300`；全量 XML 转义。ZIP 导出见 3.10。

### 3.15 一键安装与管理脚本（核心交付）

- **`install.sh`**：`curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash`（或下载后 `sudo bash install.sh`）；脚本自装为 `/usr/local/bin/jotty`；子命令 `jotty install|update|uninstall|status|info|start|stop|restart|port|backup|restore|firewall|about`。
- **交互菜单**：任意目录输入 `jotty` 打开（清屏重绘、输入序号、回车返回）：基础功能（1 安装 / 2 更新 / 3 卸载）、服务管理（4 状态 / 5 查看或重置登录信息 / 6 启动 / 7 停止 / 8 重启）、配置管理（9 备份 / 10 恢复 / 11 修改端口 / 12 放行防火墙端口）、高级（13 更新管理脚本 / 14 安装修复 systemd / 15 关于）、0 退出。未安装只显示安装与关于 / 退出。
- **安装流程（自动，不交互提问）**：检查 root / systemd / Linux / 架构 → 已安装则进菜单 → 下载最新 Release 二进制与 `SHA256SUMS` 并校验 → 建系统用户 `jotty`（nologin）与 `/opt/jotty`、`/opt/jotty/data`（0700）、`/opt/jotty/backups` → 随机生成端口（20000–29999 未占用）、用户名（`jotty_` + 4 位）、密码（16 位无歧义字符）、站点地址 `http://<公网 IP>:<端口>` → `jotty init` → 写 `/etc/systemd/system/jotty.service`（`User=jotty`、`ExecStart=/opt/jotty/jotty serve --data-dir /opt/jotty/data`、`Restart=always`、开机自启）→ `systemctl enable --now jotty` → 本机探测 `/__health` 含 `jotty-health-ok` → ufw / firewalld 启用时放行端口 → 写 `/opt/jotty/install-info.txt`（0600：地址 / 用户名 / 密码 / 端口 / 时间）→ 打印地址、用户名、密码并提示安全组放行。
- **更新**：下载最新 Release + 校验 → 自动备份 `data/` → 停服务 → 旧二进制留 `.bak` → 替换 → 启动 → 健康检查；失败自动回滚；数据不动；无迁移历史（结构不符删 `data/app.db` 重建）；`/opt/jotty` 设为 `root:${RUN_GROUP} 0775`。
- **卸载**：醒目警告将删除 `/opt/jotty` 全部内容、systemd 服务与 `/usr/local/bin/jotty`；**必须手动输入 `delete`（完全匹配）**才执行，其他输入或回车取消；执行后停用删除服务、删目录与命令、`daemon-reload`，可选关闭曾放行端口。
- **菜单其他项**：状态（服务、端口、数据目录、磁盘、版本）；查看 / 重置登录信息（读 `install-info.txt`，重置调 `jotty passwd` 并更新文件）；启停重启走 `systemctl`；备份 / 恢复调 `jotty backup` / `jotty restore`；修改端口改写 `config.json` 并重启（校验合法且未占用）；放行防火墙端口；更新管理脚本（重拉 `install.sh` 覆盖）；关于。
- **二进制子命令**：`serve [--data-dir] [--listen]`；`init …`；`passwd --data-dir --username --password`（重置并吊销该用户全部会话）；`backup --data-dir --out <zip>`（SQLite 在线备份 + 打包 `uploads/ private_uploads/ avatars/ config.json`）；`restore --data-dir --from <zip>`；`version`。
- 无脚本手动方式仍可用：上传二进制到 `/opt/jotty/jotty` 运行，走网页安装向导；面板反代到监听端口并申请 HTTPS。

### 3.16 后续候选

邀请码注册、TOTP、编辑历史、用户简介、随机漫游 / 那年今日（未排期）。候选不实现，除非用户指定。

### 3.17 无刷新站内导航（pjax，核心体验）

- **原则**：应用外壳（侧栏 / 后台页签、主题、已加载样式与脚本）只加载一次；站内跳转只替换主内容区并同步地址与状态，不整页白屏或整页重载；SSR 多页 + 渐进增强，不引入 SPA 框架。
- **覆盖**：所有同源站内 GET——首页时间线 / 分页 / 标签 / 搜索 / 日期筛选、详情、用户主页与热力图日期、账户设置、后台全部页签与筛选 / 分页；**后台页签切换必须无整页刷新**。
- **整页跳转**：退出登录、登录 / 注册、安装向导提交与完成、`/admin/export` 下载、`/feed.xml`、媒体 / 头像 URL、跨域外链、文件上传表单（导入 / 头像上传）、系统监听端口表单，以及未标 `data-pjax-form` 的非 GET 表单。
- **实现**：容器 `data-pjax`（前台 `#app-main`，后台 `#admin-main`）；拦截同源 `<a>`（忽略修饰键 / 中键、`download`、`target` 非 `_self`、`rel=external`、`#` / `javascript:`）；`fetch` 同 URL（带 Cookie、`Accept: text/html`、`X-Requested-With: pjax`），`DOMParser` 解析后只替换容器，同步 `<title>`、选中态与共享区域，`history.pushState`；`popstate` 前进 / 后退并恢复滚动；失败（网络 / 非 2xx / 解析失败 / 非预期页面 / 超时 8s）`location.assign`；连续点击用 `AbortController` 取消旧请求；后台响应不缓存。
- **加载反馈**：请求超过 **250ms** 才在主内容区顶部显示 2px MD3 线性进度条淡入，完成淡出；不阻塞点击。
- **过渡动画（硬性）**：
  - **默认克制版**：只做轻量交叉淡化——旧内容淡出 60ms → 新内容淡入 140ms，总 ≤200ms，**无位移、无缩放**；方向滑动与上移仅保留为可选模式（`data-nav-transition="axis"`，默认 `fade`）。`prefers-reduced-motion` 瞬时替换。
  - 可选 `axis`（显式启用）：后台页签 Shared Axis X（M3 转场，右移 +32px / 左移 −16px，总 300ms）；前台 Fade Through（淡出 90ms → 淡入 + `translateY(8px→0)` 210ms）。
  - **打断与性能**：过渡中再点新链接立即取消旧过渡，不排队不滞留；动画期间不触发滚动跳动；过渡期间主内容区不加 `will-change`、滤镜、阴影或 `mix-blend-mode`；卡片↔详情、缩略图↔灯箱共享元素在整页与 pjax 两条路径都有效。
  - **禁止空白帧**：任何一帧主内容区不得完全空白；新内容先就位并与旧内容叠放交叉过渡，**禁止「先清空 → 再渲染 → 再淡入」**；慢请求保留旧内容 + 进度条；reduced-motion 同样不得空白帧。
  - **禁止串壳**：前台只换 `#app-main`、后台只换 `#admin-main`；响应 `body[data-shell]` 与当前不一致时整页跳转；不得把含侧栏 / 页签 / 页脚的整段塞进主内容区；替换后不得同时存在两套外壳。
  - **最小重绘（DOM morph）**：按结构 / `id` / `data-key` 对齐做节点级 morph，只更新真正变化的节点；页头、页签栏、筛选 / 搜索栏、卡片外框与表头、未变数据行、空状态容器保留原节点，不重绘、不重复入场、不丢内部状态（输入值、滚动、展开态、焦点、进行中的动画）；禁止整块淡出再淡入；差异过大无法对齐时才整块替换（同样不得空白帧）。
  - **动画只作用于变化区块**：进入 / 退出动画只加在本次新增或移除的区块；整块交叉过渡只在内容几乎完全不同（如换后台页签）时使用。
- **表单无刷新保存**：账户设置（显示名 / 用户名 / 密码 / 创建与吊销 API 令牌）与后台操作（头衔、徽标、成员配额 / 重置密码 / 启禁用 / 删除、笔记删除、回收站恢复与彻底删除、AI 角色保存等）标 `data-pjax-form`，普通 POST（CSRF 不变）走 pjax 表单模式：提交中按钮 busy（`data-jotty-submitting` / `is-busy` / `aria-busy` / `disabled`）；成功 303 回当前页带 `ok`，失败 400/422 渲染带字段错误与旧值的页面；替换后按 `name` 回写控件（密码框清空、复选 / 单选 / 下拉同步、清理临时 hidden）；成功 `form-alert--success` 派发 Toast，失败保留输入并以错误 Toast 提示第一条字段错误；同页保存保持滚动；壳层身份区、身份菜单、站点名、页脚说明、主题即时同步。**错误 Flash**：`PageBase.FlashKind` 区分 `success` / `error`，错误码渲染红色 `form-alert--error`（`role="alert"`），其余 `form-alert--success`（`role="status"`）。**仍整页提交**：登录 / 注册 / 登出、安装向导、导出下载、导入（multipart）、系统监听端口、头像上传与重置。
- **状态与可访问性**：主题 / 种子色不重载不闪回；替换后焦点移到主内容 `h1`（`tabindex="-1"`）或 `main`，`aria-live="polite"` 播报标题；关闭已打开浮层；push 滚顶、pop 恢复历史滚动；Toast / Flash 正常；校验错误原页回显并保留输入。
- **性能与预算**：不引第三方 pjax 库，自写脚本 gzip **≤8192 B**（`TestPjaxGzipBudget`）；桌面可 hover / focus 100ms 预取（仅无副作用页面，内存缓存 ≤30s，不预取导出 / 退出 / 媒体）。
- **验收**：后台连续切换所有页签无整页刷新（`window.__appBootId` 不变）、URL / 选中态 / 内容同步；首页→详情→主页→返回、筛选、搜索、分页、前进 / 后退、刷新、深链正确；页签切换时头部与页签栏不闪不重排；表单校验保留输入、成功 Toast 且停留当前页签；断网或 500 回退整页；禁 JS 全链路可用；无白屏闪烁。

### 3.18 个人 API v1 与令牌作用域

- **令牌与作用域**：`api_tokens.scopes` 显式保存（逗号分隔，规范顺序 `memos:read`、`memos:write`、`tags:read`）；上限对所有账号都是该基础集合，管理 / 设置 / 成员 / 导出类永不进作用域；未知或超限拒绝（`token_scope_invalid`）。每账号最多 10 个有效令牌；只存 SHA-256 哈希与短前缀；明文只显示一次；随时吊销。
- **签发**：账户设置勾选作用域创建；后台成员管理「为成员签发 API 令牌」（`POST /admin/members/token`，仅 owner + CSRF），明文只在提交后的成员页显示一次，审计 `member.token`。
- **鉴权**：`/api/v1/*` 只认 `Authorization: Bearer jotty_pat_…`（不读 Cookie 会话、不走 Cookie CSRF）；账号禁用 / 令牌吊销 → 401；缺作用域 → 403 `insufficient_scope`；未知 `/api/v1/*` → JSON 404；限流 60 次/小时/令牌（429 + `Retry-After`）。401 `message` 区分三种：缺头 →「缺少 Authorization: Bearer 令牌」；非 `Bearer ` 前缀 →「Authorization 头格式应为 Bearer <令牌>」；Bearer 为空 / 无效 / 吊销 / 禁用 →「令牌无效或已吊销」；均带 `WWW-Authenticate: Bearer realm="jotty"`。
- **端点**：`GET /api/v1/me`；`GET /api/v1/memos`（`q` / `tag` / `visibility` / `from` / `to` / `mine` / `limit` 1–100 / `cursor`；`tag` 空 / 仅 `#` / 超 30 字符 → 400 `invalid_tag`；`mine` 仅 `1`/`true`/`0`/`false`/空，其余 400 `invalid_mine`）；`GET /api/v1/memos/{id}`；`POST /api/v1/memos`（默认 `public`）；`PATCH /api/v1/memos/{id}`（局部更新 content / visibility / tags，公开↔受限同步迁移图片目录）；`DELETE /api/v1/memos/{id}`（软删进回收站）；`POST /api/v1/memos/{id}/restore`；`DELETE /api/v1/memos/{id}/purge`（清图片）；`POST /api/v1/memos/{id}/pin`（`{"pinned":bool}` 或省略切换）；`PUT /api/v1/memos/{id}/reactions`（白名单表情，以账号身份切换）；`GET /api/v1/tags`。
- **权限与安全**：全部走 `visibleTo` 与归属校验——只能看自己的全部 + 他人公开 / 登录可见，他人「仅自己可见」一律 404；写操作只允许自己的笔记，对他人（哪怕公开）一律 404；API 写操作记审计（`api.memo.create/update/delete/restore/purge/pin`，含令牌前缀与 ID）；JSON 错误统一 `{"ok":false,"error":"…","message":"…"}`；请求体 ≤128 KB。
- **文档与测试**：`docs/API.md` 记录全部端点、作用域、错误码、限流与工具声明；`api_v1_test.go` 覆盖越权、成员签发、跨用户 404、分页筛选、图片迁移、回收站、限流与禁用账号。

### 3.19 自定义徽标、系统徽标与头衔图标

- **徽标与头衔同构**：`/admin/badges`（仅 owner + CSRF）：名称（1–12 字符、不分大小写唯一、上限 50）、颜色（同头衔 9 色）、可选内置图标；可授予 / 撤销、支持「授予全体」（只加授予、不改佩戴）。表：`badges`、`user_badges`、`users.badge_id`、`titles.icon`；删除徽标同事务清理授予与佩戴。
- **佩戴规则**：头衔与徽标各最多佩戴 1 枚；用户可从已授予中佩戴或摘下；未授予不可通过任何请求佩戴（403）；站长可从全库任意佩戴。`POST /settings/badge` 限流 20 次/小时/用户；失效徽标自动回退；佩戴变更写 `badge.wear` 审计。站长佩戴自定义徽标或「不显示」时不再显示「站长」。
- **系统徽标「站长」**：并入徽标库，`badges.system = 1`；`CreateOwnerTx` 自动创建、授予并默认佩戴。计入 50 上限，**仅站长持有与佩戴**：不可删除、不可改名（只能改颜色与图标）、不可「授予全体」；`SaveUserBadges` 对站长强制保留系统徽标授予，对非站长授予 / 佩戴返回 `ErrBadgeSystem`（HTTP `badge_system`，提示「系统徽标「站长」仅站长可佩戴，不可改名、删除或授予他人（可调整颜色与图标）」），`SetUserWornBadge` 同样拒绝；全站统一 `badge_chip` / `title_chip`（无 `owner-badge` 独立标记、无 `owner_badge_hidden`）；后台徽标管理系统徽标卡片显示「系统内置 · 不可删除 / 改名 / 授予他人」，无「授予全体 / 删除」，编辑框名称只读；成员管理「管理徽标」仅站长自身行显示系统徽标并锁定授予；演示模式 owner 同样附系统徽标视图。
- **图标**：从内置白名单选择（sprite `<symbol id="i-…">`，不提供上传、不引外部 CDN）；非白名单拒绝；**未选图标时模板不输出任何 icon 节点**；可选图标 59 个（+「无图标」共 60 项，头衔与徽标共用；sprite 共 107 个 symbol）。
- **展示位**：卡片、详情、主页、账户设置、身份菜单、后台成员、评论区统一复用 `title_chip` / `badge_chip`；不破坏单行 / 两行布局；动效只动 transform / opacity、可中断，reduced-motion 关闭弹跳。
- **边界**：不新增角色或 `kind` 列、不参与权限；RSS 与搜索不索引徽标名；全站导出含徽标库、授予与佩戴；系统徽标不授予他人。
- **验收**：`badges_test.go`（CRUD / 重名 / 上限 / 授予 / 撤销 / 佩戴 / 摘下 / 越权 / owner 任意佩戴 / 删除清理 / 图标白名单 / 无 icon 节点 / 审计 / 静态守卫）、`badges_system_test.go`、`db/schema_test.go`。

### 3.20 导出 ZIP 导入恢复

- **入口**：`/admin/export` 页面「导入恢复」卡片（`POST /admin/import`，multipart `file`）：仅 owner + CSRF + 二次确认；结果摘要只在导入后首次渲染显示一次；审计 `export.import`。
- **格式 v2**：`manifest.format = "jotty-export-v2"`；含 `users_public[].avatar_key`、`titles.json`、`badges.json`；manifest 计数含 titles / badges。只接受 v2，v1 旧包整体拒绝（`import_invalid`）。
- **恢复范围**：笔记（内容、可见性、置顶、标签、创建 / 更新时间、作者按用户名映射）、图片（全部变体与 `memo_images`，按可见性落 `uploads/` 或 `private_uploads/`，字节按实际文件重算）、头像、头衔 / 徽标库及授予与佩戴、表情反应计数（合成 `import:<memo>:<emoji>:<n>`）。**不恢复**：密码哈希、会话、API 令牌、站点 / 外观 / 存储设置与 `config.json`。
- **合并与幂等**：已有账号按用户名（不分大小写）匹配，保留原密码 / 角色 / 状态 / 显示名；授予取并集，仅当前未佩戴时恢复佩戴、仅当前无头像时恢复头像；缺失账号新建为普通成员（绝不新建第二个 owner，包中 owner 用户名不同也按普通成员），`must_change_password=1` + 一次性随机哈希，需站长重置密码，新建成员在摘要列出。同名头衔 / 徽标复用已有条目（超 50 跳过并警告）；图片按 `base_key` 去重；同作者 + 创建时间 + 内容完全相同的笔记跳过，重复导入不产生重复数据。
- **校验与安全**：ZIP 条目白名单（`manifest.json` / `notes.json` / `users_public.json` / `titles.json` / `badges.json` / `images/<32hex>/<variant>` / `avatars/<32hex>/<thumb|medium>`），拒绝绝对路径、`..`、反斜杠、盘符、重复条目与未知格式；上限：上传 512 MB、解压读取 2 GB、20000 条目、JSON 64 MB、图片变体 64 MB、头像 8 MB；仅接受 `image/webp|png|jpeg|gif` 与完整变体集合，每条最多 4 图；用户名 / 显示名 / 头衔名 / 颜色 / 图标 / 标签 / 可见性 / 正文复用现有白名单校验；表情仅 24 白名单且单表情最多 2000 条。全部库写入单事务，失败回滚并清理本次复制的媒体目录；任何校验失败不改站点数据。
- **系统徽标随包**：导出时带 `"system": true`；导入时 `system: true` 或名为「站长」的条目映射到本地系统徽标（不占上限、不建第二个）；普通成员的系统徽标授予 / 佩戴剥离，仅当前 owner 持有；站长包中显式佩戴自定义徽标则恢复该徽标，否则保持默认系统徽标。
- **站长可摘下自身徽标 / 头衔**：成员管理站长行与账户设置均可摘下（授予保留）；徽标库为空时设置页提示先到后台创建。
- **验收**：`export_import_test.go` 覆盖站长摘徽标 / 头衔、v2 导出 → 新站完整恢复（旧密码不可登录）、二次导入幂等、v1 拒绝、非法 ZIP / 路径穿越 / 格式错误无副作用、跳过摘要、权限与 CSRF、静态模板守卫；`badges_system_test.go` 覆盖系统徽标往返与伪造包剥离。

### 3.21 评论区

- **入口与权限**：只在详情页 `/m/{id}` 正文下方（`section.comments#comments`）；卡片 / 详情 ⋮ 菜单有「查看评论」（`<a href="{DetailURL}#comments">`，pjax 处理同页锚点与跨页）。**只限登录账号可评**（站长、注册成员、AI 角色绑定账号）；访客只见「登录后即可评论」提示条 + 登录按钮（`/login?next=/m/{id}`）；未登录 POST 303 到登录页。评论 1–500 字符（rune 计，去首尾空白），空 / 超长 400 并回填草稿与错误；每用户限流 30 条/小时（`comment:u:{id}`，429 + `Retry-After`）；表单走全局 CSRF。
- **层级**：最多 1 层回复。顶层 `parent_id NULL`；回复必须挂在本笔记的顶层评论上，回复「回复」或跨笔记父评论 400（`ErrBadParent`）；回复楼层的「回复」表单 `parent_id` 取 `ThreadID`（所在顶层评论），不会形成第二层；删除顶层评论回复级联删除。
- **显示**：头像 / 显示名 / 头衔 / 徽标复用身份组件；相对时间 + 悬停绝对时间；正文纯文本转义（不渲染 Markdown，`white-space: pre-wrap`）；AI 评论带 `ai-tag`「AI」（`data-ai="1"`）；**纯文本，无表情包**。
- **视觉（硬性，v3.54 圆角卡片 + 论坛楼层）**：评论区是详情页正文下方的一张 surface 卡片（与笔记卡片同底色 / 1px 边框 / `--md-shape-lg` 16px 圆角 / elevation 1），不再是透明裸列表；楼层之间用 1px hairline 分隔（`.comment` 顶部边框）。楼层行 = 圆形头像（桌面 34px、手机 32px，`--md-shape-full`）+ 内容列（meta / 引用 / 正文 / 操作区）。顺序由 `DetailPage.FlatComments` 给出（「顶层 + 其回复」连续排列），全帖连续编号 `Floor`，楼层号 `#N`（`label-medium`、`outline` 色）右对齐；回复楼层显示引用行「回复 @<父作者显示名>」（左侧 3px 主线 + 轻背景 + `body-small`），顶层不显示。评论输入框与回复输入框共用风格：`--md-shape-lg`（16px，v3.61）圆角、浅容器底、聚焦主色描边 + 淡主色环；主发表按钮内容宽度右对齐（手机不再通栏）。操作区在楼层左下方：「回复」「删除」为全圆角 pill 文字按钮（`label-medium`、字重 500，高 ≥32px、手机 ≥34px，左侧与正文对齐，悬停 8% 状态层；回复主色、删除 `on-surface-variant` 悬停转 `error`），两按钮同行且顺序「回复 → 删除」。「回复」是 `button[data-reply-toggle]`（`aria-expanded` / `aria-controls`），点击在操作行下方展开**整宽**回复表单（不是 `<details>`）：`--md-shape-lg` 圆角容器 + 轻容器底 + 内嵌 `surface` 底 textarea + 右下内容宽度 `btn--filled` 「发送回复」，打开时自动聚焦 textarea，同一时刻只展开一个，再次点击收起；切换逻辑在 `app-notes.js` 用文档级事件委托（pjax 换页后仍生效），表单默认 `hidden` 且 `[hidden] { display: none; }` 兜底。访客态不输出操作区（模板 `{{if or $.CanComment .CanDelete}}`）。AI 评论头像保留主色细环与 `ai-tag`。手机 360 / 390 / 412px 无横向滚动；`prefers-reduced-motion` 取消按钮过渡。`comments_floor_test.go` 守卫旧卡片语言与旧操作行不回流。
- **删除**：`POST /memo/{id}/comments/{cid}/delete`；站长可删任意，成员仅删自己的；303 回 `/m/{id}#comments`，`Accept: application/json` 返回 JSON（`ok/message`）；站长删他人评论写 `admin_log` `comment.delete`。
- **实现约束**：`detail.html` 以 `FlatComments` 为唯一渲染数据源（嵌套 `Comments` / `Replies` 仅内部组装与统计），`CommentView` 含 `Floor` / `ReplyTo` / `ThreadID`。

### 3.22 AI 角色

- **定位**：每个角色绑定一个普通账号（1:1，`ai_personas.user_id UNIQUE`），可发公开笔记、在公开笔记下评论、回复真人评论；所有角色共用后台一套 OpenAI 兼容模型配置（base URL / API Key / model）。
- **后台 `/admin/ai`（仅 owner）**：① 模型：总开关 `ai_enabled`、`ai_api_base`（默认 `https://api.deepseek.com`，校验 http(s) URL，≤200 字符）、`ai_api_key`（密码框，**只写不读**，只显示「已设置 / 未设置」，留空保持，`ai_api_key_clear=1` 清除）、`ai_model`（≤80 字符）；② 节奏与预算：`ai_daily_calls`（1–1000，默认 20，**含失败**）、`ai_interval_min` / `ai_interval_max`（5–1440，默认 30 / 180，随机轮班区间，每轮最多 1 次调用）、`ai_post_gap_min` / `ai_post_gap_max`（0–10080，默认 240 / 720 分钟，自动发帖随机间隔，0 = 不限制）、`ai_reply_cooldown`（0–1440，默认 2 分钟）；③ 角色列表：显示名 / @用户名 / 启停 / 今日主动与回复计数；折叠表单编辑提示词（1–2000 字符）、温度（0–1.5，存百分数 0–150）、`max_tokens`（64–2000）、每日主动上限（0–100）、每日回复上限（0–100）、启用；每角色「发言一次」「解除绑定」；④ 新建角色：用户名 + 显示名 + 参数 + 提示词，后端建普通账号（随机 24 位密码，不展示）+ 角色行，用户名占用 400；⑤ 话题卡池：添加（1–100 字符）/ 删除；⑥ 最近调用记录 20 条（时间 / 角色 / 动作·由头 / 成功或失败原因（含模型原始返回片段）/ tokens / 笔记链接）；⑦ 页头「立即运行一轮」。
- **创建与解绑**：解绑只删 `ai_personas` 行（`ai_runs` 级联），账号及其笔记 / 评论保留；无转移绑定入口；角色可在成员页像普通成员一样授予头衔 / 徽标。
- **调度模型**：`App.Start` 启动分钟级 ticker：首次 tick 只在 `[ai_interval_min, ai_interval_max]` 内随机取下次轮班时间，未到点不调用；到点执行 `runAIRound(ctx, "auto", 0)`（超时 90s），结束后再随机取下一次；关闭 `ai_enabled` 清空待执行时间，重新开启后重新随机。`aiMu.TryLock` 串行化，并发返回 `busy`；先校验总开关与配置，再查当日总调用 `CountAIRunsSince(dayStart)`（站点时区零点），达 `ai_daily_calls` 返回 `budget`。优先级：① 消费 `ai_triggers` pending（最多看 20 条）——对每个启用角色检查回复冷却（`LastPersonaReplyAt`）与当日回复数（`CountPersonaRunsSince(action=reply)`）：达 `reply_limit` 置 `expired` 并继续下一个，冷却中跳过，否则以真人评论（顶层或回复）为由头生成**回复**（挂到该评论所在顶层线程；真人评的是回复则 `parent_id` 取其父评论 id；≤500 rune），成功置 `done`、失败置 `expired`；② 无 trigger 时「自由行动」：`mode=auto/free` 在已启用且今日主动数（`post/comment`，排除 `cue_kind=manual`）< `daily_limit` 的角色中随机挑一个；**发帖降频（站点级随机间隔）**：每次自动发帖成功后把下次允许自动发帖时间写入设置 `ai_next_post_at`（`now + rand(ai_post_gap_min, ai_post_gap_max)`，跨重启保留；手动「发言一次」不写入也不受限）；当前时间早于该值即为发帖冷却：约 75% 概率（或冷却中强制）去站内随机公开笔记（排除自己的）下发顶层评论（`cue_kind=memo`），否则发公开笔记；冷却中若无公开笔记可评则返回 `cooldown` 跳过，绝不强行发帖；发笔记由头约 60% 话题卡 > 约 22% 站内公开笔记 > 其余自由 / 时间。`mode=speak` 强制指定角色发笔记（`cue_kind=manual`，不计每日主动上限，绕过冷却）。超过 24 小时的 pending trigger 置 `expired`。
- **AI 评论不触发 AI**：仅 `is_ai=false` 的真人评论插入时写 `ai_triggers`：触发笔记作者的启用角色（若作者是 AI），以及回复 AI 角色顶层评论时触发该 AI；AI 评论（含调度器与角色账号经表单发布）不产生 trigger；自由行动可去其他角色或真人公开笔记下发顶层评论。
- **模型调用与兼容**：`internal/ai.Client`——`POST {baseURL}/chat/completions`（base 归一化：去末尾 `/` 与误贴的 `/chat/completions`，无路径自动补 `/v1`，保留查询串），60s 超时，`stream=false`，`Authorization: Bearer <key>`，`User-Agent: jotty`，`temperature = 百分数/100`，`max_tokens`；`content` 兼容字符串、`null` 与 `[{type,text}]` 分片数组；`content` 为空时回退 `reasoning_content`；网络错误 / 429 / 5xx 自动重试 1 次（间隔 400ms，401/400 等不重试）；错误信息从 `{"error":{"message":…}}` 提取并按 rune 截断；解析 `choices[0].message.content` 与 `usage`；非 2xx / 非 JSON / 缺 choices 带截断错误。每次尝试（成功或失败）写一行 `ai_runs`；失败时把模型原始返回片段（折叠换行、截 80 字）写入 `error`；`CountPersonaRunsSince` 只统计成功且 `cue_kind != 'manual'` 的自动行动。
- **提示词与解析**：system 说明角色名 / @用户名、人设、只输出单个 JSON `{"text":"…"}`、简体中文口语化短句、不用 Markdown 标题 / 列表；user 带当前时间（站点时区）、任务、由头材料（截断后的公开笔记 / 话题卡 / 真人评论）、该角色最近 3 条自己的笔记或评论（每条截 60 字）。`parseAIOutput` 容忍代码围栏并截取第一个 `{` 到最后一个 `}`；不守 JSON 时退回首行外的原始文本；兼容字段 `text`（优先）/ `content` / `message` / `reply`；空文本报错。上限：发笔记 2000 rune，评论 / 回复 500 rune。
- **手动操作与闪信**：`runAIRound("free")` / `runAIRound("speak", id)`，303 回 `?ok=ai_ran` 或 `?err=ai_failed|ai_disabled|ai_noconfig|ai_budget|ai_busy|ai_noone|ai_cooldown`（错误类红色），并写 `admin_log`（`ai.settings`、`ai.persona.create/update/delete`、`ai.speak`、`ai.run`、`ai.card.add/delete`、`ai.persona.avatar`、`ai.persona.avatar_reset`）。
- **预设与头像**：新建角色表单上方 3 张内置预设卡（大肥鱼 `dafeiyu`、小克 `xiaoke`、龙娘 `longniang`），点击填表（`data-ai-preset` → `[data-ai-create-form]`），字段仍可改；内容见 `internal/ai/presets.go`。角色卡显示绑定账号头像（52px `lg`）；「更换头像」`POST /admin/ai/personas/{id}/avatar`（multipart `image`，复用 `media.ProcessAvatar` + `avatars/` + `store.SetAvatarKey`，≤5MB，PNG/JPEG/WebP/GIF，换头像删旧文件）与 `/avatar/reset`；闪信 `ai_avatar_saved` / `ai_avatar_reset` / `ai_avatar_bad` / `ai_avatar_failed`；multipart `_csrf` 由 CSRF 中间件对 owner 的 `/admin/ai/` 路径有界解析（8MB）后校验；头像上传按钮为 MD 风格（隐藏原生 input，`data-ai-avatar-pick` 触发并回显文件名）。
- **验收**：`ai_comments_test.go`、`ai_presets_avatar_test.go`、`ai_persona_form_test.go`（人设表单校验错误可见、非法保存不改库；创建失败保留已填内容并保持展开、编辑失败自动展开该角色编辑区）、`ai_frequency_test.go`（评论优先 / 冷却转评论 / 冷却过期可发且重设下次时间 / 冷却无目标跳过 / `ai_cooldown` 闪信 / 随机轮班与发帖间隔窗口 / 调度器到期才运行并重摇下次时间）、`internal/ai/client_test.go`（字段兼容 / 分片 content / base 归一化 / 429·5xx 重试 / 401 不重试 / 错误体解析 / rune 截断）、`db/schema_test.go`；Playwright 实拍覆盖发帖 / 回复 / 删除 / 预设卡 / 角色管理 / 头像。

### 3.23 后台一键更新

- **入口与权限**：`/admin/update`（`admin_nav` 用 `refresh` 图标，仅 owner，`mwOwner`），POST 走 CSRF。页面显示当前版本、平台、程序路径、最新 Release 版本 / 时间 / 更新说明（截断 1500 rune）与发布页链接；最新 Release 内存缓存 5 分钟（失败也缓存），「检查更新」强制刷新并 303 `?ok=update_checked`。
- **检查更新**：`internal/updater` 请求 `GET {JOTTY_UPDATE_API_BASE 或 https://api.github.com/repos/Linyumoe/jotty}/releases/latest`，读 `tag_name`（必须 `vX.Y.Z`）、`body`、`html_url`、`published_at`、资产；按 `jotty-{GOOS}-{GOARCH}` 选包且必须有 `SHA256SUMS`；缺失或无效应报错。仅当前版本为正式 Release 时查询与展示；`dev` / `ci-*` 不查询、不可一键更新。
- **一键更新（`POST /admin/update/apply`）**：① 校验 owner + CSRF，`updateApplyMu.TryLock` 防并发（409）；重新强制检查版本，已不旧于最新则 303 `?ok=update_latest`；② 下载 `SHA256SUMS`（≤64 KiB）取期望摘要，资产流式写程序同目录 `.jotty-update-*`（≤96 MiB，含 `size` 时校验字节数），校验失败或下载错误清临时文件、原二进制不动；③ `chmod 0755`，旧二进制改名 `<exe>.bak`，临时文件改名 `<exe>`（失败恢复 `.bak`）；路径由 `os.Executable()` + `EvalSymlinks`。
- **重启与回跳**：写 `admin_log` `update.apply`（含前后版本）；响应重启页（`data-update-restarting`、`data-target-version`），nonce 内联脚本轮询 `/__health`，就绪后跳 `/admin/update?ok=update_done`；约 800ms 后 `App.Shutdown` 平滑关闭 HTTP / AI 调度 / 数据库，再 `syscall.Exec(exe, os.Args, os.Environ())` 同 PID 重启；exec 失败记日志并 `os.Exit(1)` 交 systemd 拉起。
- **平台与边界**：`syscall.Exec` 仅 Unix（`updater.CanRestart()`）；Windows 可编译但页面禁用并说明、POST 400。服务用户须能写程序目录：`install.sh` 把 `/opt/jotty` 设为 `root:${RUN_GROUP} 0775`；不可写时页面显示警告与修复命令（`sudo chown root:jotty /opt/jotty && sudo chmod 775 /opt/jotty`）。
- **安全与验收**：只从 GitHub API 返回的资产地址下载并与同一 Release 的 `SHA256SUMS` 校验，不提供任意 URL 参数；`JOTTY_UPDATE_API_BASE` 仅服务端环境变量覆盖。测试：`updater_test.go`、`update_test.go` / `update_page_test.go` / `update_apply_test.go`；Playwright 覆盖更新页桌面与手机。

### 3.24 Material Design 3 规范（硬性，视觉唯一权威）

- **依据**：所有界面严格遵循 **Material Design 3（m3.material.io，含 M3 Expressive）**。本文其它条款中的旧视觉数值与此冲突时，以 M3 为准并在同次改动中对齐；新增界面不得引入 M3 之外的视觉语言。
- **组件**：一律使用 M3 组件的形态与变体（filled / tonal / outlined / text / elevated 按钮、FAB、导航栏 / rail / 抽屉、Menu、Dialog、Snackbar、Chip、TextField、Switch、Card、List、Tabs、Tooltip、进度指示、Badge 等）及其标准高度 / 内边距 / 图标位；不得手写与 M3 形态不符的仿制品，不得自造组件变体。
- **颜色**：只用 M3 color roles（`primary` / `on-primary` / `primary-container` / … / `surface` / `surface-container-lowest…highest` / `surface-variant` / `outline` / `outline-variant` / `error` 等），明暗两套 role 必须齐全对应；动态取色由种子生成整套 role。**禁止硬编码 hex 或自造语义色**（确需扩展的 success / warn 必须成对提供 container / on / outline 角色并按明暗两套定义）。组件默认配色取 M3 默认角色映射（如 filled 按钮 `primary` / `on-primary`）。
- **字阶**：只用 M3 type scale——`display` / `headline` / `title` / `body` / `label` × `large` / `medium` / `small` 共 15 级，字号 / 行高 / 字重 / 字距取 token；**不自造字号档**。
- **形状**：只用 M3 shape scale——`extra-small 4` / `small 8` / `medium 12` / `large 16` / `extra-large 28` / `full 9999`（px）；组件取其 M3 默认形状（对话框 `extra-large`、按钮 / 图标按钮 / 胶囊 / 头像 `full`、文本框 `extra-small` 等）；**例外（产品偏好：更圆润，v3.54 / v3.61）**：卡片、编辑器、tile、提示条、菜单外框、评论卡片等原本取 `medium` 的表面统一取 `large 16`，菜单项取 `medium 12`，**文本输入框（`.text-input`，含评论 / 回复输入框与后台、设置、AI 各表单）取 `large 16`（v3.61，替代 M3 文本框默认 `extra-small 4`）**，编辑器标签输入取 `medium 12`，引用块取 `small 8`；**禁止 6 / 10 / 13 / 14 / 18 / 20 / 22 / 24px 这类散值**。
- **层级**：M3 elevation level 0–5（surface tint + shadow），按组件默认 level 使用；不得随意叠阴影。
- **状态层**：hover 0.08 / focus 0.10 / pressed 0.10 / dragged 0.16（用当前前景色叠加）；焦点指示为 M3 focus indicator（2–3px）。
- **动效**：M3 Expressive 组件动效为 motion physics（spring tokens：`spatial` / `effects` × `fast` / `default` / `slow`，在 CSS 用 `linear()` 或 WAAPI spring 拟合，不自定 stiffness / damping）；转场用 M3 easing / duration tokens——easing：`emphasized`（CSS 无此值时按官方说明回退 `standard`）、`emphasized decelerate` `cubic-bezier(0.05,0.7,0.1,1)`、`emphasized accelerate` `cubic-bezier(0.3,0,0.8,0.15)`、`standard` `cubic-bezier(0.2,0,0,1)`、`standard decelerate` `cubic-bezier(0,0,0,1)`、`standard accelerate` `cubic-bezier(0.3,0,1,1)`；duration：`short1–4` 50/100/150/200ms、`medium1–4` 250/300/350/400ms、`long1–4` 450/500/550/600ms、`extra-long1–4` 700/800/900/1000ms。**禁止自造曲线**（MD2 的 `0.4,0,0.2,1`、无 spec 依据的弹跳曲线如 `0.34,1.56,0.64,1` 都不得新增）。
- **可访问性**：触控目标 ≥48px（视觉可小，热区不得小）；文本对比度 ≥ WCAG AA（正文 4.5:1，大字 / 图形 3:1）。
- **允许的有意偏离**（产品决策，不算违规）：① 三端无顶部应用栏；② 自定义侧栏 / 抽屉（宽 288–320px，非标准 NavigationDrawer 宽度）；③ 评论区为紧凑论坛楼层（§3.21）；④ 卡片内联编辑器的底部操作行布局（§3.3）。除这 4 条外不得偏离。
- **存量收敛（已清零）**：`web/static/css/app.css` 的 `:root` 定义全套 `--md-*` token——字阶 `--md-type-<display|headline|title|body|label>-<large|medium|small>-{size,line,weight,track}`、形状 `--md-shape-{none,xs,sm,md,lg,xl,full}`、层级 `--md-elevation-0..5`（M3 官方 box-shadow，主题无关）、动效 `--md-ease-*` 与 `--md-dur-*`（取值见上）；语义别名 `--r-*` / `--dur-*` / `--ease-*` 一律指向 `--md-*`。散值圆角、非 M3 字号 / 字重 / 字距、非 token 时长、旧缓动曲线（含内联 `cubic-bezier`）与原始阴影均已换成 token（状态层统一 hover 8% / pressed 10%），新代码不得再写散值——**包含允许偏离 ③ 的评论区块**（v3.54：评论卡片 `--md-shape-lg`、圆形头像 `--md-shape-full`、操作 pill 按钮 `label-medium`、回复表单内嵌容器；正文 `body-medium`、引用 / 时间 / 游客 / 空态 `body-small`、楼层号 `label-medium`、作者名 / 小节标题 `title-small` / `title-medium`、AI 标签 `label-small`）。组件形状（v3.54 起）：卡片 `.surface-card` / `.editor` / `.note-card` / `.admin-card` / `.stat-card` / `.ai-persona` 等 `--md-shape-lg`（16）；菜单 `.menu` 外框 `--md-shape-lg`、`.menu__item` `--md-shape-md`（12）；文本框 `.text-input` `--md-shape-lg`（16，v3.61）；评论输入框 / 回复输入框 `--md-shape-lg`（16，v3.61）；编辑器标签输入 `.editor__tag-input` `--md-shape-md`（12，v3.61）；FAB `--md-shape-lg`（16）；对话框 `--md-shape-xl`（28）；按钮 / 图标按钮 / 胶囊 `full`。两个组件实现细节：① 自定义 `<select>` 按 M3 exposed dropdown 呈现（隐藏原生箭头，尾部 `expand_more` 图标，包装 `.select-field`）；② 多列表单（如 `/admin/ai` 创建 / 编辑人设）用 CSS subgrid 让「标签 / 输入 / 错误」共享行轨道，标签折行不再把该字段输入框挤离同行基线（`@supports not (grid-template-rows: subgrid)` 回退为标签底对齐）。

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
- **按需读 SPEC**：不要整篇通读；按任务定位章节（§3.x / §3.24 / §6 / §4.1）。迭代历史查 `docs/CHANGELOG.md`。
- **动效与视觉**：改动任何界面、动画、过渡、pjax、菜单 / 弹窗前加载 `jotty-motion` 技能，并遵守 §3.24 的 M3 硬性条款。
