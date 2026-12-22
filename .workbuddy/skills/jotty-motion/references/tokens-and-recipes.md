# Token 与组件配方

> Jotty 自身 token 以 SPEC §3.13（`docs/spec/motion.md`）为准（MD3 体系）。Emil Kowalski 的取值只在 SPEC 未规定时作为补充。**不要另造平行 token**：优先复用代码库已有的 `--ease-*` / `--duration-*`；缺什么就往同一套 token 里加。

## 缓动

**Jotty（SPEC 优先）**

| 用途 | 曲线 |
|---|---|
| 标准 | `cubic-bezier(0.2, 0, 0, 1)` |
| 强调 / 弹性 | `cubic-bezier(0.34, 1.56, 0.64, 1)` 或 WAAPI spring / CSS `linear()` |
| 加速（退场） | `cubic-bezier(0.3, 0, 0.8, 0.15)` |
| 减速（进场） | `cubic-bezier(0.05, 0.7, 0.1, 1)` |

**Emil 补充（SPEC 未规定时用）**

```css
--ease-out: cubic-bezier(0.23, 1, 0.32, 1);      /* UI 进场/退场，强减速 */
--ease-in-out: cubic-bezier(0.77, 0, 0.175, 1);  /* 屏幕内移动/变形 */
--ease-drawer: cubic-bezier(0.32, 0.72, 0, 1);   /* iOS 风格抽屉 */
```

**选择顺序（Emil）**：进场 / 退场 → ease-out；屏幕内移动 / 变形 → ease-in-out；hover / 颜色变化 → ease；匀速运动（跑马灯、进度条）→ linear；默认 → ease-out。

**绝对不要在 UI 上用 `ease-in`**：它起步慢，正好拖慢用户盯着看的那一刻；200ms 的 ease-out 比 200ms 的 ease-in 感觉更快。浏览器内置的 ease-out 太弱，刻意设计的动画用上面的强曲线。

## 时长

| 元素 | 时长 |
|---|---|
| 按钮按压反馈 | 100–160ms |
| Tooltip、小浮层 | 125–200ms |
| 下拉菜单、选择器 | 150–250ms |
| 弹窗、抽屉 | 200–500ms |
| 营销 / 讲解类 | 可以更长 |

**规则**：UI 动画保持在 300ms 以内；弹窗、抽屉、面板、Toast 是有记录的例外。180ms 的下拉比 400ms 的更跟手。

**Jotty 时长档位（SPEC）**：微交互 100–200ms；标准 250–350ms；容器 / 共享元素 350–600ms；列表编排每项 40ms、最多 8 项；页面切换默认 ≤200ms（v3.11）。

## 属性与物理感

- 只用 `transform` 与 `opacity`（Jotty 另允许 `filter` 用于遮罩模糊、`clip-path` 用于主题圆形揭示）。`width` / `height` / `margin` / `padding` / `top` / `left` 会触发布局与重绘。
- **绝不从 `scale(0)` 开始**：从 `scale(0.9–0.97)` + `opacity: 0` 起。现实中没有东西凭空出现。
- 浮层 / 菜单 / Tooltip 的 `transform-origin` 设在触发元素上；**弹窗例外**，居中显示。
- `translate()` 用百分比（相对自身尺寸），优先于写死像素。
- 不要用父元素的 CSS 变量驱动子元素的 transform（会为每个子元素重算样式），直接设在该元素上。
- 按钮按压：`transform: scale(0.97)`（0.95–0.98 之间），`transition: transform 160ms var(--ease-out)`。

## 工具选择（由便宜到贵）

| 需求 | 工具 |
|---|---|
| hover、按压、颜色、可用 class/属性控制的状态切换 | CSS transition |
| 挂载时的进场动画，无需 JS 状态 | CSS `@starting-style` |
| 预定动作，且页面加载繁忙时仍需流畅 | CSS animation（`transform` / `opacity` 走合成线程） |
| 需要程序控制又要 CSS 性能，不引库 | WAAPI（`element.animate()`） |
| 弹簧、布局动画、退场动画、手势驱动 | 动效库 —— **Jotty 不使用**，改用 WAAPI spring 或 CSS `linear()` |

页面加载繁忙时 CSS 动画比 JS 更稳（rAF 会在加载、脚本、绘制时掉帧）。预定动作交给 CSS，动态与可打断的动作交给 JS。

## 可打断与退场

- **快速重复触发的元素用 transition，不用 keyframes**（Toast、开关等）：transition 会从当前值重新瞄准，keyframes 从零重启。
- 手势用弹簧，因为被打断时保留速度。Jotty 无动效库时用 WAAPI + 弹簧参数或 CSS `linear()`。
- **怎么进就怎么出**：从底部滑入的 Toast 从底部离开。
- 用户在「决定」时慢、系统响应时快（长按确认 2s 线性，松开后 200ms ease-out）。

## reduced-motion 与指针门控（随动画一起交付）

```css
@media (prefers-reduced-motion: reduce) {
  .element { animation-name: fade; }  /* 相同时间，只留 opacity，去掉位移 */
}
@keyframes fade { from { opacity: 0; } }

@media (hover: hover) and (pointer: fine) {
  .element:hover { transform: scale(1.05); }  /* 触屏点击会误触发 hover */
}
```

reduced-motion 意味着**更少更轻**，不是零：保留帮助理解的过渡，去掉位移与位置变化。Jotty 额外要求：**降级后仍不得出现空白帧**。

## 组件配方要点

- **按钮**：状态层 + 涟漪 + 轻缩放；按压 `scale(0.97)`、100–160ms。
- **下拉菜单 / Tooltip**：从锚点缩放淡入，150–200ms，菜单项 20ms 错峰；方向按可用空间统一判定（默认向下，不足则向上翻转），三端同一逻辑。
- **Dialog**：居中，`scale(0.92→1)` + 淡入，遮罩淡入；手机底部按钮固定、内容可内滚。
- **Toast**：transition（可打断），从哪进从哪出。
- **手风琴 / 展开全文**：高度动画是唯一可接受的 `height` 例外，或用 `grid-template-rows` 过渡。
- **列表行插入 / 删除**：只动该行（≤8px 位移 + 淡入淡出），其余行 FLIP 补位；错峰 30–80ms。
- **页签指示胶囊**：滑动 ≤200ms，不得晚于内容出现。
- **页面切换（pjax）**：DOM morph + 轻量交叉淡化（旧 60ms → 新 140ms，≤200ms，无位移），旧内容保留到新内容就位。

## 「不要这样写」自检表

| 不要 | 改成 |
|---|---|
| `transition: all` | 明确写出属性名 |
| `transform: scale(0)` 进场 | `scale(0.95)` + `opacity: 0` |
| UI 上用 `ease-in` | ease-out 或强自定义曲线 |
| 刻意设计的动画用浏览器内置 ease-out | `cubic-bezier(0.23, 1, 0.32, 1)` |
| 快捷键 / 每天上百次的操作加动画 | 不加动画 |
| 无理由超过 300ms 的 UI 动画 | 150–250ms |
| 锚定触发元素的浮层用 `transform-origin: center` | 设在触发元素上（弹窗除外） |
| Toast / 开关 / 快速触发元素用 keyframes | CSS transition |
| 动 `width` / `height` / `margin` / `padding` / `top` / `left` | `transform` / `opacity` |
| 未门控的 `:hover` 动效 | `@media (hover: hover) and (pointer: fine)` |
| 缺 `prefers-reduced-motion` | 更轻的变体，而不是零 |
| 所有元素同时进场 | 30–80ms 错峰 |
| 整块主内容区淡出再淡入 | 节点级 morph，动画只给变化区块 |
| 先清空容器再渲染再淡入 | 新内容先就位，再叠放交叉过渡 |

来源：SPEC §3.13（`docs/spec/motion.md`）/ §3.17（`docs/spec/pjax.md`）（v3.9–v3.13 增补）；Emil Kowalski `animate` 与 `review-animations` 技能（MIT）。
