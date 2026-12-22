# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.20**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.20 导出 ZIP 导入恢复

- **入口**：`/admin/export` 页面「导入恢复」卡片（`POST /admin/import`，multipart `file`）：仅 owner + CSRF + 二次确认；结果摘要只在导入后首次渲染显示一次；审计 `export.import`。
- **格式 v2**：`manifest.format = "jotty-export-v2"`；含 `users_public[].avatar_key`、`titles.json`、`badges.json`；manifest 计数含 titles / badges。只接受 v2，v1 旧包整体拒绝（`import_invalid`）。
- **恢复范围**：笔记（内容、可见性、置顶、标签、创建 / 更新时间、作者按用户名映射）、图片（全部变体与 `memo_images`，按可见性落 `uploads/` 或 `private_uploads/`，字节按实际文件重算）、头像、头衔 / 徽标库及授予与佩戴、表情反应计数（合成 `import:<memo>:<emoji>:<n>`）。**不恢复**：密码哈希、会话、API 令牌、站点 / 外观 / 存储设置与 `config.json`。
- **合并与幂等**：已有账号按用户名（不分大小写）匹配，保留原密码 / 角色 / 状态 / 显示名；授予取并集，仅当前未佩戴时恢复佩戴、仅当前无头像时恢复头像；缺失账号新建为普通成员（绝不新建第二个 owner，包中 owner 用户名不同也按普通成员），`must_change_password=1` + 一次性随机哈希，需站长重置密码，新建成员在摘要列出。同名头衔 / 徽标复用已有条目（超 50 跳过并警告）；图片按 `base_key` 去重；同作者 + 创建时间 + 内容完全相同的笔记跳过，重复导入不产生重复数据。
- **校验与安全**：ZIP 条目白名单（`manifest.json` / `notes.json` / `users_public.json` / `titles.json` / `badges.json` / `images/<32hex>/<variant>` / `avatars/<32hex>/<thumb|medium>`），拒绝绝对路径、`..`、反斜杠、盘符、重复条目与未知格式；上限：上传 512 MB、解压读取 2 GB、20000 条目、JSON 64 MB、图片变体 64 MB、头像 8 MB；仅接受 `image/webp|png|jpeg|gif` 与完整变体集合，每条最多 4 图；用户名 / 显示名 / 头衔名 / 颜色 / 图标 / 标签 / 可见性 / 正文复用现有白名单校验；表情仅 24 白名单且单表情最多 2000 条。全部库写入单事务，失败回滚并清理本次复制的媒体目录；任何校验失败不改站点数据。
- **系统徽标随包**：导出时带 `"system": true`；导入时 `system: true` 或名为「站长」的条目映射到本地系统徽标（不占上限、不建第二个）；普通成员的系统徽标授予 / 佩戴剥离，仅当前 owner 持有；站长包中显式佩戴自定义徽标则恢复该徽标，否则保持默认系统徽标。
- **站长可摘下自身徽标 / 头衔**：成员管理站长行与账户设置均可摘下（授予保留）；徽标库为空时设置页提示先到后台创建。
- **验收**：`export_import_test.go` 覆盖站长摘徽标 / 头衔、v2 导出 → 新站完整恢复（旧密码不可登录）、二次导入幂等、v1 拒绝、非法 ZIP / 路径穿越 / 格式错误无副作用、跳过摘要、权限与 CSRF、静态模板守卫；`badges_system_test.go` 覆盖系统徽标往返与伪造包剥离。
