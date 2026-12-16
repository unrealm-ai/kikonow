# 首页图墙素材

首页（`view=market`，访客访问 `/` 时同样展示）顶部的双行滚动图墙与「AI 员工交付的作品」轨道都由 `manifest.json` 驱动。替换素材时只需要改这个目录，不用改代码，也不用重新构建前端。

## 当前素材

首发版本是 KIKO 自有宣传物料的压缩副本（高度 520px，WebP），原图位于仓库 `docs/assets/`。这些文件是占位素材，计划替换为用 RunningHub 平台为 KIKO 生成的专属素材。

## 替换规则

- 只放 KIKO 拥有版权或已获书面授权的素材。不要下载、热链或截取 RunningHub 等第三方网站展示的作品和横幅。
- 图片建议高度 480 至 600px，单张不超过 200 KB；视频用 `type: "video"`，提供 `poster`，单个不超过 4 MB，页面会静音循环播放。
- `label`、`title`、`caption` 必须同时提供 `zh-CN` 与 `en-US`。
- `action.type` 取 `section`（`templates` / `theater` / `selfhost` / `gallery`）、`scenario`（`complaints` / `meeting` / `incident`）或 `template`（官方模板 key）。缺失或不认识的条目会被页面忽略。
- 新增或替换后在此表登记来源。

| 文件 | 来源 | 权利说明 |
| --- | --- | --- |
| night.webp、chip.webp | `docs/assets/bd-deck/` | KIKO 自有 |
| launch.webp、release.webp | `docs/assets/kiko-launch-cover.jpg`、`kiko-product-release-poster.jpg` | KIKO 自有 |
| boss、friday、court、rpg、wuxian、weekly、heihua、reply、day1、quiz、opus（.webp） | `docs/assets/*-cover.jpg` | KIKO 自有 |
| hero-backdrop-light.webp、hero-backdrop-dark.webp | 为 `/new1` 定制生成的亮/暗色极简建筑光影背景图（WebP） | KIKO 自有 |
