# folio v0.1.0-beta.2

Second public beta prerelease of **folio** (formerly YouTube Reader) for **macOS (Apple silicon)** and **Android (7.0+)**. This beta completes the three-round design-parity pass across both clients against the folio clean prototypes.

- **macOS**: `youtube-reader-0.1.0-beta.2-arm64.dmg` (arm64, ad-hoc signed, not notarized)
- **Android**: `youtube-reader-0.1.0-beta.2-android.apk` (API 24+, R8-minified, debug-signed beta APK)

## English

### Highlights

This beta finishes the R1–R3 design-parity work on both clients, aligning every workspace, settings surface, state and motion with the folio clean prototypes while keeping all four workspaces (**Videos**, **RSS**, **Read Later**, and **WeRead**) on the same local-first sync model.

#### Shared Capabilities & Fixes
- **Full design-parity pass (R1–R3)**: Both clients now follow the prototype tokens for spacing, typography, elevation, colors and control faces, including default, hover, focus, active, disabled, loading, error and empty states with bilingual copy in English and Simplified Chinese.
- **Themes & foundations**: OKLCH-based color systems, 8 preset color palettes, 4 reading themes, light/dark modes, Geist typography with Chinese fallbacks (`LXGW WenKai` / `Sarasa UI SC`), font scaling and Reduce Motion.
- **AI & settings**: Custom OpenAI-compatible base URL support, corrected Simplified-Chinese translation labels, reading-theme tonal streaming summary cards with stop, copy and regenerate controls, per-provider `/models` lists and masked API keys.
- **Motion & evidence gates**: UI parity evidence validation and gesture/motion regression tests now guard screenshot completeness, motion frames, Reduce Motion behavior and timezone-sensitive assertions.
- **Local-first sync & privacy**: Groups, read states, favorites, RSS subscriptions/reads/stars, and Read Later links/highlights sync through `youtube-reader-sync.json`. API keys, AI keys/models, WeRead cookies, and local appearance preferences never enter the sync file.

#### macOS
- **Shell & command palette**: Aligned the top bar, rail, command palette, settings sidebar and status popover with the prototype; removed the extra rail active plate and leading bar; the menu bar status item uses the folio icon, folded copy and local clock, falling back to the workspace top-right corner when the item is offscreen.
- **Videos**: Video card hover lift, favorite badge bounce, copy-check feedback, watched-state dimming and the floating detail panel aligned with prototype spacing and jelly motion.
- **RSS & Read Later readers**: Finished stage 4 RSS/Read Later parity with updated `Aa` typography popover, reading-theme tonal AI summary card, progress/highlight rails, H2 outline rail, two-line excerpts, source badges, delete collapse animation and 5-second undo toast; Read Later adds star motion, the reader maximize/restore button and an 8-minute reading-time indicator.
- **WeRead**: Four tabs rebuilt to the clean prototype with the sidebar status card, serif quote font, chart animations, OKLCH heat-scales, range-aware daily average / Top list / word cloud, 2×2 quote cards by default in Review, unified login modal width and animated tab thumb.
- **Settings**: Rebuilt as an in-window sheet using prototype theme tokens, covering all panes including AI settings and diagnostics with hold-to-confirm destructive actions and live memory metrics.
- **Motion details**: Rail, video card, heatmap, segmented thumb, modal recede, favorite pop and ring-confirm animations; toast entrance uses a 170 ms fade plus 260 ms Jelly scale/translate, collapsing to the final state immediately under Reduce Motion.

#### Android
- **Foundations**: Updated OKLCH color scheme, theme, motion helpers, typography/font scaling and bilingual resources to match the clean prototype; refined floating bottom bar proportions, bounce and theme colors.
- **Workspaces**: Aligned Videos, Read Later, RSS, the reader, AI summary, WeRead and video detail surfaces with the prototype, including collapsed top-bar search, scroll-hide chrome, underline tabs with `HorizontalPager`, pinned detail action bars, and inline `OfflineBanner` / static `LoadingSkeleton` states.
- **Settings**: Refactored `SettingsScreen` into a two-layer hierarchy with 7 subpages; aligned home and subpage layout, copy, Chinese subtitle wrapping and single-character wrap fixes, system/light/dark modes, dynamic color (Android 12+), motion controls and font scaling toggle.
- **WeRead**: Four tabs with `WereadRecallCard` (72×100 cover, flip/skip/copy/save), shelf-specific empty copy, searchable 4-column cover grid, stats period chips, bar/scatter toggle, day detail, 26-week activity heatmap and preference bars.
- **Fixes & verification**: Addressed batch A/B/C high, medium and low severity UI, appearance, accessibility, diagnostics and motion issues, including cover fade, AI error shake, video link formatting, and the Videos top-bar mark-all-read confirmation dialog; added gesture motion regression tests and debug previews for six-state surfaces.

### Installation & First Launch

#### macOS (Apple silicon `.dmg`)
1. Download `youtube-reader-0.1.0-beta.2-arm64.dmg`.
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
1. Download `youtube-reader-0.1.0-beta.2-android.apk` on an Android 7.0 (API 24) or newer device.
2. Open the downloaded file and allow **Install unknown apps** for your browser or file manager if prompted, then confirm installation.
3. **Note on signing**: This beta APK is signed with a debug keystore because no release keystore is configured yet. If a future release switches signing keys, Android will ask you to uninstall this beta before installing the new build (keep your sync folder handy so your data restores cleanly).

### Beta Notes & Known Limitations
- A YouTube Data API v3 key must be entered locally in Settings (never bundled or synced).
- On macOS, notification cold-click routing and LaunchAgent registration still require manual verification.
- Pre-release beta builds may receive breaking UI or sync-format refinements before 1.0.

---

## 简体中文

**folio**（原 YouTube Reader）第二个公开 beta 预发布版本，同时提供 **macOS（Apple silicon）** 与 **Android（7.0+）** 安装包。本版本完成了双端面向 folio 设计稿的三轮全量界面还原（R1–R3）。

- **macOS**：`youtube-reader-0.1.0-beta.2-arm64.dmg`（arm64，ad-hoc 签名，未公证）
- **Android**：`youtube-reader-0.1.0-beta.2-android.apk`（API 24+，已开启 R8 混淆与资源裁剪，调试签名 beta APK）

### 主要更新

本版本围绕 folio 设计稿完成双端 R1–R3 全量对齐，逐页核对工作区、设置页、六态与动效，同时保持 **视频 / RSS / 稍后读 / 微信读书** 四个工作区共用同一套本地优先同步模型。

#### 双端共用与修复
- **三轮设计稿全量对齐（R1–R3）**：双端按设计稿统一间距、排版、层级、配色与控件状态，补齐默认、悬停、聚焦、按下、禁用、加载中、错误与空状态，并修正中英双语文案。
- **主题与基础系统**：采用 OKLCH 配色体系，提供 8 套预设色板、4 套阅读主题、浅色/深色模式、Geist 字体（中文回落 `LXGW WenKai` / `Sarasa UI SC`）、字号缩放与 Reduce Motion。
- **AI 与设置**：支持自定义 OpenAI 兼容 Base URL，修正简体中文翻译标签，流式总结卡随阅读主题配色并支持停止/复制/重新生成，保留按服务商拉取 `/models` 与 API Key 遮罩。
- **动效与证据门禁**：新增界面还原证据校验与手势/动效回归测试，覆盖截图矩阵、动效关键帧、Reduce Motion 与时区敏感断言。
- **本地优先同步与隐私**：分组、已读状态、收藏、RSS 订阅/已读/星标与稍后读链接/划线经 `youtube-reader-sync.json` 同步；API Key、AI 密钥与所选模型、微信读书 Cookie 及本地外观偏好绝不进入同步文件。

#### macOS 端
- **主窗口与命令面板**：对齐顶栏、导航轨、命令面板、设置侧栏与状态弹层；移除导航轨多余选中底板与前导条；菜单栏状态项改用 folio 图标、折叠文案与本地时钟，状态项离屏时回退到工作区右上角。
- **视频工作区**：视频卡片悬停上浮、收藏弹跳、复制勾选反馈、已看弱化与浮动详情面板的间距和果冻动效对齐设计稿。
- **RSS 与稍后读阅读器**：完成第 4 阶段 RSS / 稍后读还原，更新 `Aa` 排版弹层、阅读主题流式 AI 总结卡、阅读进度/划线轨、H2 大纲轨、两行摘要、来源徽章、删除折叠动效与 5 秒撤销 Toast；稍后读补齐收藏星标动效、阅读器最大化/还原按钮与 8 分钟阅读时长。
- **微信读书**：按设计稿重建四标签与侧栏状态卡，采用衬线引文字体、图表动效与 OKLCH 热力色阶，按范围计算日均 / Top 榜 / 词云，回顾默认 2×2 引文卡片，并统一登录弹层宽度与标签页缩略动效。
- **设置页**：改为使用设计稿主题 token 的窗口内设置面板，覆盖包括 AI 设置与诊断在内的全部页面，保留 1.5 秒长按确认危险操作与实时内存指标。
- **动效细节**：导航轨、视频卡片、热力图、分段控制器滑块、弹层后退、收藏弹跳与圆环确认动效齐备；Toast 入场采用 170 ms 淡入加 260 ms Jelly 缩放位移，Reduce Motion 下立即呈现终态。

#### Android 端
- **基础系统**：按设计稿更新 OKLCH 配色方案、主题、动效辅助、字体缩放与双语资源；校准悬浮底栏比例、回弹与配色。
- **工作区**：视频、稍后读、RSS、阅读器、AI 总结、微信读书与视频详情全面对齐设计稿，包括顶栏内联搜索、滚动隐藏栏、下划线标签与 `HorizontalPager`、固定详情操作栏，以及内联 `OfflineBanner` 与静态 `LoadingSkeleton` 状态。
- **设置页**：将 `SettingsScreen` 重构为两层、7 个子页面的层级结构；对齐首页与子页布局、文案、中文副标题换行与单字换行问题，支持跟随系统/浅色/深色、Android 12+ 动态取色、动效与字体缩放开关。
- **微信读书**：四标签页保留「旧句重逢」卡片（72×100 封面，翻转/跳过/复制/保存），补齐书架空状态专属文案、可搜索四列封面网格、统计周期切换、柱状/散点图切换、单日详情、26 周活动热力图与偏好占比。
- **修复与验证**：修复 A/B/C 三批高、中、低严重度问题，覆盖界面、外观、无障碍、诊断与动效，包括封面淡入、AI 错误抖动、视频链接排版与视频顶栏批量标为已读确认弹窗；新增手势动效回归测试与六态调试预览。

### 安装与首次启动说明

#### macOS（Apple silicon `.dmg`）
1. 下载 `youtube-reader-0.1.0-beta.2-arm64.dmg`。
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
1. 在 Android 7.0（API 24）及以上设备下载 `youtube-reader-0.1.0-beta.2-android.apk`。
2. 点击安装包，按系统提示为浏览器或文件管理器开启「安装未知应用」权限后确认安装。
3. **签名说明**：目前仓库尚未配置正式发布密钥，本 beta APK 使用调试密钥签名。若后续版本更换正式签名密钥，覆盖安装前需要先卸载旧版本（请保留同步文件夹以便恢复数据）。

### Beta 说明与已知限制
- YouTube Data API v3 Key 需在设置中本地填写（不会内置或同步）。
- macOS 通知冷启动点击路由与 LaunchAgent 注册仍需人工实机核验。
- 作为公开 beta 预发布版，1.0 正式版之前界面细节或同步格式仍可能调整。
