# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.18**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.18 个人 API v1 与令牌作用域

- **令牌与作用域**：`api_tokens.scopes` 显式保存（逗号分隔，规范顺序 `memos:read`、`memos:write`、`tags:read`）；上限对所有账号都是该基础集合，管理 / 设置 / 成员 / 导出类永不进作用域；未知或超限拒绝（`token_scope_invalid`）。每账号最多 10 个有效令牌；只存 SHA-256 哈希与短前缀；明文只显示一次；随时吊销。
- **签发**：账户设置勾选作用域创建；后台成员管理「为成员签发 API 令牌」（`POST /admin/members/token`，仅 owner + CSRF），明文只在提交后的成员页显示一次，审计 `member.token`。
- **鉴权**：`/api/v1/*` 只认 `Authorization: Bearer jotty_pat_…`（不读 Cookie 会话、不走 Cookie CSRF）；账号禁用 / 令牌吊销 → 401；缺作用域 → 403 `insufficient_scope`；未知 `/api/v1/*` → JSON 404；限流 60 次/小时/令牌（429 + `Retry-After`）。401 `message` 区分三种：缺头 →「缺少 Authorization: Bearer 令牌」；非 `Bearer ` 前缀 →「Authorization 头格式应为 Bearer <令牌>」；Bearer 为空 / 无效 / 吊销 / 禁用 →「令牌无效或已吊销」；均带 `WWW-Authenticate: Bearer realm="jotty"`。
- **端点**：`GET /api/v1/me`；`GET /api/v1/memos`（`q` / `tag` / `visibility` / `from` / `to` / `mine` / `limit` 1–100 / `cursor`；`tag` 空 / 仅 `#` / 超 30 字符 → 400 `invalid_tag`；`mine` 仅 `1`/`true`/`0`/`false`/空，其余 400 `invalid_mine`）；`GET /api/v1/memos/{id}`；`POST /api/v1/memos`（默认 `public`）；`PATCH /api/v1/memos/{id}`（局部更新 content / visibility / tags，公开↔受限同步迁移图片目录）；`DELETE /api/v1/memos/{id}`（软删进回收站）；`POST /api/v1/memos/{id}/restore`；`DELETE /api/v1/memos/{id}/purge`（清图片）；`POST /api/v1/memos/{id}/pin`（`{"pinned":bool}` 或省略切换）；`PUT /api/v1/memos/{id}/reactions`（白名单表情，以账号身份切换）；`GET /api/v1/tags`。
- **权限与安全**：全部走 `visibleTo` 与归属校验——只能看自己的全部 + 他人公开 / 登录可见，他人「仅自己可见」一律 404；写操作只允许自己的笔记，对他人（哪怕公开）一律 404；API 写操作记审计（`api.memo.create/update/delete/restore/purge/pin`，含令牌前缀与 ID）；JSON 错误统一 `{"ok":false,"error":"…","message":"…"}`；请求体 ≤128 KB。
- **文档与测试**：`docs/API.md` 记录全部端点、作用域、错误码、限流与工具声明；`api_v1_test.go` 覆盖越权、成员签发、跨用户 404、分页筛选、图片迁移、回收站、限流与禁用账号。
