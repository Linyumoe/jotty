---
name: jotty-motion
description: Jotty（小记）前端动效的实现与验收手册。写或改任何动画、页面切换、pjax 无刷新导航、菜单/弹窗/Toast/列表编排、审查动效观感、做动效验收时使用本技能。它把 SPEC 的动效硬性条款（无空白帧、最小重绘、默认克制版过渡、菜单方向统一、reduced-motion 降级）与 Emil Kowalski 动画技能的取值表合成一套可执行流程。动效是 Jotty 的核心验收项，不允许后补或跳过。
agent_created: true
---

# Jotty Motion

Jotty 的动效以「克制、局部、无空白帧」为基调：只动真正变化的区块，只用 `transform` / `opacity`，过渡短促，不做整页闪一下。本技能给出从「该不该动」到「怎么实现」再到「怎么验收」的完整流程。

## 权威来源与优先级

1. **`SPEC.md`（唯一需求来源）** — §3.13 视觉与动效（`docs/spec/motion.md`）、§3.17 无刷新站内导航（`docs/spec/pjax.md`，经 `SPEC.md` §3 索引定位）、§3.24（`docs/spec/md3.md`）、§9 默认值中动效相关条目。**动手前必须回读这些章节的最新内容**，本技能的摘录可能滞后于 SPEC。
2. `references/spec-motion-rules.md` — 上述条款的速查摘录。
3. `references/tokens-and-recipes.md` — Jotty 缓动/时长 token、组件配方要点、Emil 补充取值。

冲突时以 SPEC 为准：SPEC 的 MD3 缓动 token（标准 `cubic-bezier(0.2,0,0,1)` 等）优先于 Emil 的 `--ease-out: cubic-bezier(0.23,1,0.32,1)`；SPEC 没规定的细节才用 Emil 的取值。

## 硬性红线（不可协商）

- **只用 `transform` / `opacity`**（FLIP 测距除外；`clip-path` 仅用于主题圆形揭示）。不动 `width` / `height` / `margin` / `padding` / `top` / `left`。
- **不出现空白帧**：任何过渡的每一帧，主内容区都不得完全空白。新内容先插入就位再交叉过渡；禁止「先清空容器 → 再渲染 → 再淡入」。
- **最小重绘**：pjax 替换主内容区用节点级 DOM morph，只更新真正变化的节点。页面头部、页签栏、筛选栏、卡片外框、未变数据行保留原节点与状态，不重绘、不重播动画。
- **动画只作用于变化区块**：进入/退出动画只加在本次新增或移除的区块上；未变化元素不参与任何淡入、位移、缩放。
- **默认过渡是克制版**：页面切换只做轻量交叉淡化（旧 60ms 淡出 → 新 140ms 淡入，总 ≤200ms），**无位移、无缩放**。方向滑动（`data-nav-transition="axis"`）为可选模式，默认关闭。
- **菜单/浮层方向三端统一**：默认向下展开，仅当下方空间不足时自动向上翻转；不得按端写死方向。
- **不引入第三方动效库与外部 CDN**：CSS 变量 + Transitions/Animations + WAAPI + 自写 FLIP helper + View Transitions；pjax 脚本自写、gzip ≤8KB。
- **`prefers-reduced-motion: reduce` 随动画一起交付**：取消位移/缩放/共享元素/视差，仅保留极短淡入或直接切换，但**仍不得出现空白帧**。
- **不得让高频动作用动画**：键盘快捷键、每天上百次的操作不加动画（SPEC §3.13 清单之外的默认判断）。
- **`will-change` 只在动画期间添加**；过渡期间不给主内容区加滤镜、阴影、`mix-blend-mode`（避免发虚、亮度跳变、双影）。

## 工作流程

1. **回读 SPEC**：§3.13、§3.17、§9 动效条目，确认当前版本的硬性要求。
2. **判断该不该动**：按频率分级——每天上百次（快捷键、命令面板）不加动画；每天几十次（hover、列表导航）只做极轻反馈或不动；偶发（弹窗、抽屉、Toast）标准动画；罕见/首次（引导、成功庆祝）才允许「 delight 」。
3. **命名目的**：反馈 / 空间连续性 / 状态指示 / 避免突兀跳变 / 解释。命不出目的就不做。
4. **选最便宜的工具**：能用 CSS transition 就不写 JS；进场用 `@starting-style`；预定动作且需在加载期保持流畅用 CSS animation；需要程序控制又不想引库用 WAAPI。**Jotty 不装动效库**。
5. **取值**：从 `references/tokens-and-recipes.md` 取曲线与时长，优先复用代码库已有 token，**不要另造一套平行 token**。
6. **实现**：满足上面的红线；可打断（用 transition 而非 keyframes 处理可快速重复触发的元素）；`transform-origin` 设在触发元素上（弹窗除外）。
7. **自检**：逐条对照红线与 SPEC §3.13 清单；参照 `references/tokens-and-recipes.md` 的「不要这样写」表。
8. **验收**（SPEC v3.16：**不使用自动化浏览器**，不安装/不依赖 Playwright、Browser Use 等；以下均为人工手测或静态检查，缺少自动化环境不得阻塞交付）：
   - 慢放逐帧看：人工用 DevTools Animation inspector 或手动录屏 2–5× 慢放，确认无空白帧、无双影、无亮度跳变、无抖动。
   - 打断测试：动画进行到一半时再点别处，不跳变、不叠页、不残留旧页。
   - 三档手机宽度（360 / 390 / 412px）与桌面各看一遍；开启系统「减少动态效果」再各看一遍。
   - 观感主观标准：切换后视线不需要重新找内容，不觉得「整页闪了一下」。
9. **交付说明**（简短）：一行材料清单（工具 / 属性 / 曲线 / 时长），加上需要人眼确认的检查点。

## 何时配合 Emil 动画技能（已装在用户级 `~/.workbuddy/skills/`）

| 场景 | 技能 |
|---|---|
| 从零写一个动画并要一次通过严格审查 | `animate`（含 RECIPES.md 组件配方） |
| 审查已有动画代码 / diff | `review-animations`（STANDARDS.md 是取值依据） |
| 全局动效审计并给优先级改造方案 | `improve-animations` |
| 找出并删掉不该有的动画（观感发腻时首选） | `remove-animations` |
| 动画掉帧、性能排查 | `animation-performance` |
| 多个元素协同编排（谁先谁后、谁不动） | `choreograph` |
| 动画被打断时跳变/重启 | `interrupt-ui` |
| 需要准确描述动效需求 | `animation-vocabulary` |

使用这些技能时，把 SPEC 的红线作为额外约束传进去；它们给的取值若与 SPEC 冲突，以 SPEC 为准。

## 常见任务的默认做法

- **页面/页签切换**：DOM morph + 轻量交叉淡化（≤200ms，无位移）。旧内容保留到新内容就位后再开始淡出。
- **列表行新增/删除**：只对该行做进入/退出（≤8px 位移 + 淡入淡出），其余行用 FLIP 补位。
- **下拉菜单 / Tooltip**：从触发元素缩放淡入（`transform-origin` 在锚点），150–200ms，菜单项 20ms 错峰；方向按可用空间统一判定。
- **Dialog**：居中，`scale(0.92→1)` + 淡入，遮罩淡入；手机端底部按钮固定、可内滚。
- **Toast**：用 transition 而非 keyframes（可打断），从哪进就从哪出。
- **按钮**：状态层 + 涟漪 + 轻缩放；按压 `scale(0.97)`、100–160ms。
- **主题切换**：View Transitions 圆形揭示或交叉淡入，`theme-color` 与占位色同步。

## 资源

- `references/spec-motion-rules.md` — SPEC 动效条款速查（§3.13 清单 14 项、§3.17 pjax 过渡与硬性增补、§9 相关默认值）。
- `references/tokens-and-recipes.md` — Jotty 缓动/时长 token、Emil 补充取值、组件配方要点、「不要这样写」自检表。
