# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.6**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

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
