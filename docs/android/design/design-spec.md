# folio Android 设计契约

本文是 Android 客户端的视觉与交互契约。共用原则见 [`docs/design/ui-principles.md`](../../design/ui-principles.md)，行为与同步契约见 [`parity.md`](../parity.md)，逐屏映射到平台组件见 [`platform-mapping.md`](platform-mapping.md)。

> 基准形态：Compact Phone（`WindowWidthSizeClass.COMPACT`，参考视口 **390×844 dp**）。旧 `prototype.html` 已删除，不得作为参考；一切以当前代码、PDF 决定与 `folio-clean-prototypes-handoff.zip` 设计底稿为准。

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
- `ExtendedColors` 包含六个槽位：`quietArt`（趣味空状态插画色板）、`ai`（总结卡颜色）、`workspace`（四工作区品牌色 `videos/rss/readLater/weRead`）、`warning`、`feedPalette`（8 色订阅源兜底）、`feedInk`。不得引用不存在的 `faint` / `workspaceVideo` 等旧名。
- 8 套预设色板 × 4 种风格（Tonal Spot / Vibrant / Expressive / Neutral）经 `ColorSchemeGenerator.kt` 派生 `colorScheme`；`AppearanceSettings` 的 themeMode、amoledPureBlack、dynamicColor、palette、schemeStyle、reduceMotion、hapticsEnabled、dockFollowTheme、fontScale13 仅存本机 SharedPreferences，不进同步文件。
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
- 悬浮胶囊四底栏（`FloatingBottomBar.kt`）：四项为 **Videos / RSS / Read Later / WeRead**，采用 folio SVG 几何图标（选中 Filled / 未选中 Outlined），选中态是连续滑动胶囊指示器（`fastSpatialSpec` 插值），底部带 surface 渐隐遮罩。`dockFollowTheme` 开启时胶囊跟随主题主色；`AppRoot.kt` 已完整接入 `BottomBarConfig` 的 5 个手势开关（双击 Videos/RSS 开启时分别打开频道管理与订阅管理，关闭时打开底栏自定义；长按 Videos/RSS 开启时先弹确认框再单事务标记对应未读条目已读；`confirmSwipeDelete` 控制稍后读左滑删前确认并与列表内开关同步），顺序、显隐与全部 5 个手势开关均在 `Settings → Customize bottom bar` 调整并仅存本机（`sh.calvin.reorderable` 长按拖动，至少保留一项）。触控热区 ≥ 48×48 dp、相邻 ≥ 8 dp。
- 设置入口不是底栏标签：每个主页面顶栏右上角的齿轮打开全屏 Settings（带返回箭头，隐藏底栏）；设置页为 M3E 分组卡片列表，不是二级滑入路由。
- `fontScale13` 开关在 `AppRoot.kt` 将应用内 `fontScale` 乘以 1.3，开启后须按第 9 节复检关键页面。
- `enableEdgeToEdge()` 在 `setContent` 之前调用；`innerPadding` 传给 `LazyColumn(contentPadding = …)` 并 `consumeWindowInsets`，不在父容器上叠 `Modifier.padding`；含输入框的页面用 `WindowInsetsRulers.Ime`。

## 5. 各工作区规格

### 5.1 视频

- 顶栏：搜索按钮、收藏、频道/分组抽屉、刷新、设置齿轮。点搜索后顶栏**原位**变为返回箭头 + 输入框 + 清除，不占列表高度；退出搜索清空关键词。列表页没有常驻过滤条与搜索框。
- **全部 / 未看 / 收藏**下划线 Tab 与 `HorizontalPager` 联动，指示条按 `currentPage + currentPageOffsetFraction` 实时插值；Scope Chip 与下拉刷新位于 Tab 下方，列表页不重复画过滤条。
- 内容：默认双列 `LazyVerticalGrid(GridCells.Fixed(2))` 的 16:9 卡片，16 dp 圆角、时长角标、收藏角标、20 dp 频道头像、未读点、两行标题截断；已看卡片标题弱化，频道名可省略，相对时间不截断。短标题用 `maxLines = 2`、`TextOverflow.Ellipsis`，长词软断行。
- 频道与分组 `ModalBottomSheet` 支持内联添加、分组长按拖拽排序、内联退订确认与 Undo Snackbar；Shorts 必须过滤。
- 频道页沿用双列网格，末尾 `ChannelHistoryControl` 只用 `OutlinedButton`（可用/加载/耗尽三态），近期无上传时画趣味插画空状态卡（`FilledTonalButton`）。
- 点卡片进入视频详情页，操作栏吸底固定（打开外部 YouTube 才标记已读），可用系统预测性返回退回。

### 5.2 RSS

- 顶栏：全部已读、刷新、订阅管理、设置齿轮；搜索收起至顶栏，**今日 / 全部未读 / 星标**三标签 `HorizontalPager` 取代常驻筛选胶囊，管理 Sheet 支持分组拖拽排序。
- 文章行：18 dp 网站图标或 8 色 5 几何兜底、源名省略、相对时间固定、星标高亮；左侧 8 dp 未读圆点、两行标题、可选双语译文标题、两行摘要、右侧 72 dp 缩略图（失败回落订阅源图标）。已读行用字重与 muted 区分，**禁止**用 opacity 降对比。
- 全文文章打开全屏独立阅读器（隐藏底栏），标题下内联胶囊触发可折叠 AI 总结卡；总结卡使用阅读主题同色系 tonal 样式，支持 SSE 流式吐字、停止与复制；失败保留摘要，可重新生成并永久缓存。
- 悬浮操作栏提供已读 / 星标 / 浏览器打开 / 抓全文 / 排版 / 分享 / 章节；`ReadingAppearanceSheet.kt` 内联阅读辅助、4 套阅读主题、12–26 sp 字号与内联字体列表（28/36/48 em 三档）。
- **双端对称双轨**（`ReadingTickRails.kt`）：左轨为 9 刻度阅读进度 + 已保存划线标记，右轨为自适应 H2 大纲；两轨下沉至拇指区（`28×196 dp`，距底 96 dp、距边 8 dp），滚动中淡出、停留后浅灰、触摸时回到默认色并显示预览气泡，点击刻度/划线跳转。大纲 `< 2` 个隐藏、`2–12` 个 1:1、`> 12` 个上限 12 个均匀采样；非交互指示器不拦截系统返回手势。

### 5.3 稍后读

- 顶栏含添加链接、刷新、来源/星标筛选胶囊、搜索；列表支持 Raindrop/RSS/手动来源与收藏筛选，正文离线可读。
- 列表行显示两行正文摘要与紧凑来源 / 已缓存 / 高亮计数徽章；支持左滑删除、右滑已读切换、卡片操作区星标切换、列表内删前确认开关（`rl-confirm-delete-toggle`）、卡片塌缩动画与撤销 Snackbar。
- 阅读器复用 `ArticleDetailScreen`，因此同样使用左 9 刻度进度+划线 / 右自适应 H2 大纲双轨与 `Aa` 面板；跨段落划词可保存高亮，高亮按块内 rune 区间同步，支持编辑、删除与笔记。

### 5.4 微信读书

- 四标签 **今日 / 回顾 / 书架 / 统计**；「旧句重逢」卡片含 72×100 dp 封面与翻转 / 跳过 / 复制 / 收藏动作。
- 书架为搜索 + 统计条 + 4 列纯封面网格（3:4 比例）；统计含周/月/年/全部滑动周期、柱状/散点切换、点击柱详情、26 周活跃热力图、仅基于真实缓存字段的偏好分析与导出统计文本分享（`Intent.EXTRA_TEXT`）。
- 网页版 Cookie 登录：`WereadPairingPanel.kt` 支持粘贴 Cookie 与一次性扫码配对（二维码含 `folio-pair://v1` 载荷、6 位码、120 秒 TTL）。Cookie 只存本机私有目录，不进同步文件、日志或备份。
- 过期时提示重新登录但保留已缓存书架；详情失败跳过单本并保存其余书籍与笔记。

### 5.5 设置

- 全屏两层结构（顶栏返回，隐藏底栏）：首页是 4 组 7 张入口卡片——`Content & Sync` 下 `Sync & Storage`、`Navigation Bar & Gestures`、`Reading & Fonts`；`AI & API` 下 `YouTube API`、`AI & Translation`；`Appearance & Language` 下 `Appearance & Language`；`About` 下 `About & Diagnostics`。每张卡片为图标 + 标题 + 一行副标题 + 右侧状态值（如 `Sync folder selected`、`No API key set`、`Light · EN`、版本号）与箭头。
- 七个二级页：`Sync & Storage`（同步目录 SAF、设备 ID）；`Navigation Bar & Gestures`（顶部悬浮底栏预览胶囊，点按切换显隐、长按拖拽排序；`Bottom bar gestures` 与 `Read Later gestures` 开关组：双击 Videos / RSS、长按 Videos / RSS、滑动删除前确认，全部持久化并接线）；`Reading & Fonts`（阅读字体与导入字体目录）；`YouTube API`（API Key 与后台刷新间隔）；`AI & Translation`（OpenCode Go / DeepSeek / OpenAI / Gemini 切换、遮罩 Key、各自模型下拉与自定义 Base URL，四态完整；SSE 流式输出与停止）；`Appearance & Language`（主题下拉 跟随系统/浅色/深色、AMOLED 纯黑、动态取色、8 套配色圆点选择、方案风格下拉 色调聚焦/活泼/鲜艳/中性、界面语言下拉 简体中文/English、动效与反馈的减少动态效果，及更下方的触感、底栏跟随主题色、1.3× 字号）；`About & Diagnostics`（版本、内存、诊断日志，清空日志为 1.5 s 长按确认）。
- 与设计底稿的已知偏差（待收口）：设计底稿的外观页用三行下拉（主题模式 / 配色方案 / 方案风格）且没有「动态取色」行；实现把配色方案做成 8 个圆点网格并保留动态取色开关。设计底稿的导航页标题为 `Navigation Bar`、以带开关的列表行调整显隐；实现页标题为 `Customize bottom bar`，用可点按的底栏预览胶囊调整显隐。
- 所选模型与密钥只存本机 SharedPreferences/DataStore，不进同步文件。

## 6. 五态与双语

- 状态优先级：`!HasAPIKey || ChannelCount == 0 → Empty`；`Refreshing && 无缓存 → Loading`；有可见内容 → Content（缓存优先）；被筛选为空 → Empty；无缓存且离线 → Offline；无缓存且有失败 → Error。
- 状态容器水平居中、最大宽 320 dp、外边距 32 dp；结构为 56×56 dp 图标 → 标题 → 说明 → 可选原因盒 → 操作区。`Common.kt` 的 `OfflineBanner` 在视频、RSS、稍后读离线或同步目录不可用且仍有缓存时，显示于工作区顶部（`CloudOff` 图标 + 说明 + Retry，浅/深专属琥珀色）并保留下方缓存内容；无缓存的 Offline 才显示完整 `StatePane`。首次 Loading 使用静态 `LoadingSkeleton` 骨架卡，无脉冲动画。
- 双语词条：English（默认）/ 简体中文，设置页即时切换。底栏为 `Videos/RSS/Read Later/WeRead` 与 `视频/RSS/稍后读/微信读书`；微信读书 `Today/Review/Shelf/Stats` 与 `今日/回顾/书架/统计`。状态与空状态文案来自同一处，不带 em dash、不写感叹号、不伪造百分比。

## 7. 动效与 Reduce Motion

- 颜色与透明度用 `fastEffectsSpec` 且无回弹；空间位移/形变用 `fastSpatialSpec` / `defaultSpatialSpec`；全屏转场与预测性返回用 `slowSpatialSpec`。sheet 退场 160 ms / page 退场 190 ms 为非对称 `tween`（`folioSheetExitSpec` / `folioPageExitSpec`）；手势打断由弹簧继承速度，不把弹簧包在固定 `tween` 里。
- 破坏性操作使用 1.5 s 长按充能确认 `HoldToConfirmButton`（`FolioHoldToConfirmDurationMs = 1500`），表单抖动与卡片塌缩用 `FolioCollapseDurationMs = 160`。
- 系统 Reduce Motion 时：位移、缩放、波浪动画瞬时切换；颜色保留极短平滑；骨架屏保持静止。
- 禁止 `LocalMotionScheme`（已移除）、`WavyProgressIndicator`（已重命名）、固定时长截断弹簧。

## 8. 无障碍与隐私

- 所有控件有语义标签与可见焦点态；Touch target ≥ 48×48 dp；`font_scale = 1.3` 下不裁切、不重叠；`start`/`end` 与 `Icons.AutoMirrored.*` 支持 RTL。
- Cookie、API Key、AI Key、模型选择、划线与笔记正文只存本机；诊断只输出字段名与数量；同步文件里没有任何凭据或正文。
- 断网显示缓存内容，不把网络失败伪装成空库。

## 9. 390×844 验收矩阵

每屏在四组完整组合下截图对照：**Light×English、Light×简体中文、Dark×English、Dark×简体中文**。必检屏幕：视频列表（三标签 HorizontalPager 与 Scope Chip）、频道页与抽屉、吸底操作栏的视频详情、RSS 列表（三标签 HorizontalPager）、RSS 阅读器（含 `Aa` 面板与左进度+划线 / 右大纲双轨）、稍后读列表与阅读器、微信读书四标签（含书架 4 列网格与统计热力图）、设置页与自定义底栏、底栏手势开关、五态（Empty/Loading/Error/Offline/Content，含内联离线横幅）。

附加压测：`font_scale = 1.3` 或设置页 `fontScale13` 开启后复检关键列表、设置行、底栏标签与对话框；验收后恢复。对照底稿尚未收口的差异见 [`acceptance-gaps.md`](../design/acceptance-gaps.md)。每处视觉或布局差异必须逐条书面说明：属于参考层微调还是实现偏差，偏差须在验收前修复。风格漂移是缺陷，不是备注。
