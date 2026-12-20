# folio Android 设计契约

本文是 Android 客户端的视觉与交互契约。共用原则见 [`docs/design/ui-principles.md`](../../design/ui-principles.md)，行为与同步契约见 [`parity.md`](../parity.md)，逐屏映射到平台组件见 [`platform-mapping.md`](platform-mapping.md)。

> 基准形态：Compact Phone（`WindowWidthSizeClass.COMPACT`，参考视口 **390×844 dp**）。旧 `prototype.html` 已删除，不得作为参考；一切以当前代码与 PDF 决定为准。

## 1. 三层契约

- **绑定层**：信息架构（四个功能完整的工作区）、组件族与密度、状态语义、双语词条、颜色角色、inset 与触控下限、动效类别。实现必须严格照做。
- **参考层**：具体间距、字号阶梯、图标字形、圆角层级。按 M3E token 落地，允许平台适配的微调。
- **不要求层**：示例数据、占位图、仅为填满版面的像素值。不复刻任何静态稿。

## 2. 主题与颜色

`Theme.kt` 的根主题是 `MaterialExpressiveTheme`：

```kotlin
colorScheme = if (darkTheme) darkColorScheme() else expressiveLightColorScheme()
motionScheme = MotionScheme.expressive()
```

- 浅色用 M3E 表达型亮色方案，深色用 `darkColorScheme()` 并显式绑定本项目的 surface 层级；深色不是浅色反色。
- `ExtendedColors` 实际包含五个槽位：`quietArt`（趣味空状态插画色板）、`ai`（总结卡渐变）、`warning`、`feedPalette`（8 色订阅源兜底）、`feedInk`。不得引用不存在的 `faint` / `workspaceVideo` 等旧名。
- 颜色从 `MaterialTheme.colorScheme` 与 `LocalExtendedColors.current` 读取；组件内禁止 `Color(0xFF…)` 字面量，禁止自创品牌色。默认不启用壁纸动态取色。
- 工作区品牌色只用于图标：视频 `#ff0033` / 深色 `#ff5b74`，RSS `#2bb24c` 深浅一致，稍后读 `#f46b26` / 深色 `#ff8b52`，微信读书 `#35a8ff` / 深色 `#6cc3ff`；未选中图标用 `onSurfaceVariant`（muted），不用品牌变体。
- 正文与正文级文字在浅/深两套 surface 上均须 ≥ 4.5:1；`onSurfaceVariant` 可用于次级文字与底栏未选中态，但不得用低对比色承载正文。

## 3. 字体与排版

- 界面字体跟随系统 `FontFamily.SansSerif`，代码与路径用 `FontFamily.Monospace`；阅读器由 `ArticleFont.kt` 以 WOFF2 注入 Geist，中文回落与 macOS 同源。
- 设置页通过 SAF `OpenDocumentTree` 一次性授权字体文件夹，复制 `.ttf`/`.otf` 到应用私有目录并注入阅读器；授权丢失可重新选择，正文回落内置字体。
- 所有字号与行高用 `sp` 并响应系统缩放；字重只用 Normal / Medium / SemiBold；计数、时长、时间戳开启 `tnum` 等宽数字。
- 阅读器字号为 **12–26 sp 滑块**（`ArticleTemplate.MIN_FONT_SIZE_SP = 12`、`MAX_FONT_SIZE_SP = 26`），阅读宽度三档 **28 / 36 / 48 em**（`ReadingWidth.NARROW/MEDIUM/WIDE`）；字号与宽度存在本机 `readerPrefs`，正文、标题、行高、引用、代码与段距一起变化。
- WebView 的 CSS 显式跟随 App 主题（浅/深），正文两端对齐并优化中文段距；双语逐段对照或纯译文替换由顶栏状态切换。

## 4. 间距、圆角与导航外壳

- 4 pt 阶梯：4/8/12/16/20/24/32 / 40 / 48 dp。内容左右边距 16 dp，视频网格列间距与行间距 12 dp。
- 圆角按语义：角标 4 dp、输入与引用 8 dp、普通卡片 12–16 dp、弹层与对话框 20–28 dp、头像与胶囊 50%。
- 悬浮胶囊四底栏（`FloatingBottomBar.kt`）：四项为 **Videos / RSS / Read Later / WeRead**，选中用 Filled 图标、未选中 Outlined；顺序与显隐在 `Settings → Customize bottom bar` 调整（`sh.calvin.reorderable` 长按拖动，至少保留一项），偏好仅存本机。触控热区 ≥ 48×48 dp、相邻 ≥ 8 dp。
- 设置入口不是底栏标签：每个主页面顶栏右上角的齿轮打开全屏 Settings（带返回箭头，隐藏底栏）。
- `enableEdgeToEdge()` 在 `setContent` 之前调用；`innerPadding` 传给 `LazyColumn(contentPadding = …)` 并 `consumeWindowInsets`，不在父容器上叠 `Modifier.padding`；含输入框的页面用 `WindowInsetsRulers.Ime`。

## 5. 各工作区规格

### 5.1 视频

- 顶栏：搜索按钮、收藏、频道/分组抽屉、刷新、设置齿轮。点搜索后顶栏**原位**变为返回箭头 + 输入框 + 清除，不占列表高度；退出搜索清空关键词。列表页没有常驻过滤条与搜索框。
- 内容：默认双列 `LazyVerticalGrid(GridCells.Fixed(2))` 的 16:9 卡片，16 dp 圆角、时长角标、20 dp 频道头像、未读点、两行标题截断；频道名可省略，相对时间不截断。短标题用 `maxLines = 2`、`TextOverflow.Ellipsis`，长词软断行。
- `All` / `All Unwatched` / `Favorites` 与频道/分组目的地收进 `ModalBottomSheet`。Shorts 必须过滤。
- 频道页沿用双列网格，末尾 `ChannelHistoryControl` 只用 `OutlinedButton`（可用/加载/耗尽三态），近期无上传时画趣味插画空状态卡（`FilledTonalButton`）。
- 点卡片进入视频详情页（打开外部 YouTube 才标记已读），可用系统预测性返回退回。

### 5.2 RSS

- 顶栏：全部已读、刷新、订阅管理、设置齿轮；顶部筛选胶囊（All / Today / Unread / Starred + 分组）与搜索框。
- 文章行：18 dp 网站图标或 8 色 5 几何兜底、源名省略、相对时间固定、星标高亮；左侧 8 dp 未读圆点、两行标题、可选双语译文标题、两行摘要、右侧 72 dp 缩略图（失败回落订阅源图标）。已读行用字重与 muted 区分，**禁止**用 opacity 降对比。
- 全文文章打开全屏独立阅读器（隐藏底栏），触发可折叠 AI 总结卡；失败保留摘要，可重新生成并永久缓存。
- 悬浮操作栏提供已读 / 星标 / 浏览器打开 / 抓全文 / 排版 / 分享 / 章节；`Aa` 面板含 12–26 sp 与 28/36/48 em 三档。
- 三态刻度轨（大纲 + 进度/高亮）：滚动中淡出、停留后浅灰、触摸刻度时回到默认色；只映射 H2，`< 2` 个隐藏、`2–12` 个 1:1、`> 12` 个上限 12 个均匀采样；非交互，不拦截系统返回手势。

### 5.3 稍后读

- 顶栏含添加链接、刷新、来源/星标筛选胶囊、搜索；列表支持 Raindrop/RSS/手动来源与收藏筛选，正文离线可读。
- 阅读器同样有左侧大纲与右侧高亮轨；跨段落划词可保存高亮，高亮按块内 rune 区间同步，支持编辑、删除与笔记。

### 5.4 微信读书

- 四标签 **今日 / 回顾 / 书架 / 统计**；书架含书籍详情、划线、笔记、热门划线与书评，统计含周/月/年/全部范围的每日柱状图、阅读时长 Top 3 与分类偏好。
- 网页版 Cookie 登录：`WereadPairingPanel.kt` 支持粘贴 Cookie 与一次性扫码配对（二维码含 `folio-pair://v1` 载荷、6 位码、120 秒 TTL）。Cookie 只存本机私有目录，不进同步文件、日志或备份。
- 过期时提示重新登录但保留已缓存书架；详情失败跳过单本并保存其余书籍与笔记。

### 5.5 设置

- 全屏页，分组：同步目录（SAF）、YouTube API Key、刷新间隔、双 AI 接口（OpenCode Go / DeepSeek 切换、遮罩 Key、各自模型下拉，从 OpenAI 兼容 `/models` 拉取，四态完整）、翻译配置、阅读字体与字号、主题、界面语言、自定义底栏。
- 所选模型与密钥只存本机 SharedPreferences/DataStore，不进同步文件。

## 6. 四态与双语

- 状态优先级：`!HasAPIKey || ChannelCount == 0 → Empty`；`Refreshing && 无缓存 → Loading`；有可见内容 → Content（缓存优先）；被筛选为空 → Empty；无缓存且离线 → Offline；无缓存且有失败 → Error。
- 状态容器水平居中、最大宽 320 dp、外边距 32 dp；结构为 56×56 dp 图标 → 标题 → 说明 → 可选原因盒 → 操作区。Loading 用静态 12 张骨架卡，无脉冲动画。
- 双语词条：English（默认）/ 简体中文，设置页即时切换。底栏为 `Videos/RSS/Read Later/WeRead` 与 `视频/RSS/稍后读/微信读书`；微信读书 `Today/Review/Shelf/Stats` 与 `今日/回顾/书架/统计`。状态与空状态文案来自同一处，不带 em dash、不写感叹号、不伪造百分比。

## 7. 动效与 Reduce Motion

- 颜色与透明度用 `fastEffectsSpec` 且无回弹；空间位移/形变用 `fastSpatialSpec` / `defaultSpatialSpec`；全屏转场与预测性返回用 `slowSpatialSpec`。手势打断由弹簧继承速度，不把弹簧包在固定 `tween` 里。
- 系统 Reduce Motion 时：位移、缩放、波浪动画瞬时切换；颜色保留极短平滑；骨架屏保持静止。
- 禁止 `LocalMotionScheme`（已移除）、`WavyProgressIndicator`（已重命名）、固定时长截断弹簧。

## 8. 无障碍与隐私

- 所有控件有语义标签与可见焦点态；Touch target ≥ 48×48 dp；`font_scale = 1.3` 下不裁切、不重叠；`start`/`end` 与 `Icons.AutoMirrored.*` 支持 RTL。
- Cookie、API Key、AI Key、模型选择、划线与笔记正文只存本机；诊断只输出字段名与数量；同步文件里没有任何凭据或正文。
- 断网显示缓存内容，不把网络失败伪装成空库。

## 9. 390×844 验收矩阵

每屏在四组完整组合下截图对照：**Light×English、Light×简体中文、Dark×English、Dark×简体中文**。必检屏幕：视频列表、频道页与抽屉、视频详情、RSS 列表、RSS 阅读器（含 `Aa` 面板与刻度轨三态）、稍后读列表与阅读器、微信读书四标签、设置页与自定义底栏、四态（Empty/Loading/Error/Offline）。

附加压测：`font_scale = 1.3` 后复检关键列表、设置行、底栏标签与对话框；验收后恢复。每处视觉或布局差异必须逐条书面说明：属于参考层微调还是实现偏差，偏差须在验收前修复。风格漂移是缺陷，不是备注。
