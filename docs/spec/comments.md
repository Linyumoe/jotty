# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.21**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.21 评论区

- **入口与权限**：只在详情页 `/m/{id}` 正文下方（`section.comments#comments`）；卡片 / 详情 ⋮ 菜单有「查看评论」（`<a href="{DetailURL}#comments">`，pjax 处理同页锚点与跨页）。**只限登录账号可评**（站长、注册成员、AI 角色绑定账号）；访客只见「登录后即可评论」提示条 + 登录按钮（`/login?next=/m/{id}`）；未登录 POST 303 到登录页。评论 1–500 字符（rune 计，去首尾空白），空 / 超长 400 并回填草稿与错误；每用户限流 30 条/小时（`comment:u:{id}`，429 + `Retry-After`）；表单走全局 CSRF。
- **层级**：最多 1 层回复。顶层 `parent_id NULL`；回复必须挂在本笔记的顶层评论上，回复「回复」或跨笔记父评论 400（`ErrBadParent`）；回复楼层的「回复」表单 `parent_id` 取 `ThreadID`（所在顶层评论），不会形成第二层；删除顶层评论回复级联删除。
- **显示**：头像 / 显示名 / 头衔 / 徽标复用身份组件；相对时间 + 悬停绝对时间；正文纯文本转义（不渲染 Markdown，`white-space: pre-wrap`）；AI 评论带 `ai-tag`「AI」（`data-ai="1"`）；**纯文本，无表情包**。
- **视觉（硬性，v3.54 圆角卡片 + 论坛楼层）**：评论区是详情页正文下方的一张 surface 卡片（与笔记卡片同底色 / 1px 边框 / `--md-shape-lg` 16px 圆角 / elevation 1），不再是透明裸列表；楼层之间用 1px hairline 分隔（`.comment` 顶部边框）。楼层行 = 圆形头像（桌面 34px、手机 32px，`--md-shape-full`）+ 内容列（meta / 引用 / 正文 / 操作区）。顺序由 `DetailPage.FlatComments` 给出（「顶层 + 其回复」连续排列），全帖连续编号 `Floor`，楼层号 `#N`（`label-medium`、`outline` 色）右对齐；回复楼层显示引用行「回复 @<父作者显示名>」（左侧 3px 主线 + 轻背景 + `body-small`），顶层不显示。评论输入框与回复输入框共用风格：`--md-shape-lg`（16px，v3.61）圆角、浅容器底、聚焦主色描边 + 淡主色环；主发表按钮内容宽度右对齐（手机不再通栏）。操作区在楼层左下方：「回复」「删除」为全圆角 pill 文字按钮（`label-medium`、字重 500，高 ≥32px、手机 ≥34px，左侧与正文对齐，悬停 8% 状态层；回复主色、删除 `on-surface-variant` 悬停转 `error`），两按钮同行且顺序「回复 → 删除」。「回复」是 `button[data-reply-toggle]`（`aria-expanded` / `aria-controls`），点击在操作行下方展开**整宽**回复表单（不是 `<details>`）：`--md-shape-lg` 圆角容器 + 轻容器底 + 内嵌 `surface` 底 textarea + 右下内容宽度 `btn--filled` 「发送回复」，打开时自动聚焦 textarea，同一时刻只展开一个，再次点击收起；切换逻辑在 `app-notes.js` 用文档级事件委托（pjax 换页后仍生效），表单默认 `hidden` 且 `[hidden] { display: none; }` 兜底。访客态不输出操作区（模板 `{{if or $.CanComment .CanDelete}}`）。AI 评论头像保留主色细环与 `ai-tag`。手机 360 / 390 / 412px 无横向滚动；`prefers-reduced-motion` 取消按钮过渡。`comments_floor_test.go` 守卫旧卡片语言与旧操作行不回流。
- **删除**：`POST /memo/{id}/comments/{cid}/delete`；站长可删任意，成员仅删自己的；303 回 `/m/{id}#comments`，`Accept: application/json` 返回 JSON（`ok/message`）；站长删他人评论写 `admin_log` `comment.delete`。
- **实现约束**：`detail.html` 以 `FlatComments` 为唯一渲染数据源（嵌套 `Comments` / `Replies` 仅内部组装与统计），`CommentView` 含 `Floor` / `ReplyTo` / `ThreadID`。
