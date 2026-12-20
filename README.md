# Jotty（小记）· 碎片笔记站

Jotty 是一个可以自己托管的碎片笔记站：Go 单二进制、内嵌 SQLite（纯 Go，WAL，无 cgo）、服务端渲染 + 原生 JS 的 Material Design 3 界面，支持动态取色与完整的浅色 / 深色主题。

> 当前版本：**v0.27.0**（生产版）｜ 详细版本记录与历史手测清单见 [RELEASE_NOTES.md](RELEASE_NOTES.md) ｜ 产品规范见 [SPEC.md](SPEC.md) ｜ API 文档见 [docs/API.md](docs/API.md)。

## 目录

- [功能特性](#功能特性)
- [快速开始](#快速开始)
- [日常管理](#日常管理)
- [配置与数据目录](#配置与数据目录)
- [安全与隐私提示](#安全与隐私提示)
- [开发与测试](#开发与测试)
- [已知限制](#已知限制)
- [常见问题](#常见问题)
- [服务器手测清单（v0.27.0）](#服务器手测清单v0270上线前逐项确认)

---

## 功能特性

- **笔记与编辑**：Markdown 安全渲染（服务端清洗、无外网资源）与编辑器实时预览；发布 / 内联编辑 / 删除 / 置顶；编辑器行内编辑按钮显示「修改」；本地与离线草稿自动保存恢复；时间线滚动到底自动按需加载。
- **独立标签**：标签存 `memos.tags` 独立字段，不再写进正文；编辑器底部操作栏「标签」图标按钮带数量徽标，点开浮层可输入、自动拆条、建议补全与增删胶囊；侧栏按标签筛选。
- **三档可见性**：公开（默认）/ 仅登录 / 仅自己。「仅登录 / 仅自己」在卡片上显示可见性小标签，「公开」不显示标签；不可见资源一律 404（owner 也不能查看或删除他人「仅自己」笔记）。
- **外链品牌 Logo**：渲染 Markdown 外链时识别 27 个常见站点（GitHub、B站、知乎、微信、YouTube、X、Telegram 等），在链接文字前插入内置品牌原色 SVG（近黑色品牌用白底圆角 tile）；仅处理 `http(s)`，未收录域名不加 logo，RSS 与搜索摘要仍为纯文本，全程不联网抓取。
- **时间线、搜索与筛选**：左侧导航侧栏内置常驻搜索框、月历（有笔记日期带圆点）与标签 chips，支持 `q` / `tag` / `date` 组合筛选并可分享、刷新、浏览器前进后退。
- **图片与头像**：选图 / 粘贴 / 拖拽上传，WebP 三档 + GIF（静态缩略图 / 动态原图）+ 主色占位，受控媒体路由、配额与限流；灯箱按需取图；自定义头像全站即时更新。
- **表情反应**：白名单 emoji、匿名签名 Cookie 与登录用户均可反应；失败自动回滚并提示错误。
- **详情、主页与 RSS**：笔记永久链接、用户主页与近 12 个月热力图、Atom RSS（仅公开笔记、纯文本）。
- **回收站**：软删除保留 7 天，可恢复或彻底删除（清理图片目录）；作者 `/recycle` 与站长 `/admin/recycle`，每日维护任务自动清理过期条目。
- **后台管理（`/admin`，仅站长）**：成员管理（启用 / 禁用 / 重置密码 / 删除 / 配额覆盖）、头衔库与徽标库、内置图标选择、授予与佩戴、内容管理、回收站、导出 ZIP 与**导入恢复**（上传此前导出的 ZIP，把笔记、图片、成员、头像、头衔 / 徽标与表情反应恢复到重装或新站；系统徽标「站长」随导入映射到本地内置徽标）、操作日志、轻量统计（无 Cookie 日 PV/UV）、站点 / 外观 / 存储与限流设置。
- **头衔与徽标身份标识**：头衔与徽标各最多佩戴 1 枚，颜色沿用 9 色，图标只从内置图标集选择（不提供上传；v0.27.0 扩充至 60 项：无图标 + 59 个常用身份图标，头衔与徽标共用）；未选图标时只显示颜色文字 chip，不渲染任何图标节点。普通成员只能从「已授予」中佩戴或摘下，站长可从全库佩戴，也可在账户设置或后台成员管理（站长自身行）随时摘下自己佩戴的徽标 / 头衔。**「站长」已并入徽标库作为系统内置徽标**：默认金色 + 管理员图标，随建站自动创建，仅站长持有与佩戴，不可删除 / 改名 / 授予他人，站长可在后台「徽标管理」调整其颜色与图标；站长同样严格最多佩戴 1 枚徽标，在账户设置「我的徽标」或后台「管理徽标」中可像普通徽标一样摘下 / 重戴「站长」，佩戴其他徽标或选择「不显示徽标」时不再显示「站长」，角色、后台访问与权限完全不变。徽标仅作身份展示（例如 AI 机器人「大肥鱼」），不新增角色、不参与任何权限判断，RSS 与搜索索引不包含徽标名称。
- **PWA 与 API v1**：manifest、仅缓存 `/assets/` 的 Service Worker、离线草稿。个人 API 令牌仅存哈希、只显示一次，60 次/小时/令牌；v0.24.0 起提供完整 `/api/v1`（`/me`、笔记列表/详情/创建/编辑/删除到回收站/恢复/彻底删除/置顶/表情、标签），每个令牌带显式作用域（`memos:read` / `memos:write` / `tags:read`），只能为本人基础权限的子集；站主可在后台为专门账号（如 AI 机器人）签发令牌，便于外部 Agent 自主发日记。详见 [docs/API.md](docs/API.md)。
- **界面与多端**：Material Design 3、浅色 / 深色 / 跟随系统、种子色动态取色；三端响应式（无顶栏，桌面常驻侧栏，平板 / 手机抽屉）；pjax 无刷新站内导航且默认过渡为轻量淡化；支持 `prefers-reduced-motion`；手机端无「写笔记」悬浮按钮，保留「回到顶部」并在编辑时隐藏以免遮挡发布 / 修改按钮。
- **部署**：Linux amd64 / arm64 单二进制、systemd 服务、一键 `install.sh` 管理脚本（安装 / 更新自动备份回滚 / 备份恢复 / 改端口 / 卸载二次确认）。

---

## 快速开始

### 方式一：一键脚本安装（推荐，Linux + systemd）

要求：Linux（amd64 / arm64）、root、systemd、`curl` 或 `wget`、`sha256sum`。

```bash
curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash
```

脚本会下载对应架构二进制并用 `SHA256SUMS` 校验，创建 `jotty` 系统用户，随机生成端口、用户名与密码并执行 `jotty init` 写入 `/opt/jotty/data`（`0700`），安装并启动 `/etc/systemd/system/jotty.service`，等待 `/__health` 返回 `jotty-health-ok`，然后打印访问地址与登录信息（同时写入 `/opt/jotty/install-info.txt`，权限 `0600`）。

安装后在任意目录执行 `sudo jotty` 打开管理菜单：安装 / 更新（自动备份 → 替换 → 健康检查，失败自动回滚）/ 卸载（需手动输入 `delete`）/ 状态 / 登录信息与重置密码 / 启停重启 / 备份恢复 / 修改端口 / 防火墙 / 更新脚本 / 修复服务 / 关于。也可直接使用子命令：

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

`jotty.service` 中的 `ExecStart` 默认为 `/opt/jotty/jotty serve --data-dir /opt/jotty/data`，按实际目录调整。若不加 `--site-url`，默认使用 `http://127.0.0.1:8080` 风格的本机地址；监听默认 `127.0.0.1:8080`；`jotty init --help` 可查看全部参数。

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

反代后请把 `data/config.json` 中的 `app_url` 改为对外 `https://` 地址，或登录后在后台「站点设置」顶部黄色提示里点击「改为 `https://当前域名`」一键填入并保存，并确认 `trusted_proxies` 包含反代地址（默认含 `127.0.0.1`、`::1`）；反代需透传 `X-Forwarded-Proto` 与 `X-Forwarded-Host`。

### 方式三：1Panel / 宝塔面板

1. 新建站点或「进程守护」项目：启动命令 `/opt/jotty/jotty serve --data-dir /opt/jotty/data`，运行目录 `/opt/jotty`。
2. 先执行一次 `jotty init`（参数同上），或启动后打开站点按安装向导创建 owner。
3. 站点配置反向代理到 `127.0.0.1:28080`，上传限制设为 `≥ 16m`，透传 `Host` / `X-Forwarded-For` / `X-Forwarded-Proto`。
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

- `passwd` 重置指定用户密码、要求下次登录强制改密，并吊销其全部会话。
- `backup` 使用 SQLite `VACUUM INTO` 生成一致性快照，连同 `config.json`、`uploads/`、`private_uploads/`、`avatars/` 打包为 ZIP；输出路径**必须位于数据目录之外**。
- `restore` 校验 ZIP 条目（拒绝路径穿越与非法条目）与 SQLite 文件头，原子替换数据目录内容，失败自动回滚；**请先停止服务再执行**。

### 所有者忘记密码

在 `data/config.json` 中把 `recovery_token` 填为 ≥ 24 位的自定口令（默认空 = 禁用），访问 `/owner/recover` 重置 owner 密码（限流 5 次/小时）；**用完后请立即清空 `recovery_token`**。服务器本机也可用 `jotty passwd --username <owner> --password <新密码>` 直接重置，或在 `sudo jotty` 菜单选登录信息 / 重置密码。

### 备份、恢复与更新

- 后台导出与导入：`/admin/export`（仅站长，二次确认）生成全站 ZIP（`jotty-export-v2`）：`manifest.json`、`notes.json`（全部笔记、可见性、置顶、作者、标签、反应统计与图片映射）、`users_public.json`（含 `avatar_key`、头衔 / 徽标佩戴与授予）、`titles.json`、`badges.json`、`images/`、`avatars/`；包含非公开内容，**不含密码哈希、会话令牌与 API 令牌**，临时文件下载后立即删除；系统徽标「站长」随 `badges.json` 的 `"system": true` 导出（不占普通徽标上限），导入时映射到当前站点内置的系统徽标（普通成员的授予 / 佩戴会被剥离，仅站长持有）。同页「导入恢复」可上传该 ZIP（v1 / v2 均可，≤512 MB）把数据恢复到重装或新站：已有账号按用户名匹配并保留原密码 / 角色 / 状态，同名头衔 / 徽标、图片与完全相同的笔记自动跳过（重复导入不会重复），新建成员为普通成员且需站长在「成员管理」重置密码后才能登录；非法 / 损坏 / 越界 ZIP 整体拒绝，导入失败回滚且不写入任何数据。
- 整站备份 / 恢复：`sudo jotty backup`（默认输出 `/opt/jotty/backups/`）与 `sudo systemctl stop jotty` 后 `sudo jotty restore`。
- 更新与回滚：`sudo jotty update`（菜单 2）自动备份 → 校验 SHA256 → 替换二进制 → 重启 → 健康检查，失败自动回滚旧二进制；数据目录与配置在更新中保留。

### 配额与限流（默认值）

- 普通用户存储配额 200 MB（全部图片变体字节之和，不含头像），owner 不限；后台可覆盖单人配额或恢复默认。
- 发帖 ≤ 20 条/小时/用户，上传 ≤ 40 张/小时/用户，头像 ≤ 10 次/小时，头衔切换 / 徽标切换各 ≤ 20 次/小时。
- 媒体与头像请求共用 60 次/分、600 次/10 分/IP 限流；登录失败 5 次/IP 锁定 15 分钟；注册 3 次/小时/IP；反应 30 次/分。
- 所有阈值均可在后台「存储与限流」页调整。

### 后台管理（`/admin`，仅 owner）

- **成员管理**：启用 / 禁用（立即吊销会话）、重置密码（一次性临时密码并强制改密）、删除成员（级联清理笔记 / 图片 / 头像 / 反应 / 授予 / 会话 / API 令牌）、单人配额覆盖、管理头衔、管理徽标、**为成员签发 API 令牌**（选择成员、名称与作用域，明文只显示一次）；禁止对 owner 自身执行禁用 / 重置 / 删除 / 配额操作，**但站长自身行的「管理头衔 / 管理徽标」可用，可随时摘下自己佩戴的徽标 / 头衔（授予保留）；「管理徽标」对话框仅站长自身行显示系统徽标「站长」行（授予锁定，可勾选 / 取消佩戴）**；非 owner 访问 `/admin*` 返回 403。
- **头衔管理**：名称 1–12 字符、全站唯一不区分大小写、9 种预设颜色、上限 50 个；支持新建 / 编辑 / 删除与「授予全体」；头衔纯装饰，不改权限，RSS 与搜索不包含头衔。
- **内容管理与回收站**：按可见范围列出并删除笔记（软删除进回收站，7 天内可恢复 / 彻底删除），owner 始终无法查看或删除他人「仅自己」笔记。
- **概览统计**：成员 / 笔记 / 图片 / 回收站 / 今日 PV / 今日 UV 六张统计卡、近 7 天发布柱图与 PV/UV 行图、近 90 天累计；无 Cookie，不存原始 IP / UA，UV 哈希次日清理，日统计保留 90 天。
- **操作日志**：站点 / 外观 / 存储 / 成员 / 头衔 / 徽标 / 笔记删除 / 导出 / 导入等敏感操作写入 `admin_logs`。

---

## 配置与数据目录

默认数据目录为 `./data`（脚本安装为 `/opt/jotty/data`）：

```text
data/
├── config.json          # 0600：监听地址、app_url、session_secret、recovery_token、trusted_proxies、timezone 等
├── app.db               # SQLite（WAL）：users / tokens(会话) / api_tokens / titles / user_titles / sessions /
│                        # memos(含 deleted_at, tags) / memo_images / reactions / settings / login_attempts /
│                        # rate_limits / admin_logs / stats_daily / stats_uv_hashes 等
├── uploads/             # 公开图片
├── private_uploads/     # 非公开图片
└── avatars/             # 自定义头像
```

- 备份数据目录时请连同 `config.json` 一起保存；不要把数据目录提交到版本库（`.gitignore` 已忽略 `data/`、`*.db`、`*.zip` 等）。
- `session_secret` 泄露等同会话伪造风险，`config.json` 权限必须保持 `0600`。

---

## 安全与隐私提示

- **公开笔记与图片对所有访客可见，请勿发布敏感信息**；「仅登录」对任何已登录用户可见；「仅自己」仅作者本人可见（owner 也无法查看或删除他人「仅自己」笔记）。
- 头像、显示名、用户名、头衔属于公开资料；头衔纯装饰、不代表任何权限，请勿创建「官方 / 管理员 / 站长」等易混淆头衔。
- 请通过 HTTPS 对外提供服务，云安全组仅放行必要端口；网页安装向导请参考上文「安装抢注」提示尽快初始化。
- 媒体与头像通过受控路由提供，不可站外直链，私有文件未授权一律 404 且 `no-store`；响应头包含 CSP（nonce 脚本白名单、无外网资源）、`X-Content-Type-Options`、`Referrer-Policy`、`Permissions-Policy`、`X-Frame-Options`，HTTPS 下附加 HSTS。
- 反代请只做纯反代，不要把 `/opt/jotty` 或 `data/` 配成 `root` / `alias`；请求体上限建议 ≥ 16m，并透传 `Host`、`X-Forwarded-For`、`X-Forwarded-Proto`。
- 全站导出 ZIP 与备份包含非公开内容，请仅保存在可信位置；回收站保留 7 天期间图片仍占磁盘与配额，请勿把回收站当长期备份。
- API 令牌明文只显示一次，服务器仅存 SHA-256 哈希与短前缀；每个令牌 60 次/小时，泄露后立即在账户设置吊销。令牌权限 = 所选作用域 ∩ 账号权限，管理 / 设置类接口永不开放；给 AI / 机器人使用时请单独建普通账号并由站主签发最小作用域令牌，不要复用站长账号。`/api/v1/*` 只认 Bearer 令牌、不读取 Cookie 会话。
- 离线草稿仅存在当前浏览器 `localStorage`，不跨设备同步；Service Worker 只缓存 `/assets/` 下带哈希静态资源，不缓存 HTML、私有接口与媒体。
- 动态取色只能跟随系统明暗，网页无法读取手机壁纸或系统调色板；如需其他主题色请在后台外观设置选择种子色。默认输出 `robots: noindex`，可在后台开启索引。

---

## 开发与测试

开发规范（发布审批、验证门槛、测试与文档同步要求，AI 助手与人协作者均须遵守）见 [AGENTS.md](AGENTS.md)。

要求 Go ≥ 1.22（以 `go.mod` 为准）。前端无需构建步骤；只有修改动态取色 vendor 或全量色板 token 时才需要 Node 脚本。

```bash
# 格式 / 静态检查 / 测试（CI 同款门禁）
gofmt -l .                              # 必须无输出
go vet ./...
staticcheck ./...                       # go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
go test ./... -count=1 -cover > coverage.txt
python3 scripts/check-coverage.py coverage.txt   # 逐包覆盖率下限

# 前端语法与纯函数单测（Node 自带 node:test，无需 npm install）
for f in web/static/js/*.js; do node --check "$f"; done
node --test tests/js/core.test.js

# 真实浏览器 e2e 冒烟（可选，本地发版前跑；需要 Go + Python playwright + Chromium）
python scripts/e2e/smoke.py             # 自动构建临时二进制、起临时实例、46 项断言
# 若浏览器未安装：pip install playwright && python -m playwright install chromium

# pjax.js 体积预算：原始文件 gzip 后必须 ≤ 8192 B（由 TestPjaxGzipBudget 强制守卫）
node -e "const z=require('zlib'),f=require('fs');console.log(z.gzipSync(f.readFileSync('web/static/js/pjax.js'),{level:9}).length)"

# 本地运行
go build -o jotty ./cmd/jotty
./jotty init --data-dir ./data --listen 127.0.0.1:28080 \
  --site-url http://127.0.0.1:28080 --username admin --password 'Passw0rd!234' --display-name '站长'
./jotty serve --data-dir ./data

# 重新生成动态取色色板（可选）
# npm i --no-save @material/material-color-utilities esbuild
# node scripts/gen-tokens.mjs
# esbuild scripts/mcu-entry.js --bundle --format=iife --global-name=JottyMCU \
#   --minify --outfile=web/static/js/vendor/mcu.js
```

**动效规范**：所有动效（页面切换、pjax、菜单 / 弹窗 / Toast、列表编排）统一遵循项目 `jotty-motion` 技能红线：只用 `transform` / `opacity`、不出现空白帧、最小重绘、动画只作用于变化区块、默认克制版过渡、`prefers-reduced-motion` 随动画交付、不引第三方动效库。

**验收方式**：代码审查 + `go test` / httptest + 静态回归断言 + `scripts/e2e/smoke.py` 真实 Chromium 冒烟 + 真机手测。未手测项会在发布说明中列为待真机验收。

仓库结构：

```text
cmd/jotty/             CLI 入口（serve / init / passwd / backup / restore / version）
internal/auth/         argon2id、输入校验、会话与 CSRF 令牌
internal/config/       data/config.json 读写与校验
internal/db/           SQLite 打开、PRAGMA、迁移建表
internal/store/        用户、会话、设置、限流、日志等数据访问
internal/ops/          安装、改密、备份、恢复
internal/markdown/     Markdown 渲染、XSS 清洗、独立标签解析、外链品牌 logo
internal/demo/         内置演示数据集（仅未安装预览可用）
internal/server/       HTTP 路由、页面模型、后台与 API 处理（含 /api/v1）
docs/                  API.md（API v1 端点、作用域、错误码与 Agent 接入示例）
web/                   embed 的模板（含 partials/）、CSS、JS（core.js / pjax.js / app.js 入口 +
                       app-theme/shell/editor/notes/lightbox/pages/boot 7 个按序 defer 分片）
tests/js/              Node 自带 node:test 前端纯函数单测
scripts/               动态取色脚本、check-coverage.py 覆盖率门禁、e2e/smoke.py 冒烟脚本
install.sh             一键安装 / 管理脚本
jotty.service          systemd 单元示例
.github/workflows/     CI 与 Release 工作流
```

**CI / Release**：推送到 `main` 或 PR 运行 `gofmt` / `go vet` / `staticcheck` / JS `node --check` / `node --test` / `go test -cover` + 覆盖率门禁 / 交叉编译 / `install.sh` 语法检查；推送 `v*` 标签构建并发布 Release（`jotty-linux-amd64`、`jotty-linux-arm64`、`SHA256SUMS`、`jotty.service`、`install.sh`）。真实浏览器冒烟不放进默认 CI，发版前本地运行。

---

## 已知限制

1. 回收站条目保留 7 天期间图片仍占磁盘与配额；彻底删除或到期清理后才释放。
2. 离线草稿只存在当前浏览器 `localStorage`，不跨设备同步，清理站点数据即丢失。
3. 个人 API 令牌提供 `/api/v1` 的笔记读写、回收站、置顶、表情与标签接口；图片上传仍走网页端，管理 / 设置类接口不开放给令牌；每个令牌 60 次/小时。
4. Service Worker 仅缓存带哈希的 `/assets/` 静态资源，不提供离线页面或离线读笔记。
5. 访问统计为服务端页面级计数，无客户端埋点；UV 依赖 IP+UA 哈希，同一 NAT 多设备可能被区分为多个 UV。
6. 邀请码注册、TOTP、ZIP 导入、编辑历史、用户简介等候选功能属可选，未在本版实现。
7. 图片前端压缩依赖浏览器 `createImageBitmap` / WebP 编码能力，老旧浏览器回退原始文件由服务端校验兜底。
8. 每日维护任务随进程运行（启动后执行一次，此后每 24 小时一次），进程长期停止期间到期清理会在下次启动后补跑。
9. 时间线分页每批精确计数与过滤，超大笔记量（数千条以上）首页请求仍需扫描全部可见行；个人站点规模下无碍。
10. 详情 / 用户主页 / RSS / 后台概览使用 200 条上限的有界窗口。

---

## 常见问题

- **访问显示安装向导 / 想重新安装**：停止服务后删除 `data/` 目录再启动即可重新初始化。
- **后台改了端口后连不上**：新地址即时生效并写入 `config.json`，请确认云安全组 / 防火墙放行新端口；绑定失败会保留旧端口并提示。
- **执行 `jotty` 提示 command not found**：`install.sh` 会安装到 `/usr/local/bin/jotty`；手动部署请用绝对路径或自行创建软链接。
- **备份失败提示路径在数据目录内**：请把 `--out` 指向数据目录之外，例如 `/opt/jotty/backups/backup-$(date +%Y%m%d-%H%M%S).zip`。
- **从旧版本更新**：`sudo jotty update`（菜单 2）自动备份、替换二进制、重启并做健康检查，失败自动回滚。

---

## 服务器手测清单（v0.27.0，上线前逐项确认）

1. **升级与回归**：`sudo jotty` 选 2 更新到 `v0.27.0`，确认自动备份、健康检查与回滚正常；本版新增数据库迁移 v5（`badges.system` 列与数据迁移），升级后笔记 / 成员 / 头衔 / 徽标 / 令牌保持不变；老站后台「徽标管理」出现系统徽标「站长」（若老站此前已摘下站长标识则不自动佩戴；若站长原本佩戴自定义徽标则保留自定义；原名为「站长」的普通徽标被提升为系统徽标并从其他成员撤销）。
2. **系统徽标外观与佩戴**：站长登录查看首页 / 详情 / 主页 / 侧栏身份菜单 / 设置页身份行，名字旁显示金色「站长」徽标 chip（与普通徽标同样式）；`/admin/badges` 中系统徽标卡片标记「系统内置 · 不可删除 / 改名 / 授予他人」，无「授予全体」「删除」按钮，编辑对话框名称只读、颜色与图标可改；改成其他颜色 / 图标后全站生效（如紫色皇冠）。
3. **站长单徽标与摘下 / 重戴**：`/settings` →「我的徽标」列出全库徽标含「站长」，当前佩戴「站长」；点「不显示徽标」→ 全站不再显示「站长」而权限不变；点其他自定义徽标 → 只显示该徽标；点回「站长」→ 恢复；刷新保持，`/admin/logs` 可见 `badge.wear`。
4. **后台成员管理对话框**：`/admin/members` → 站长自身行「管理徽标」对话框包含系统徽标行（勾选锁定）；普通成员行不显示系统徽标行；站长保存后系统徽标授予始终保留；尝试给普通成员授予 / 佩戴系统徽标、或删除 / 改名 / 授予全体系统徽标均提示「系统徽标「站长」仅站长可佩戴，不可改名、删除或授予他人（可调整颜色与图标）」（`?ok=badge_system`）。
5. **图标扩充**：后台「新建头衔」「新建徽标」「编辑徽标」图标选择器显示 60 项（无图标 + 59 个内置图标，含皇冠 / 奖杯 / 奖章 / 钻石 / 火箭 / 火焰 / 云朵 / 月亮 / 太阳 / 咖啡 / 音乐 / 耳机 / 书本 / 学校 / 画笔 / 相机 / 电影 / 游戏 / 宠物 / 花朵 / 指南针 / 定位 / 礼物 / 铃铛 / 灯泡 / 科学 / 终端 / 蛋糕 / 羽毛 / 叶子 / 虫子 / 管理员等），保存后卡片 chip 正确渲染对应图标；无图标仍不渲染 icon 节点。
6. **导出导入**：`/admin/export` 导出 ZIP → 解压确认 `manifest.json` 不再含 `owner_badge_hidden`，`badges.json` 含一条 `"system": true` 的「站长」、`users_public.json` 含站长当前徽标 `"system": true`；新站导入后仍只有 1 个系统徽标且站长佩戴与导出时一致（导出佩戴自定义则恢复自定义）；手工构造把系统徽标授予 / 佩戴给普通成员的包导入后，该成员不持有也不佩戴系统徽标。
7. **权限与边界**：普通成员直接 `POST /settings/badge` 佩戴系统徽标返回 403；普通成员设置页看不到未授予徽标；`POST /settings/owner-badge` 已不存在；`/admin/badges` 新建同名「站长」返回 `badge_taken`。
8. **历史功能回归**：徽标库 / 头衔库新增编辑删除、成员管理、导入恢复 v1 / v2、账户设置佩戴与令牌、API `/api/v1`、RSS、卡片 chip、无图标徽标不渲染 icon 节点、`prefers-reduced-motion`、手机 360px 无横向滚动均正常。
9. **说明**：v0.26.1 的独立「站长身份标识」开关、`POST /settings/owner-badge` 接口与 `owner_badge_hidden` 设置已移除，由系统徽标取代；「站长」现在是徽标库中的系统徽标，勿删除 / 改名 / 授予他人。

> 历史版本（v0.23.2 及以前）的详细改动、验证记录与手测清单已归档到 [RELEASE_NOTES.md](RELEASE_NOTES.md)。

---

## 版本历史

每个版本的详细改动与验证数据见 [RELEASE_NOTES.md](RELEASE_NOTES.md)。

- **v0.27.0**：「站长」并入徽标库成为系统内置徽标（默认金色 + 管理员图标，仅站长持有与佩戴，不可删除 / 改名 / 授予他人，可改颜色与图标），移除 v0.26.1 的独立站长身份标识开关与接口；站长严格限佩戴 1 枚徽标（佩戴其他徽标时不显示「站长」）；头衔 / 徽标内置图标由 27 个扩充到 59 个（+ 无图标共 60 项）；数据库迁移 v5（`badges.system` 列与数据迁移）；导出 / 导入保留系统徽标并剥离普通成员的系统徽标授予。
- **v0.26.1**：站长的「站长」身份标识可摘下 / 重新显示（账户设置「我的徽标」卡片与后台成员管理「管理徽标」对话框），摘下后全站名字旁不再显示「站长」标签但角色、后台与权限不变，已佩戴的自定义徽标 / 头衔不受影响；导出包通过 `manifest.owner_badge_hidden` 保留该偏好并在导入恢复时生效。
- **v0.26.0**：站长可在后台成员管理与账户设置摘下自己佩戴的徽标 / 头衔（成员管理不再禁用站长自身行的「管理徽标 / 管理头衔」）；`/admin/export` 新增「导入恢复」（`POST /admin/import`，仅站长 + CSRF + 二次确认），支持导入 v1 / v2 导出 ZIP 恢复笔记、图片、成员、头像、头衔 / 徽标与表情反应，重复导入幂等、非法包整体拒绝；导出升级为 `jotty-export-v2`（新增 `avatar_key`、`titles.json`、`badges.json`）。
- **v0.25.0**：自定义徽标库（仅站长管理、可授予 / 撤销 / 授予全体），头衔与徽标各限佩戴 1 枚，内置图标白名单（无图标不渲染任何 icon 节点），徽标用于 AI 身份标识但不新增角色或权限；数据库迁移 v4。
- **v0.24.0**：完整 `/api/v1`（读取 / 创建 / 编辑 / 置顶 / 表情 / 删除进回收站 / 恢复 / 彻底删除 / 标签）、令牌作用域（`memos:read` / `memos:write` / `tags:read`，权限 = 作用域 ∩ 账号权限）、后台为成员签发令牌、`docs/API.md`；限流保持 60 次/小时/令牌。
- **v0.23.2**：移动端编辑时隐藏「回到顶部」避免与发布按钮重叠；编辑态按钮改为「修改」；公开笔记乐观卡片不再短暂显示「公开」chip；取消置顶即时回到时间顺序；README 重整。
- **v0.23.1**：外链品牌 Logo 增加左侧间距；移除移动端右下角「写笔记」FAB，回到顶部按钮下移。
- **v0.23.0**：标签入口改为底部图标 + 浮层；外链 27 个常见站点品牌 Logo；修复发布按钮重复「发布发布」。
