# Jotty（小记）· 碎片笔记站

Jotty 是一个可自托管的碎片笔记站：Go 单二进制、内嵌 SQLite（纯 Go，WAL，无 cgo）、服务端渲染 + 原生 JS 的 Material Design 3 界面，支持动态取色与浅色 / 深色主题。

> 当前版本：**v0.38.0** ｜ [更新记录](RELEASE_NOTES.md) ｜ [产品规范](SPEC.md) ｜ [API 文档](docs/API.md) ｜ [开发规范](AGENTS.md)

## 目录

- [功能特性](#功能特性)
- [快速开始](#快速开始)
- [日常管理](#日常管理)
- [配置与数据目录](#配置与数据目录)
- [安全与隐私提示](#安全与隐私提示)
- [开发与测试](#开发与测试)
- [已知限制](#已知限制)
- [常见问题](#常见问题)
- [服务器手测清单（v0.38.0）](#服务器手测清单v0380上线前逐项确认)

---

## 功能特性

- **笔记与编辑**：Markdown 安全渲染与实时预览；工具栏含代码块按钮与标题级别直选，手机固定 7 格一行（不横向滚动），低频按钮收进「更多」并在工具栏下方就地展开，支持长按提示；全站输入框圆角 16px；代码块宽度随内容自适应，左上角显示语言标签、右上角一键复制，并按语言做语法高亮；发布、内联编辑、删除、置顶；草稿自动保存；时间线滚动加载。
- **标签与筛选**：标签独立存储；底部标签浮层支持输入、补全与增删；侧栏按关键词、标签、日期组合筛选。
- **三档可见性**：公开（默认）/ 登录可见 / 仅自己可见；后两档在卡片上显示标签，不可见资源一律 404。
- **外链品牌 Logo**：识别 27 个常见站点并在链接前显示品牌图标；RSS 与搜索保持纯文本，不联网抓取。
- **图片与头像**：选图 / 粘贴 / 拖拽上传，WebP 三档 + GIF + 主色占位；灯箱看大图；自定义头像全站即时更新。
- **表情反应**：白名单 emoji，访客与登录用户均可反应；失败自动回滚。
- **评论区（v3.42 引入，v3.49 论坛楼层，v3.54 圆角卡片，v3.64 tonal M3 细化）**：笔记详情页可评论，只限登录账号可评；1–500 字符、最多 1 层回复；笔记 ⋮ 菜单可「查看评论」直达；AI 角色评论带「AI」标签；站长可删任意评论、成员可删自己的。讨论以紧凑论坛楼层呈现：全帖连续编号 `#1 / #2 / …` 右对齐、楼层间细线分隔；回复显示「回复 @某某」引用块且不缩进；从任意楼层回复都挂到所在顶层评论，仍只有 1 层回复。v3.54 视觉：评论区收进与笔记同款的圆角卡片（16px）、圆形头像。v3.64 视觉：主发表表单改为 tonal 面板（登录者头像 + 实时字数 `N/500` + 右对齐填充发表按钮）、楼层号改 tonal 胶囊、回复引用改带图标的 tonal chip、回复楼层为桌面缩进的 tonal 子卡片且锚点高亮；「回复 / 删除」改图标 + 文字 pill 按钮（40px 高、按压微缩、focus-visible 轮廓），回复框 200ms 顶部滑入（reduced-motion 取消）；桌面 / 手机 360–412px、深色主题同步适配。
- **AI 角色（v3.42）**：后台「AI 角色」页共享一套 OpenAI 兼容模型配置（接口地址可填根地址、`…/v1` 或完整 `/chat/completions`，缺 `/v1` 自动补全）；角色绑定普通账号，可设人设 / 温度 / 每日主动发言与真人回复上限；**随机时间轮班**（在设定的最短–最长间隔内随机取下次时间，不再固定节拍），手动「立即运行一轮」与单角色「发言一次」；真人互动优先回复，AI 评论不触发 AI；自由行动以评论为主（约 75% 去评论、25% 才发笔记），**站点级随机发帖间隔**（默认 4–12 小时，任意角色自动发帖后重新随机，期间只评论；手动发言不受限）；带话题卡池与每日总调用上限（含失败请求）；内置 3 张预设人格卡（大肥鱼 / 小克 / 龙娘）可一键填表，角色支持自定义头像上传与恢复默认。
- **后台一键更新（v3.43）**：后台「更新」页展示当前版本与最新 GitHub Release，可「检查更新」和「一键更新到最新版」：自动下载匹配平台的二进制、校验 SHA256SUMS、替换并重启服务（旧版本保留为 `jotty.bak`）。仅 owner 可用，且仅支持 Linux / macOS 服务端（Windows 与开发版本禁用按钮并说明原因）。官方安装脚本已将 `/opt/jotty` 设为 `root:jotty 0775`；已装机用户需用新版 `install.sh update` 更新一次，或按页面提示执行 `sudo chown root:jotty /opt/jotty && sudo chmod 775 /opt/jotty` 修复目录写权限，之后后台按钮才能替换程序文件。
- **详情、主页与 RSS**：永久链接、用户主页与近 12 个月热力图、Atom RSS（仅公开笔记）。
- **回收站**：删除后保留 7 天，可恢复或彻底删除；作者在 `/recycle`，站长在 `/admin/recycle`。
- **后台管理**：成员、头衔库、徽标库、内容、回收站、导入导出、日志与站点 / 外观 / 存储设置（仅站长）。
- **身份展示**：头衔与徽标各最多佩戴 1 枚，图标取自 60 项内置图标（无图标 + 59 个）；「站长」是系统内置徽标，仅站长持有与佩戴；头衔与徽标仅作展示，不影响权限。
- **PWA 与 API v1**：支持离线草稿；`/api/v1` 令牌带作用域，60 次/小时/令牌。详见 [docs/API.md](docs/API.md)。
- **界面与多端**：Material Design 3、浅色 / 深色 / 跟随系统、动态取色；三端响应式（无顶栏，桌面常驻侧栏，平板 / 手机抽屉）；pjax 无刷新导航与无刷新表单保存（账户设置、后台操作保存后即时更新壳层身份区与页脚）；支持 `prefers-reduced-motion`。
- **部署**：Linux amd64 / arm64 单二进制、systemd 服务、`install.sh` 一键安装与更新。

---

## 快速开始

### 方式一：一键脚本安装（推荐，Linux + systemd）

要求：Linux（amd64 / arm64）、root、systemd、`curl` 或 `wget`、`sha256sum`。

```bash
curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash
```

脚本会校验并安装二进制、创建 `jotty` 系统用户、初始化 `/opt/jotty/data`（`0700`）并启动 systemd 服务，完成后打印访问地址与登录信息（同时写入 `/opt/jotty/install-info.txt`，`0600`）。

安装后在任意目录执行 `sudo jotty` 打开管理菜单（安装 / 更新 / 卸载 / 状态 / 登录信息与重置密码 / 启停 / 备份恢复 / 改端口 / 防火墙 / 修复服务等），也可直接使用子命令：

```bash
sudo jotty install | update | uninstall | status | info | start | stop | restart \
     | port | backup | restore | firewall | update-script | repair | about | menu | help
```

### 方式二：手动二进制 + systemd + 反向代理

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

# 3. systemd
sudo cp jotty.service /etc/systemd/system/jotty.service
sudo systemctl daemon-reload
sudo systemctl enable --now jotty
curl http://127.0.0.1:28080/__health   # => jotty-health-ok
```

`jotty.service` 的 `ExecStart` 默认为 `/opt/jotty/jotty serve --data-dir /opt/jotty/data`，按实际目录调整。`jotty init --help` 可查看全部参数。

Caddy 反代示例：

```caddyfile
notes.example.com {
    encode zstd gzip
    reverse_proxy 127.0.0.1:28080
    request_body {
        max_size 16MB
    }
}
```

Nginx 反代示例：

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

反代后请把 `app_url` 改为对外 `https://` 地址（登录后在后台「站点设置」点击黄色提示里的「改为 `https://当前域名`」即可），并确认 `trusted_proxies` 包含反代地址（默认含 `127.0.0.1`、`::1`）；反代需透传 `X-Forwarded-Proto` 与 `X-Forwarded-Host`。

### 方式三：1Panel / 宝塔面板

1. 新建站点或「进程守护」项目：启动命令 `/opt/jotty/jotty serve --data-dir /opt/jotty/data`，运行目录 `/opt/jotty`。
2. 先执行一次 `jotty init`（参数同上），或启动后打开站点按安装向导创建 owner。
3. 站点配置反向代理到 `127.0.0.1:28080`，上传限制设为 `≥ 16m`，透传 `Host` / `X-Forwarded-For` / `X-Forwarded-Proto`。
4. 申请 Let's Encrypt 证书并开启强制 HTTPS。

> **安装抢注警告**：网页安装向导没有额外口令保护。以公网可达方式启动且尚未初始化时，请第一时间完成安装，或直接用 `jotty init` / 一键脚本初始化。若被抢注，停止服务并删除 `data/` 后重新初始化。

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

- `passwd` 重置指定用户密码，下次登录强制改密并吊销全部会话。
- `backup` 用 `VACUUM INTO` 生成一致性快照并打包配置与文件，输出路径必须在数据目录之外。
- `restore` 校验 ZIP 与数据库文件头并原子替换，失败自动回滚；请先停止服务。

### 所有者忘记密码

在 `data/config.json` 设置 ≥ 24 位的 `recovery_token`（默认空 = 禁用），访问 `/owner/recover` 重置 owner 密码（限流 5 次/小时），**用完后立即清空**。也可在服务器上执行 `jotty passwd` 或 `sudo jotty` 菜单重置。

### 备份、恢复与更新

- 后台导出：`/admin/export` 生成 `jotty-export-v2` ZIP（笔记、图片、头像、成员、头衔 / 徽标库；含非公开内容，不含密码哈希、会话与 API 令牌，下载后删除临时文件）；同页「导入恢复」可把 v1 / v2 包合并恢复到重装或新站（≤ 512 MB，重复导入幂等，非法包整体拒绝）。
- 整站备份 / 恢复：`sudo jotty backup`（默认输出 `/opt/jotty/backups/`）与停服后 `sudo jotty restore`。
- 更新与回滚：`sudo jotty update` 自动备份 → 校验 SHA256 → 替换二进制 → 重启 → 健康检查，失败自动回滚；数据目录与配置保留。

### 配额与限流（默认值）

- 普通用户图片配额 200 MB（不含头像），owner 不限；后台可覆盖单人配额。
- 发帖 ≤ 20 条/小时/用户，上传 ≤ 40 张/小时/用户，头像 ≤ 10 次/小时，头衔 / 徽标切换各 ≤ 20 次/小时。
- 媒体与头像共用 60 次/分、600 次/10 分/IP；登录失败 5 次/IP 锁 15 分钟；注册 3 次/小时/IP；反应 30 次/分。
- 阈值可在后台「存储」页调整。

### 后台管理（`/admin`，仅 owner）

- **成员**：启用 / 禁用、重置密码、删除、配额覆盖、管理头衔 / 徽标、签发 API 令牌；站长自身不可被禁用 / 重置 / 删除，但可管理自己的头衔与徽标。
- **头衔 / 徽标**：名称 1–12 字符、上限 50 个、9 种预设颜色与内置图标；支持授予全体；删除时清理全部授予与佩戴。
- **内容与回收站**：按可见范围管理笔记；站长无法查看或删除他人「仅自己可见」笔记，删除操作写入操作日志。
- **概览统计**：成员 / 笔记 / 图片 / 回收站 / 今日 PV / UV 统计卡与近 7 天图表；无 Cookie，不存原始 IP / UA，日统计保留 90 天。
- **操作日志**：设置、成员、头衔、徽标、内容、导出导入等操作写入 `admin_logs`。

---

## 配置与数据目录

默认数据目录为 `./data`（脚本安装为 `/opt/jotty/data`）：

```text
data/
├── config.json          # 0600：监听地址、app_url、session_secret、recovery_token、trusted_proxies、timezone 等
├── app.db               # SQLite（WAL）：users / api_tokens / sessions / titles / badges / memos / reactions 等
├── uploads/             # 公开图片
├── private_uploads/     # 非公开图片
└── avatars/             # 自定义头像
```

备份时请连同 `config.json` 一起保存；`config.json` 权限须保持 `0600`，不要提交数据目录到版本库。

---

## 安全与隐私提示

- 公开内容对所有访客可见，请勿发布敏感信息；登录可见对所有已登录用户可见；仅自己可见仅作者本人可看（站长也不能看他人该级别笔记）。
- 头像、显示名、用户名、头衔为公开资料；头衔纯装饰，请勿使用「官方 / 管理员 / 站长」等易混淆名称。
- 请通过 HTTPS 对外提供服务并仅放行必要端口；网页安装向导请尽快完成初始化。
- 媒体与头像走受控路由，私有文件未授权一律 404；响应头含 CSP 等安全头，HTTPS 下附加 HSTS。
- 反代只做纯反代，不要把数据目录配成 `root` / `alias`；请求体上限建议 ≥ 16m 并透传转发头。
- 导出包与备份含非公开内容；回收站保留 7 天期间图片仍占空间，勿当作长期备份。
- API 令牌仅存哈希、只显示一次（60 次/小时），泄露后立即在账户设置吊销；权限 = 作用域 ∩ 账号权限，给 AI 使用时请单独建普通账号。
- 离线草稿仅存当前浏览器 `localStorage`；Service Worker 只缓存 `/assets/` 下的带哈希静态资源。
- 动态取色只能跟随系统明暗；默认输出 `robots: noindex`，可在后台开启索引。

---

## 开发与测试

开发规范（发布审批、验证门槛、测试与文档同步要求，AI 助手与人协作者均须遵守）见 [AGENTS.md](AGENTS.md)。

要求 Go ≥ 1.22（以 `go.mod` 为准）。前端无需构建步骤；只有修改动态取色 vendor 或全量色板 token 时才需要 Node 脚本。

```bash
# 格式 / 静态检查 / 测试（CI 同款门禁；Go 规范见 AGENTS.md §11）
golangci-lint fmt --diff                # 必须无 diff（gofumpt + goimports；格式化用 golangci-lint fmt ./...）
go vet ./...
golangci-lint run ./...                 # 必须 "0 issues."
go test ./... -count=1 -cover > coverage.txt
python3 scripts/check-coverage.py coverage.txt
go test -race ./... -count=1            # 竞态检查（需要 CGO / gcc）
go mod tidy && git diff --exit-code go.mod go.sum
# 可选：govulncheck ./...               # 依赖已知漏洞扫描（CI 必跑）

# 前端语法与纯函数单测（Node 自带 node:test）
for f in web/static/js/*.js; do node --check "$f"; done
node --test tests/js/core.test.js

# 真实浏览器冒烟（发版前运行；需要 Python playwright + Chromium）
python scripts/e2e/smoke.py             # 自动构建临时实例，46 项断言
# 若浏览器未安装：pip install playwright && python -m playwright install chromium

# pjax.js 体积预算：gzip 后 ≤ 8192 B（TestPjaxGzipBudget 强制守卫）
node -e "const z=require('zlib'),f=require('fs');console.log(z.gzipSync(f.readFileSync('web/static/js/pjax.js'),{level:9}).length)"

# 本地运行
go build -o jotty ./cmd/jotty
./jotty init --data-dir ./data --listen 127.0.0.1:28080 \
  --site-url http://127.0.0.1:28080 --username admin --password 'Passw0rd!234' --display-name '站长'
./jotty serve --data-dir ./data
```

- **Go 代码规范**：见 [AGENTS.md §11](AGENTS.md#11-go-开发规范自-v0350-之后生效)——分层依赖（depguard 强制）、`log/slog` 结构化日志、错误 `%w` 包装、表驱动测试、`golangci-lint` 零告警；格式用 `golangci-lint fmt`。
- **动效规范**：遵循项目 `jotty-motion` 技能——只用 `transform` / `opacity`、不出现空白帧、最小重绘、默认克制过渡、`prefers-reduced-motion` 降级、不引第三方动效库。
- **验收方式**：代码审查 + `go test` / httptest + 静态回归断言 + `scripts/e2e/smoke.py` + 真机手测。

仓库结构：

```text
cmd/jotty/             CLI 入口（serve / init / passwd / backup / restore / version）
internal/auth/         argon2id、输入校验、会话与 CSRF 令牌
internal/config/       data/config.json 读写与校验
internal/db/           SQLite 打开、PRAGMA 与单份最终结构建表（无迁移历史）
internal/store/        用户、会话、设置、限流、日志等数据访问
internal/ops/          安装、改密、备份、恢复
internal/markdown/     Markdown 渲染、XSS 清洗、独立标签解析、外链品牌 logo
internal/demo/         内置演示数据集（仅未安装预览可用）
internal/server/       HTTP 路由、页面模型、后台与 API 处理（含 /api/v1）
docs/                  API.md（API v1 端点、作用域、错误码与接入示例）
web/                   embed 的模板、CSS、JS（core.js / pjax.js / app.js 入口 + 按序 defer 分片）
tests/js/              Node 自带 node:test 前端纯函数单测
scripts/               动态取色脚本、check-coverage.py 覆盖率门禁、e2e/smoke.py 冒烟脚本
install.sh             一键安装 / 管理脚本
jotty.service          systemd 单元示例
.github/workflows/     CI 与 Release 工作流
```

**CI / Release**：推送到 `main` 或 PR 运行 `golangci-lint fmt --diff` / `go vet` + `golangci-lint run` / `govulncheck` / `go mod tidy` 检查 / JS 语法与单测 / `go test -cover` + 覆盖率门禁 / `go test -race` / 交叉编译 / `install.sh` 语法检查；推送 `v*` 标签构建并发布 Release（`jotty-linux-amd64`、`jotty-linux-arm64`、`SHA256SUMS`、`jotty.service`、`install.sh`）。真实浏览器冒烟在发版前本地运行。

---

## 已知限制

1. 回收站条目保留 7 天期间图片仍占磁盘与配额，彻底删除或到期后释放。
2. 离线草稿仅存当前浏览器 `localStorage`，不跨设备同步。
3. API 令牌支持笔记读写、回收站、置顶、表情与标签；图片上传仍走网页端，管理 / 设置类接口不开放。
4. Service Worker 仅缓存 `/assets/` 静态资源，不提供离线页面。
5. 访问统计为服务端页面级计数；UV 依赖 IP + UA 哈希，同一 NAT 多设备可能被区分为多个 UV。
6. 邀请码注册、TOTP、编辑历史、用户简介等未在本版实现。
7. 图片前端压缩依赖浏览器 `createImageBitmap` / WebP 能力，老旧浏览器回退原始文件由服务端校验。
8. 每日维护任务随进程运行（启动后一次，此后每 24 小时一次）。
9. 时间线分页每批精确计数；超大笔记量首页请求会扫描全部可见行。
10. 详情 / 用户主页 / RSS / 后台概览使用 200 条上限的有界窗口。

---

## 常见问题

- **显示安装向导 / 想重新安装**：停止服务后删除 `data/` 再启动。
- **后台改端口后连不上**：新地址即时生效并写入 `config.json`，请放行云安全组 / 防火墙；绑定失败会保留旧端口并提示。
- **`jotty` 提示 command not found**：`install.sh` 安装到 `/usr/local/bin/jotty`；手动部署请用绝对路径或自建软链接。
- **备份提示路径在数据目录内**：把 `--out` 指向数据目录之外，例如 `/opt/jotty/backups/backup-$(date +%Y%m%d-%H%M%S).zip`。
- **从旧版本更新**：`sudo jotty update`（菜单 2）自动备份、替换、重启并做健康检查，失败自动回滚。

---

## 服务器手测清单（v0.38.0，上线前逐项确认）

1. **升级与回归**：`sudo jotty` 选 2 更新到 `v0.38.0`，备份 / 健康检查 / 回滚正常；本版无表结构变更、无新增接口、无权限 / 限流变化，**可从 v0.37.0 数据直接升级，无需删库**；升级后后台「更新」页可看到当前版本为 `v0.38.0`。注意：若从 v0.31.x 或更早版本升级，因 v0.32.0 删除了 `comments.sticker` 列，仍需先删 `data/app.db` 重建。
2. **评论区 · 桌面**：主发表表单为 tonal 卡片面板（登录者头像 + 左下实时字数 `0/500` + 右下填充「发表评论」）；输入中英文 / emoji 时字数实时更新（emoji 记 1 个字符），草稿回填后计数正确、超 500 变红。楼层号为右对齐 tonal 胶囊（`#1` 等），回复楼层显示带回复图标的「回复 @某某」chip 且为缩进 46px 的 tonal 子卡片；点时间锚点后目标楼层出现主色淡底 + 细环高亮。楼层操作区为「回复 / 删除」图标 + 文字 pill 按钮（高 40px、同一行）；点「回复」在下方整宽展开回复框（约 200ms 顶部滑入、自动聚焦、同一时刻只展开一个、再点收起），发送按钮内容宽度右对齐。
3. **评论区 · 手机与深色**：360 / 390 / 412px 无横向滚动；回复楼层子卡片不缩进（贴合列表整宽）；操作按钮图标与正文左对齐且高 ≥40px；主发表按钮内容宽度右对齐且高 ≥40px；深色主题下 tonal 卡片 / 输入框非纯黑；系统「减少动态效果」下回复框瞬间出现、操作按钮无过渡。
4. **访客与空态**：未登录访问详情页只见 tonal 登录提示条（圆形图标 + 「登录后即可评论 / 参与讨论，留下你的想法」+ 登录按钮），页面不输出评论表单与操作区；新发布且无评论的笔记显示居中的 tonal 空态卡片（「还没有评论」）。
5. **核心回归与视觉**：发布 / 编辑 / 删除 / 置顶、评论与回复提交、后台各表单与 AI 角色正常；桌面 / 平板工具栏不溢出、卡片 / 编辑器 / 评论区 / 输入框 16px 圆角、手机无横向滚动、深色主题与「减少动态效果」正常；控制台无 pageerror、无静态资源 404。
6. **后台一键更新**：后台「更新」页能检查到最新 Release（`v0.38.0`）；点「一键更新」后页面显示「正在重启服务」并自动跳回，服务恢复后当前版本变为新版本；旧二进制保留为 `/opt/jotty/jotty.bak`。

---

## 版本历史

每个版本的详细改动与验证数据见 [RELEASE_NOTES.md](RELEASE_NOTES.md)。

- **v0.38.0**：评论区 tonal M3 重做（v3.64）——主发表表单改为 tonal 卡片面板（登录者头像 + 实时字数 `N/500` + 右对齐填充发表按钮），`#N` 楼层号改 tonal 胶囊，回复引用改带图标的 tonal chip，回复楼层改桌面缩进 46px 的独立 tonal 子卡片并带锚点高亮；操作按钮改 16px 图标 + 文字 pill（40px 高、按压微缩、`focus-visible` 轮廓），回复框 200ms 顶部滑入（reduced-motion 取消）；访客条 / 空态 tonal 卡片化，手机 360–412px 与深色主题同步适配。同时包含 v3.63 文档重构（`SPEC.md` §3 按功能域拆到 `docs/spec/` 24 个文件、`AGENTS.md` 新增功能 → 文件速查表与一致性清理，不改代码行为）。**无数据结构变更、无新增接口、无权限 / 限流 / 配额变化**，可从 v0.37.0 直接升级，无需删库。
- **v0.37.0**：输入框圆角统一 16px（`.text-input` 含后台 / 设置 / AI / 登录注册、评论与回复输入框；编辑器标签输入 12px）；编辑器工具栏不再横向滚动——桌面 / 平板空间不足换行，手机固定 7 列等宽网格一行 7 个（加粗 / 斜体 / 标题 / 引用 / 行内代码 / 代码块 / 更多）；「更多」面板改为在工具栏下方就地展开（与工具栏等宽、不遮正文），手机「标题」菜单同样就地展开，桌面「标题」菜单仍为弹出层；修复手机点「更多」时整条工具栏往左跳一下再复原的问题（根因是工具栏横向滚动 + scroll-snap 吸附）。**无数据结构变更、无新增接口、无权限 / 限流 / 配额变化**，可从 v0.36.0 直接升级，无需删库。
- **v0.36.0**：工程质量与可维护性升级（**无用户可见行为变化**）——落地 Go 工程规范（gofumpt + goimports、`.golangci.yml` 零告警、`log/slog` 结构化日志、分层依赖约束），拆分全部超 150 行函数，补齐 store 直接测试并把覆盖率门槛提到 75%（实测 80.8%），修复 AI 随机钩子与每日维护协程的并发 / 生命周期隐患，放宽测试 HTTP 客户端超时修复 CI 偶发超时。**无数据结构变更、无新增接口、无权限 / 限流 / 界面变化**，可从 v0.35.0 直接升级，无需删库。
- **v0.35.0**：全站卡片圆角统一 16px（`--md-shape-md` → `--md-shape-lg`，含笔记卡片 / 编辑器 / 评论区 / 菜单外框），评论区重新设计为圆角卡片：圆形头像、与笔记同底色同边框的容器、「回复 / 删除」改同行 pill 文字按钮（删除悬停 / 按下变红），点「回复」在楼层下方展开整宽回复框（自动聚焦、同一时刻只开一个、再点收起），发送按钮改填充样式，输入框圆角 12px 且深色聚焦不纯黑。**无数据结构变更、无新增接口、无权限 / 限流变化**，可从 v0.34.0 直接升级，无需删库。
- **v0.34.0**：AI 角色随机化调度 + OpenAI 兼容接口加固 + 评论区紧凑论坛楼层 + MD3 token 全量收敛 + 后台表单对齐。AI 改为区间随机轮班（默认 30–180 分钟）与站点级随机发帖间隔（默认 4–12 小时，期间只评论），OpenAI 兼容客户端归一化接口地址、兼容 `content` 字符串 / null / 分片数组与 `reasoning_content`、失败重试 1 次；创建 / 编辑人设失败不再清空表单并自动展开出错角色；评论区改为紧凑论坛楼层（全帖连续编号 `#1 / #2 / …`、细分隔线、引用块、右下角小文字操作、无卡片无阴影）；`app.css` 全面换用 `--md-*` token（motion / shape / elevation / 15 级字阶），散值圆角、非 M3 字号、旧缓动曲线与原始阴影清零，状态层统一 8% / 10%，`<select>` 改 M3 exposed dropdown，AI 人设表单用 subgrid 对齐输入框基线。**无数据结构变更、无新增接口、无权限 / 限流变化**，可从 v0.33.0 直接升级，无需删库。
- **v0.33.0**：评论区视觉重做（v3.47）——顶层评论卡片化、左侧时间线脊线与节点、嵌套回复肘线、AI 评论强调、回复 / 删除统一 30px 图标胶囊、输入框焦点环、圆角方头像与移动端 / reduced-motion 适配；新增 `i-reply` 图标。**无数据结构变更、无新增接口**，可从 v0.32.1 直接升级，无需删库。
- **v0.32.1**：修复 AI 角色偶发「模型未返回可用内容」——兼容模型用 `content` / `message` / `reply` 字段代替 `text` 的回复，以及思考链模型把正文放在 `reasoning_content`（`content` 为空）的回复；失败日志现记录模型原始返回片段（截断），便于诊断。纯容错加固，表结构未变，可从 v0.32.0 直接升级。
- **v0.32.0**：修复成员管理页「管理徽标 / 管理头衔」按钮在连续 pjax 导航后点击无反应的问题（dialog 节点被替换后闭包持有旧节点导致 `showModal()` 报错）；笔记 ⋮ 菜单新增「查看评论」入口，直达详情页评论区；**彻底移除评论区表情包**（用户选择 UI、`comments.sticker` 列、8 个 SVG、AI 生成表情逻辑与相关测试 / 文档全部删除，评论改为纯文本）。**表结构变更：删除 `comments.sticker` 列，升级需删库重建**。
- **v0.31.0**：后台页签按「设置 / 用户 / 内容 / 运维」分组重排（概览 / 站点 / 外观 / 存储 / 系统 / 更新 → 成员 / 头衔 / 徽标 → 内容 / 回收站 / AI 角色 → 导出 / 日志）；AI 角色头像上传改为 MD 风格「选择图片」按钮（隐藏原生文件框、回显文件名）；修正 `install.sh` 更新成功提示中的过时迁移文案，并把 `coverage.txt` 纳入 `.gitignore`。
- **v0.30.0**：新增评论区（只限登录、单层回复、8 个内置表情包、AI 标签、站长可删任意）与「AI 角色」后台页（共享 OpenAI 兼容配置、3 张预设人格卡、自定义头像、定时轮班与手动触发、真人互动优先、防 AI 互回循环、每日调用上限）；新增后台「更新」页，可检查 GitHub Release 并一键下载 / 校验 / 替换 / 自动重启（仅 Linux / macOS 服务端，旧机需一次性目录权限调整）。
- **v0.29.1**：审查问题修复：API 401 区分「缺少 Authorization / 非 Bearer 格式 / 令牌无效或已吊销」三种提示文案；`GET /api/v1/memos` 的 `tag=` 空值与非法 `mine` 值返回 400（`invalid_tag` / `invalid_mine`）；侧栏月历未来日期置灰不可点、下月箭头未来时禁用；已安装站点 boot JSON `demo` 改为 `false`；登录 `next` 拒绝控制字符与反斜杠。
- **v0.29.0**：代码块升级为「顶栏（语言标签 + 右上角复制按钮）+ 代码区」，新增内置轻量语法高亮（JS/TS/Go/Python/Bash/JSON/HTML/CSS/SQL/YAML/Diff/C 系/Rust/Ruby/Lua/INI，浅色 / 深色两套配色，未知语言仅转义）；移除全部数据兼容层（数据库取消迁移历史压成单份 `schemaDDL`、导入只接受 `jotty-export-v2`、标签只解析 JSON、令牌作用域去掉列默认值）；清理死样式与死代码；收敛 23 个版本守卫测试，拆分 Go 与前端大文件。
- **v0.28.0**：账户设置与后台操作无刷新保存（显示名 / 用户名 / 密码 / 令牌、头衔、徽标、成员、笔记、回收站），壳层身份区与页脚即时同步；编辑器新增「代码块」按钮，标题按钮显示当前级别并可直选 正文 / H1–H3；手机工具栏低频按钮收进「更多」菜单，长按按钮显示名称提示；后台错误提示改为红色 alert 样式。
- **v0.27.1**：手机端表情反应不再出现溢出光斑；可见性菜单在窄屏钳制于视口内；后台「回到首页」按钮与账户设置对齐；可见性标签精简为「公开 / 登录可见 / 仅自己可见」并去掉副标题；全站文案与 README 精简。
- **v0.27.0**：「站长」成为徽标库中的系统内置徽标（仅站长持有与佩戴，不可删除 / 改名 / 授予他人）；站长限佩戴 1 枚徽标；内置图标扩充至 60 项；数据库迁移 v5；导出 / 导入保留系统徽标。
- **v0.26.1**：「站长」身份标识可摘下 / 重新显示（v0.27.0 已由系统徽标取代）。
- **v0.26.0**：站长可摘下自己佩戴的徽标 / 头衔；新增全站导入恢复；导出升级为 `jotty-export-v2`。
- **v0.25.0**：自定义徽标库，头衔与徽标各限佩戴 1 枚，内置图标白名单；数据库迁移 v4。
- **v0.24.0**：完整 `/api/v1` 与令牌作用域；后台为成员签发令牌。
- **v0.23.2**：移动端编辑时隐藏「回到顶部」；编辑按钮改为「修改」；公开笔记乐观卡片不显示可见性标签。
- **v0.23.1**：外链品牌 Logo 间距调整；移除移动端「写笔记」FAB。
- **v0.23.0**：标签入口改为底部图标 + 浮层；外链 27 个站点品牌 Logo。
