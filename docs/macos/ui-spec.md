# folio macOS 界面规格

本文件是 macOS（Go/MyGo）客户端的界面权威规格，遵守 [双端 UI 总则](../design/ui-principles.md)。这里只写本端的具体尺寸、组件与交互；共用原则不再重复。所有数值取自当前 `main` 代码与 `folio-clean-prototypes-handoff.zip` 设计底稿，不以早期原型或已删除的 `prototype.html` 为准。

## 1. 窗口骨架与顶栏

- 主窗口自绘边框：隐藏插入式 title bar，把系统红绿灯放进 **40 pt 统一顶栏**（`toolbarHeight = 40`，`trafficLightInsetX/Y = 14`，垂直居中）。顶栏左侧是红绿灯、folio 字标与侧栏切换；中央是 24 pt 高的 **⌘K 命令入口药丸**（`SurfaceAlt` 底、放大镜 + `Search or command` / `搜索或运行命令` + `⌘K`）；右侧是「全部标为已读」「未读筛选」图标按钮（仅视频与 RSS 显示）与溢出菜单。顶栏之下是 **48 pt 竖排导航轨**（`railWidth = 48`），轨右侧是可调宽度的主侧栏区、中心内容区和可浮动的详情面板。
- 每个工作区持有独立的搜索词、筛选、导航选择、选中项与滚动位置；切换只隐藏无关元素。工作区顺序可拖动持久化，也可 `Cmd+1..4` 切换；`Cmd+K` 打开全局命令面板（`command_palette.go`，宽 520 pt、距顶 86 pt、列表最高 320 pt），按标题/分类/命令 ID 过滤，提供工作区切换、刷新、侧栏切换、设置、三种添加入口，以及视频/RSS 的全部标为已读与未读筛选，Escape 关闭。
- 刷新入口位于导航轨底部，按当前工作区分发：视频走 YouTube 近期刷新，RSS 抓全部订阅源，稍后读重载本地列表并重试失败正文，微信读书同步划线笔记。每个工作区各自维护刷新 Spinner 与禁用态。菜单栏 `View → Refresh` 与 `Cmd+R` 跟随当前工作区；不可用的命令置灰而不是隐藏。
- 首次打开 1280×808 居中，最小 960×640；之后记住上次尺寸与位置，显示器不在线时回到默认。分栏分隔线可拖动，宽度写入本地设置。
- `Scrollbars(false)` 用在 RSS 与稍后读正文（`rss_reader.go`、`read_later_ui.go`）：阅读区不显示系统滚动条，改由刻度轨与键盘完成结构跳转。

## 2. 导航轨与工作区图标

- 48 pt 轨上四个 34 pt slot（`railButton = 34`），工作区图标墨迹高度统一为 **15 pt**（`ui/workspace_icons.go` 的 `WorkspaceIconSize = 15`），轨内搜索/刷新/添加/设置等 SF Symbol 为 **18 pt**（`railGlyph = 18`）；都不带计数角标。
- 品牌色只上色当前工作区图标：视频 `#ff0033`（深色 `#ff5b74`）、RSS `#2bb24c`（深浅相同）、稍后读 `#f46b26`（深色 `#ff8b52`）、微信读书 `#35a8ff`（深色 `#6cc3ff`）；其余三个用 muted grey（浅 `#7a7a7a`，深 `#919294`）。
- 选中态只给工作区图标着品牌色（见上），不画底板、胶囊或竖条；悬停画 1 pt `WorkspaceDockHoverOutline` 细轮廓，按下画 1 pt `Accent` 轮廓；拖动时目标槽位在插入边沿画 2 pt 全高强调色插入线。悬停在 slot 上经 600 ms 预热后显示仅含工作区名的 tooltip，预热后 600 ms 内移至相邻槽位即刻显示（焦点命中也立即显示），并响应本地 `RailFollowTheme`（跟随主题色板）与 `ReduceMotion`（瞬时切换指示器）设置。轨底部固定按当前工作区分发的刷新、快速添加与设置入口。
- 有频道头像、封面、缩略图失败时走多级兜底：monogram → 种子几何图 → 中性占位，绝不出现破图或空白帧。

## 3. 视频工作区

- 四工作区统一沿用 40 pt 顶栏 + 48 pt 主竖轨 + 主侧栏区：视频、RSS 与稍后读使用可折叠的 260 pt 主侧栏（`sidebar()` 按工作区切换内容；稍后读在沉浸最大化阅读时同步收起侧栏），微信读书在主侧栏区呈现专属导航列。所有工作区共享同一套状态语义与 ⌘K 入口。
- 侧栏固定 Library 标题与全宽搜索框在滚动列表之上；列表为 All videos、Favorites、OPML 分组及其频道、未分组。搜索只在当前分组内生效；旧的 `ChannelFilter` 字段仅为兼容读取，不再画控件，未读筛选已上移到顶栏右侧。
- 侧栏视觉（YOR-144 批准）：保留 48 pt 窄轨，260 pt 侧栏选中态采用柔和圆角胶囊（`PillActive` 底色、`SidebarPillRadius = 9`、1 pt 细描边，满足 WCAG AA 4.5:1），未选中线性图标用 `Muted`、选中图标用 `Accent`；分组标题为微大写（10.5 pt）；常规行高 32 pt（`SidebarRowHeight = 32`），不启用树形缩进连线。
- 侧栏底部固定纯信息型状态卡（`sidebarStatusFooter`）：绿色就绪圆点 + `Local library ready` / `本地库就绪`、当前工作区摘要（频道数 / 订阅源数 / `Offline reading`）与计数胶囊，不再放 `Settings / Add / Refresh` 快捷操作；这些入口统一在 48 pt 窄轨底部。分组可拖动排序、重命名，频道右键或悬停 450 ms 后点击行尾退订快捷按钮取消订阅（分组与未分组视频频道行均支持，移入按钮保持可见且点击走确认弹窗而不选中频道，收藏视频永久保留）；频道可在分组间拖动，未分组区域始终可达；右键分组或 All videos 可触发「全部标记已看」确认弹窗，分组抓手支持键盘排序。
- 中心网格填满中间区，16:9 缩略图、头像、两行标题、未读点、相对时间；卡片右上角收藏星标（已收藏时显示）、右下角时长胶囊，已看视频标题弱化为 muted；默认 5 列，设置里 2–8 列，按窗宽分配列宽并预留滚动条槽。Shorts 默认隐藏。频道页底部有 28 pt 描边的“载入更早视频 (50 条)”按钮，翻页 token 存本地，耗尽后退化为静态说明。
- **没有过滤条**：搜索框只在侧栏，网格直接接顶栏；旧文档里的 54 pt dock、22 pt 图标、常驻过滤条均不成立。
- 详情面板仅选中视频时出现，浮在网格之上 12 pt 内边距处，默认 340 pt、280–480 pt 可拖分隔线调整；展开 420 ms 带约 8% jelly 过冲，收起 220 ms，Reduce Motion 瞬时切换。底部为固定操作栏：Open on YouTube…、Copy link（复制成功后 1.6 s 内显示勾选）、Favorite/Unfavorite（220 ms 弹跳）；Escape 或网格外点击关闭并把焦点还给网格。在 YouTube 打开才标记已读。

## 4. RSS 工作区

- 侧栏 Smart Feeds：Today（最近 24 小时未读及计数）、All Unread（全部未读及总数）、Starred（星标及计数）；随后是 RSS 分组、订阅源与未分组。订阅源行 34 pt、24 pt 圆角 favicon，无图标时用种子几何图；抓取失败显示可见错误标记与 tooltip。
- 中栏文章列表 400 pt 默认、260–480 pt 可调，每行尾部 72×48 pt 缩略图（失败回落到订阅源图标）。`J`/`K` 步进并打开文章，`M` 标已读，`S` 星标，`Command-O` 打开原文，`Command-Shift-U` 按当前列范围批量已读（单个事务、一次计数刷新）。
- 阅读器占剩余宽度且不小于 320 pt，正文列宽 **36 em**（默认 16 pt 时为 576 pt），位于文章自带 48 pt 内边距中居中；五步字号 14/16/18/20/22 pt 在设置页 Reading 窗格或正文 `Aa` 排版弹层调整，4 套阅读主题与字体实时预览，标题、六级标题、行高、引用、代码与段落间距同步缩放。正文用 `Scrollbars(false)`，隐藏系统滚动条。
- 双轨对称布局：左缘 24 pt 阅读进度轨（2 pt 竖线 + 强调色填充）；右缘 24 pt 刻度轨，每个 H2 一条 8 pt 间距的短标，轨道高度限制在正文视口 10–25% 并居中；当前节的标放大并取强调色，点击平滑滚到标题，悬停打开 230 pt 预览卡（标题加两行正文，截断 56 字符）。超过上限的章节合并采样；没有 H2 时不画右轨。
- 标题下内联 AI 胶囊触发总结；总结卡使用与当前阅读主题同色系的 tonal 样式，支持 SSE 流式吐字、停止与复制，失败回落摘要。顶栏「全部标为已读」按当前工作区批量落库并发布同步。
- 全文抓取：选中只有摘要的文章触发后台队列（并发 3），失败或不足约 100 字回落摘要并给出紧凑说明；`Retry Full Text` 走同一队列。图片失败保留带 alt 的边框占位与“在浏览器打开原图”链接，不破坏阅读。

## 5. 稍后读工作区

- 链接来源：直接输入网址、RSS 阅读器内“发送到稍后读”、Raindrop 导入；正文按需抓取并本地缓存，可离线读。不区分归档/已读；支持星标与删除。
- 双轨布局：正文左侧为绝对定位的 24 pt 划线轨（亮黄标记映射已保存高亮，悬停显示引文、点击跳到对应块），右侧为 24 pt 大纲轨（所有标题级别、悬停预览、点击跳转），与 RSS 共用 24 pt 刻度几何。跨段落划词出现浮动 Save highlight，高亮按块内 rune 区间保存，字号变化不错位，并以 `readLater.highlights` 同步（含 tombstone）。
- 侧栏（`readLaterSidebar`）：与其他主工作区共用可折叠的 260 pt 侧栏，顶部固定 `Read Later` / `稍后读` 标题，滚动区提供 5 个筛选行与实时计数：**All Saved / 全部保存**、**Starred / 星标**、**Raindrop**、**From RSS / 来自 RSS**、**Manual / 手动添加**，支持键盘上下键切换；底部状态卡（`sidebarStatusFooter`）额外显示 `Maximize reader` / `沉浸最大化阅读`（`Enter`）与 `Firefox extension` / `火狐扩展已就绪`（`:17832`）。
- 列表列（`Saved Links` / `稍后读列表`）：顶部右侧提供 `+ Save URL` / `保存链接` 快捷按钮，行内显示来源徽章、两行正文摘要与高亮计数，保留搜索框与站点筛选胶囊；删除采用折叠动效与撤销 Toast（软删除恢复窗口，不破坏既有 tombstone 同步模型）。正文同样提供 `Aa` 排版弹层与同色系流式 AI 总结卡。
- 沉浸阅读：回车切换最大化（`readLaterMaximized`），最大化时侧栏、文章列表与导航轨收起，正文占满视口；向上滚动到顶带显示顶栏，向下滚动越过阈值隐藏顶栏。同工作区内保留阅读位置。
- 火狐扩展监听 `127.0.0.1:17832`，`POST /read-later` 收 `{url, title}`；打包脚本在 `Scripts/`，未上架签名走 Mozilla 免费 unlisted 通道。

## 6. 微信读书工作区

- 四标签固定为 **今日 / 回顾 / 书架 / 统计**（`WereadTab = today | review | shelf | stats`），书架含书籍详情、划线、想法、热门划线与本地笔记；统计基于 `/web/book/readinfo` 日数据，给出阅读时长、每日柱状图、Top 3 与分类偏好。统计页顶部为周 / 月 / 年 / 全部滑动分段器（默认月），仅年 / 全部显示全年热力图；回顾页「旧句重逢」支持翻转与复制动效。
- 微信读书导航列内置近 13 周 × 7 天的 **Pulse 脉冲热力图卡片**（`wereadSidebarPulseHeatmap`）；今日与统计标签页偏上方内置 **全年阅读热力图**（`wereadAnnualHeatmap`，模仿 Pulse 53 周 × 7 天网格），直接使用本机 `WereadReadDays` 年度每日阅读数据渲染；5 级色阶由工作区品牌色与 `SurfaceAlt` 混合生成，兼顾浅/深色可读性，含双语摘要与图例、空数据年提示及同步加载态，不引入新依赖。
- 登录面板三态：二维码扫码（`wereadLoginTab = qr`，内嵌临时 WebView，轮询Cookie）、手动粘贴 Cookie（`manual`）、局域网配对（`pair`）。Cookie 只要 `wr_skey` 与 `wr_vid` 齐全即视为完整，只写本机 SQLite 的 `meta.weread_web_cookie`，不进同步文件、日志或测试夹具。
- 一次性配对：`core/weread_pair.go` 开临时 HTTP 服务，TTL 120 秒、6 位十进制码，二维码载荷为 `folio-pair://v1?addr=…&id=…&code=…&exp=…`，仅 `/pair/info` 与 `/pair/claim` 两个端点；公钥用 X25519，领取后立即使码失效并清空内存中的 Cookie。旧官方 Skill 网关解析保留为历史兼容路径，不再是默认数据源。

## 7. 设置窗口

- 独立 **740×560** 不可缩放窗口（`settingsWindowWidth/Height`），52 pt 标题栏 + 40 pt 顶部 7 窗格分段控制栏（`settingsPaneNames`，非左侧导航）：**General / Appearance / AI & API / Reading / Backups / Notifications / About**（中文：通用 / 外观 / AI 与接口 / 阅读排版 / 备份与同步 / 通知 / 关于与诊断）。标题与选中窗格同步，记住上次窗格，编辑即存，Escape 关闭。外观 token 由 `core.Settings` 与 `ui/palettes.go`、`ui/reading_themes.go` 提供，色板、风格、主题模式、阅读主题、导航轨跟随色板与 Reduce Motion 仅存本机，并同步接入设置窗口与主窗口（`toolbar.go`、`detail.go`、`status.go`、`rail.go`）。
- General：刷新间隔（Manual/5/15 默认/30/60 分钟）、Shorts、网格列数、界面语言、后台 helper、OPML 导入（不再包含内存与诊断日志段）。
- Appearance：独立双语窗格，包含主题模式（跟随系统 / 浅色 / 深色）、8 套色板、4 种色彩风格、4 套阅读主题、导航轨跟随主题色板、减少动效与恢复默认；全部仅存本机，不同步。
- About：独立双语窗格，展示应用版本（读取嵌入式 `mygo.json` 清单）、运行环境（Go 版本）、平台架构（GOOS/GOARCH）、本地资料库数量（频道 / 订阅源 / 稍后读），以及从 General 移入的内存占用与脱敏运行日志诊断段（日志清空为 1.5 s 长按确认）。
- Backups：收藏备份路径、导出/恢复、共享同步文件、抹除本地收藏。Notifications：逐频道授权与批量开关、系统拒绝时的设置入口。
- AI & API：YouTube Key 置顶（遮罩、显隐、失焦校验），随后 AI 区分段切换 OpenCode Go / DeepSeek / OpenAI / Gemini 并支持自定义 OpenAI 兼容 Base URL，各自遮罩 Key + 显隐 + 模型下拉；填入 Key 后从对应 `/models` 拉取聊天模型，支持加载、失败重试、空列表与未填 Key 四态；清除 Key 用 1.5 s 长按确认（`holdConfirmButton`）。所选模型存 `settings.json`，缺失回退默认。Key 只在本机，不同步、不记日志、不回显到错误里。
- Reading：阅读字体选择（默认 Geist + 中文回落，可搜索系统字体、预览、恢复默认），只影响 RSS 与稍后读正文；正文五档 14/16/18/20/22 pt（`NormalizeArticleSize`），总结与翻译各 11–24 pt 数值步进（`ai_ui.go`），存在本地设置。
- 界面语言跟随系统：中文系统显示简体中文，其余显示英文；切换即时生效并记住。

## 8. Token 速查

| 类别 | 值 / 来源 |
| --- | --- |
| 顶栏 | 40 pt（`toolbar.go:22`）；⌘K 命令药丸 24 pt；红绿灯 inset 14 pt（`window_frame.go:36`） |
| 导航轨 | 48 pt（`rail.go:41`）；34 pt slot、18 pt SF Symbol、15 pt 工作区图标墨迹（`ui/workspace_icons.go:27`） |
| 命令面板 | 520 pt 宽、距顶 86 pt、列表最高 320 pt（`command_palette.go`） |
| 设置窗 | 740×560 pt；标题栏 52 pt、窗格栏 40 pt、7 窗格（`settings.go`） |
| 侧栏 | 260 pt 默认，220–320 pt 可调 |
| 详情面板 | 340 pt 默认，280–480 pt；展开 420 ms / 收起 220 ms（`detail.go:28-29`） |
| RSS 列表 / 阅读 | 400 pt 默认（260–480）/ ≥ 320 pt；正文 36 em；刻度轨 24 pt |
| 间距 | 4 pt 阶梯：4/8/12/16/20/24/32（40/48 扩展） |
| 表面色（浅/深） | App `#f7f7f5`/`#191a1c`，Surface `#ffffff`/`#25272b`，Sidebar `#f1f1ee`/`#1f2023` |
| 强调色 | 默认 `#2f6699`（浅）/ `#7fb1e8`（深），8 套色板 × 4 种风格动态派生；品牌工作区色见第 2 节 |
| 字体 | Geist + LXGW WenKai + Sarasa UI SC（`ui/fonts.go`）；系统字体可选 |
| 动效 | 交互色 120 ms、popover 180 ms、详情 420/220 ms；jelly / drawer / exit / spatial-decel / effects-fast 曲线族；同时响应系统 Reduce Motion 与本地 `settings.ReduceMotion`（瞬时） |
| 状态 | `PaneContent` / `PaneLoading` / `PaneOffline` / `PaneError` / `PaneEmpty`（`ui/states.go`） |

## 9. 验收对照

- 单测与静态检查：`make test`（`go vet ./...` 与 `go test ./...`）。
- 安装到 `/Applications` 后用既有本地数据核对：四工作区切换、⌘K 命令面板、顶栏全部标为已读与未读筛选、主侧栏搜索与分组、详情底部操作栏、RSS 三栏与双轨及 `Aa` 面板、稍后读最大化/双轨/高亮与删除撤销、微信读书登录/配对/统计分段器与脉冲热力图、7 窗格设置、语言切换、离线与错误态。
- 每项都要覆盖浅色/深色与中/英；Reduce Motion 下位移必须瞬时。
- 打包与 DMG 校验由 CI 完成：`make dmg` + `hdiutil verify`，本地不重复，除非改动触及打包本身。
