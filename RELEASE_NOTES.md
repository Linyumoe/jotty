# Jotty v0.16.1-m1（M3 灯箱体验修复）

这是 v0.16.0-m1 的纯修复版，只改灯箱动效，不涉及需求、数据格式或 M3 功能范围。M3（图片与自定义头像）的全部功能保持可用。

## 修复了什么

- **放大图片不再卡顿**：移除了打开灯箱时的整页 View Transition（它把整页拍成快照，并在缩放时持续合成一层全屏模糊）；灯箱改为背景 + 图片局部淡入，不重绘整页。入场动画只保留 `opacity`，不再用 `filter: blur()` / `transform: scale()` 关键帧——此前 `fill-mode: both` 会把 `scale(1)` 钉住并压制放大变换。缩放过渡由 220ms 缩到 160ms，`will-change: transform` 只在放大期间挂到图片本身，复位即移除。
- **侧边栏不再变半高**：整页快照会让 `position: sticky; height: 100dvh` 的侧栏在过渡中高度算错；现在开灯箱只切换 `body.overflow` 与灯箱自身的显隐，侧栏是纯局部变化，不参与任何过渡。
- 关闭灯箱时清理 `will-change` 与 `transition` 内联样式，避免残留影响下次打开。

## 保持一致的部分

图片上传（三来源 + 前端压缩）、WebP 三档 + GIF、受控媒体 / 头像路由、配额与可见性迁移、自定义头像全站同步、各档限流与安全头——行为与 v0.16.0-m1 完全相同。

## 线上需要怎么做

在服务器任意目录执行 `sudo jotty`，选菜单 **2「更新」**：自动备份 → 下载并校验新二进制 → 替换 → 重启 → 健康检查，失败自动回滚。`config.json`、数据库、`data/uploads/`、`data/private_uploads/`、`data/avatars/` 与已有图片 / 头像全部保留。

## 验证

`go vet ./...`、`go test ./...`（含新增灯箱动效静态回归断言）、`node --check`、`bash -n install.sh`、linux amd64/arm64 交叉编译，全部通过。CI 与 Release 资产校验见 GitHub。

完整说明见仓库 `README.md`。
