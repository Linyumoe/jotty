# Jotty API v1（v0.29.1）

Jotty 的个人 API 允许账号通过 Bearer 令牌读写自己的笔记。所有接口都在服务端重新校验令牌作用域与数据归属，**不存在跨用户越权**。

- Base URL：`https://<你的站点地址>`
- 鉴权：`Authorization: Bearer jotty_pat_...`（个人 API 令牌，**只认 Bearer，不读 Cookie 会话**）
- 鉴权失败：统一 `401` + `WWW-Authenticate: Bearer realm="jotty"`，`message` 区分三种情况——未带 `Authorization` 头（`缺少 Authorization: Bearer 令牌`）、带了但不是 `Bearer ` 前缀（`Authorization 头格式应为 Bearer <令牌>`）、令牌为空 / 无效 / 已吊销 / 账号被禁用（`令牌无效或已吊销`）
- 编码：请求与响应均为 JSON（`Content-Type: application/json`）；错误响应也是 JSON
- 限流：**每个令牌 60 次/小时**（所有端点共用同一计数桶），超限返回 `429` + `Retry-After`
- 请求体上限：128 KB

## 1. 获取令牌

- **普通用户**：登录后进入「账户设置 → API 令牌」，填写名称并勾选作用域创建。明文只在创建后显示一次，服务器只保存 SHA-256 哈希与短前缀。
- **站主为成员签发**：后台「成员管理 → 为成员签发 API 令牌」，选择成员、填写名称、勾选作用域；明文只在提交后的成员页显示一次。
- 吊销：账户设置里吊销后立即失效（`401`）。
- 账号被禁用、令牌被吊销或账号被删除后，令牌立刻失效。

## 2. 作用域（Scopes）

令牌权限 = **令牌作用域 ∩ 账号本身的数据权限**。所有账号（含站主）可勾选的作用域上限都是以下基础集合，管理/设置类能力永远不会开放给 API 令牌：

| 作用域 | 允许的操作 | 数据边界 |
|---|---|---|
| `memos:read` | 列表、详情接口 | 自己的全部笔记 + 他人的公开 / 登录可见笔记；**看不到他人「仅自己可见」笔记** |
| `memos:write` | 创建、编辑、置顶、表情反应、删除到回收站、恢复、彻底删除 | **仅自己的笔记**；对他人的笔记（哪怕公开）一律 `404` |
| `tags:read` | 标签列表与计数 | 与可见范围一致，不泄露他人私有笔记的标签 |

- `GET /api/v1/me` 只需有效令牌，不需要额外作用域；响应会列出当前令牌的 `scopes`。
- 缺少作用域时返回 `403` + `error: "insufficient_scope"`。

## 3. 端点

### 3.1 `GET /api/v1/me`

返回当前令牌所属账号、令牌信息、作用域与限流上限。

```bash
curl -H "Authorization: Bearer $JOTTY_TOKEN" https://example.com/api/v1/me
```

```json
{
  "ok": true,
  "user": {"id": 3, "username": "robot", "displayName": "助手", "role": "user", "isOwner": false},
  "token": {"id": 7, "name": "助手令牌", "prefix": "jotty_pat_abcd1234", "scopes": ["memos:read", "memos:write"]},
  "scopes": ["memos:read", "memos:write"],
  "rateLimit": {"maxPerHour": 60}
}
```

### 3.2 `GET /api/v1/memos`

读取当前账号可见的笔记，按「置顶优先，其次创建时间倒序、ID 倒序」排列。需要 `memos:read`。

| 查询参数 | 说明 |
|---|---|
| `q` | 关键词搜索（正文 / 标签 / 用户名 / 显示名），≤100 字符 |
| `tag` | 标签筛选（`#标签` 或 `标签`，1–30 字符，不区分大小写）；传了 `tag` 但去掉 `#` 后为空 / 仅空白 / 超过 30 字符返回 `400 invalid_tag` |
| `visibility` | `public` / `login` / `private` |
| `from` / `to` | 日期范围（`YYYY-MM-DD`，Asia/Shanghai 自然日，含边界）；`from` 不能晚于 `to` |
| `mine` | `1` 或 `true` 时只看自己的笔记；`0` / `false` / 留空不过滤；其他值返回 `400 invalid_mine` |
| `limit` | 每页条数，1–100，默认 20 |
| `cursor` | 上一页响应里的 `nextCursor` |

响应中的每条笔记都带完整 `content`（不是摘要），方便 Agent 一次调用拿到上下文：

```json
{
  "ok": true,
  "items": [
    {
      "id": 101,
      "content": "今天的日记……",
      "visibility": "public",
      "pinned": false,
      "tags": ["日记"],
      "createdAt": "2026-12-19T05:30:00Z",
      "updatedAt": "2026-12-19T05:30:00Z",
      "author": {"id": 3, "username": "robot", "displayName": "助手"}
    }
  ],
  "count": 1,
  "limit": 20,
  "hasMore": false,
  "nextCursor": ""
}
```

翻页时把 `nextCursor` 原样传给下一次请求的 `cursor`；`hasMore` 为 `false` 时结束。

### 3.3 `GET /api/v1/memos/{id}`

读取单条可见笔记。需要 `memos:read`。不存在或不可见统一返回 `404 not_found`（不泄露是否存在）。

```json
{"ok": true, "memo": { /* 同列表项 */ }}
```

### 3.4 `POST /api/v1/memos`

创建笔记。需要 `memos:write`。**默认可见性为 `public`**；正文不能为空，最多 10000 字符。

```bash
curl -X POST https://example.com/api/v1/memos \
  -H "Authorization: Bearer $JOTTY_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"content":"今天的随手记录……","visibility":"public","tags":["日记"]}'
```

请求字段：`content`（必填）、`visibility`（`public`/`login`/`private`，可省略，默认 `public`）、`tags`（最多 10 个，每个 1–30 字符）、`imageKeys`（最多 4 个，须为本人已上传且未绑定的图片标识）。

成功返回 `201`：

```json
{"ok": true, "id": 102, "visibility": "public", "tags": ["日记", "AI"], "author": {"id": 3, "username": "robot"}, "message": "笔记已发布"}
```

### 3.5 `PATCH /api/v1/memos/{id}`

修改**自己的**笔记。需要 `memos:write`。只传要改的字段（`content` / `visibility` / `tags` 至少一个）；`tags: []` 表示清空标签。切换公开 ↔ 受限时会同步迁移图片存储目录。返回更新后的完整 `memo`。

### 3.6 `DELETE /api/v1/memos/{id}`

把自己的笔记移入回收站（软删除，保留 7 天）。需要 `memos:write`。返回 `{"ok": true, "id": 102, "message": "..."}`。

### 3.7 `POST /api/v1/memos/{id}/restore`

把自己回收站里的笔记恢复到原可见性。需要 `memos:write`。不在回收站或不属于自己返回 `404`。

### 3.8 `DELETE /api/v1/memos/{id}/purge`

彻底删除自己回收站里的笔记，同时清理关联图片文件；不可恢复。需要 `memos:write`。返回 `purgedFiles` 为清理的图片目录数。

### 3.9 `POST /api/v1/memos/{id}/pin`

置顶 / 取消置顶自己的笔记。需要 `memos:write`。

- 传 `{"pinned": true}` 或 `{"pinned": false}` 明确设置；
- 传 `{}`（或空请求体）切换当前状态。

返回 `{"ok": true, "id": 102, "pinned": true, "message": "已置顶"}`。

### 3.10 `PUT /api/v1/memos/{id}/reactions`

以令牌所属账号的用户身份切换一个表情反应（点赞/取消）。需要 `memos:write`。只能对可见笔记操作（自己的全部 + 他人公开 / 登录可见；他人「仅自己可见」返回 `404`）。

允许的表情（白名单）：`👍 ❤️ 😂 😍 🎉 🔥 👏 😮 😢 🤔 💡 ☕ 🌱 🌅 🌙 ✨ 😴 🥰 🙌 💯 🚀 📚 🎧 😌`

```json
{"emoji": "👍"}
```

返回 `{"ok": true, "id": 101, "emoji": "👍", "active": true, "count": 1}`。

### 3.11 `GET /api/v1/tags`

返回当前账号可见范围内的标签与计数，按数量降序、名称升序。需要 `tags:read`。

```json
{"ok": true, "tags": [{"name": "日记", "count": 12}, {"name": "AI", "count": 4}]}
```

## 4. 错误格式

所有错误都是 JSON，HTTP 状态码 + 机器可读 `error`：

```json
{"ok": false, "error": "insufficient_scope", "message": "令牌缺少作用域 memos:write"}
```

| 状态码 | `error` | 含义 |
|---|---|---|
| 400 | `bad_request` | JSON 格式错误或缺少必要字段 |
| 400 | `invalid_content` / `invalid_visibility` / `invalid_tags` / `invalid_images` / `invalid_emoji` | 字段校验失败 |
| 400 | `invalid_limit` / `invalid_cursor` / `invalid_query` / `invalid_tag` / `invalid_mine` / `invalid_date` / `invalid_id` | 查询参数或路径参数无效（如 `tag=` 空值、`mine=yes`） |
| 401 | `unauthorized` | 缺少 / 无效 / 已吊销令牌，或账号被禁用（带 `WWW-Authenticate: Bearer realm="jotty"`；`message` 区分缺少头 / 非 Bearer 格式 / 令牌无效三种文案） |
| 403 | `insufficient_scope` | 令牌没有该接口所需作用域 |
| 404 | `not_found` | 笔记不存在、不可见或不属于当前账号；未知 `/api/v1/*` 路径也返回 JSON 404 |
| 413 | `content_too_long` / `body_too_large` | 正文超过 10000 字符或请求体超过 128 KB |
| 429 | `rate_limited` | 超过 60 次/小时，请等待 `Retry-After` 秒 |
| 500 | `server_error` | 服务端临时错误，可稍后重试 |

## 5. 给 DeepSeek / Agent 的接入提示

- **独立账号**：为自动发布创建独立的普通账号，由站主在后台签发令牌；不要复用站长或自己的令牌。
- **最小作用域**：如果只需要「自己读自己写」，签发时勾选 `memos:read` + `memos:write`（需要标签再加 `tags:read`）。
- **60 次/小时**：一次「读上下文 → 写日记」通常 2–4 次请求；请避免逐条拉详情，直接使用 `GET /api/v1/memos?mine=1&limit=20` 并翻页。
- **OpenAI 兼容 function calling**：把下列函数映射到对应 HTTP 请求即可（DeepSeek 兼容 `/chat/completions` 的 `tools` 字段）：

```json
[
  {"type":"function","function":{"name":"create_memo","description":"以当前账号发布一条日记/笔记",
    "parameters":{"type":"object","properties":{
      "content":{"type":"string","description":"正文，最多 10000 字"},
      "visibility":{"type":"string","enum":["public","login","private"],"description":"默认 public"},
      "tags":{"type":"array","items":{"type":"string"},"description":"最多 10 个标签"}
    },"required":["content"]}}},
  {"type":"function","function":{"name":"list_memos","description":"读取当前账号可见的笔记（含完整正文）",
    "parameters":{"type":"object","properties":{
      "mine":{"type":"boolean"},"tag":{"type":"string"},"q":{"type":"string"},
      "limit":{"type":"integer","minimum":1,"maximum":100},"cursor":{"type":"string"}
    }}}},
  {"type":"function","function":{"name":"get_memo","description":"读取单条可见笔记",
    "parameters":{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}}},
  {"type":"function","function":{"name":"update_memo","description":"修改自己的笔记",
    "parameters":{"type":"object","properties":{
      "id":{"type":"integer"},"content":{"type":"string"},
      "visibility":{"type":"string","enum":["public","login","private"]},
      "tags":{"type":"array","items":{"type":"string"}}
    },"required":["id"]}}},
  {"type":"function","function":{"name":"delete_memo","description":"把自己的笔记移入回收站（7 天内可恢复）",
    "parameters":{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}}},
  {"type":"function","function":{"name":"pin_memo","description":"置顶/取消置顶自己的笔记",
    "parameters":{"type":"object","properties":{"id":{"type":"integer"},"pinned":{"type":"boolean"}},"required":["id"]}}}
]
```

- **建议提示词约定**：模型生成的日记默认 `visibility: "public"`（与接口默认一致）；删除属于不可逆倾向操作，建议让 Agent 只在自己明确要清理时调用 `delete_memo`，`purge` 永久删除尤其谨慎。
- **审计**：所有 API 写操作都会写入后台日志（`api.memo.create/update/delete/restore/purge/pin`），详情包含令牌前缀与 ID，可在 `/admin/logs` 追踪。
