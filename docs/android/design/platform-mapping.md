# macOS → Android 平台映射

本文把 macOS 的每个交付界面映射到 Android 的 Jetpack Compose / Material 3 Expressive（M3E）组件或平台机制，供 Kotlin 工程师逐屏移植。它不重复视觉数值（见 [`design-spec.md`](design-spec.md)）或行为契约（见 [`parity.md`](../parity.md)），只回答“这一屏在手机上用什么实现、差在哪里”。引用以当前代码文件名与语义为准，不使用已失效的历史行号。

## 1. 已锁定的手机架构

1. 顶级导航是四 tab 悬浮胶囊底栏（`FloatingBottomBar.kt`），顺序与显隐本机可调；设置从顶栏齿轮进入全屏页，不再是底栏 tab。
2. 视频默认双列 16:9 网格，搜索在顶栏原位展开、分组与目的地进 `ModalBottomSheet`；RSS 紧凑两行列表 + 全屏阅读器。
3. 四个工作区都功能完整；稍后读与微信读书不是占位页。
4. 主题为 `MaterialExpressiveTheme` + `expressiveLightColorScheme()` / `darkColorScheme()` + `MotionScheme.expressive()`；禁用已退役的 `NavigationBar`、`SegmentedButton`、`BottomAppBar`、`MediumTopAppBar`、`SmallFloatingActionButton` 等组件。

## 2. 窗口外壳与导航

| macOS 表面 | Android 实现 | 差异与取舍 |
| --- | --- | --- |
| 40 pt 统一顶栏（红绿灯内嵌、字标、侧栏切换、溢出菜单） | `TopAppBar`（64 dp）在 `Scaffold` 内；leading 打开目的地抽屉，trailing 刷新 + 溢出菜单 | 手机没有红绿灯与窗口拖拽；顶栏沿用系统高度 |
| 48 pt 竖轨 + 260 pt 可缩放侧栏 | `FloatingBottomBar` + `ModalBottomSheet` 承载分组/频道/Smart Feeds | `NavigationDrawer` 在 M3E 已退役；抽屉保留全宽给网格 |
| 工作区拖动排序、`Cmd+1..4` | `Settings → Customize bottom bar` 长按拖动；直接点击 tab | 顺序仅本机持久化；无悬停 tooltip 与快捷键 |
| 独立 740×560 设置窗口、七窗格 | 全屏 `SettingsScreen`（顶栏返回），四个分组、七个入口卡片组成的可滚动列表 | 设置不再是独立窗口，打开时隐藏底栏 |
| 主窗口尺寸/位置持久化 | 单 Activity、`enableEdgeToEdge()`、肖像优先 | 手机窗口恒为全屏，无几何持久化 |
| 菜单栏状态项 + popover | 顶栏状态入口 + `ModalBottomSheet` | 手机没有系统菜单栏；状态语义一致 |

## 3. 视频工作区

| macOS 表面 | Android 实现 | 差异与取舍 |
| --- | --- | --- |
| 侧栏 Library + 固定搜索 + 分组频道树 | 顶栏原位搜索 + `Channels & Groups` `ModalBottomSheet`（`All`/`All Unwatched`/`Favorites`/分组/频道） | 窄屏放不下侧栏；原位搜索不占列表高度，保持网格全高 |
| 多列网格（默认 5，2–8 可调） | `LazyVerticalGrid(GridCells.Fixed(2))` 的 16 dp 圆角卡片 | 默认双列为批准决定；列数设置不上手机 |
| 卡片：16:9 缩略图、头像、两行标题、未读点、相对时间 | 同语义的 `OutlinedCard`，失败缩略图回落到 PlayArrow 占位 | 触摸没有 hover/selection halo；点击进详情，打开 YouTube 才标已读 |
| 频道页历史回填按钮与空频道插画卡 | `ChannelHistoryControl`（OutlinedButton 三态）+ `QuietChannelEmpty`（浅/深两套色板） | 50 条/页、2 配额、游标与回填豁免与桌面一致 |
| 右侧 340 pt 浮动详情面板（420/220 ms） | 全屏 `VideoDetailScreen` 或 `ModalBottomSheet` + 预测性返回 | 手机无并排面板；弹簧运动替代宽度动画 |
| 空态：未配置 / 无频道 / 无视频 / 收藏空 / 筛选空 | `Common.kt` 的居中状态容器 + `StatePane`，文案同源 | 主操作打开设置或添加订阅；无悬停 tooltip |

## 4. RSS 工作区

| macOS 表面 | Android 实现 | 差异与取舍 |
| --- | --- | --- |
| 44 pt 过滤条 + 200 pt 搜索 + Unread 勾选 | 顶栏搜索 + 筛选胶囊行（All/Today/Unread/Starred + 分组） | 手机上勾选变为胶囊，语义相同 |
| 中栏文章列表 + 72×48 缩略图 | `LazyColumn` 紧凑两行行（`RssScreen.kt`），右侧 72 dp 缩略图与图标兜底 | 去掉第三行摘要；已读用字重/muted 区分，不用 opacity |
| 右侧三栏阅读器 + 36 em 正文 + 24 pt 刻度轨 | 全屏 `ArticleDetailScreen` + WebView（`ArticleTemplate.kt`），12–26 sp / 28-36-48 em，三态 `ReadingTickRails` | 全屏 push + 预测性返回取代分栏；刻度轨为非交互指示器 |
| 6 图标阅读头 + 五步字号 | 悬浮操作栏 + `Aa` 面板（滑块与增减） | macOS 字号在设置页 Reading，手机在读界面就近可达 |
| 全文抓取队列 + 失败回落摘要 | `data/FullTextQueue.kt` + `RssRepository`，读者一次性抓取并本地缓存 | 手机不跑静默队列；摘要永远是回落 |
| AI 总结/翻译（双服务商 + 模型选择） | `AiSummaryCard.kt` + `AiClient.kt` + 设置页模型下拉 | 密钥与模型只存本机，不进同步文件 |
| 五种 RSS 空态 | `RssScreen` 内同一套双语文案与恢复按钮 | 无订阅/筛选无结果时给出直接操作 |

## 5. 稍后读与微信读书

| macOS 表面 | Android 实现 | 差异与取舍 |
| --- | --- | --- |
| 稍后读：来源/星标筛选、搜索、大纲与高亮双轨、回车最大化、下滑藏顶栏 | `ReadLaterScreen.kt` + 大纲/高亮轨 + 阅读器；全屏阅读为主 | 手机没有回车与顶栏隐藏手势；最大化由全屏阅读器承担 |
| 火狐扩展 127.0.0.1:17832 投递 | Raindrop 文件导入 + 手动输入 + RSS 发送到稍后读 | 手机端不跑火狐扩展监听 |
| 微信读书四标签与扫码/手动/配对登录 | `WereadScreen.kt` 四标签 + `WereadPairingPanel.kt` | 登录面板变为手机对话框/页面，Cookie 存私有目录 |
| 统计日柱状图、Top 3、分类偏好 | `WereadStatsTab.kt` | 数据源相同（`/web/book/readinfo`），呈现按屏宽重排 |
| 划线/想法/热门划线同步 | `WereadWebParser.kt` + `WereadRepository.kt` | 解析容错与本机 Cookie 轮换两端对齐；不打印正文 |

## 6. 设置、同步与状态

| macOS 表面 | Android 实现 | 差异与取舍 |
| --- | --- | --- |
| General（间隔/Shorts/列数/helper/OPML） | 分布于 `Sync & Storage`、`YouTube API` 与 `Appearance & Language`；helper 由 `WorkManager` 承担；列数不上手机；OPML 延后 | 平台机制差异，不是功能缺失 |
| Backups（收藏备份、同步文件、强制接管） | SAF `CreateDocument`/`OpenDocument` 与 `OpenDocumentTree` | SAF URI 替代 POSIX 路径 |
| Notifications（逐频道授权、批量开关、拒绝提示） | `POST_NOTIFICATIONS` 权限入口 + 分组 `ListItem` + Switch | 权限由系统管理，语义一致 |
| API（双 Key、模型下拉）与 Reading（字体/字号） | 同分组的 `OutlinedTextField` + 模型 `ExposedDropdownMenuBox` + 字号设置 | 密钥与模型本机存储 |
| 单文件同步（原子读改写、冲突合并） | `SyncFile.kt` / `SyncCycle.kt` / `SyncRepository.kt`，进程内 `Mutex` + pending journal | SAF 没有跨进程 flock 与原子 rename；用串行化与重读-合并-重试替代 |
| 本地 flock / helper / 窗口几何 / 快捷键 | 不适用 | 手机单进程、单窗口、触摸与系统返回 |

## 7. 刻意不移植的差异

1. 双击重命名、悬停 tooltip、右键菜单 → 长按动作表 / `more_vert` + `AlertDialog`。
2. 多窗格可拖分隔线 → 单 `Scaffold` + 抽屉 + 全屏 push。
3. 跨列表拖动 + “移入此组”气泡 → `Move to group…` 选择器，触摸更确定。
4. 系统边缘返回手势由预测性返回承担；任何非交互轨不得拦截。
5. 桌面端 brand colour、指针态、菜单栏状态项只保留语义，不照搬形态。

## 8. 验收

逐屏在 390×844、浅/深 × 中/英四组下截图对照 `design-spec.md`，差异逐条书面说明。构建与单元检查：`cd android && ./gradlew --no-daemon lint testDebugUnitTest assembleDebug`。
