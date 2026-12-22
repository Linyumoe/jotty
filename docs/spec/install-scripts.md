# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.15**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.15 一键安装与管理脚本（核心交付）

- **`install.sh`**：`curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash`（或下载后 `sudo bash install.sh`）；脚本自装为 `/usr/local/bin/jotty`；子命令 `jotty install|update|uninstall|status|info|start|stop|restart|port|backup|restore|firewall|about`。
- **交互菜单**：任意目录输入 `jotty` 打开（清屏重绘、输入序号、回车返回）：基础功能（1 安装 / 2 更新 / 3 卸载）、服务管理（4 状态 / 5 查看或重置登录信息 / 6 启动 / 7 停止 / 8 重启）、配置管理（9 备份 / 10 恢复 / 11 修改端口 / 12 放行防火墙端口）、高级（13 更新管理脚本 / 14 安装修复 systemd / 15 关于）、0 退出。未安装只显示安装与关于 / 退出。
- **安装流程（自动，不交互提问）**：检查 root / systemd / Linux / 架构 → 已安装则进菜单 → 下载最新 Release 二进制与 `SHA256SUMS` 并校验 → 建系统用户 `jotty`（nologin）与 `/opt/jotty`、`/opt/jotty/data`（0700）、`/opt/jotty/backups` → 随机生成端口（20000–29999 未占用）、用户名（`jotty_` + 4 位）、密码（16 位无歧义字符）、站点地址 `http://<公网 IP>:<端口>` → `jotty init` → 写 `/etc/systemd/system/jotty.service`（`User=jotty`、`ExecStart=/opt/jotty/jotty serve --data-dir /opt/jotty/data`、`Restart=always`、开机自启）→ `systemctl enable --now jotty` → 本机探测 `/__health` 含 `jotty-health-ok` → ufw / firewalld 启用时放行端口 → 写 `/opt/jotty/install-info.txt`（0600：地址 / 用户名 / 密码 / 端口 / 时间）→ 打印地址、用户名、密码并提示安全组放行。
- **更新**：下载最新 Release + 校验 → 自动备份 `data/` → 停服务 → 旧二进制留 `.bak` → 替换 → 启动 → 健康检查；失败自动回滚；数据不动；无迁移历史（结构不符删 `data/app.db` 重建）；`/opt/jotty` 设为 `root:${RUN_GROUP} 0775`。
- **卸载**：醒目警告将删除 `/opt/jotty` 全部内容、systemd 服务与 `/usr/local/bin/jotty`；**必须手动输入 `delete`（完全匹配）**才执行，其他输入或回车取消；执行后停用删除服务、删目录与命令、`daemon-reload`，可选关闭曾放行端口。
- **菜单其他项**：状态（服务、端口、数据目录、磁盘、版本）；查看 / 重置登录信息（读 `install-info.txt`，重置调 `jotty passwd` 并更新文件）；启停重启走 `systemctl`；备份 / 恢复调 `jotty backup` / `jotty restore`；修改端口改写 `config.json` 并重启（校验合法且未占用）；放行防火墙端口；更新管理脚本（重拉 `install.sh` 覆盖）；关于。
- **二进制子命令**：`serve [--data-dir] [--listen]`；`init …`；`passwd --data-dir --username --password`（重置并吊销该用户全部会话）；`backup --data-dir --out <zip>`（SQLite 在线备份 + 打包 `uploads/ private_uploads/ avatars/ config.json`）；`restore --data-dir --from <zip>`；`version`。
- 无脚本手动方式仍可用：上传二进制到 `/opt/jotty/jotty` 运行，走网页安装向导；面板反代到监听端口并申请 HTTPS。
