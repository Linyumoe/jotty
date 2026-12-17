# Jotty（小记）· 碎片笔记站 — 需求规格（SPEC v3.9）

> **版本**：v3.9（2026-12-18）｜**状态**：M1 第一版已部署试看（https://www.malaoer.top/）；本版修正实机细节：后台表单操作区不得包裹在整宽空卡片里且桌面按钮不全宽、输入框使用 MD3 token（禁止纯黑底）、站点地址探测与 IP:端口告警、顶栏搜索图标去重与移除多余 logo 按钮、账户设置身份预览去重（显示名=用户名时不再重复 @用户名，并补头衔/站长标识）、配额进度条语义（owner 不限不显示满条）；v3.7 追加：表单操作按钮行与其下方提示/信息框之间必须留 ≥16px 间距（不得贴靠）；v3.8 追加：全站按钮内容水平垂直居中（图标+文字整体居中、左右 padding 对称，「新建头衔」按钮为验收点，不得文字偏右贴边）；v3.9 追加：按钮内不得有隐藏图标/空白节点占位、站点地址「改为 https://…」一键按钮必须真实保存生效、pjax 过渡禁止出现整屏空白帧、后台壳与前台壳不得互相串内容（串壳一律回退整页）
> **项目名**：**Jotty**（中文「小记」），命令行 `jotty`，服务 `jotty.service`，推荐仓库 `Linyumoe/jotty`，线上目录 `/opt/jotty`
> **唯一需求来源**：本文件。与聊天记忆、旧摘要冲突时以本文件为准；项目从零用 Go 实现。

## 1. 已确认决策

| 议题 | 结论 |
|---|---|
| 定位 | 自托管碎片笔记站：以自用为主、公开可读；注册用户可发布，站长 owner 拥有最高权限 |
| 托管 | 自购 Linux 云服务器（VPS，2C2G 起，香港/新加坡/日本免备案）；可同机跑其他服务 |
| 部署 | GitHub Actions 交叉编译 Go 单二进制（`CGO_ENABLED=0`，linux amd64/arm64）发 Release；**一键脚本**（`curl ... \| bash`）完成安装/更新/卸载/日常管理；同时兼容网页安装向导 + 面板（1Panel/宝塔）反代 + HTTPS |
| 数据库 | SQLite 单文件 `data/app.db`（纯 Go 驱动 `modernc.org/sqlite`，无 cgo，WAL）；不用 MySQL；迁移表 `schema_migrations`，启动时自动执行 |
| 账号体系 | 多用户、开放注册（owner 可关；关闭时前台隐藏全部注册入口并拒绝注册请求）；**owner 由安装向导或 `jotty init` 创建**，不可删除/降级；其余均为 user |
| 权限 | 访客只读 + 可点表情反应；登录用户发布并管理自己的笔记；owner 另有后台、站点设置、成员管理、删除可见范围内任意笔记（不含他人「仅自己」） |
| 密码与找回 | argon2id；登录后改密；owner 忘记密码：`config.json` 填 `recovery_token` 后走 `/owner/recover`；普通用户由 owner 后台重置临时密码（强制改密） |
| 可见性 | 每篇笔记三选一：公开（默认）/ 仅登录 / 仅自己；不可见资源一律 404，不泄露存在性 |
| 首页发布 | 登录后首页时间线顶部**直接内嵌编辑器**（不跳页、不弹窗）；格式工具栏图标按钮；可见性为图标按钮 + 菜单；手机折叠为「写点什么…」点击原地展开 |
| 卡片操作 | 卡片右上角一排纯图标按钮：`复制链接` `编辑` `置顶` `删除`（无「永久链接」按钮，点卡片时间进 `/m/{id}`；卡片底部无文字操作栏） |
| 顶栏 | 左站点名、中搜索框（内嵌放大镜图标按钮，无独立搜索按钮）、右侧操作区整体**靠右**（主题/取色、登录+注册（仅开放注册时）/ 头像芯片）；账户设置 / 后台（仅 owner）/ 退出 收进头像芯片下拉菜单；**三端统一**：头像芯片只显示圆形头像（不显示显示名、头衔、站长标识），身份与头衔放在下拉菜单头部 |
| 页脚 | 紧凑单行纯文字：`© 年份 站点名` + 可选 ICP/公安备案号 + 可选说明，无大块留白（去掉「大下巴」） |
| 导航 | 站内跳转（**含后台各页签切换**）默认**无刷新局部替换（pjax + 同文档 View Transitions）**：只换主内容区并同步 URL/标题/选中态，不整页重载；保留真实 `<a href>`/表单与 SSR，JS 不可用或失败自动回退整页；详细规则见 3.17 |
| 图片 | 全部存服务器本地 `data/`，**无直链**，统一经受控路由 `/media/{base_key}/{variant}` 输出；服务端转 WebP 三档变体（480 / 1080 / ≤2048），GIF 保留动态原图 + 静态缩略图；按用户配额（默认 200MB）与频率限流 |
| 头像与头衔 | 自定义头像（WebP 96/256，经受控路由 `/avatar/{key}/{variant}`，未设置回退显示名首字 + 稳定色）；头衔由站长建库并授予，普通用户只能从已授予者中选戴，纯装饰不改权限 |
| 热力图 | 用户主页展示近 12 个月（53 周 × 7 天）发布热力图，按访客可见范围统计；点击日期筛选当日笔记 |
| 其他功能 | 表情反应（24 白名单）、搜索、标签筛选与补全、长文折叠、RSS `/feed.xml`（纯文字）、置顶、全站 ZIP 导出、后台管理 |
| 外观 | MD3 + 动态取色（12 预设 + 自定义 HEX + 自动明暗）；手机 / 平板 / 桌面三档布局；**成体系的动效是核心卖点** |
| 费用 | VPS 二三十至五十元/月 + 域名；全部本地存储，不引入对象存储等付费服务 |

## 2. 目标与非目标

**目标**：① 访客打开即看公开时间线；登录后可发、改、删笔记并选可见性。② 一条命令完成安装/更新/卸载与日常管理，装完即生成随机账号密码端口且可在后台修改。③ 全站 UI 先于功能完成，可先在真机看效果。④ 安全基线完整（权限/可见性/CSRF/XSS/限流/受控媒体/配额/安全头）。⑤ MD3 视觉与动效流畅打磨。

**非目标**：关注/私信/评论/通知/团队空间；邮件验证与找回；细分角色；链接预览抓取；非图片附件；对象存储；MySQL；容器编排与自动发布到生产机；原生 App；实时协作；日历视图；编辑历史（候选）。

## 3. 功能规格

### 3.1 首页、时间线与卡片
- 自上而下：登录用户的**内联编辑器**（未登录为「登录后即可发布笔记」提示条 + 登录按钮）→ 日期分组时间线（今天 / 昨天 / M月D日 / 跨年带年份；分组头吸顶）→ 页脚。每页约 20 条，滚动到底加载更多；空状态「写下第一条想法吧」并聚焦编辑器。
- 长文折叠：卡片正文超过约 12 行或 600 字折叠，显示「展开全文」；详情页始终全文。
- 卡片结构：头像（自定义 `thumb`，否则首字 + 稳定色圆形）→ 显示名 → 头衔胶囊（若佩戴）→ 「站长」标识（仅 owner）→ `@用户名` → 时间（`<a href="/m/{id}">`，键盘可达）→ 可见性小标签（仅「仅登录 / 仅自己」显示）；右上角图标操作组；Markdown 正文；图片网格（`thumb` + 主色占位，`loading=lazy`）；标签；表情反应条。
- **右上角图标操作组**（与作者信息同一行，右对齐，不换行；常显，有 `aria-label` + Tooltip；Tab 可达）：
  - `复制链接`（`link`，复制 `站点地址/m/{id}`，图标约 1.5s 变对勾 + Toast）
  - `编辑`（`edit`，卡片原地切换为内联编辑器；编辑态隐藏操作组）
  - `置顶 / 取消置顶`（`push_pin`，已置顶填充高亮 + `primary` 色，Tooltip 随状态切换）
  - `删除`（`delete`，最右，hover/pressed 用 `error` 色，二次确认 Dialog）
  - 权限：访客/他人只有 `复制链接`；作者 4 个；owner 对他人可见笔记 `复制链接` + `删除`。
  - 尺寸：桌面/平板 40×40（图标 20px）间距 2px；手机 34×34（图标 18–20px，热区 ≥40px）间距 0–2px，4 个单行不折叠进菜单，作者信息可换行让位。详情页头部右上、用户主页卡片同规则（按权限）。
- 顶部应用栏：三区布局。**手机**：站点名居左、操作区整体靠右（主题/取色切换、搜索图标、未登录 `登录` + `注册`（仅开放注册时显示），已登录仅圆形头像芯片——**只有圆形头像，不显示显示名、头衔与「站长」标识**，视觉 32–36px、热区 ≥44px），**不得贴左**；点搜索图标在顶栏原地展开带图标按钮与关闭按钮的搜索框。**平板/桌面**：左站点名，中搜索框（**框内只放一枚放大镜提交按钮**，位于输入框右端；输入框左侧不重复放装饰性放大镜图标；有内容时出现清除按钮），右操作区（主题/取色切换 + **仅圆形头像芯片，视觉 36–40px、热区 ≥44px；不显示显示名、头衔与「站长」标识**，与手机端一致）。**顶栏右侧操作区不得再出现独立搜索图标；顶栏最左端不得额外放 logo / 折叠按钮（站点名旁的 logo 与左侧 Rail 已承担该角色）。**
- 头像芯片下拉菜单：**顶部身份区固定两行**——第一行头像 + 显示名 + 头衔胶囊 + 「站长」标识（仅 owner），第二行 `@用户名`（无头衔或非 owner 不占位）；下方条目「账户设置」「后台」（仅 owner）「退出登录」；桌面悬停约 150ms 或点击 / 键盘聚焦打开，触屏点击，Esc / 点外部 / 滚动关闭，向右下弹出。**三端顶栏芯片都只显示圆形头像、不显示头衔与「站长」标识**。
- 其他页面（详情 / 用户主页 / 搜索 / 发现）提供「写笔记」→ 回首页滚动并聚焦编辑器；手机滚动后右下角小 FAB 仅作「回到编辑器」，桌面无 FAB。页面滚动超过一屏出现「回到顶部」按钮。
- 页脚：紧凑单行纯文字，居中，窄屏自动换行；上下内边距 12–16px（整体约 40–56px 高）；背景同页面或一条细分隔线；**禁止**固定 `min-height`、大块留白、卡片容器或装饰。备案号链接 `https://beian.miit.gov.cn/`（新窗口 + `noopener`），公安备案同理。
- 详情页 `/m/{id}`：笔记全文、图片（灯箱）、反应、作者信息、右上操作图标组；不可见访客 404。

### 3.2 账号、安装向导与账户设置
- **启动形态**：单二进制，默认监听 `127.0.0.1:8080`（`--listen` / `config.json` 的 `listen_addr` 可改）；`--data-dir`（默认 `./data`）指定数据目录。只注册显式路由：`/`、`/install`、`/install.php`（别名）、`/m/{id}`、`/u/{username}`、`/search`、`/discover`（M5）、`/login`、`/register`、`/logout`、`/settings`、`/admin*`、`/owner/recover`、`/media/{key}/{variant}`、`/avatar/{key}/{variant}`、`/feed.xml`、`/assets/*`、`/__health`；其余一律 404，数据目录从不作为静态目录。
- **网页安装向导**：`data/config.json` 不存在或库中无 owner 即安装态。安装态下 `GET /`、`/install`、`/install.php` 直接渲染安装页（200），其他非静态路由 302 到 `/install`，`/media/*`、`/avatar/*`、`/feed.xml` 404。表单：站点地址（预填当前请求地址，可改）、管理员用户名、显示名（可选）、密码 + 确认。提交：校验字段 → 以 `0600` 原子写入 `data/config.json`（`session_secret` ≥64 hex、`recovery_token: ""`、`listen_addr`、`app_url`、`trusted_proxies: ["127.0.0.1","::1"]`、`timezone: "Asia/Shanghai"`）→ 建 `data/app.db` 并迁移 → 单事务内复查无 owner 后建 `role='owner'` → 自动登录 → 跳首页。已安装后 `/install`、`/install.php` 及安装端点一律 404。被抢注：停服务删除整个 `data/` 重启（或脚本卸载重装）。
- **命令行 `jotty init`**（无头初始化，脚本安装用，见 3.15）：写同样的 `config.json` + 建库 + 建 owner，参数 `--data-dir --listen --site-url --username --password`；已安装时报错退出。
- `/__health`：`200`、`text/plain`、正文 `jotty-health-ok`（不查库、不泄配置）。
- **注册**：`registration_open=1` 时开放；用户名 2–20 字符（中英文、数字、下划线、连字符，唯一不分大小写）；密码 8–72 字符 + 二次确认；IP 限流 3 次/小时；成功自动登录；提示「无邮箱验证，忘记密码请联系站长重置」。
- **注册关闭**：前台隐藏**全部**注册入口（顶栏、登录页、空状态、其他链接），未登录只保留「登录」；`/register`（GET/POST）显示「当前暂停注册」且不建号（服务端强制）；重新开启立即恢复。
- **密码**：argon2id（`golang.org/x/crypto/argon2`，m=64MB、t=2、p=2，PHC 编码，常量时间比较）；参数偏低登录成功时透明 rehash；不写日志/URL/导出。
- **登录与会话**：用户名 + 密码，错误统一提示；同 IP 连续失败 5 次锁 15 分钟。数据库会话表存 `sha256(token)`，Cookie `HttpOnly` + `Secure` + `SameSite=Lax`，30 天绝对有效期；每请求校验 `expires_at` / `revoked_at` / 用户状态与角色；登出吊销当前会话；改密吊销本人其他会话；重置密码/禁用/删除用户吊销其全部会话。
- **强制改密**：owner 后台重置密码后 `must_change_password=1`，下次登录必须先改密。
- **所有者恢复**：`config.json` 的 `recovery_token` 填 ≥24 位自定口令后访问 `/owner/recover` 重置 owner 密码（5 次/小时限流，默认空 = 禁用），成功后吊销全部旧会话；README 提醒用后清空。
- **账户设置 `/settings`**（登录用户）：
  - **用户名**（可改，2–20 字符，唯一不分大小写，需验证当前密码；改后当前会话保留）；
  - 显示名（1–40 字符，留空用用户名）；修改密码（验证旧密码）；查看注册时间与角色、已用图片空间 / 配额（owner 显示不限）。
  - **个人资料预览身份行**：顺序「显示名 → 头衔胶囊 → 「站长」标识（仅 owner）→ @用户名」；**显示名与用户名相同时不重复显示 @用户名**（避免 `jotty_p6yw @jotty_p6yw`），只在显示名不同时补 `@用户名`；必须渲染「站长」标识（owner），不得只有名字。
  - **配额条**：owner「不限」时**不显示满格填充条**（只显示「不限」文案或不渲染进度条）；普通用户填充宽 = min(已用 / 上限, 100%)，0 字节时填充宽 0；填充用 `primary`、轨道用 `surface-container-highest`，文案与进度条语义一致。
  - **帮助文案不重复**：字段 label 写一次「显示名」，帮助文字只写「1–40 字符，留空则使用用户名」，不再前置重复的「显示名」。
  - 头像区块（上传 / 更换 / 恢复默认，规则见 3.6）；「我的头衔」区块（见 3.9）；
  - （M5）API 令牌管理。
- 改名/改头像/换头衔后全站展示即时更新（不冗余用户名/头像到笔记）。

### 3.3 编辑器、Markdown 与发布
- **首页内联编辑器**：桌面/平板常驻展开；手机默认折叠为一行（头像 + 「写点什么…」），点击原地展开、可收起，草稿保留。结构自上而下：写 / 预览分段切换 → 正文文本域（自动增高最高约 40vh；上限 10,000 字符；`#标签` 解析；标签补全：输入 `#` 或前缀弹出当前用户可见来源的已有标签，去重，键盘上下 + 回车选择）→ **格式工具栏** → 操作栏（左：可见性图标按钮；中：字数/草稿状态；右：「发布」主按钮 + 更多菜单「丢弃草稿」）。草稿按用户（编辑时按 memo id）存 localStorage。
- **格式工具栏**（图标按钮，单行、手机横向滚动；点击后文本域保持焦点；有选区则包裹/再次点击取消，无选区插入成对标记并光标置中；行级按钮作用于当前行或选区内所有行；支持 Ctrl/Cmd+B、I 与原生撤销）：

  | 按钮 | 语法 |
  |---|---|
  | B / I / S | `**文字**` / `*文字*` / `~~文字~~` |
  | H | 行首 `## ` → `### ` → 取消 循环（H1 可手打） |
  | x² / x₂ | `^文字^` / `~文字~`（单个 `~`；先匹配 `~~删除线~~`） |
  | 引用 | 行首 `> ` |
  | 代码 | 行内 `` `代码` ``；选区跨行时 ``` 代码块 |
  | 链接 | `[文字](https://…)`（小输入框填 URL） |
  | 图片 | 触发选图上传（**M1 不显示该按钮，M3 起显示**） |
  | 无序 / 有序 / 任务 | 行首 `- ` / `1. ` / `- [ ] ` |
  | 分割线 | `---` |
  | 表格 | 插入 2 行 × 3 列 GFM 表格模板 |

  **不提供下划线 U**。Markdown 支持：标题、粗/斜/删除线、列表、引用、代码（行内/块）、链接、任务清单、分割线、GFM 表格、`^上标^`、`~下标~`；不支持原始 HTML、LaTeX、外链图片与 Markdown 图片语法（图片只作附件）；解析用 `goldmark` + `bluemonday` 白名单。预览与发布共用同一安全渲染管线。
- **可见性选择**：操作栏左侧图标按钮（公开 = 地球「公开」/ 仅登录 = 人像「仅登录」/ 仅自己 = 锁「仅自己」），点击弹出 Menu 三项（附副标题）；默认公开；选择后图标切换、标签更新。
- **发布**：`Ctrl/Cmd+Enter` 或「发布」（提交中禁用防重复）；成功清空草稿、手机收起、新卡片插入顶部带入场动画 + Toast；「丢弃草稿」二次确认。编辑已有笔记时卡片原地切换为同一编辑器（预填正文/可见性/图片），保存或取消恢复。
- **图片添加（M3）**：工具栏图片按钮（手机拉起相册）、粘贴、拖拽三来源同一管线；每条最多 4 张；上传中显示占位与进度；图片作为附件按网格展示，不写入 Markdown 正文。
- 发布/编辑/删除（二次确认）/置顶自己笔记；归属校验仅本人（owner 仅可删）；删除笔记同步删除全部图片变体文件与释放配额。

### 3.4 可见性与访问控制
| 级别 | 谁能看 | 出现在 |
|---|---|---|
| 公开（默认） | 所有人 | 时间线、用户主页、搜索、标签、永久链接、RSS |
| 仅登录 | 所有已登录用户 | 登录后同上；访客 404 |
| 仅自己 | 仅作者本人（**owner 也不能看他人该级别**） | 仅作者本人登录后 |

- 统一 `visibleTo(viewer)` 作用域：时间线、搜索、标签筛选与补全、用户主页、热力图、详情、媒体、反应、RSS、导出全部复用；不可见一律 404，不返回计数，不泄露标签，不通过热力图条数泄露。
- 公开图存 `data/uploads/`，非公开图存 `data/private_uploads/`；改可见性时同一事务/流程迁移全部变体并更新 `storage_scope`，失败回滚可见性。

### 3.5 表情反应
- 反应条位于卡片底部：表情 + 计数，自己点过的描边高亮；点「+」展开选择器，点选即生效，再次点击取消。
- 白名单固定 24 个常用表情，只接受白名单值；单条最多 20 种不同表情；超限提示。
- `actor_key`：登录 `u:{user_id}`；匿名用签名 HttpOnly Cookie `jotty_visitor`（随机 ID，1 年）；IP 限流 30 次/分钟。
- 可见性：匿名仅能对公开笔记点（且 `allow_anon_reactions=1`）；登录用户仅对可见笔记点；不可见 404。owner 可关闭匿名反应（关闭后访客仍见计数）。

### 3.6 图片、媒体路由、头像与配额
- **输入**：JPEG / PNG / WebP / GIF（不支持 SVG、AVIF）；原图 ≤10MB；总像素 ≤4000 万；反代 `client_max_body_size ≥ 16m`。前端优先压缩（长边 ≤2048、WebP、目标 ≤1.5MB；GIF 保留 ≤5MB）。
- **服务端**：`image.DecodeConfig` + 解码校验真实格式 → `x/image/draw` 高质量缩放 → `gen2brain/webp`（纯 Go，无 cgo）转 WebP（q≈80，剥离 EXIF）；产出 `thumb` 长边 480（q≈72）、`medium` 1080（q≈78）、`full` ≤2048（q≈80），并提取主色 `dominant_color`；GIF 保留动态原图（≤5MB）+ 静态 `thumb`，不生成 medium/full。
- **存储**：`base_key` 随机 32 hex，文件 `data/uploads/{base_key}/{variant}.webp` 或 `data/private_uploads/...`（GIF 原图 `full.gif`）；路径只由数据库解析。
- **受控路由** `GET /media/{base_key}/{variant}`（`variant` ∈ `thumb|medium|full`）：按 `base_key` 查图并套 `visibleTo`（不可见 404）；只接受站内图片加载上下文（`Sec-Fetch-Dest: image` 且 `Sec-Fetch-Site: same-origin`，旧浏览器回退同源 `Referer` 等于 `app_url` 主机），地址栏直开 / 跨站嵌入 / 无来源抓取一律 403；响应头 `Cross-Origin-Resource-Policy: same-origin`、`X-Content-Type-Options: nosniff`、正确 `Content-Type`/`Content-Length`；公开图 `Cache-Control: private, max-age=31536000, immutable` + 强 ETag/304，非公开图 `private, no-store`；`http.ServeContent` 流式输出；IP 限流默认 60 次/分、600 次/10 分（可调，超限 429 + `Retry-After`）。
- **自定义头像**：账户设置上传 / 更换 / 恢复默认；输入 JPEG/PNG/WebP/GIF（仅首帧）≤5MB、≤4000 万像素；居中裁切正方形 → WebP 两档 `thumb` 96×96、`medium` 256×256（不保留原图），存 `data/avatars/{avatar_key}/`（`avatar_key` 随机 32 hex，记 `users.avatar_key` / `avatar_updated_at`）。更换生成新 key 并删旧目录；恢复默认置空并删文件；删用户清理目录。出口 `GET /avatar/{avatar_key}/{variant}`（`thumb|medium`，按 `users.avatar_key` 匹配，未知/旧 key 404），同源校验、CORP、`immutable` 强缓存 + ETag/304 同媒体规则，共用媒体限流。**不计入图片配额**，修改限流 ≤10 次/小时。未设置/加载失败回退显示名首字 + 稳定色，不裂图。全站统一生效（顶栏芯片、下拉菜单、卡片、详情、用户主页、账户设置、后台成员）。
- **配额**：普通用户默认 **200MB/人**（`default_user_quota_bytes = 209715200`），按该作者全部变体实际字节之和计（含待发布图片、不含头像）；owner 不限（受磁盘限制）；owner 可改默认或按人覆盖。上传前预检 + 写入后 `BEGIN IMMEDIATE` 内复核，超额拒绝并回滚文件；删除立即释放；配额用完仍可发纯文字。
- **频率限制**：发帖 ≤20 条/小时/用户、上传 ≤40 张/小时/用户、头像 ≤10 次/小时、头衔切换 ≤20 次/小时（账号 + IP 兜底）。
- **待发布图片**：`memo_id=NULL` 计入配额，24 小时后由程序内每日 goroutine 清理文件并释放；保存笔记时绑定。
- **加载策略**：卡片用 `thumb`，单图大卡片与灯箱初始用 `medium`，灯箱放大按需加载 `full`；GIF 列表只显静态缩略图，灯箱内点「播放动图」才加载原图；全部 `loading="lazy"` `decoding="async"` + 宽高 + 主色占位，加载完成淡入。
- **灯箱**：共享元素放大、滚轮/双指缩放、双击放大、拖拽平移、多图左右切换、Esc/下滑关闭、键盘方向键；所有图片走 `/media/...`。
- Markdown 中的外链图片不渲染为图片（CSP `img-src` 仅本站），显示为文字链接。

### 3.7 用户主页与热力图
- 点击作者名/头像进入 `/u/{username}`：用户信息头部（头像、显示名、头衔、站长标识、`@用户名`、可见笔记数、注册时间）→ **热力图卡片** → 该用户对当前访客可见的笔记列表（可带 `?date=YYYY-MM-DD` 筛选）。
- 热力图：GitHub 贡献图风格，最近 12 个月 = 53 周 × 7 天；周一为一周起始，列 = 周、行 = 周一…周日；顶部标月份，左侧标「一 / 三 / 五」。
- 统计口径：严格走 `visibleTo`（访客仅公开；登录访客公开 + 该用户「仅登录」；作者本人含「仅自己」；owner 看他人不含他人「仅自己」）；按 `Asia/Shanghai` 自然日聚合，SQL 用 `date(created_at, '+8 hours')`，单条 `GROUP BY` 复用 `memos(user_id, created_at)` 索引，SSR，不建表不缓存；已删除笔记不计。
- 5 级色阶：`0` / `1–2` / `3–4` / `5–7` / `≥8`，从主题色板派生，明暗可区分；摘要「近一年 N 条 · 最长连续 M 天 · 当前连续 K 天」（连续 = 有 ≥1 条可见笔记的自然日，当日未发布不算断）。
- 交互：悬停/键盘聚焦 tooltip「YYYY-MM-DD · N 条笔记」；点击有笔记日期 → `/u/{username}?date=YYYY-MM-DD`，列表上方出现胶囊「正在查看 YYYY-MM-DD · 查看全部」，再点已选日期或「查看全部」取消；空日期不可点；键盘方向键遍历 + Enter；`date` 非法或超出近 12 个月则忽略回退全部。
- 无可见笔记仍渲染全灰网格 +「还没有发布笔记」。手机：卡片全宽，网格区横向滚动（格 ≥10px、间距 3px、边缘淡出提示），不压缩格子；不放首页。

### 3.8 搜索与标签
- 搜索框内嵌放大镜按钮，回车/点击提交，进入 `/search?q=…`；有值显示清除按钮；手机点搜索图标原地展开。
- 匹配正文、标签、作者用户名/显示名，可与标签筛选组合；结果严格按可见性过滤；无结果展示空状态与清除筛选。
- 标签从正文 `#tag` 解析（不建表）；标签建议来自当前用户可见范围去重。搜索用 `LIKE`（转义 `%` `_` `\`，`ESCAPE '\'`，`COLLATE NOCASE`），不用 FTS。

### 3.9 头衔
- 独立于角色与「站长」标识的纯装饰标签，**不改变任何权限**。
- **头衔库（仅 owner）**：后台 `/admin/titles` 新建/编辑/删除；名称 1–12 码点、全站唯一不分大小写、自动 trim + 空白折叠，允许中英文/数字/空格/emoji/常见标点，**禁止 `<` `>`、换行、控制字符、零宽字符**；颜色 9 选 1：`auto`（取 `tertiary-container`）+ `primary / secondary / tertiary / rose / amber / emerald / sky / violet`（亮暗各一套容器色/文字色）；表单实时胶囊预览；全站上限 50；删除二次确认并同事务清理 `user_titles` 与佩戴者 `users.title_id`；「授予全体现有用户」二次确认批量授予（不改当前佩戴）。
- **授予（仅 owner）**：成员管理每行 `local_activity` 图标按钮打开「管理头衔」对话框：勾选该用户可用头衔 + 单选当前佩戴（「不显示」+ 已授予项），同一事务保存；撤销正在佩戴的头衔自动置空；**手机端两行布局与中文颜色名见 3.12**。
- **佩戴**：普通用户在账户设置「我的头衔」中只看到被授予的头衔，chip 单选佩戴或「不显示头衔」，点选即保存 + Toast；无可用显示「暂未获得头衔，等待站长授予」；失效自动回退「不显示」并提示；服务端校验 `user_titles` 归属；切换限流 ≤20 次/小时。普通用户无新建/编辑/删除入口，直接调用头衔写接口 403。owner 无需授予即可佩戴任意头衔。
- **显示**：纯文本 MD3 胶囊（高 20–22px、全圆角、`label-small`、容器底 + 容器前景）；顺序 **显示名 → 头衔胶囊 → 「站长」标识 → `@用户名`**，无头衔不占位；出现于卡片作者行、详情作者行、用户主页头部、头像下拉菜单头部（两行：第一行 显示名 + 头衔胶囊 + 「站长」标识，第二行 `@用户名`）、账户设置预览、后台成员列表与对话框；顶栏芯片不放头衔，**三端顶栏芯片都只显示圆形头像、不显示显示名与「站长」标识**；胶囊不换行、超宽省略并保留完整 `title`/`aria-label`，作者信息区 `min-width:0` 可收缩且不挤压操作组；纯文本转义，不解析 Markdown/HTML，不做链接/图片；颜色只映射服务端白名单 CSS 类。
- 审计与导出：头衔相关写操作记 `admin_logs`；导出 `users_public.json` 含 `current_title`、`granted_titles`；RSS 与搜索不含头衔。

### 3.10 管理后台（仅 owner，`/admin`）
- 入口仅 owner；未登录跳登录，非 owner 403。敏感操作记 `admin_logs`，全部 POST 走 CSRF + owner 中间件。
- **站点设置**：站点名称、副标题/简介、页脚说明文案、ICP 备案号、公安备案号、开放注册开关、允许匿名表情开关、允许搜索引擎收录（默认 `noindex`）、站点地址 `app_url`。
  - **站点地址（`app_url`）**：用于 RSS/Atom、复制链接、分享与绝对链接。安装向导预填与后台“检测当前访问地址”按顺序取：受信代理头（`X-Forwarded-Proto` + `X-Forwarded-Host`，仅 `trusted_proxies` 内来源）→ 请求 Host + TLS 状态；预填旁必须标注「自动探测，可修改；反代部署请填 https 域名」。
  - 后台站点设置顶部显示「当前访问地址」；当 `app_url` 是 IP、内网地址、`localhost`、`http://`，或与当前访问 Host 不一致时，显示黄色提示并给出「改为 `https://当前域名`」一键按钮（需用户点击才改，不自动修改）。保存时若 `app_url` 为 http 且非本机调试，允许保存但保持该提示。
  - **不得在没有任何提示的情况下把请求的 IP:端口写入 `app_url`**；所有生成绝对链接（复制链接、RSS、share）统一读 `app_url`，不读请求 Host 兜底。
  - **一键「改为 https://当前域名」按钮必须真实生效（v3.9，硬性）**：点击后必须**实际提交保存**（POST + CSRF，或同源 fetch 成功后更新页面状态），不得只有点击涟漪/状态层动画而状态不变。行为约定：点击 → 按钮进入 `disabled` + loading（防重复点击）→ 服务端写库 → 成功后 `app_url` 输入框值立即更新为新地址、黄色提示条消失或变为「已与当前访问地址一致」、弹出 Toast「站点地址已更新」；失败时显示错误 Toast 且不改动原值（保留用户输入）。保存必须落库：点击后刷新页面仍是 https 域名。验收：点击一次即生效，刷新不反弹，无「点了没反应」。
- **后台表单操作区（v3.6，硬性）**：保存/重置/删除等表单操作按钮**不得包裹在占满整行的卡片或空容器里**（不允许出现「超级大卡片 + 左侧全空 + 右侧一个按钮」）；操作区为**无卡片背景的按钮行**，桌面端右对齐（主按钮在最右，次要按钮在其左，间距 8–12px），与上方最后一组卡片保持 16–24px 间距或用 1px `outline-variant` 分隔线；操作区本身不加圆角卡片、大面积底色或占位。
  - 可选粘性底栏（长表单）：只包一行按钮高度（`padding: 12px 16px + 安全区`），`surface` 半透明 + 顶部 1px 分隔线（必要时 `backdrop-filter`），不遮挡内容（页面底部预留等高 padding）；手机端主按钮占满可用宽度（左右 16px 边距），次要按钮全宽或并排，不缩成右上角小按钮。
  - 各设置页（站点 / 外观 / 存储 / 系统）以及账户设置各表单（显示名 / 密码 / 头像 / 头衔）保存按钮只出现在本表单底部、只提交本表单字段；不得出现跨页或孤立的大容器操作区。
  - **桌面/平板保存按钮不得通栏全宽**（宽度按内容或 160–240px，放右侧按钮行内）；只有手机 `<600px` 才允许主按钮占满可用宽度；输入框（最后一个字段）与保存按钮行之间不得出现大片空白（间距 16–24px）。通栏大胶囊按钮只允许出现在手机端。
  - **操作行与下方提示框间距（v3.7，硬性）**：表单操作按钮行与其**下方**的提示/信息框（info / warning / callout 条、反代或防火墙说明等）之间必须留 **≥16px 间距**（三端一致，手机端同样）；不得贴靠或重叠。表单内纵向节奏统一：字段 → 操作行 16–24px，操作行 → 下方提示 16–24px；提示框内 `padding ≥14px`、图标与文字间距 ≥8px。系统页「修改监听地址」的保存按钮与其下反代提示框为验收点。
  - **输入框统一样式（MD3 token）**：背景使用 `surface-container-highest`（或 `surface-container`，暗色下与卡片同色系）、1px `outline` 边框、`on-surface` 文字、聚焦时 `primary` 2px 边框 + 轻状态层、圆角 12px、最小高度 48px；**禁止纯黑 `#000` 或浏览器默认白底**；`autofill` 背景用 `box-shadow` 覆盖为主题色，避免亮色/黑色块突兀。
  - **按钮内容居中对齐（v3.8，硬性）**：全站所有按钮（filled / tonal / outlined / text / 图标按钮，含「新建头衔」「保存并立即生效」、弹窗确认/取消、分页与筛选 chip）内容必须**水平 + 垂直居中**：`display: inline-flex; align-items: center; justify-content: center; gap: 6–8px`，左右 padding 对称（16/20/24px 两侧相等），高度由统一 `min-height`（40/48px）约束，禁止用不对称 padding、`text-indent` 或绝对定位硬推文字。带前置图标的按钮，图标 + 文字作为**一个整体**居中，不得出现文字偏右贴边、左侧大块留白或图标悬空；**「新建头衔」按钮文字居中为验收点**；多行/超长文案换行时仍保持左右对称内边距。
  - **隐藏占位排查（v3.9，硬性）**：按钮文字偏右/偏左时优先排查并消除**不可见占位**——透明或 `width:0` 却仍参与 flex 布局的图标元素、`visibility:hidden` 的图标、图标字体空字形、文本节点前后的空格/换行、`text-indent`、`::before/::after` 伪元素占位、以及给文字额外加的左/右 margin。按钮内若不需要图标就**不渲染图标元素**（或用 `display:none` 彻底移出布局）。验收：DevTools 量按钮左右可见留白差 ≤2px、文字水平居中；「新建头衔」「保存并立即生效」「发布」等所有带文字按钮逐个检查。
- **外观设置**：默认主题模式（亮/暗/跟随系统）、默认种子色（12 预设 + 自定义 HEX）、是否允许访客手动切换。
- **存储设置**：普通用户默认配额、媒体限流阈值（`media_rate_per_min` 60、`media_rate_per_10min` 600）。
- **系统（服务）页**：查看版本、数据目录、监听地址、运行时间；**修改监听端口**（写回 `config.json` 并立即在运行时重新监听；绑定失败回滚并报错；提示反代用户需同步改反代目标）。
- **成员管理**：列表（头像、ID、用户名、显示名、角色、状态、当前头衔、已授予数、注册时间、需改密标记、已用空间/配额；搜索分页；**手机端改卡片布局，见 3.12**）；启用/禁用、重置密码（随机临时密码一次性展示 + 强制改密）、删除普通用户（二次确认，级联删笔记、图片文件、头像目录、反应、授予记录）、单人配额覆盖/恢复默认、管理头衔；禁止操作 owner 自身。
- **头衔管理**：见 3.9。
- **内容管理**：笔记简版列表（按用户名/关键词），仅展示当前可见范围（不含他人「仅自己」）；可删除任意可见笔记。
- **全站导出** `/admin/export`：仅 owner、二次确认；ZIP：`manifest.json`、`notes.json`（含可见性/作者/标签/反应统计，不含密码哈希与 token）、`users_public.json`、`images/`（全部变体与映射）、`avatars/`；流式写系统临时文件后下载，下载后即删；提示含非公开内容。
- **完整备份**：`jotty backup`（一致性 SQLite 备份 + 打包 `data/` 内配置与上传文件），文件不含在数据目录内（脚本默认 `/opt/jotty/backups/`）。

### 3.11 外观与动态取色
- MD3 + Expressive：完整 tone 色板（primary / secondary / tertiary / error / neutral / neutral-variant 与 surface container 层级）、MD3 字阶、形状阶梯（12/16/24/28px 与全圆 pill）、tonal surface + 轻阴影；卡片圆角 20–24px；正文行高 1.6–1.7；暗色对比度 ≥ WCAG AA。
- 动态取色：种子色经 Material Color Utilities（`@material/material-color-utilities` 本地打包）生成亮/暗两套 CSS 变量；来源优先级：访客手动（若允许）> 后台默认 > `#6750A4`；预设 ≥12 色 + 自定义 HEX + 「恢复站点默认」；seed / 明暗存 localStorage；首屏内联轻量脚本避免闪烁（CSP nonce/哈希）；`<meta name="theme-color">` 随主色更新；自动跟随 `prefers-color-scheme`。
- 能力边界（README 说明）：网页无法读取手机壁纸 / 系统 Material You 调色板，只能自动跟随系统明暗。
- 图标用本地内联 SVG sprite / Material Symbols 本地化，无外网字体/图标/CDN 请求。

### 3.12 多端布局
| 断点 | 布局要点 |
|---|---|
| 手机 < 600px | 单列全宽；顶栏两区（站点名左、操作区右：主题、搜索图标、登录+注册或圆形头像芯片——**仅头像，不显示名称/头衔/站长标识**）；搜索原地展开；头像芯片点击弹菜单（菜单头部两行显示身份与头衔）；编辑器折叠「写点什么…」原地展开；格式工具栏横向滚动；图片网格 2 列；触控目标 ≥44px（卡片图标 34px 视觉 + ≥40px 热区，单行不折叠）；小 FAB 仅作回到编辑器；适配安全区；热力图横向滚动；页脚紧凑单行 |
| 平板 600–1023px | 左侧 Navigation Rail（首页/搜索/发布/仅圆形头像）+ 居中内容区 ≈720px；编辑器常驻展开；顶栏头像芯片与 Rail 底部头像均只显示圆形头像、悬停或点击打开同一菜单（头部两行显示身份与头衔）；工具栏单行可滚动 |
| 桌面 ≥ 1024px | 左侧 Rail/Drawer + 内容区 ≈760–800px；编辑器常驻顶部；顶栏头像芯片**仅圆形头像**（不显示显示名与站长标识），悬停约 150ms 或点击/键盘聚焦打开菜单；搜索框内嵌按钮；无 FAB；快捷键：`N` 聚焦编辑器、`/` 聚焦搜索、`Ctrl/Cmd+B`、`Ctrl/Cmd+I`、`Ctrl/Cmd+Enter` 发布、`Esc` 关闭浮层、灯箱方向键；回到顶部按钮 |
- 通用：系统字号缩放不破版、无横向溢出、长用户名/标签截断或换行统一；头衔胶囊最先省略；三端页脚一致。
- **手机端防溢出与后台适配（v3.3，硬性验收）**：
  - 视口 `<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">`；`html, body` 宽 100%、`max-width:100%`；**任何页面禁止文档级横向滚动**（`document.documentElement.scrollWidth > window.innerWidth` 即不合格）；禁止用 `zoom` / `transform: scale()` / 固定 `width:760px` 等方式把桌面布局硬塞进手机。
  - 应用外壳与后台布局在 `<600px` 一律**单列满宽**（左右 padding 12–16px）：桌面侧栏/双栏/固定宽度容器收起后，主内容必须占满视口全宽，**不得只占左半屏、右侧留白**；所有 flex/grid 子项设 `min-width:0`；图片、卡片、表单、按钮组 `max-width:100%`，长文本 `overflow-wrap:anywhere`，长显示名/头衔/用户名按省略或换行统一规则处理。
  - **宽表改卡片/堆叠行**：`<600px` 时后台成员管理、内容管理、日志、导出记录等列表不渲染多列并排表格，改为卡片（每条记录一张卡，字段按「标签 + 值」分行显示）；确需保留的表格（Markdown 正文表格、桌面数据表）必须包在 `width:100%; overflow-x:auto` 的自身滚动容器内，**不得把页面撑宽**。
  - **后台成员卡（手机）**：行 1 头像 + 显示名 + 头衔胶囊 + 「站长」标识 + 角色徽章 + 状态徽章（放不下则徽章换行，不横向溢出）；行 2 `@用户名` · `#ID` · 注册时间；行 3 配额使用（进度条 + 「已用 / 上限」，owner「不限」）与已授予头衔数；行 4 操作图标按钮（管理头衔 / 配额 / 禁用启用 / 重置密码 / 删除）可换行、热区 ≥40px、删除用 error 色；卡片间距 8–12px、圆角 16–20px。顶部搜索框与筛选 chips 全宽或可换行，说明卡片正文可换行。
  - **后台标签导航（手机）**：`概览 / 站点 / 外观 / 存储 / 成员 / 头衔 / 笔记 / 导出 / 日志 / 系统` 改为**单行横向滚动**的 chip 条（每项热区 ≥40px、两端内边距、隐藏滚动条、当前项高亮），不缩成桌面小图标、不挤成多行小方块。
  - **弹窗（Dialog）手机端**：`width: min(100vw - 24px, 420px)`、`max-height: calc(100dvh - 48px)`、`box-sizing:border-box`，内容区 `overflow-y:auto`，遮罩 `position:fixed; inset:0` 覆盖实际视口；底部按钮区固定、按钮 ≥44px 高；放不下时按钮上下堆叠或占满宽度；禁止半屏宽小弹窗、按钮溢出或内容被截断。
  - **「管理头衔」弹窗手机重排**：每项两行——第一行：勾选框（热区 ≥40px）+ 头衔胶囊 +（当前佩戴时）「当前佩戴」徽章；第二行缩进：颜色圆点 + **中文颜色名**（auto 自动 / primary 主题色 / secondary 次主题 / tertiary 第三主题 / rose 玫红 / amber 琥珀 / emerald 翠绿 / sky 天蓝 / violet 紫罗兰）+ 右侧单选「设为当前佩戴」；整项最小高 48px、分隔线或 8px 间距；禁止「名称 + 颜色: primary + 当前佩戴」挤在一行换行；保存/取消底部固定，窄屏占满宽度；勾选区只切换授予，单选/第二行才改当前佩戴，互不误触。
  - **FAB**：仅首页时间线出现（滚动后回编辑器/写笔记）；后台、详情页、搜索页、用户主页不显示，避免遮挡内容与弹窗；页面底部预留 `env(safe-area-inset-bottom)`。
  - **手机验收矩阵**：360×640、390×844、412×915 三档逐一检查全部前台页面 + 全部后台页 + 全部弹窗：无横向滚动、无半屏空白、无文字重叠或挤压、按钮热区 ≥44px、弹窗不超出视口且内部可滚到底。

### 3.13 视觉与动效（核心验收项）
- **缓动**：标准 `cubic-bezier(0.2,0,0,1)`；强调/弹性 `cubic-bezier(0.34,1.56,0.64,1)` 或 WAAPI spring / CSS `linear()`；加速 `cubic-bezier(0.3,0,0.8,0.15)`；减速 `cubic-bezier(0.05,0.7,0.1,1)`。
- **时长**：微交互 100–200ms；标准 250–350ms；容器/共享元素 350–600ms；列表编排每项 40ms、最多 8 项；动画可被操作打断、不阻塞点击；只动画 `transform` / `opacity` / `filter`（FLIP 测距）；`prefers-reduced-motion: reduce` 取消位移/缩放/共享元素/视差，仅保留极短淡入或直接切换。
- **清单（逐项验收）**：
  1. 首屏列表编排（fade + translateY(14px) + scale 0.98→1，40ms 阶梯最多 8 项）；骨架 shimmer → 内容 crossfade；无限滚动新卡片更快编排（≤6 项）。
  2. 跨页 MPA View Transitions 渐进增强：缩略图 ↔ 详情大图、卡片 ↔ 详情共享元素；不支持则普通跳转。
  3. 顶栏/大标题随滚动收起与表面层级加深（scroll-driven + JS 回退）；搜索框展开过渡。
  4. 首页内联编辑器：手机折叠条原地展开（高度平滑、工具栏/操作栏淡入上移、自动聚焦），收起反向；发布后清空收起，新卡片顶部入场；编辑已有笔记卡片 ↔ 编辑器原地交叉过渡；小 FAB 缩放淡入。
  5. 编辑器与工具栏：分段指示条滑动 + 内容交叉淡入；按钮状态层/涟漪/轻缩放、选区处于语法时高亮；可见性菜单从按钮缩放展开、图标切换缩放淡入；图片上传占位/进度环/删除收缩（M3）；头像预览遮罩缩放、更换后全站交叉淡入（M3）；标签建议逐项弹入；发布按钮加载 → 成功勾形。
  6. 卡片：悬停抬升 -2px + 阴影；按下水波；展开全文平滑展开/收起；**右上操作组**：状态层、Tooltip ~500ms 淡入上移、轻缩放 + 涟漪、置顶填充旋转 + 列表 FLIP、复制链接对勾形变 ~1.5s 复原 + Toast、编辑时操作组淡出、删除确认后收缩淡出 + FLIP 补位。
  7. 表情反应：选择器由按钮缩放弹出、逐项错峰；选中弹跳、计数滚动、底色扩散；取消反向。
  8. 灯箱：共享元素放大、遮罩淡入模糊、medium→full 淡入不闪、手势缩放平移跟手、下滑关闭跟手、边界回弹、关闭回原缩略图或收向中心。
  9. 主题与取色：View Transitions 圆形揭示（从点击控件 `clip-path: circle()` 扩散）或交叉淡入；`theme-color` 与占位色同步。
  10. 导航与浮层：Rail 指示胶囊滑动；头像下拉菜单（桌面 150ms 悬停防抖、向右下缩放淡入、菜单项 20ms 错峰、触屏点击）；手机搜索框原地展开；**站内切换过渡按 3.17 的「过渡动画」：后台页签 Shared Axis X 方向平移，前台页面 Fade Through，所有替换都可见、可打断**；Dialog 0.92→1；Menu 从锚点缩放；Switch 滑块回弹；Snackbar 滑入；回到顶部淡入、平滑滚动。
  11. 状态反馈：MD3 状态层与水波；表单校验错误淡入 + 轻抖；进度与成功/失败反馈；标签筛选与热力图日期筛选 FLIP 重排。
  12. 热力图：进入视口按周列 8ms 阶梯淡入 + 0.92→1 缩放（每格 180ms，仅一次）；悬停放大 1.15 + tooltip；选中描边 + 涟漪；日期筛选胶囊缩放进入；换色随变量过渡。
  13. 头衔：切换佩戴时新胶囊弹性缩放 + 勾选形变、旧预览缩淡出、名字行 2px 位移；「管理头衔」对话框从按钮缩放淡入、行 20ms 错峰、勾选轻弹、保存后列表胶囊交叉淡入。
  14. 无动画场景：RSS/打印不加载动画脚本；打印样式展开全文并隐藏 FAB/浮层。
- 技术：CSS 变量 + Transitions/Animations + WAAPI + 自写 FLIP helper + View Transitions（含 3.17 pjax 的同文档 View Transitions）；不引重型动画库与外部 CDN；`will-change` 仅动画期间添加；中端手机 60fps。

### 3.14 RSS 与导出
- `GET /feed.xml`：Atom 1.0，`Content-Type: application/atom+xml; charset=utf-8`；最新 20 条**公开**笔记；纯文字 HTML（不内嵌图片，图片以「〔图片〕」占位）；作者显示名/用户名、`updated`、链接 `/m/{id}`；`?tag=` 可选；`Cache-Control: public, max-age=300`；全量 XML 转义。
- ZIP 导出见 3.10。

### 3.15 一键安装与管理脚本（核心交付）
- **`install.sh`（随仓库发布）**：用法 `curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash`（也支持下载后 `sudo bash install.sh`；脚本自身安装为 `/usr/local/bin/jotty`）。
- **菜单**：安装后在任何目录输入 `jotty`（root / `sudo jotty`）打开交互菜单（清屏重绘、输入序号选择、回车返回）：
  ```
  欢迎使用 Jotty 管理脚本
  基础功能： 1 安装 Jotty   2 更新 Jotty   3 卸载 Jotty
  服务管理： 4 查看状态     5 查看/重置登录信息   6 启动   7 停止   8 重启
  配置管理： 9 备份数据    10 恢复数据     11 修改端口   12 放行防火墙端口
  高级选项： 13 更新管理脚本  14 安装/修复 systemd 服务  15 关于
  0 退出脚本
  ```
  未安装时只显示「安装」与「关于/退出」；已安装时显示完整菜单。也支持子命令 `jotty install|update|uninstall|status|info|start|stop|restart|port|backup|restore|firewall|about`。
- **安装流程（自动，不交互提问）**：检查 root、systemd、Linux 与架构（amd64/arm64）→ 检测到已安装则直接进菜单 → 下载最新 Release 二进制与 `SHA256SUMS` 并校验 → 创建系统用户 `jotty`（nologin）与目录 `/opt/jotty`、`/opt/jotty/data`（0700，属主 jotty）、`/opt/jotty/backups` → **随机生成**：端口（20000–29999 中未占用）、用户名（`jotty_` + 4 位随机字母数字）、密码（16 位无歧义字符）、站点地址 `http://<探测到的公网 IP>:<端口>` → 调用 `/opt/jotty/jotty init --data-dir /opt/jotty/data --listen 0.0.0.0:<端口> --site-url <地址> --username <用户名> --password <密码>` → 写 `/etc/systemd/system/jotty.service`（`User=jotty`、`ExecStart=/opt/jotty/jotty serve --data-dir /opt/jotty/data`、`Restart=always`、开机自启、`WorkingDirectory=/opt/jotty`）→ `systemctl enable --now jotty` → 本机探测 `http://127.0.0.1:<端口>/__health` 含 `jotty-health-ok` → 若 ufw/firewalld 处于启用状态则放行该端口 → 写入 `/opt/jotty/install-info.txt`（0600：地址/用户名/密码/端口/时间）→ 打印访问地址、用户名、密码，并提示：**云厂商安全组同样需放行该端口；登录后可在后台修改用户名、密码与端口**。
- **更新**：下载最新 Release + 校验 → 先自动备份 `data/` 到 `/opt/jotty/backups/` → 停服务 → 旧二进制留 `.bak` → 替换 → 启动 → 健康检查；失败自动回滚旧二进制并提示；数据不动，启动时自动迁移。
- **卸载**：醒目警告「将删除 `/opt/jotty` 全部内容（程序、数据库、全部笔记、图片、头像、配置、备份）以及 systemd 服务与 `/usr/local/bin/jotty`，不可恢复」；**必须手动输入 `delete`（完全匹配）才执行**，输入其他内容或直接回车即取消；执行后停用并删除服务、删除 `/opt/jotty` 与 `/usr/local/bin/jotty`、`daemon-reload`，若之前放行过防火墙端口一并关闭（可选）。
- **菜单其他项**：查看状态（服务状态、监听端口、数据目录、磁盘占用、版本）；查看/重置登录信息（读 `install-info.txt` 显示地址/用户名/端口；重置密码调 `jotty passwd` 并更新文件）；启动/停止/重启走 `systemctl`；备份/恢复调 `jotty backup` / `jotty restore`；修改端口改写 `config.json` 的 `listen_addr` 并重启服务（校验端口合法且未被占用；提示反代用户同步改反代目标）；放行防火墙端口（ufw/firewalld，无则提示手工）；更新管理脚本（重新拉取最新 `install.sh` 覆盖 `/usr/local/bin/jotty`）；关于（版本/仓库）。
- **二进制子命令**：`jotty serve [--data-dir] [--listen]`（默认；读 `config.json`）；`jotty init ...`（无头初始化）；`jotty passwd --data-dir --username --password`（重置密码并吊销该用户全部会话）；`jotty backup --data-dir --out <zip>`（SQLite 在线备份 + 打包 `uploads/ private_uploads/ avatars/ config.json`）；`jotty restore --data-dir --from <zip>`（停服务状态下校验并还原）；`jotty version`。
- 无脚本的手动方式仍可用：上传二进制到 `/opt/jotty/jotty`，以 `--data-dir /opt/jotty/data` 运行，浏览器访问 `/` 走网页安装向导；面板反代到监听端口并申请 HTTPS。

### 3.16 后续功能（M5，已确认要做，排在 v1 之后）
回收站（`memos.deleted_at` 软删除，保留 7 天，作者/owner 可恢复或彻底删除，彻底删除时清文件）；后台轻量统计（用户/笔记/图片/登录/回收站概览 + 无 Cookie 日 PV/UV：每日盐哈希 IP+UA，不存原 IP，保留 90 天）；PWA（manifest + 仅缓存静态资源的 SW + 离线草稿，绝不缓存 HTML/私有接口）；个人 API Token（仅存哈希、只显示一次，`POST /api/v1/memos`，60 次/小时）；随机漫游 / 那年今日（`/discover`，仅从可见笔记抽取）；邀请码注册、TOTP、ZIP 导入、编辑历史、用户简介（候选）。

### 3.17 无刷新站内导航（pjax，核心体验）
- **原则**：应用外壳（顶栏、侧栏/后台页签、主题、已加载样式与脚本）只加载一次；站内跳转只替换主内容区并同步地址与状态，**不出现整页白屏或整页重载**；仍是 SSR 多页架构 + 渐进增强，不引入 SPA 框架。
- **覆盖范围**：所有同源站内 GET 链接——首页时间线/分页/标签筛选、笔记详情、用户主页与热力图日期筛选、搜索提交与清除、账户设置、编辑页、后台全部页签与列表筛选/分页等。**后台页签（概览 / 站点 / 外观 / 存储 / 成员 / 头衔 / 笔记 / 导出 / 日志 / 系统）切换必须无整页刷新**。
- **整页跳转（不走 pjax）**：退出登录、安装向导提交与安装完成、`/admin/export` 导出下载、`/feed.xml`、媒体/头像 URL、跨域外链、带文件上传的表单、以及任何非 GET 表单提交（POST 后正常 303 跳转）。
- **实现约定**：可替换容器标记 `data-pjax`（前台 `#app-main`，后台 `#admin-main`，页签内容区可再细分）；脚本拦截同源 `<a>` 点击（忽略 Ctrl/Cmd/Shift/中键、`download`、`target` 非 `_self`、`rel=external`、`href` 为 `#`/`javascript:`）；`fetch` 同一 URL（带 Cookie、`Accept: text/html`、`X-Requested-With: pjax`），`DOMParser` 解析后只替换容器，同步更新 `<title>`、顶部导航/页签选中态与只读共享区域，`history.pushState` 更新地址；`popstate` 处理前进/后退并恢复原滚动位置；失败（网络错误/非 2xx/解析失败/返回非预期页面/超时 8s）回退 `location.assign(href)` 整页跳转；连续点击用 `AbortController` 取消旧请求，以最后一次为准；后台页响应不缓存。
- **加载反馈**：请求超过 150ms 才在顶栏下方显示 2px MD3 线性进度条（不确定进度）淡入，完成后淡出；不阻塞点击（可继续点下一个链接）；切换内容用交叉淡入 + 8px 上移（≤250ms），不用整页骨架。
- **过渡动画（v3.5，核心视觉验收）**：所有成功完成的 pjax 替换**必须播放可见过渡，不允许瞬时硬切**（仅 `prefers-reduced-motion: reduce` 时退化为 ≤90ms 淡入或瞬时），且视图切换只作用主内容区（顶栏、后台页签栏、侧栏保持不动、不闪）。
  - **实现**：优先 `document.startViewTransition` 包裹容器替换，用 `:root[data-nav-transition="axis"]` / `[data-nav-transition="fade"]` 切换对应的 `::view-transition-old/new(...)` CSS 动画；不支持 View Transitions 的浏览器用同参数的容器级 CSS/WAAPI 回退（旧内容动画后插入新内容并播进入动画），效果方向与时长一致。旧/新快照统一 `mix-blend-mode: normal`，避免文字重影。
  - **后台页签（Shared Axis X，方向感知，总 300ms）**：按后台页签在导航中的先后顺序——点右侧页签时新内容从右 +32px 滑入 + 淡入（240ms，减速缓动），旧内容向左 −16px 滑出 + 淡出（120ms，加速缓动）；点左侧页签方向相反；浏览器前进/后退、地址栏直达、深层链接按历史方向（push/前进向右、pop/后退向左）；刷新或首屏不做方向动画。页签选中态胶囊/下划线同步滑动（≤200ms），不得晚于内容出现。
  - **前台页面切换（Fade Through，总 300ms）**：旧内容淡出（90ms，线性）→ 新内容淡入 + `translateY(8px→0)`（210ms，减速缓动），几乎无位移缩放；首页→详情、详情→用户主页、用户主页/搜索、账户设置等所有站内 GET 跳转统一用它。列表筛选/分页/标签/热力图日期只做交叉淡入或 FLIP，不做整体横移。
  - **方向判定**：通过点击的 `<a>` 与当前 URL 的关系（后台页签用固定顺序表；同类列表的上一页/下一页可判定向前/向后）；无法判定时退回 Fade Through。
  - **打断与性能**：过渡中再次点击新链接立即取消旧过渡（`transition.skipTransition()` 或直接换内容重播），不排队、不出现旧页滞留；动画期间不触发整页滚动跳动；`will-change` 仅在过渡期间添加；卡片↔详情、缩略图↔灯箱的共享元素（3.13 第 2、8 条）在整页进入与 pjax 两条路径都保持有效。
  - **验收**：在后台依次点「概览 → 外观 → 存储 → 成员 → 概览」能明显看到左右方向滑动；首页点卡片进详情、返回能看到 Fade Through；过渡中再点别处不卡、不叠页；开启系统「减少动态效果」后无位移/缩放；Chrome / Safari / Firefox 当前版本均可见动画。
  - **禁止空白帧（v3.9，硬性）**：过渡期间**任何一帧都不得出现主内容区完全空白**（无任何元素、整块不可见）。旧内容必须保持可见直到新内容已在 DOM 中就位并开始显现；实现上采用**叠放交叉过渡**（新内容先插入并与旧内容同层叠放，旧淡出与新淡入有时间重叠）或 View Transitions 快照叠放，**禁止「先清空容器 → 再渲染 → 再淡入」的顺序**，也禁止旧内容淡出结束后新内容才从 `opacity:0` 起播而中间留空窗。请求较慢（>150ms）时保留旧内容 + 顶栏进度条，不清空主内容区；`prefers-reduced-motion` 降级同样不得出现空白帧（≤90ms 淡入或瞬时替换）。验收：录屏慢放逐帧检查，后台页签切换、前台跳转、列表筛选分页均无空白帧。
  - **禁止串壳（v3.9，硬性）**：pjax 只替换与当前页面**同一套外壳**的主内容区——前台页面只替换 `#app-main`，后台页面只替换 `#admin-main`；若响应文档是另一套外壳（后台页点左侧「首页/搜索/发现/写笔记」等前台链接，或前台页面进入后台），**一律整页跳转**（`location.assign`），不做容器替换。替换前校验响应中目标容器存在且 `body[data-shell]`（`app` / `admin`）与当前一致；只取目标容器内容，**不得**把含侧栏、顶栏、后台页签、页脚的整段结构塞进主内容区；替换后 DOM 中不得同时存在两套侧栏/顶栏/页签/页脚，壳标记在 pjax 期间不得变化（检测到不一致立即回退整页）。验收：不得出现「后台标题 + 后台页签 + 前台侧栏 + 前台时间线/发现空状态」这类混合页面；后台任意页签点前台导航必须整页跳转且后台壳完全消失；前台进入后台同样整页；连续快速切换 20 次、前进/后退均不串壳。
- **状态与可访问性**：主题/种子色不重载、不闪回默认；替换后焦点移到主内容 `h1`（`tabindex="-1"`）或 `main`，`aria-live="polite"` 播报新页面标题；关闭已打开的下拉/弹窗；push 时滚到顶部、pop 时恢复历史滚动；Toast/Flash 在替换后正常显示；表单校验错误原页回显并保留已填内容。
- **后台表单**：保存/删除/重置等 POST 仍是普通表单提交（CSRF 规则不变），成功后 303 回当前页签（可带 Flash 查询参数）；若返回 HTML 且结构匹配则同样走 pjax 替换，保留当前页签与 Toast；校验失败直接渲染带错误与旧值的页面（422/400），不跳走。
- **性能与预算**：不引第三方 pjax/SPA 库，自写脚本 gzip ≤8KB；桌面端可对站内链接做 hover/focus 100ms 预取 GET（仅无副作用页面，内存缓存 ≤30s，不预取导出/退出/媒体）；服务端对 `X-Requested-With: pjax` 可跳过无关区块渲染（可选优化，不强制）。
- **验收**：后台从概览连续切换所有页签无整页刷新（页面启动时写入的标记如 `window.__appBootId` 在切换前后不变，地址栏、选中态与内容同步）；首页→详情→用户主页→返回、标签筛选、搜索、分页、浏览器前进/后退、刷新当前 URL、直接打开深链都正确；表单校验失败保留输入、保存成功显示 Toast 且停留在当前页签；断网或 500 回退整页跳转不卡死；禁用 JS 后所有链接与表单仍可用；键盘与读屏焦点正常；全程无白屏闪烁、主题不闪回默认。

## 4. 权限与安全

### 4.1 权限矩阵
| 能力 | 访客 | user | owner |
|---|---|---|---|
| 浏览公开笔记 / 用户主页 / 搜索 / RSS | ✓ | ✓ | ✓ |
| 浏览「仅登录」 | 404 | ✓ | ✓ |
| 浏览「仅自己」 | 404 | 仅自己的 | 仅自己的（不含他人） |
| 热力图统计 | 仅公开 | 公开 + 仅登录 | 同上；本人含仅自己，不含他人仅自己 |
| 表情反应 | 仅公开（开关开时） | 可见笔记 | 可见笔记 |
| 发布 / 上传 / 编辑 / 置顶 | ✗ | 仅自己的 | 仅自己的 |
| 删除笔记 | ✗ | 仅自己的 | 自己的 + 可见范围内他人（不含他人仅自己） |
| 账户设置 / 改用户名 / 改密 / 头像 / 佩戴头衔 | ✗ | ✓（自己的；头衔仅限已授予） | ✓（头衔任意） |
| 后台、站点/外观/系统设置、成员管理、头衔库与授予、全站导出 | ✗ | ✗ | ✓（不可操作 owner 自身） |
| 修改配额 / 查看全站占用 | ✗ | ✗ | ✓ |
| 回收站 / API Token（M5） | ✗ | 仅自己的 | 全部 |

### 4.2 安全基线
- **安装安全**：仅未安装态可用；单进程互斥 + 事务 + 唯一约束只能建一个 owner；任何参数不能指定 role；`config.json` 0600 原子写入，`data/` 0700 且属主为运行用户；安装完成后 `/install` 系列一律 404。
- **鉴权与归属**：中间件每请求从库读当前用户（不信任会话缓存 role）；写操作校验归属；不接收前端 `user_id`；头衔只读不参与权限；SQL 全参数化，`LIKE` 转义，错误不暴露 SQL；统一 `visibleTo`，热力图/主页/`?date=`/搜索禁止绕过；`date` 严格校验 `YYYY-MM-DD` 且在近 12 个月。
- **所有者保护**：owner 不可删除/禁用/降级（无修改 role 入口）；事务内复查；`/owner/recover` 需 `recovery_token`（常量时间比较，默认禁用，5 次/小时）。
- **会话与 Cookie**：见 3.2；`session_secret` 用于访客 Cookie 等签名；`config.json` 不进 Git、不写日志。
- **客户端 IP**：默认只取对端地址；仅当来源在 `trusted_proxies` 时才解析 `X-Forwarded-For` 最右侧可信跳；反代需覆盖写入该头。
- **限流**：登录失败 5 次/IP 锁 15 分钟；注册 3 次/小时；反应 30 次/分；发帖 20/时、上传 40/时、头像 10/时、头衔切换 20/时；媒体与头像共用 60/分、600/10 分/IP；`rate_limits` 用 `INSERT ... ON CONFLICT(rate_key) DO UPDATE` 原子自增（窗口过期同语句重置）；超限 429 + `Retry-After`。
- **XSS**：Markdown 禁用原始 HTML + bluemonday 白名单；拒绝 `javascript:` 等协议；外链 `rel="noopener noreferrer"`；模板全转义（用户名、显示名、头衔、站点设置、备案号、RSS XML、JSON）；后台无存储型 XSS。
- **CSRF**：所有非 GET 校验 Session 内随机 Token + Origin/Sec-Fetch-Site。
- **响应头**：CSP（`default-src 'self'`、`script-src 'self'` + nonce、`style-src 'self' 'unsafe-inline'`、`img-src 'self' data: blob:`、`frame-ancestors 'none'`、`base-uri 'self'`、`form-action 'self'`）、`X-Content-Type-Options: nosniff`、`Referrer-Policy: strict-origin-when-cross-origin`、`Permissions-Policy`；媒体/头像额外 `Cross-Origin-Resource-Policy: same-origin`；HTTPS 强制 + HSTS。
- **上传与媒体**：见 3.6；文件只写数据目录；`data/` 不被任何路由或反代静态映射暴露；未知路由 404；错误日志写 stdout / `data/logs/`，错误页不含堆栈/路径/SQL。
- **导出/备份**：仅 owner、二次确认、CSRF；导出临时文件下载后即删；备份含密钥与非公开图片需妥善保管；`data/` 一致性备份禁止直接拷贝运行中的 `app.db`。
- **隐私**：公开笔记与图片所有人可见，README 提示勿公开敏感信息；头像为公开资料；非公开永久链接 404；媒体 URL 不可站外使用。

## 5. 技术栈

| 层 | 选型 |
|---|---|
| 语言 | Go ≥ 1.22（CI 建议最新稳定版）；单二进制 `CGO_ENABLED=0`，交叉编译 linux amd64/arm64；无运行时依赖 |
| HTTP | 标准库 `net/http` + `chi`（或 1.22 ServeMux）；`html/template` + `embed` 内嵌模板与静态资源；中间件：安全头/CSP nonce、会话、CSRF、限流、owner |
| 数据库 | `modernc.org/sqlite` + `database/sql`；WAL、`foreign_keys=ON`、`busy_timeout=5000`、`synchronous=NORMAL`；`schema_migrations`；写操作用 `BEGIN IMMEDIATE` 短事务 |
| 图片 | 标准库 `image/*` + `x/image/webp`（解码）+ `x/image/draw`（缩放）+ `gen2brain/webp`（纯 Go 编码，无需 cgo）；`archive/zip` 导出 |
| Markdown | `yuin/goldmark`（GFM 表格/删除线/任务清单，禁用原始 HTML）+ `microcosm-cc/bluemonday` + 自写上标/下标扩展 |
| 认证 | `sessions` 表 + `golang.org/x/crypto/argon2`；Cookie 令牌 `crypto/rand` |
| 前端 | Go 模板 + 原生 JS 模块（ES Modules）+ 手写 CSS（MD3 Token），`embed` 内嵌带内容哈希查询串；无 SPA、无前端构建；动效 CSS + WAAPI + View Transitions；图标本地内联 SVG；动态取色 `@material/material-color-utilities` 本地打包 |
| RSS / 导出 | `encoding/xml` 写 Atom；`archive/zip` 流式导出 |
| 配置 | `data/config.json`（0600）：`app_env`、`app_url`、`listen_addr`、`session_secret`、`recovery_token`、`trusted_proxies`、`timezone`；`--data-dir` / `--listen` 可覆盖；环境变量 `JOTTY_DATA_DIR` 可选 |
| 部署 | GitHub Actions 交叉编译 → Release（二进制、`SHA256SUMS`、`jotty.service`、`install.sh`）；一键脚本安装/更新/卸载；也兼容 1Panel/宝塔面板进程守护 + 反代 + HTTPS 或 systemd + Caddy |

## 6. 数据模型（SQLite）

通用：主键 `INTEGER PRIMARY KEY`；所有 `*_at` 存 UTC ISO-8601 文本 `YYYY-MM-DDTHH:MM:SSZ`（字典序即时间序）；布尔 `INTEGER` 0/1；枚举用 `TEXT` + 应用层校验；外键显式 `ON DELETE CASCADE / SET NULL`；迁移在启动时按 `schema_migrations.version` 升序在事务内执行；建表顺序 `titles → users → user_titles → sessions → memos → memo_images → reactions → 其余`。

- `users`：`id`、`username UNIQUE COLLATE NOCASE`、`display_name`、`password_hash`、`role`（owner/user）、`status`（active/disabled）、`must_change_password`、`storage_quota_bytes NULL`、`avatar_key NULL`、`avatar_updated_at NULL`、`title_id NULL REFERENCES titles(id) ON DELETE SET NULL`、`created_at`、`updated_at`、`last_login_at NULL`。
- `titles`：`id`、`name UNIQUE COLLATE NOCASE`、`color`（auto/primary/secondary/tertiary/rose/amber/emerald/sky/violet）、`created_at`、`updated_at`。
- `user_titles`：`user_id`、`title_id`、`granted_at`、`granted_by NULL`；PK `(user_id, title_id)`；索引 `(title_id)`。
- `sessions`：`id`、`user_id`、`token_hash UNIQUE`、`created_at`、`last_seen_at`、`expires_at`、`revoked_at NULL`；索引 `(user_id)`、`(expires_at)`。
- `memos`：`id`、`user_id`、`content`、`visibility`（public/login/private）、`pinned`、`created_at`、`updated_at`、（M5）`deleted_at NULL`；索引 `(created_at)`、`(pinned, created_at)`、`(user_id, created_at)`、`(visibility, created_at)`。
- `memo_images`：`id`、`user_id`、`memo_id NULL`（NULL = 待发布）、`storage_scope`（public/private）、`base_key UNIQUE`、`mime`、`width`、`height`、`dominant_color`、`size_bytes`、`medium_size_bytes`、`thumb_size_bytes`、`created_at`；索引 `(memo_id)`、`(user_id, created_at)`、`(storage_scope)`。
- `reactions`：`id`、`memo_id`、`emoji`、`actor_key`、`created_at`；`UNIQUE (memo_id, emoji, actor_key)`。
- `settings`：`setting_key PK`、`value`、`updated_at`；键：`site_title`、`site_subtitle`、`footer_note`、`icp_number`、`police_number`、`registration_open`、`allow_anon_reactions`、`allow_indexing`、`default_theme`、`default_seed_color`、`allow_theme_switch`、`default_user_quota_bytes`、`media_rate_per_min`、`media_rate_per_10min`。
- `login_attempts`（`ip`、`username NULL`、`success`、`created_at`；索引 `(ip, created_at)`）、`rate_limits`（`rate_key PK`、`window_start`、`count`）、`admin_logs`（`id`、`user_id NULL`、`action`、`detail`、`ip`、`created_at`）、`schema_migrations`（`version PK`、`applied_at`）。
- M5 预留：`api_tokens`（`user_id`、`name`、`token_prefix`、`token_hash UNIQUE`、`last_used_at`、`revoked_at`、`created_at`）；`stats_daily`（`date PK`、`pv`、`uv`）；`stats_uv_hashes`（`date`、`hash`，`UNIQUE(date, hash)`）。
- 外键只清行数据；**图片/头像文件由应用层在删笔记、删图、删用户、换头像时同步删除**；删用户级联删其笔记、图片、反应、会话、授予记录、令牌，`admin_logs.user_id` 置空。
- 并发：写操作短事务；配额复核、owner 保护、头衔撤销用 `BEGIN IMMEDIATE`；`SQLITE_BUSY` 短暂重试 ≤2 次；事务内不做转码。

## 7. 里程碑（UI 优先）

### M1 — 全站 UI 预览 + 一键安装脚本 + 系统闭环
**先做完所有界面**，用内置演示数据把整站跑起来，在真机上看布局、配色与动效；同时把安装脚本与系统管理做实。
- 工程：`go.mod`、`cmd/jotty/main.go`、`chi`、`html/template` + `embed`、配置加载、SQLite 打开/PRAGMA/迁移框架（**全部表一次建好，含 `titles`/`user_titles`/`avatar_key` 等**）、子命令 `serve / init / passwd / backup / restore / version`、`/__health`。
- 真实可用：网页安装向导 + `jotty init`（写 `config.json` 0600、建库、建 owner）；登录/登出/会话；账户设置**修改用户名与密码**真实生效；后台「系统」页**修改监听端口**真实生效（运行时重绑、失败回滚）；后台站点设置可读写 `settings`。
- **演示数据（仅渲染用）**：内置一套演示数据集（多作者、20+ 条笔记、若干头衔、反应计数、用户主页热力图、图片占位图/本地 SVG/渐变），使所有页面无需真实写入即可完整浏览；未登录为访客视图，用 owner 账号登录后可见作者视图与全部后台页面；发布/上传/反应/注册在 M1 只做界面与视觉反馈（提示演示模式），不要求持久化。
- **UI 全量**：按 3.1–3.13 实现全部页面与组件——首页时间线（内联编辑器、格式工具栏、可见性菜单、头像菜单、搜索框、日期分组、长文折叠、卡片右上图标组、表情条、页脚）；详情 `/m/{id}`；用户主页 + 热力图；搜索页；发现页；登录/注册页；账户设置（用户名/密码/显示名/头像/我的头衔/配额显示/令牌区块）；后台（概览/站点设置/外观/成员/头衔/笔记/导出/日志/系统）；安装页；404/403/500；灯箱、Dialog、Menu、Tooltip、Toast、骨架屏、空状态；三档响应式、明暗、12 预设 + 自定义取色与换色动效、3.13 动效清单全部实现；**3.17 无刷新导航（pjax）外壳与后台页签切换**在 M1 随 UI 一并做出（避免后期返工）。
- **安装脚本**：`install.sh` + `systemd` + `/usr/local/bin/jotty` 管理菜单，按 3.15 实现安装、更新、卸载（输入 `delete` 才执行）、状态/登录信息/重置密码/启停重启/备份恢复/改端口/防火墙/关于；随机用户名、随机密码、随机端口；安装完打印地址与凭据；`jotty` 任意目录可用。
- 注册/登录真实流程、协议与限流可在 M2 补齐；M1 登录只接受真实 owner 账号。
- **验收**：干净 Debian/Ubuntu VPS 执行安装命令后，脚本输出地址/用户名/密码；浏览器能打开首页、登录 owner 后能走遍全部页面与后台；手机 / 平板 / 桌面布局无溢出、页脚紧凑单行、顶栏操作区靠右、卡片 4 图标单行、编辑器折叠与展开正常；**手机 360px 下全部前台与后台页面、全部弹窗符合 3.12 手机端防溢出规范：无文档级横向滚动、后台满宽无半屏空白、成员管理卡片化、弹窗满宽可内部滚动、「管理头衔」两行布局、FAB 仅时间线显示**；**3.17 pjax 验收通过：后台各页签连续切换无整页刷新（boot 标记不变）、URL/后退/刷新正常、表单校验保留输入、禁用 JS 可回退整页**；`jotty` 在任意目录出菜单；后台改端口、账户设置改用户名/密码后立即生效且重启后保持；`jotty update` 保留数据；`jotty uninstall` 不输入 `delete` 取消、输入 `delete` 后 `/opt/jotty` 与命令全部清理；`go vet` / `go test` / 交叉编译通过。

### M2 — 真实数据核心（接上 M1 的 UI）
- 注册/登录/登出/会话/强制改密/`/owner/recover`；权限与归属校验；`visibleTo` 在时间线、详情、标签、搜索、用户主页、热力图、RSS 全面生效。
- 笔记 CRUD、置顶、可见性切换；Markdown 安全渲染（预览共用）；标签解析/筛选/补全；搜索；分页加载；长文折叠；表情反应（匿名 Cookie + 登录、白名单、限流、开关）；详情页；用户主页与热力图真实 SQL（`date(created_at,'+8 hours')`、`?date=` 筛选）；RSS；CSRF、限流、CSP 与安全头、错误页。
- **验收**：发布/编辑/删除/置顶立即反映在时间线；三档可见性全套 404 校验（含直接请求接口）；访客/登录/作者的热力图条数互不泄露；XSS 用例全部不生效；关闭注册无任何注册入口且 POST `/register` 不建号；CSRF 缺失被拒；登录失败锁定、限流 429；RSS 只含公开笔记且纯文字；所有写操作跨用户越权被拒。

### M3 — 图片与自定义头像
- 上传（选图/粘贴/拖拽）+ 前端压缩；服务端校验、WebP 三档、主色、GIF、剥离 EXIF；`/media/{key}/{variant}` 与 `/avatar/{key}/{variant}` 受控路由（可见性、防直链、CORP、缓存、304、限流、流式）；配额预检 + 事务内复核；待发布图片 24 小时清理；改可见性迁移变体；灯箱接真实图片；自定义头像上传/更换/恢复默认；工具栏图片按钮启用；导出含 `avatars/`。
- **验收**：卡片加载 `thumb`、灯箱按需 `medium/full`；站外嵌入 / 地址栏打开 / 无来源脚本请求均 403；`/data/*`、`/uploads/*` 404；私有图未登录 404；配额超额被拒且纯文字可发；删除立即释放空间并删文件；公开↔私密切换变体迁移且失败回滚；头像更换后全站更新、旧 key 404 且旧目录删除、恢复默认回退首字、超限被拒、不计入配额；GIF 列表静态、灯箱可播放。

### M4 — 后台完整、头衔、导出、安全加固与上线文档
- 站点设置/外观/存储设置落库并生效；成员管理（启禁用、重置密码、删除、配额覆盖、管理头衔）；头衔库 `/admin/titles`、授予对话框、账户设置「我的头衔」、全站头衔胶囊；内容管理；`/admin/export` ZIP；`admin_logs`；系统页完善；备份/恢复命令与文档；安全响应头/CSP/反代与数据隔离复核；3.13 动效逐项打磨与性能实测；README（脚本安装、面板部署、更新回滚、恢复、备份、配额、常见问题、SECURITY 提示）；服务器手测清单。
- **验收**：4.1 权限矩阵逐项通过；头衔创建/编辑/删除/授予/佩戴/撤销/上限/非法输入/越权全部符合 3.9；导出 ZIP 结构完整且不含密码哈希/token；非 owner 访问 `/admin*` 与写接口 403；owner 无法查看或删除他人「仅自己」；CSP 无违规、无外网资源请求；3.13 清单逐项演示通过；备份还原后数据完整；`prefers-reduced-motion` 全量降级；手机真机无明显掉帧；**360/390/412px 下全部后台页面与弹窗仍无横向滚动、无半屏空白、弹窗可滚到底**。

### M5 — 后续功能（3.16）
回收站、后台统计 + 无 Cookie PV/UV、PWA、API Token、随机漫游/那年今日，及候选功能。

## 8. 云服务器与部署核对清单
- [ ] VPS：Linux，2C2G 起，系统盘 ≥20GB，Debian 12/13 或 Ubuntu 22.04/24.04（amd64/arm64 均可）；香港/新加坡/日本（免备案）或内地（备案）；留意续费价
- [ ] 安全组/防火墙：放行 22、80、443；**脚本安装时放行随机应用端口**（仅当直接 IP:端口 访问时）；面板/反代模式则只监听回环且不放行应用端口；时间同步 NTP
- [ ] 两种部署二选一：**脚本直装**（`curl ... | sudo bash`，随机端口 + 随机账号密码，直接 `http://IP:端口` 访问，可后续加反代）；或面板（1Panel/宝塔）进程守护 + 反向代理 + Let's Encrypt + 强制 HTTPS（反代 `client_max_body_size ≥ 16m`，透传 Host / X-Forwarded-For / X-Forwarded-Proto）
- [ ] 反代只做纯反代，**不得**把 `/opt/jotty` 或 `data/` 配成 `root` / `alias`；面板改强密码 + 安全入口，不装用不到的服务
- [ ] 备份：`jotty backup` 或面板计划任务每日备份 `data/`，文件放服务器外（异地/下载）；`data/` 权限 0700，运行用户 `jotty`，`config.json` 0600
- [ ] 域名：A/AAAA 解析到服务器 IP，DNS 生效后再签证书；不启用 HTTPS 时 `Secure` Cookie 需按实际 scheme 处理（建议尽快上 HTTPS）

## 9. 默认值（未另行回复即按此执行）
1. 表情白名单固定 24 个；每条 ≤4 图；变体 `thumb` 480 / `medium` 1080 / `full` ≤2048（WebP），`full` 单张 ≤1.5MB；GIF 原图 ≤5MB + 静态缩略图；单图输入 ≤10MB、≤4000 万像素。
2. 默认 `robots: noindex`（后台可开）；页脚/README 提示勿公开敏感信息。
3. 时间：库内 UTC ISO-8601 文本；展示相对时间 + 悬停/点开绝对时间，按浏览器时区；时间线日期分组按浏览器自然日；热力图按 `Asia/Shanghai`（`date(created_at,'+8 hours')`）。
4. v1 删除即时永久（二次确认并清文件）；M5 改回收站保留 7 天。
5. 主题偏好存 localStorage；默认种子色 `#6750A4`；预设 12 色；默认允许访客切主题与换色。
6. 用户名 2–20、密码 8–72、显示名 1–40；密码优先 argon2id（m=64MB,t=2,p=2）；会话 30 天；登录失败 5 次锁 15 分钟；注册 3 次/小时；恢复页 5 次/小时。
7. 安装：`data/config.json` 不存在或库中无 owner 即安装态；`/`、`/install`、`/install.php` 直出安装页；`/__health` 返回 `jotty-health-ok`；已安装后 `/install*` 404；被抢注则删 `data/` 重装。
8. 匿名反应默认开启；登录按账号、匿名按 `jotty_visitor` Cookie；反应限流 30 次/分/IP；单条最多 20 种表情。
9. 新笔记默认公开；不可见资源一律 404；长文折叠阈值约 12 行或 600 字。
10. 图片全部本地、无直链；公开 `data/uploads/`、私有 `data/private_uploads/`；唯一出口 `/media/{base_key}/{variant}`；头像出口 `/avatar/{avatar_key}/{variant}`；`/data/*`、`/uploads/*` 一律 404。
11. 防盗链严格：媒体只接受同源图片加载上下文（Sec-Fetch 或同源 Referer），否则 403；公开图 `private, max-age=31536000, immutable` + ETag/304，私有图 `private, no-store`；媒体/头像 IP 限流 60/分、600/10 分。
12. 加载策略：列表 `thumb`、单图/灯箱初始 `medium`、放大再加载 `full`；GIF 点击才播放；全部懒加载 + 主色占位。
13. 配额：普通用户 200MB（全部变体字节之和，含待发布、不含头像）；owner 不限；上传前预检 + 写后复核；发帖 20/时、上传 40/时、头像 10/时、头衔切换 20/时；待发布图片 24 小时清理。
14. 头像：输入 ≤5MB、GIF 取首帧、居中裁切、输出 96/256 WebP，存 `data/avatars/{avatar_key}/`；未设置/失败回退显示名首字 + 稳定色；更换/恢复/删用户清旧文件；导出含 `avatars/`。
15. 头衔：名称 1–12 字符、9 色、全站上限 50、不设每人持有上限；顺序「显示名 → 头衔胶囊 → 站长 → @用户名」；顶栏芯片不放头衔，三端统一仅圆形头像（不显示显示名、头衔、站长标识）；头像下拉菜单头部按该顺序分两行显示（第一行 显示名 + 头衔胶囊 + 站长标识，第二行 @用户名）；RSS/搜索不含头衔。
16. 热力图：仅用户主页；53 周 × 7 天周一起始；色阶 0 / 1–2 / 3–4 / 5–7 / ≥8；摘要「近一年 N 条 · 最长连续 M 天 · 当前连续 K 天」；点击日期 `?date=` 筛选；空数据全灰网格；手机横向滚动。
17. 卡片操作：右上角 4 个图标（复制链接/编辑/置顶/删除），访客 1 个、作者 4 个、owner 对他人 2 个；无「永久链接」按钮；点击时间进详情；卡底无文字操作栏；手机 34px 视觉 + ≥40px 热区、单行不折叠。
18. 首页编辑器：桌面/平板常驻展开，手机折叠「写点什么…」原地展开；工具栏顺序 B、I、S、H、x²、x₂、引用、代码、链接、图片（M3 起显示）、无序、有序、任务、分割线、表格；不提供下划线 U；H 在 H2→H3→正文循环。
19. 顶栏：左站点名、右操作区整体右对齐；中间搜索框内嵌图标按钮；登录 + 注册（仅开放注册时）或头像芯片；账户设置/后台/退出只在头像芯片菜单。
20. 页脚：紧凑单行纯文字（约 40–56px 高），无大块留白/固定高度/装饰容器；备案号留空不占位。
21. 动画 Token：微交互 100–200ms、标准 250–350ms、共享元素 350–600ms、列表 40ms × 最多 8 项；`prefers-reduced-motion` 全量降级；动效为 v1 核心验收项，不可后补跳过。
22. ZIP 导出仅 owner；含非公开笔记与全部图片变体/头像，不含密码/token 哈希；下载后即删临时文件。
23. 备份固定为整个 `data/` 目录的一致性备份（`jotty backup` 产 zip，含 `config.json`、`app.db` 在线备份、`uploads/`、`private_uploads/`、`avatars/`）；恢复 = 停服务 → 还原 → 启动；备份不放 Web/数据目录。
24. 脚本安装默认 `/opt/jotty`：二进制 `/opt/jotty/jotty`，数据 `/opt/jotty/data`，备份 `/opt/jotty/backups`，运行用户 `jotty`，systemd `jotty.service`，凭据文件 `/opt/jotty/install-info.txt`（0600）；随机端口 20000–29999、用户名 `jotty_` + 4 位、密码 16 位；卸载必须输入 `delete`。
25. `config.json`：`app_env=production`、`app_url`、`listen_addr`（手动默认 `127.0.0.1:8080`，脚本安装 `0.0.0.0:<随机端口>`）、`session_secret`（≥64 hex）、`recovery_token=""`、`trusted_proxies=["127.0.0.1","::1"]`、`timezone="Asia/Shanghai"`；0600 原子写入。
26. M5：回收站 7 天；统计保留 90 天，UV 哈希次日清理；API token 60 次/小时；SW 不缓存 HTML/私有接口。
27. 手机端适配（v3.3，硬性）：360/390/412px 下任何页面与弹窗无文档级横向滚动、无半屏空白；后台宽列表卡片化、标签导航单行横向滚动；弹窗 `min(100vw - 24px, 420px)`、`calc(100dvh - 48px)` 内滚；「管理头衔」两行布局 + 中文颜色名；禁止整页缩放适配；FAB 仅时间线显示。
28. 无刷新导航（v3.4）：站内 GET 跳转与后台全部页签切换走 pjax（只换 `#app-main` / `#admin-main`，更新 URL/标题/选中态），进度条延迟 150ms、失败或禁用 JS 回退整页；退出、安装提交、导出下载、外链、文件上传、POST 表单走整页；pjax 脚本自写、gzip ≤8KB。
29. 操作行与下方提示框间距（v3.7，硬性）：任何表单保存/操作按钮行与其下方提示/警告/说明框之间 ≥16px，不得贴靠；字段→操作行、操作行→提示框均为 16–24px。
30. 按钮内容居中（v3.8，硬性）：所有按钮（含图标+文字）内容作为整体水平垂直居中，左右 padding 对称，无文字偏右贴边或单侧大留白；「新建头衔」为验收点。
31. 按钮居中排查（v3.9，硬性）：按钮内不得有透明/零宽/隐藏图标或空白文本节点、伪元素占位参与布局；不需要图标就不渲染；左右可见留白差 ≤2px。
32. 站点地址一键按钮（v3.9，硬性）：「改为 https://当前域名」点击后必须真实提交并落库（loading → 写库 → 输入框更新 + 黄条消失 + Toast），刷新不反弹；不得只有点击动画。
33. 过渡无空白帧（v3.9，硬性）：pjax 过渡任何一帧主内容区都不得完全空白；新内容先就位再交叉过渡，禁止先清空再渲染；慢请求保留旧内容 + 进度条。
34. pjax 不串壳（v3.9，硬性）：前台只换 `#app-main`、后台只换 `#admin-main`；响应外壳与当前不一致时整页跳转；不得出现两套侧栏/顶栏/页签共存或后台壳内渲染前台内容。

## 10. 风险与边界
- **安装抢注**：网页安装向导无口令保护，部署启动后应立刻打开完成安装或使用脚本安装；若被抢注，卸载重装（删 `data/`）。
- **数据目录隔离**：`data/` 不在任何反代 `root`/`alias` 下；脚本模式直接暴露随机端口时建议尽快配置 HTTPS（或后续加反代）；`config.json` 0600、`data/` 0700、运行用户非 root；面板反代需核对不把 `/opt/jotty` 当网站根。
- **可见性是最大回归点**：所有查询必须走 `visibleTo`，热力图/搜索/媒体/反应/RSS 专项越权测试。
- **受控媒体兼容性**：依赖 `Sec-Fetch-*` / `Referer` 与 CORP，极旧 WebView 可能被误拒；站外无法直链图片、RSS 无图属预期。
- **带宽与 CPU**：VPS 带宽有限，靠三档变体、懒加载、GIF 点击播放、强缓存/304、媒体限流缓解；Go WebP 转码是峰值点，1C1G 或并发达 4 张 2048px 需注意。
- **磁盘**：变体约占原图 1.3–1.5 倍；配额按全部变体计；开放注册可被刷配额，靠限流 + 关闭注册 + 禁用/删用户兜底；WAL 与备份也占磁盘。
- **SQLite 单写入者**：短事务 + `busy_timeout` + 重试 + 限流足够本站量级；不提供 MySQL 迁移。
- **脚本风险**：需 root 与 systemd；自动放行防火墙端口后暴露公网，随机密码仅打印一次并存 `/opt/jotty/install-info.txt`（可从菜单查看/重置）；卸载不可恢复必须输入 `delete`；更新失败自动回滚二进制，迁移只向前，破坏性迁移前先备份。
- **动画与浏览器差异**：View Transitions / scroll-driven / `@property` 渐进增强；低端机降级；共享元素与灯箱手势需真机验证。
- **注册滥用与找回**：无邮箱验证，靠限流/关闭注册/禁用兜底；普通用户忘记密码只能 owner 重置；动态取色不能读取手机壁纸。
- **头衔防冒充**：不改变权限；治理上避免「官方/管理员/站长」等名称；纯文本转义 + 颜色白名单映射；后台固定提示「头衔仅作展示，不代表任何权限」。
- **M5 预留风险**：API Token 泄露、SW 误缓存、回收站图片仍占磁盘。

## 11. 变更记录
- **v3.9（2026-12-18）**：**实机 bug 修正**——① 按钮居中补「隐藏占位排查」（透明/零宽图标、空白文本节点、伪元素占位一律清除，留白差 ≤2px）；② 站点地址「改为 https://当前域名」一键按钮必须真实提交落库并回显（loading → 写库 → 输入框更新 + 黄条消失 + Toast，刷新不反弹），禁止只有点击动画；③ pjax 过渡**禁止空白帧**（新内容先就位再交叉过渡，禁止先清空再渲染；慢请求保留旧内容 + 进度条）；④ pjax **禁止串壳**（前台只换 `#app-main`、后台只换 `#admin-main`，外壳不一致整页跳转，不得出现后台壳内渲染前台内容或两套侧栏/页签共存）；同步 3.10、3.17、§9 第 31–34 条、§12。
- **v3.8（2026-12-18）**：**按钮对齐修正**——全站按钮（filled / tonal / outlined / text / 图标按钮，含「新建头衔」等）内容必须水平 + 垂直居中，图标 + 文字作为整体居中、左右 padding 对称，禁止文字偏右贴边或单侧大留白；同步 3.10、§9 第 30 条、§12 版本引用。
- **v3.7（2026-12-18）**：**间距修正**——后台表单按钮行与其下方提示/信息框（3.10 表单操作区、系统页「修改监听地址」等）之间必须留 ≥16px，禁止贴靠；表单纵向节奏统一为字段 → 操作行 → 下方提示各 16–24px；同步 §9 第 29 条。
- **v3.6（2026-12-18）**：**实机细节修正**——① 后台表单操作区（3.8）：禁止整宽空卡片包一个右对齐按钮，改为无卡片按钮行 / 紧凑粘性栏（桌面右对齐、手机主按钮全宽），各设置页只提交本页；② 站点地址（3.8 站点设置）：探测优先受信代理头 → Host，预填标注可改，IP/内网/http 或与当前域名不一致时顶部黄色提示 + 一键改为当前 https 域名，禁止静默写入 IP:端口，复制链接/RSS 统一读 `app_url`；③ 顶栏（3.1）：搜索框内只保留右端一枚放大镜提交按钮，右侧操作区不再放独立搜索图标，顶栏最左不放多余 logo/折叠按钮；④ 账户设置（3.2）：个人资料预览显示名与用户名相同时不重复 `@用户名` 并补「站长」标识，owner「不限」不显示满格配额条，label 与帮助文案不重复；⑤ 表单控件（3.8）：桌面保存按钮不通栏全宽、输入框使用 MD3 token 禁止纯黑底。
- **v3.5（2026-12-18）**：**细化切换动画（3.17 过渡动画）**——要求所有 pjax 替换必须有可见过渡、不允许瞬时硬切；后台页签改为方向感知的 Shared Axis X（新页按左右顺序 +32px 滑入、旧页 −16px 滑出，总 300ms，前进/后退按历史方向）；前台页面统一 Fade Through（淡出 90ms + 淡入上移 8px 210ms）；不支持 View Transitions 时用同参数 CSS/WAAPI 回退；过渡可打断、页签指示同步滑动、reduced-motion 降级；同步 3.13 第 10 条、3.17、§11、§12 版本引用。
- **v3.4（2026-12-18）**：**新增 3.17 无刷新站内导航（pjax）**——站内 GET 链接与后台全部页签切换只替换主内容区、更新 URL/标题/选中态，不整页重载；同文档 View Transitions 过渡、150ms 延迟进度条、后退/刷新/深链/表单校验回显、失败与无 JS 回退整页；同步 §1 决策表、3.13 技术行、M1 UI 与验收、§9 第 28 条、§12 开头指令。
- **v3.3（2026-12-18）**：**手机端防溢出与后台适配规范**——新增 3.12 硬性条款：后台页面 `<600px` 单列满宽（修复只占左半屏/右侧留白）、宽表改卡片列表、后台标签导航单行横向滚动、弹窗满宽可内滚、「管理头衔」两行布局 + 中文颜色名、FAB 仅时间线显示、360/390/412px 验收矩阵；同步 3.9、3.10、M1/M4 验收、§9 第 27 条、§12。
- **v3.2（2026-12-18）**：顶栏头像芯片「仅圆形头像、不显示显示名/头衔/站长标识」从手机端扩展到**三端统一**（桌面 36–40px、平板 Rail 底部头像同）；头衔与站长标识只在头像下拉菜单头部两行显示；同步 3.1、3.9、3.10 平板/桌面行、§9 第 15 条。
- **v3.1（2026-12-18）**：手机端顶栏头像芯片只保留圆形头像（去掉显示名、头衔与「站长」标识）；头像下拉菜单头部固定为两行（第一行 显示名 + 头衔胶囊 + 「站长」标识，第二行 `@用户名`）；同步 3.1、3.9、3.10、§9 第 15 条。
- **v3.0（2026-12-18）**：**精简重写 + 项目定名 Jotty（小记）+ UI 优先 + 一键安装脚本**——删除历次版本补丁式行文与细节重复（94k → 约 30k 字符）；里程碑改为「M1 全站 UI（演示数据）+ 安装脚本/系统闭环 → M2 真实数据 → M3 图片头像 → M4 后台/头衔/导出/验收/文档 → M5 后续」；新增 3.15 一键脚本（`curl | bash` 安装、`jotty` 菜单、更新/卸载需输入 `delete`、随机用户名/密码/端口、systemd、备份恢复）；新增 `jotty` 子命令（`serve/init/passwd/backup/restore/version`）；新增账户设置改用户名、后台系统页改端口并运行时生效；名称统一为 Jotty（`/opt/jotty`、`jotty.service`、`jotty-health-ok`、`jotty_visitor`）。
- **v2.0（2026-12-18）**：技术栈改为 Go 单二进制 + VPS + 纯 Go SQLite；安装向导极简化；配置改 `data/config.json`。
- **v3.0 之前（2026-12-17）**：早期版本已归档；期间确定的功能（三档可见性、受控媒体路由、WebP 三档、配额限流、自定义头像、卡片操作改版、热力图、头衔系统、MD3 动效清单、多端布局、安装向导、页脚与顶栏细节）均已并入正文，旧条目不再保留。

## 12. 执行交接说明（给新会话）

- **唯一需求来源**：本文件（SPEC v3.9）。开工前完整阅读第 1–12 节；实现中如遇矛盾先按最严格安全解释执行并更新本文件。
- **工作区**：`C:/Users/Linyumoe/WorkBuddy/2026-12-17-19-26-06/`（只含本 SPEC）。新仓库建议 `Linyumoe/jotty`（用户创建并授权推送，凭据不进聊天/仓库）；从零开始。
- **开发与验证**：本地只需 Git（Windows，不要求本地 Go）。GitHub Actions 每次 push/PR：`go vet ./...`、`go test ./...`（`httptest` 覆盖 3.15 脚本相关后端：`init`、`passwd`、`backup/restore`、`/__health`、安装向导、端口重绑等）、`CGO_ENABLED=0 go build` 交叉编译 `linux/amd64` 与 `linux/arm64`；打 tag 触发 Release：`jotty-linux-amd64`、`jotty-linux-arm64`、`SHA256SUMS`、`jotty.service`、`install.sh`。测试用临时目录作 `--data-dir`，不写仓库。
- **部署方式**：① 一键脚本（3.15）装到 `/opt/jotty`，随机端口直连，或之后加反代；② 手动上传二进制 + 1Panel/宝塔进程守护 + 反代 + Let's Encrypt（启动命令 `/opt/jotty/jotty serve --data-dir /opt/jotty/data`，工作目录 `/opt/jotty`）；③ systemd + Caddy 也可。README 写全三种。
- **服务器现状**：目标为自购 VPS（2C2G，香港/新加坡/日本，Debian/Ubuntu）+ 域名 `www.malaoer.top`（未备案）。开发可先用 CI 与本地测试推进，不阻塞于服务器到位。
- **执行节奏**：严格按 M1 → M2 → M3 → M4 → M5，一次只做一个里程碑。每个里程碑先给计划、验收项与手测清单，完成后 CI 全绿 + 用户手测确认，再更新本文件顶部状态与变更记录后进入下一里程碑。M1 要把 UI 与动效一次做到位，不要留到 M4「以后再美化」。
- **代码约定**：`git init`；提交按里程碑；`.gitignore` 排除 `data/`、`jotty`、`dist/`、备份与临时导出；`data/` 配置、数据库、图片绝不提交。
- **报告格式**：完成项、CI 结果、二进制/安装命令获取方式、服务器手测清单、逐条验收结果、未解决风险、下一里程碑入口。
- **新会话可直接使用的开头指令**：「先完整阅读 `SPEC.md`（本版 v3.9，重点 §3、§7 M1、§9、§12），按 **M1** 里程碑用 **Go** 从零实现项目 **Jotty（小记）**：技术栈 Go ≥ 1.22 + chi + html/template + embed + `modernc.org/sqlite`（纯 Go SQLite，WAL，无 cgo），单二进制，子命令 `serve/init/passwd/backup/restore/version`，默认监听 `127.0.0.1:8080`、`--data-dir` 默认 `./data`。**M1 的核心是先把全站 UI 做完**（按 3.1–3.13 全部页面、组件、三档响应式、动态取色、3.13 动效清单，用内置演示数据渲染：首页时间线 + 内联编辑器 + 格式工具栏 + 可见性图标菜单 + 头像芯片下拉菜单 + 搜索框内嵌按钮 + 卡片右上 4 图标组 + 页脚紧凑单行、详情页、用户主页与热力图、搜索、**发现（本次只保留页面空壳与空状态，不填演示内容，真实功能随 M5）**、登录注册、账户设置、后台各页、安装页、错误页、灯箱/Dialog/Toast/骨架/空状态），演示数据下不要求持久化；**同时真实可用**：网页安装向导与 `jotty init`（写 `data/config.json` 0600、建库迁移全部表、建 owner）、登录会话、账户设置修改用户名与密码、后台系统页修改监听端口（运行时重绑、失败回滚）。**同时交付一键安装脚本 `install.sh`**：`curl -fsSL ... | sudo bash` 安装为 `/usr/local/bin/jotty` 管理命令（任意目录输入 `jotty` 出菜单：安装/更新/卸载/状态/查看重置登录信息/启停重启/备份恢复/改端口/防火墙/关于），随机端口（20000–29999）、随机用户名（`jotty_`+4 位）、随机密码（16 位），`jotty init` 等价无头初始化，systemd `jotty.service`（User=jotty，/opt/jotty 与 data 0700），健康检查 `/__health` 返回 `jotty-health-ok`，安装完打印地址与凭据并提示后台可改；**卸载必须手动输入 `delete` 才删除 `/opt/jotty` 全部数据与命令**；更新前自动备份、失败回滚。**顶栏头像芯片按 v3.1/v3.2 三端统一只显示圆形头像（不显示名称、头衔、站长标识），身份与头衔统一放在头像下拉菜单头部的两行（第一行 头像 + 显示名 + 头衔胶囊 + 站长标识（仅 owner），第二行 @用户名），其下才是菜单条目**。**手机端按 3.12 v3.3 硬性规范实现：360px 下无文档级横向滚动、后台页单列满宽无半屏空白、后台宽列表卡片化、标签导航单行横向滚动、弹窗满宽可内滚、「管理头衔」两行布局与中文颜色名、FAB 仅时间线显示**。**站内导航按 3.17 v3.4 实现无刷新 pjax：后台全部页签切换、列表筛选分页、首页→详情→用户主页等站内 GET 跳转只替换主内容区并同步 URL/标题/选中态，配合同文档 View Transitions、150ms 延迟进度条、后退/刷新/深链与失败回退整页，禁用 JS 仍可用**。CI 执行 `go vet` / `go test` 并交叉编译 linux amd64/arm64，Release 产出双架构二进制、`SHA256SUMS`、`jotty.service`、`install.sh`。先给出 M1 实现计划与验收清单，再开始实现并推送 GitHub Actions；并按 v3.5–v3.7 落实：pjax 切换过渡动画（3.17）、后台表单操作区/站点地址探测/顶栏去重/账户设置细节（3.10、3.2、3.1），以及表单操作按钮行与其下方提示框间距 ≥16px（3.10、§9 第 29 条）；全站按钮内容水平垂直居中、图标+文字整体居中、左右 padding 对称（v3.8，§9 第 30 条，「新建头衔」为验收点）；并按 v3.9 修复实机 bug：按钮内隐藏占位清除、站点地址一键按钮真实保存生效、pjax 过渡无空白帧、前后台外壳不串内容（不一致即整页跳转）（§9 第 31–34 条）。不要跳到后续里程碑。」
