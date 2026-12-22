# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.21**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.21 评论区

- **入口与权限**：只在详情页 `/m/{id}` 正文下方（`section.comments#comments`）；卡片 / 详情 ⋮ 菜单有「查看评论」（`<a href="{DetailURL}#comments">`，pjax 处理同页锚点与跨页）。**只限登录账号可评**（站长、注册成员、AI 角色绑定账号）；访客只见「登录后即可评论」提示条 + 登录按钮（`/login?next=/m/{id}`）；未登录 POST 303 到登录页。评论 1–500 字符（rune 计，去首尾空白），空 / 超长 400 并回填草稿与错误；每用户限流 30 条/小时（`comment:u:{id}`，429 + `Retry-After`）；表单走全局 CSRF。
- **层级**：最多 1 层回复。顶层 `parent_id NULL`；回复必须挂在本笔记的顶层评论上，回复「回复」或跨笔记父评论 400（`ErrBadParent`）；回复楼层的「回复」表单 `parent_id` 取 `ThreadID`（所在顶层评论），不会形成第二层；删除顶层评论回复级联删除。
- **显示**：头像 / 显示名 / 头衔 / 徽标复用身份组件；相对时间 + 悬停绝对时间；正文纯文本转义（不渲染 Markdown，`white-space: pre-wrap`）；AI 评论带 `ai-tag`「AI」（`data-ai="1"`）；**纯文本，无表情包**。
- **视觉（硬性，v3.54 圆角卡片 + 论坛楼层，v3.64 tonal M3 细化）**：
  - **容器与头部**：评论区是详情页正文下方的一张 surface 卡片（与笔记卡片同底色 / 1px 边框 / `--md-shape-lg` 16px 圆角 / elevation 1），不是透明裸列表；楼层之间用 1px hairline 分隔（`.comment` 顶部边框）。标题 `reaction` 图标收进 30px 主色容器圆（手机 28px），标题与计数胶囊之间用 1px hairline 填满；计数胶囊 `label-medium` 500、`tabular-nums`（`--md-surface-container-high` 底）。
  - **楼层行**：圆形头像（桌面 34px、手机 32px，`--md-shape-full`；AI 评论保留主色细环 + `ai-tag`）+ 内容列（meta / 引用 / 正文 / 操作区）。顺序由 `DetailPage.FlatComments` 给出（「顶层 + 其回复」连续排列），全帖连续编号 `Floor`；楼层号 `#N` 为右对齐 tonal 胶囊（`label-small` 500、`tabular-nums`、高 22px、`surface-container-high` 70% 底）；回复楼层显示引用 chip「回复 @<父作者显示名>」（`--md-shape-sm` 8px 圆角、`surface-container` 78% 底、左侧 14px 主色 reply 图标 mask、`body-small`），顶层不显示。
  - **主发表表单**：tonal 卡片面板（`--comment-card` 底 + 边框 + `--md-shape-lg` 圆角 + 桌面 12px / 手机 10px 内边距）；头行「留下评论」（`title-small` 700）+ 右侧提示（`body-small`）；表单行 = 登录者头像（桌面 34px / 手机 32px，圆形）+ 输入列；textarea 共用 `--md-shape-lg`（16px，v3.61）圆角、`--md-surface` 底、聚焦主色描边 + 3px 14% 主色环；底部操作行左侧实时字数 `N/500`（`label-small` 500、`tabular-nums`，超限 `error` 色；JS 按 Unicode 码点计数，与服务端 rune 上限一致），右侧内容宽度 `btn--filled`「发表评论」（桌面 / 手机均右对齐、内容宽度；桌面沿用 `btn--sm` 34px，手机高 ≥40px）。
  - **回复楼层与锚点**：回复楼层 `.comment--reply` 为独立 tonal 子卡片（桌面左缩进 46px 对齐正文列、手机不缩进；`--comment-card` 底 + 边框 + `--md-shape-lg` 圆角）；`:target` 锚点目标加 6% 主色底 + 1px 主色 22% 环高亮（`scroll-margin-top` 避免被头部遮挡）。
  - **操作区**：楼层左下方图标 + 文字 pill 按钮（`label-medium` 500、图标 16px；高 ≥40px；左侧与正文对齐；悬停 8% / 按下 10% 状态层 + `scale(0.96)`；回复主色、删除 `on-surface-variant` 悬停 / 按下转 `error` + `error` 8%；`focus-visible` 2px 主色轮廓 + 2px offset），两按钮同行且顺序「回复 → 删除」。「回复」是 `button[data-reply-toggle]`（`aria-expanded` / `aria-controls`），点击在操作行下方展开**整宽**回复表单（不是 `<details>`）：tonal 容器 + `--md-shape-lg` 圆角 + 顶部 200ms `translateY(-4px)` / opacity 入场（`--md-dur-short4` + `--md-ease-standard`）；内嵌 `surface` 底 textarea + 左下计数 + 右下内容宽度 `btn--filled`「发送回复」（手机高 ≥40px），打开时自动聚焦 textarea，同一时刻只展开一个，再次点击收起；切换逻辑与计数在 `app-notes.js` 用文档级事件委托（pjax 换页后仍生效，`app-boot.js` 初始化并刷新计数），表单默认 `hidden` 且 `[hidden] { display: none; }` 兜底。
  - **访客态 / 空态**：访客条为 tonal 卡片（36px 圆形图标 + 标题 `title-small` 500 / 提示 `body-small` + 右侧 `btn--tonal` 登录）；空态为居中 tonal 卡片（40px 圆形图标 + 标题 / 提示）；访客态不输出操作区（模板 `{{if or $.CanComment .CanDelete}}`）。
  - **适配**：手机 360 / 390 / 412px 无横向滚动；`prefers-reduced-motion` 取消按钮过渡 / 按压位移与回复框入场动画。`comments_floor_test.go` 守卫旧卡片语言、旧操作行与 v3.64 tonal 结构不回流。
- **删除**：`POST /memo/{id}/comments/{cid}/delete`；站长可删任意，成员仅删自己的；303 回 `/m/{id}#comments`，`Accept: application/json` 返回 JSON（`ok/message`）；站长删他人评论写 `admin_log` `comment.delete`。
- **实现约束**：`detail.html` 以 `FlatComments` 为唯一渲染数据源（嵌套 `Comments` / `Replies` 仅内部组装与统计），`CommentView` 含 `Floor` / `ReplyTo` / `ThreadID`。
