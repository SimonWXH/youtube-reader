# folio v0.1.0-beta.1

First public beta prerelease of **folio** (formerly YouTube Reader) for **macOS (Apple silicon)** and **Android (7.0+)**.

- **macOS**: `youtube-reader-0.1.0-beta.1-arm64.dmg` (arm64, ad-hoc signed, not notarized)
- **Android**: `youtube-reader-0.1.0-beta.1-android.apk` (API 24+, R8-minified, debug-signed beta APK)

## English

### Highlights

This beta brings the redesigned folio interface and completed core capabilities across both clients, keeping all four workspaces (**Videos**, **RSS**, **Read Later**, and **WeRead**) on one local-first sync model.

#### Shared Capabilities & AI
- **Unified bilingual UI & theming**: English (default) and Simplified Chinese switchable in Settings, separately authored light/dark palettes, 8 preset color palettes, 4 reading themes, Geist typography with Chinese fallbacks (`LXGW WenKai` / `Sarasa UI SC`), and Reduce Motion support.
- **Streaming AI summaries**: Server-Sent Events (SSE) token streaming with stop, copy, and regenerate controls; automatic summarization limited to longer RSS articles; OpenAI and Gemini presets plus custom OpenAI-compatible base URL alongside OpenCode Go and DeepSeek, with per-provider `/models` fetching and API key redaction.
- **Workspace bulk mark-all-read**: Top-bar bulk read action writes once to the local library and sync file, scoped strictly to Videos or RSS.
- **Local-first sync & privacy**: Groups, read states, favorites, RSS feeds/reads/stars, and Read Later links/highlights sync through `youtube-reader-sync.json`. API keys, AI keys/models, WeRead cookies, and local appearance preferences never enter the sync file.

#### macOS
- **Main shell & command palette**: 40 pt unified top bar with centered traffic lights and `⌘K` command entry pill, global `⌘K` command palette, 48 pt navigation rail with workspace brand colors, sliding active indicator, tooltip warmup, and bottom refresh/add/settings actions.
- **Videos**: Full-height grid with sidebar search (no permanent filter strip), pill-style sidebar groups with keyboard reordering and hover unsubscribe (450 ms delay with confirmation), favorite star badge, duration pill, watched dimming, floating jelly-eased detail panel with copy checkmark and favorite bounce, and 50-item history backfill.
- **RSS & Read Later readers**: Shared `Aa` typography popover (4 reading themes, size stepper, Default/Serif/Mono font switch), reading-theme tonal streaming AI summary card, RSS left reading-progress rail + right H2 section rail, Read Later left highlight rail + right adaptive outline rail, immersive mode, source filters/badges, two-line excerpts, highlight counts, and delete collapse animation with 5-second undo toast.
- **WeRead**: Four tabs (`Today / Review / Shelf / Stats`), 13-week Pulse sidebar heatmap, 53-week annual heatmap shown on Year/All views, segmented period picker, Old quote flip/copy transitions, and QR/cookie/LAN pairing login.
- **7-pane Settings**: `General`, `Appearance`, `AI & API`, `Reading`, `Backups`, `Notifications`, and `About & Diagnostics` (740×560), with hold-to-confirm destructive actions (1.5 s), live memory metrics, and sanitized diagnostics logs.
- **Performance**: Bounded URL-shared image cache with idle memory reclaim, batched RSS SQLite writes, removal of redundant `blocks_json`, and reduced Mercury extraction allocations.

#### Android
- **Floating bottom bar & gestures**: Custom geometric workspace icons with sliding capsule indicator, bottom scrim, optional theme-accent tint, customizable order/visibility, and toggleable double-tap/long-press gestures (including confirmed Videos bulk mark-all-read).
- **Videos**: Underline tabs with `HorizontalPager`, inline top-bar search, fully localized Channels & Groups bottom sheet with group reordering and undo, favorite badge, watched dimming, pinned detail action bar, pull-to-refresh, and empty-state history backfill.
- **RSS & Read Later**: Collapsed top-bar search, 3-tab `HorizontalPager` (`Today / Unread / Starred`), left 9-tick progress/highlight rail and right adaptive H2 outline rail, reading-theme streaming AI summary card with inline font list, Read Later two-line excerpts, compact badges, swipe-delete confirmation toggle, collapse animation, and undo snackbar.
- **WeRead**: Four tabs with `WereadRecallCard` (72×100 cover, flip/skip/copy/save), searchable 4-column cover shelf grid, stats tab with period chips, bar/scatter chart toggle, day detail, 26-week activity heatmap, preference bars, export share, and one-time QR or 6-digit LAN pairing with Mac.
- **Material 3 Expressive Settings & states**: Grouped card Settings with system/light/dark mode, 8 color schemes, Material You dynamic color (Android 12+), motion controls, font scaling toggle, inline `OfflineBanner`, and static `LoadingSkeleton`.
- **Performance & stability**: Local caches migrated to SQLite, network bitmap downsampling to prevent oversized Canvas crashes, and R8 minification/resource shrinking enabled for release builds.

### Installation & First Launch

#### macOS (Apple silicon `.dmg`)
1. Download `youtube-reader-0.1.0-beta.1-arm64.dmg`.
2. Open the disk image and drag **folio** into `/Applications`.
3. This build is ad-hoc signed and not notarized (folio is a personal, non-commercial app built without a paid Apple Developer account). On first launch, macOS Gatekeeper will report that the developer cannot be verified.
4. Authorize folio using either method (only for builds downloaded from a trusted source):
   - **System Settings**: Click **Done** on the alert, open **System Settings** -> **Privacy & Security**, scroll to **Security**, click **Open Anyway** next to **folio**, authenticate, and click **Open**.
   - **Terminal**:
     ```sh
     xattr -d com.apple.quarantine "/Applications/folio.app"
     ```
   Both options authorize only **folio** and do not disable Gatekeeper globally.

#### Android (`.apk`)
1. Download `youtube-reader-0.1.0-beta.1-android.apk` on an Android 7.0 (API 24) or newer device.
2. Open the downloaded file and allow **Install unknown apps** for your browser or file manager if prompted, then confirm installation.
3. **Note on signing**: This beta APK is signed with a debug keystore because no release keystore is configured yet. If a future release switches signing keys, Android will ask you to uninstall this beta before installing the new build (keep your sync folder handy so your data restores cleanly).

### Beta Notes & Known Limitations
- A YouTube Data API v3 key must be entered locally in Settings (never bundled or synced).
- On macOS, notification cold-click routing and LaunchAgent registration still require manual verification.
- Pre-release beta builds may receive breaking UI or sync-format refinements before 1.0.

---

## 简体中文

**folio**（原 YouTube Reader）首个公开 beta 预发布版本，同时提供 **macOS（Apple silicon）** 与 **Android（7.0+）** 安装包。

- **macOS**：`youtube-reader-0.1.0-beta.1-arm64.dmg`（arm64，ad-hoc 签名，未公证）
- **Android**：`youtube-reader-0.1.0-beta.1-android.apk`（API 24+，已开启 R8 混淆与资源裁剪，调试签名 beta APK）

### 主要更新

本版本完成了按 folio 设计稿进行的双端界面改版与缺失功能补齐，**视频 / RSS / 稍后读 / 微信读书** 四个工作区继续共用同一套本地优先同步模型。

#### 双端共用与 AI 能力
- **双语界面与主题系统**：默认英文，设置页可切换简体中文；浅色与深色模式独立配色，提供 8 套预设色板、4 套阅读主题、Geist 字体（中文回落 `LXGW WenKai` / `Sarasa UI SC`）以及减少动效开关。
- **流式 AI 总结**：支持 SSE 流式吐字、停止生成、复制与重新生成；仅对长篇 RSS 文章自动触发总结；除 OpenCode Go 与 DeepSeek 外，新增 OpenAI / Gemini 预设与自定义 OpenAI 兼容 Base URL，支持按服务商拉取 `/models` 列表并遮罩/脱敏 API Key。
- **工作区批量标为已读**：顶栏「全部标为已读」严格按当前工作区（视频或 RSS）一次性落库并写入同步文件。
- **本地优先同步与隐私**：分组、已读状态、收藏、RSS 订阅/已读/星标与稍后读链接/划线经 `youtube-reader-sync.json` 同步；API Key、AI 密钥与所选模型、微信读书 Cookie 及本地外观偏好绝不进入同步文件。

#### macOS 端
- **主窗口骨架与命令面板**：40 pt 统一顶栏（红绿灯居中、中央 `⌘K` 命令药丸），全局 `⌘K` 命令面板，48 pt 竖排导航轨（工作区品牌色、滑动选中胶囊、悬停预热 tooltip，底部整合刷新/添加/设置入口）。
- **视频工作区**：移除常驻过滤条，搜索框移入侧栏；胶囊式侧栏分组支持键盘排序与悬停 450 ms 退订快捷按钮（走确认弹窗）；视频卡片补齐收藏星标、时长胶囊与已看弱化标题；浮动详情面板支持果冻回弹动画、复制勾选反馈、收藏弹跳与每次 50 条历史回填。
- **RSS 与稍后读阅读器**：共用 `Aa` 排版弹层（4 套阅读主题、字号步进、默认/衬线/等宽字体切换）与同色系流式 AI 总结卡；RSS 补齐左侧阅读进度轨与右侧 H2 刻度轨；稍后读统一左划线轨 / 右自适应大纲轨，支持沉浸阅读、来源筛选与徽章、两行摘要、高亮计数、删除折叠动效与 5 秒撤销 Toast。
- **微信读书**：固定 **今日 / 回顾 / 书架 / 统计** 四标签，导航列内置近 13 周 Pulse 脉冲热力图，年/全部视图展示 53 周全年热力图，支持周期分段器、「旧句重逢」翻转/复制动效，以及扫码/手动 Cookie/局域网配对三种登录方式。
- **7 窗格设置窗口**：740×560 独立窗口，涵盖通用、外观、AI 与接口、阅读排版、备份与同步、通知、关于与诊断；危险清空操作采用 1.5 秒长按确认，关于页展示实时内存与脱敏运行日志。
- **性能优化**：新增有界 URL 共享图片缓存与空闲内存回收，RSS 刷新批量事务落库、移除冗余 `blocks_json` 并降低 Mercury 正文提取内存分配。

#### Android 端
- **悬浮底栏与手势**：定制 folio 几何工作区图标、连续滑动胶囊指示器、底部渐变遮罩、可选强调色底栏、顺序与显隐自定义，以及可开关的双击/长按手势（含带确认的视频批量标为已读）。
- **视频工作区**：下划线标签页 + `HorizontalPager` 左右滑动，顶栏内联展开搜索，完整中英双语的频道与分组抽屉（支持分组排序与撤销），收藏角标、已看弱化、固定底部操作栏、下拉刷新与空状态历史回填。
- **RSS 与稍后读**：搜索收入顶栏，RSS 采用 `今日 / 未读 / 星标` 三标签 `HorizontalPager`；阅读双轨改为左 9 刻度进度与划线轨、右自适应 H2 大纲轨；AI 总结卡随阅读主题配色并支持流式光标、停止/复制/重新生成，外观面板内联字体列表；稍后读补齐两行摘要、紧凑来源徽章、左滑删除确认开关、折叠动效与撤销提示条。
- **微信读书**：升级「旧句重逢」卡片（72×100 封面、翻转/跳过/复制/保存）、带搜索与统计条的四列纯封面书架网格，以及支持周期切换、柱状/散点图切换、单日详情、26 周活动热力图、偏好占比与文本导出分享的统计页；支持通过二维码或 6 位局域网配对码一次性同步 Mac 登录态。
- **Material 3 Expressive 设置与状态**：分组卡片式设置页支持跟随系统/浅色/深色、8 套配色方案、Android 12+ 动态取色、动效与字体缩放开关；工作区接入内联 `OfflineBanner` 离线横幅与静态 `LoadingSkeleton` 骨架屏。
- **性能与稳定性**：本地缓存迁移至 SQLite，网络位图降采样以避免超大 Canvas 崩溃，release 构建启用 R8 混淆与资源裁剪。

### 安装与首次启动说明

#### macOS（Apple silicon `.dmg`）
1. 下载 `youtube-reader-0.1.0-beta.1-arm64.dmg`。
2. 打开磁盘映像，将 **folio** 拖入 `/Applications`。
3. 本构建为个人非商业项目的 ad-hoc 签名版本，未经过 Apple 公证。首次启动时，macOS Gatekeeper 会提示无法验证开发者，属正常现象。
4. 仅针对你信任来源下载的安装包，可任选以下方式放行：
   - **系统设置**：在弹窗中点击「完成」，打开 **系统设置** → **隐私与安全性**，向下滚动到「安全性」，在 **folio** 旁点击「仍要打开」，通过密码或 Touch ID 验证后点击「打开」。
   - **终端命令**：
     ```sh
     xattr -d com.apple.quarantine "/Applications/folio.app"
     ```
   以上两种方式均仅对 **folio** 放行一次，不会全局关闭 Gatekeeper。

#### Android（`.apk`）
1. 在 Android 7.0（API 24）及以上设备下载 `youtube-reader-0.1.0-beta.1-android.apk`。
2. 点击安装包，按系统提示为浏览器或文件管理器开启「安装未知应用」权限后确认安装。
3. **签名说明**：目前仓库尚未配置正式发布密钥，本 beta APK 使用调试密钥签名。若后续版本更换正式签名密钥，覆盖安装前需要先卸载旧版本（请保留同步文件夹以便恢复数据）。

### Beta 说明与已知限制
- YouTube Data API v3 Key 需在设置中本地填写（不会内置或同步）。
- macOS 通知冷启动点击路由与 LaunchAgent 注册仍需人工实机核验。
- 作为首个公开 beta 预发布版，1.0 正式版之前界面细节或同步格式仍可能调整。
