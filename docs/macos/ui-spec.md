# folio macOS 界面规格

本文件是 macOS（Go/MyGo）客户端的界面权威规格，遵守 [双端 UI 总则](../design/ui-principles.md)。这里只写本端的具体尺寸、组件与交互；共用原则不再重复。所有数值取自当前 `main` 代码，不以早期原型或已删除的 `prototype.html` 为准。

## 1. 窗口骨架与顶栏

- 主窗口自绘边框：隐藏插入式 title bar，把系统红绿灯放进 **40 pt 统一顶栏**（`toolbarHeight = 40`，`trafficLightInsetX/Y = 14`，垂直居中），顶栏左侧为红绿灯，随后是 folio 字标、侧栏切换与右侧溢出菜单。顶栏之下是 **48 pt 竖排导航轨**（`railWidth = 48`），轨右侧是可调宽度的侧栏、中心内容区和可浮动的详情面板。
- 每个工作区持有独立的搜索词、筛选、导航选择、选中项与滚动位置；切换只隐藏无关元素。工作区顺序可拖动持久化，也可 `Cmd+1..4` 切换。
- 刷新入口按当前工作区分发：视频走 YouTube 近期刷新，RSS 抓全部订阅源，稍后读重载本地列表并重试失败正文，微信读书同步划线笔记。每个工作区各自维护刷新Spinner与禁用态。菜单栏 `View → Refresh` 与 `Cmd+R` 跟随当前工作区；不可用的命令置灰而不是隐藏。
- 首次打开 1280×808 居中，最小 960×640；之后记住上次尺寸与位置，显示器不在线时回到默认。分栏分隔线可拖动，宽度写入本地设置。
- `Scrollbars(false)` 用在 RSS 与稍后读正文（`rss_reader.go`、`read_later_ui.go`）：阅读区不显示系统滚动条，改由刻度轨与键盘完成结构跳转。

## 2. 导航轨与工作区图标

- 48 pt 轨上四个 slot，图标墨迹高度统一为 **15 pt**（`ui/workspace_icons.go` 的 `WorkspaceIconSize = 15`）；15 pt 是从多份 SVG 实测墨迹归一化得到的值，不是旧文档里的 22 pt，也不带计数角标。
- 品牌色只上色当前工作区图标：视频 `#ff0033`（深色 `#ff5b74`）、RSS `#2bb24c`（深浅相同）、稍后读 `#f46b26`（深色 `#ff8b52`）、微信读书 `#35a8ff`（深色 `#6cc3ff`）；其余三个用 muted grey（浅 `#7a7a7a`，深 `#919294`）。
- 选中态由图标颜色单独表达，不在墨迹背后画底色：悬停 1 pt 描边、按下强调色描边、拖动时在插入边沿画 2 pt 全高强调色插入线。tooltip 只有工作区名，显示在 slot 下方。
- 有频道头像、封面、缩略图失败时走多级兜底：monogram → 种子几何图 → 中性占位，绝不出现破图或空白帧。

## 3. 视频工作区

- 侧栏固定 Library 标题与全宽搜索框在滚动列表之上；列表为 All videos、Favorites、OPML 分组及其频道、未分组。搜索只在当前分组内生效；旧的 `ChannelFilter`/`UnreadOnly` 字段仅为兼容读取，不再画控件。
- 侧栏视觉（YOR-144 批准）：保留 48 pt 窄轨，260 pt 侧栏选中态采用柔和圆角胶囊（`PillActive` 底色、`SidebarPillRadius = 9`、1 pt 细描边，满足 WCAG AA 4.5:1），未选中线性图标用 `Muted`、选中图标用 `Accent`；分组标题为微大写（10.5 pt）；常规行高 32 pt（`SidebarRowHeight = 32`），不启用树形缩进连线。
- 侧栏底部固定状态摘要卡与快捷入口（`sidebarStatusFooter`）：展示本地库就绪状态、当前工作区计数与 `Settings / Add / Refresh` 快捷操作，随当前工作区分发；48 pt 窄轨底部的快速添加、刷新与设置图标保留不变。分组可拖动排序、重命名、右键取消订阅（收藏视频永久保留）；频道可在分组间拖动，未分组区域始终可达。
- 中心网格填满中间区，16:9 缩略图、头像、两行标题、未读点、相对时间；默认 5 列，设置里 2–8 列，按窗宽分配列宽并预留滚动条槽。Shorts 默认隐藏。频道页底部有 28 pt 描边的“载入更早视频 (50 条)”按钮，翻页 token 存本地，耗尽后退化为静态说明。
- **没有过滤条**：搜索框只在侧栏，网格直接接顶栏；旧文档里的 54 pt dock、22 pt 图标、常驻过滤条均不成立。
- 详情面板仅选中视频时出现，浮在网格之上 12 pt 内边距处，默认 340 pt、280–480 pt 可拖分隔线调整；展开 420 ms 带约 8% jelly 过冲，收起 220 ms，Reduce Motion 瞬时切换。含 Open on YouTube…、Copy link、Favorite/Unfavorite；Escape 或网格外点击关闭并把焦点还给网格。在 YouTube 打开才标记已读。

## 4. RSS 工作区

- 侧栏 Smart Feeds：Today（最近 24 小时未读及计数）、All Unread（全部未读及总数）、Starred（星标及计数）；随后是 RSS 分组、订阅源与未分组。订阅源行 34 pt、24 pt 圆角 favicon，无图标时用种子几何图；抓取失败显示可见错误标记与 tooltip。
- 中栏文章列表 400 pt 默认、260–480 pt 可调，每行尾部 72×48 pt 缩略图（失败回落到订阅源图标）。`J`/`K` 步进并打开文章，`M` 标已读，`S` 星标，`Command-O` 打开原文，`Command-Shift-U` 按当前列范围批量已读（单个事务、一次计数刷新）。
- 阅读器占剩余宽度且不小于 320 pt，正文列宽 **36 em**（默认 16 pt 时为 576 pt），位于文章自带 48 pt 内边距中居中；五步字号 14/16/18/20/22 pt 在设置页 Reading 窗格调整，标题、六级标题、行高、引用、代码与段落间距同步缩放。正文用 `Scrollbars(false)`，隐藏系统滚动条。
- 右缘 24 pt 刻度轨：每个 H2 一条 8 pt 间距的短标，轨道高度限制在正文视口 10–25% 并居中；当前节的标放大并取强调色，点击平滑滚到标题，悬停打开 230 pt 预览卡（标题加两行正文，截断 56 字符）。超过上限的章节合并采样；没有 H2 时不画轨。
- 全文抓取：选中只有摘要的文章触发后台队列（并发 3），失败或不足约 100 字回落摘要并给出紧凑说明；`Retry Full Text` 走同一队列。图片失败保留带 alt 的边框占位与“在浏览器打开原图”链接，不破坏阅读。

## 5. 稍后读工作区

- 链接来源：直接输入网址、RSS 阅读器内“发送到稍后读”、Raindrop 导入；正文按需抓取并本地缓存，可离线读。不区分归档/已读；支持星标与删除。
- 左侧大纲轨（所有标题级别、悬停预览、点击跳转）与右侧高亮轨；跨段落划词出现浮动 Save highlight，高亮按块内 rune 区间保存，字号变化不错位，并以 `readLater.highlights` 同步（含 tombstone）。
- 沉浸阅读：回车切换最大化（`readLaterMaximized`），最大化时文章列表与导航轨收起，正文占满视口；向上滚动到顶带显示顶栏，向下滚动越过阈值隐藏顶栏。同工作区内保留阅读位置。
- 火狐扩展监听 `127.0.0.1:17832`，`POST /read-later` 收 `{url, title}`；打包脚本在 `Scripts/`，未上架签名走 Mozilla 免费 unlisted 通道。

## 6. 微信读书工作区

- 四标签固定为 **今日 / 回顾 / 书架 / 统计**（`WereadTab = today | review | shelf | stats`），书架含书籍详情、划线、想法、热门划线与本地笔记；统计基于 `/web/book/readinfo` 日数据，给出阅读时长、每日柱状图、Top 3 与分类偏好。
- 今日与统计标签页偏上方内置 **全年阅读热力图**（`wereadAnnualHeatmap`，模仿 Pulse 53 周 × 7 天网格），直接使用本机 `WereadReadDays` 年度每日阅读数据渲染；5 级色阶由工作区品牌色与 `SurfaceAlt` 混合生成，兼顾浅/深色可读性，含双语摘要与图例、空数据年提示及同步加载态，不引入新依赖。
- 登录面板三态：二维码扫码（`wereadLoginTab = qr`，内嵌临时 WebView，轮询Cookie）、手动粘贴 Cookie（`manual`）、局域网配对（`pair`）。Cookie 只要 `wr_skey` 与 `wr_vid` 齐全即视为完整，只写本机 SQLite 的 `meta.weread_web_cookie`，不进同步文件、日志或测试夹具。
- 一次性配对：`core/weread_pair.go` 开临时 HTTP 服务，TTL 120 秒、6 位十进制码，二维码载荷为 `folio-pair://v1?addr=…&id=…&code=…&exp=…`，仅 `/pair/info` 与 `/pair/claim` 两个端点；公钥用 X25519，领取后立即使码失效并清空内存中的 Cookie。旧官方 Skill 网关解析保留为历史兼容路径，不再是默认数据源。

## 7. 设置窗口

- 独立 520×540 窗口，五个窗格：**General / Backups / Notifications / API / Reading**（`settingsPaneNames`）。标题随窗格变化，记住上次窗格，编辑即存，Escape 关闭。
- General：刷新间隔（Manual/5/15 默认/30/60 分钟）、Shorts、网格列数、界面语言、后台 helper、OPML 导入。Backups：收藏备份路径、导出/恢复、共享同步文件、抹除本地收藏。Notifications：逐频道授权与批量开关、系统拒绝时的设置入口。
- API：YouTube Key 置顶（遮罩、显隐、失焦校验），随后 AI 区用分段控件切换 OpenCode Go / DeepSeek，各自遮罩 Key + 显隐 + 模型下拉；填入 Key 后从 `/openai/v1/models` 或 `/models` 拉取聊天模型，支持加载、失败重试、空列表与未填 Key 四态；所选模型存 `settings.json`，缺失回退默认。Key 只在本机，不同步、不记日志、不回显到错误里。
- Reading：阅读字体选择（默认 Geist + 中文回落，可搜索系统字体、预览、恢复默认），只影响 RSS 与稍后读正文；正文五档 14/16/18/20/22 pt（`NormalizeArticleSize`），总结与翻译各 11–24 pt 数值步进（`ai_ui.go`），存在本地设置。
- 界面语言跟随系统：中文系统显示简体中文，其余显示英文；切换即时生效并记住。

## 8. Token 速查

| 类别 | 值 / 来源 |
| --- | --- |
| 顶栏 | 40 pt（`toolbar.go:21`）；红绿灯 inset 14 pt（`window_frame.go:36`） |
| 导航轨 | 48 pt（`rail.go:15`）；图标墨迹 15 pt（`ui/workspace_icons.go:27`） |
| 侧栏 | 260 pt 默认，220–320 pt 可调 |
| 详情面板 | 340 pt 默认，280–480 pt；展开 420 ms / 收起 220 ms（`detail.go:28-29`） |
| RSS 列表 / 阅读 | 400 pt 默认（260–480）/ ≥ 320 pt；正文 36 em；刻度轨 24 pt |
| 间距 | 4 pt 阶梯：4/8/12/16/20/24/32（40/48 扩展） |
| 表面色（浅/深） | App `#f7f7f5`/`#191a1c`，Surface `#ffffff`/`#25272b`，Sidebar `#f1f1ee`/`#1f2023` |
| 强调色 | `#2f6699`（浅）/ `#7fb1e8`（深）；品牌工作区色见第 2 节 |
| 字体 | Geist + LXGW WenKai + Sarasa UI SC（`ui/fonts.go`）；系统字体可选 |
| 动效 | 交互色 120 ms、popover 180 ms、详情 420/220 ms；Reduce Motion 瞬时 |
| 状态 | `PaneContent` / `PaneLoading` / `PaneOffline` / `PaneError` / `PaneEmpty`（`ui/states.go`） |

## 9. 验收对照

- 单测与静态检查：`make test`（`go vet ./...` 与 `go test ./...`）。
- 安装到 `/Applications` 后用既有本地数据核对：四工作区切换、侧栏搜索与分组、详情面板、RSS 三栏与刻度轨、稍后读最大化与高亮、微信读书登录与配对、五窗格设置、语言切换、离线与错误态。
- 每项都要覆盖浅色/深色与中/英；Reduce Motion 下位移必须瞬时。
- 打包与 DMG 校验由 CI 完成：`make dmg` + `hdiutil verify`，本地不重复，除非改动触及打包本身。
