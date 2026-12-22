# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.11**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.11 外观与动态取色

- 完整 M3 color roles（primary / on-primary / primary-container / … / surface / surface-container-lowest…highest / surface-variant / outline / outline-variant / error 等）、M3 字阶、M3 shape scale、M3 elevation、状态层——全部按 §3.24 执行；暗色对比度 ≥ WCAG AA。
- 动态取色：种子色经 Material Color Utilities（`@material/material-color-utilities` 本地打包）生成亮 / 暗两套 role 变量；优先级：后台默认（站点种子色 / 明暗）> 系统 `prefers-color-scheme` > `#6750A4`；预设 ≥12 色 + 自定义 HEX +「恢复站点默认」在后台外观设置；seed / 明暗存 localStorage；首屏内联轻量脚本避免闪烁（CSP nonce / 哈希）；`<meta name="theme-color">` 随主色更新。
- **取色入口**：访客侧无手动换色入口（顶栏已移除）；配置统一在后台「外观」；身份菜单「主题 / 外观」仅 owner 见并跳后台外观页；**禁止任何点了没反应的死按钮**。
- 能力边界（README 说明）：网页无法读取手机壁纸 / 系统 Material You 调色板，只跟随系统明暗。
- 图标用本地内联 SVG sprite / Material Symbols 本地化，无外网字体 / 图标 / CDN 请求。
