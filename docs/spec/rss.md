# Jotty SPEC §3 拆分文件

> 来源：`SPEC.md` §3 功能规格；编号 **§3.14**，条款原文原样搬移（未改一字）。
> 索引：[SPEC.md §3 功能规格](../../SPEC.md#3-功能规格)

### 3.14 RSS 与导出

- `GET /feed.xml`：Atom 1.0，`Content-Type: application/atom+xml; charset=utf-8`；最新 20 条**公开**笔记；纯文字 HTML（不内嵌图片，图片以「〔图片〕」占位）；作者显示名 / 用户名、`updated`、链接 `/m/{id}`；`?tag=` 可选；`Cache-Control: public, max-age=300`；全量 XML 转义。ZIP 导出见 3.10。
