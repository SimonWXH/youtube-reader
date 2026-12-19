# folio — Android (Phone) Design Contract

> **Target Form Factor:** Android Compact Phone (`WindowWidthSizeClass.COMPACT`, width `< 600dp`; reference viewport `390×844dp`)  
> **Scope:** Videos & RSS v1 design contract (`docs/android/design/prototype.html` as visual reference)  
> **Toolchain Baseline:** Jetpack Compose Material 3 Expressive `androidx.compose.material3:material3:1.5.0` (stable, 2026-11-18), Compose Core `1.13.0`, Android Target SDK `35+`  
> **Primary Sources:**  
> - Project Go tokens & state copy: `ui/theme.go`, `ui/typography.go`, `ui/states.go`, `ui/backfill.go`  
> - Visual reference: `docs/android/design/prototype.html`  
> - Upstream public standards: Material 3 Expressive (`androidx.compose.material3:material3:1.5.0`) component & token specifications, Jetpack Compose (`1.13.0`) animation/state/performance guidance, and Android Edge-to-Edge & Predictive Back guidelines  
> **Provenance:** The local agent skill set and `ui/theme.go` / `ui/typography.go` / `ui/states.go` / `ui/backfill.go` served as the working reference when authoring this contract; the local skill set is not part of this repository, and all rules and values below are self-contained.

---

## 1. 三层契约 (Three-Tier Contract)

本契约将设计要求显式划分为三层，所有条款均可逐条核对。

### 1.1 绑定层（Binding — 实现必须严格照做）

1. **信息架构与导航骨架**：
   - Compact (`< 600dp`) 单栏布局，底部采用四项悬浮胶囊底栏（`FloatingPillSurface` 内 `Row`，高度 `64dp`，距屏幕左右各 `16dp`、底部手势区上方 `10dp`），顶级 destination 为 `Videos`、`RSS`、`Read Later`、`WeRead`；底栏顺序与显隐可在设置页「自定义底栏」中调整（至少保留 1 项可见，默认四项全显、顺序即上述顺序），长按拖动排序并带触感反馈。
   - 设置入口不再是底栏标签：`Videos`、`RSS`、`Read Later`、`WeRead` 四个主页面顶栏右上角均放置齿轮 `IconButton`，打开全屏 `Settings` 页（顶栏带返回箭头，隐藏底栏）；`Read Later` 已接入完整列表、正文阅读与划线（顶栏另有添加链接、刷新、来源/星标筛选胶囊、搜索框与来源卡片）；`WeRead` 已接入四标签（`今日` / `回顾` / `书架` / `统计`）与网页版 Cookie 登录同步，`统计` 提供周 / 月 / 年 / 全部范围的每日柱状图、阅读时长 Top 3 与分类偏好，`书架` 的书籍详情包含划线、笔记、热门划线、书评与本地笔记。
   - 频道树与订阅源分组（替代桌面端侧栏）通过 `ModalBottomSheet` 呈现，顶部带 `32dp × 4dp` 拖拽手柄与 `+ Add` 入口（遵循 Material 3 Expressive 1.5.0 Bottom Sheet 规范）。
2. **每屏组件族与混合密度**：
   - **Videos 时间线（Screen 1A）**：`TopAppBar`（搜索、收藏、频道/分组抽屉、刷新、设置齿轮；搜索按钮位于收藏左侧）+ 可选配额/状态内联横幅 + **默认双列 `LazyVerticalGrid(GridCells.Fixed(2))` 视频卡**（`16dp` 圆角、16:9 缩略图带时长角标、频道头像 `20dp`、未看蓝点、2 行标题截断、频道名省略而相对时间永不截断），内容边距 `16dp`、列间距与行间距 `12dp`。主屏幕不保留 `FilterChip` 行与常驻搜索框：点击搜索按钮后顶栏原位展开为返回箭头 + 输入框 + 清除按钮，不额外占用列表高度，退出搜索清空关键词；频道/分组目的地与 `All` / `All Unwatched` / `Favorites` 收进「频道与分组」`ModalBottomSheet`。Shorts 必须过滤。
   - **频道页与历史回溯（Screen 2）**：频道作为 `Videos` 的筛选目的地沿用双列视频格；列表末尾为 `ChannelHistoryControl`（可用态为 `OutlinedButton`，绝不用 primary 实心填充按钮；加载态禁点；耗尽态退化为静态文案；上一页无长视频或失败时在按钮上方显示内联原因；依据 `ui/backfill.go`）。频道近期无视频时用趣味插画空状态卡（浅/深两套色板移植自 macOS `drawQuietChannelArt`，文案与 `ChannelEmptyCopy` 对齐），卡内操作为 `FilledTonalButton`（预览已确认；非 primary 填充），耗尽后改为完成文案且不再显示按钮。
   - **RSS 时间线（Screen 3）**：`TopAppBar`（全部已读、刷新、订阅管理、设置齿轮）+ 顶部筛选胶囊行（`All` / `Today` / `Unread` / `Starred` 与分组胶囊，等宽数字 `tnum`）+ 圆角搜索框 + **PDF 参考图卡片条目**（顶部 `18dp` 网站图标或 8 色 5 几何兜底 + 源名省略与相对时间固定 + 星标高亮；主体左侧 `8dp` 未读圆点 + 2 行标题与可选双语译文标题 + 2 行摘要 + 右侧 `72dp` 圆角文章缩略图/频道图标兜底，**禁止**用 `opacity` 降低已读行对比度）。
   - **RSS 阅读器（Screen 4）**：**全屏独立 destination**（隐藏底部悬浮胶囊），顶栏提供原文/双语/译文三态 `ButtonGroup` 切换（已配置 AI 密钥时显示），正文头部按「频道图标 → 频道名 → 作者 → 相对时间」排列；标题下方内嵌可折叠 `AI 总结` 卡片（紫色-粉色渐变标签与重新生成按钮，点开文章触发并永久缓存至文章清理）；底部悬浮 `HorizontalFloatingToolbar`（已读 / 星标 / 浏览器打开 / 抓全文 / `Aa` 排版 / 分享 / 更多 / 章节）+ `Aa` 排版面板（`12–26sp` 字号滑块与增减按钮 + 阅读宽度滑块：窄 `28em` / 适中 `36em` / 宽 `48em`）+ WebView 原生 CSS 两端对齐与中文段距优化（双语逐段对照或纯译文替换），支持**系统预测性返回（Predictive Back）**。
   - **添加订阅对话框（Screen 5）**：`AlertDialog` / `BasicAlertDialog`，字段级校验错误必须行内显示（`OutlinedTextField` `isError` + `supportingText`），离线时主操作按钮禁用并附原因说明。
   - **设置页（Screen 6）**：由主页面顶栏齿轮打开的全屏页面（顶栏带返回），包含通用同步目录、YouTube API Key 与刷新间隔、**仅存本机**的双 AI 接口（`OpenCode Go` / `DeepSeek` 切换、遮罩密钥输入，以及每个服务商的模型下拉：填好密钥后自动从该服务商的 `/models` 拉取聊天模型列表，支持加载中 / 失败重试 / 空列表 / 未填密钥状态，所选模型存入本机 SharedPreferences，未选时回退默认模型）与 AI 翻译配置（内置科技文章翻译提示词 / 自定义提示词 / 恢复默认、列表最近 25 篇未读自动译标题开关、打开正文自动翻译开关）、主题、界面语言，以及「自定义底栏」入口：胶囊列表展示四项标签，点按切换显隐（最后一项不可隐藏并提示「至少保留一个可见标签」），长按拖动重排（`sh.calvin.reorderable`），下方带显示/隐藏图例与说明，修改即时生效并本地持久化。
3. **四态表现**：
   - 状态决策逻辑严格遵循 `ui/states.go` `ContentPaneState` 与 `EmptyVariantFor`（已缓存内容永远优先于刷新/离线/错误）。
   - 必须完整实现 Empty（6 种 `EmptyVariant`）、Loading（`LinearWavyProgressIndicator` + 静态 12 张占位卡，无脉冲动画）、Error（内联 `RoleAlert` 语义，含原因与 `Retry`）、Offline（禁用 `Retry` + 保留已缓存内容）。
4. **双语词条**：
   - 支持 **English（默认）** 与 **简体中文**，设置页内即时切换；禁止硬编码单语或使用 em dash（`—`）、伪造百分比、感叹号（依据 `ui/states.go` `StateCopy` 规则）。
5. **颜色角色映射**：
   - 100% 映射自 `ui/theme.go` 浅/深两套调色板，**禁止自创品牌色**，**禁止在组件内写死 raw hex**（所有组件统一读取 `MaterialTheme.colorScheme` 与扩展颜色槽位）。
6. **Inset 与触控下限**：
   - 全屏 `enableEdgeToEdge()` + `adjustResize`（遵循 Android Edge-to-Edge 指南），所有可交互触控目标 **`≥ 48×48dp`** 且相邻热区间距 **`≥ 8dp`**（遵循 Android Accessibility 触控目标指南）。
7. **动效类别**：
   - 主题级启用 `MaterialExpressiveTheme(motionScheme = MotionScheme.expressive())`；空间位移用 `*SpatialSpec`，颜色/透明度用 `*EffectsSpec`，并严格响应系统 Reduce Motion。

### 1.2 参考层（Reference — 按 M3E token 落地，允许微调更精细）

1. **具体间距**：在 `ui/theme.go` 4pt 基准 9 档（`4/8/12/16/20/24/32/40/48dp`）内按视觉密度微调。
2. **字号阶梯**：对应 M3E `Typography` 槽位（含 `*Emphasized`）与 `ui/typography.go` 的 `sp` 映射，允许在遵循系统字体缩放（`sp`）的前提下对行高与字距做平台适配。
3. **图标字形**：统一使用 **Material Symbols**（或显式声明 `material-icons-core` 矢量图标），底部导航激活态用 Filled、未激活态用 Outlined（遵循 Material 3 Expressive 1.5.0 Navigation 图标状态规范）。
4. **形状层级**：遵循 M3E 8 档 `ShapeTokens`，允许在 `12dp` (`medium`) 与 `16dp` (`large`) 之间依据卡片容器语义选用，但同一层级必须全应用一致。

### 1.3 不要求层（Non-binding — 仅作原型示意）

1. `docs/android/design/prototype.html` 中的示例频道名、视频标题、RSS 摘要长度、未读计数等假数据。
2. 原型中为模拟缩略图使用的 CSS 渐变背景与占位图。
3. 原型为在浏览器 `348×740px`（`~0.89x` 缩放）画框内排版而使用的临时 CSS 像素微调（例如 `.m3e-icon-btn` 的 `44px` 实为 `48dp` 缩放等效值）。

---

## 2. 颜色系统 (Color System)

### 2.1 映射原则

- 所有色值唯一来源为 `ui/theme.go` `NewTokens(base, prefersDark)`。
- **严禁自创任何品牌色**；默认不启用系统壁纸动态取色（`dynamicLightColorScheme` / `dynamicDarkColorScheme`），确保与 macOS 端视觉识别一致（关于后续是否提供 Dynamic Color 开关见 `## Open questions`）。
- **浅色 vs 深色 Surface 层级反转说明**：在 `ui/theme.go` 中，浅色模式下卡片 `Surface` (`#ffffff`) 最亮、背景 `App` (`#f7f7f5`) 略暗、侧栏 `Sidebar` (`#f1f1ee`) 更暗；而在深色模式下，`App` (`#191a1c`) 最暗、`Sidebar` (`#1f2023`) 抬升、`Surface` (`#25272b`) 更亮、`SurfaceAlt` (`#2c2e33`) 更高。这与 Material 3 Expressive 1.5.0 **Surface Container Roles**（深色模式下 `surfaceContainerLowest` Tone 4 最暗，向上递增至 `surfaceContainerHigh` Tone 17）在方向上完全吻合，但在具体槽位命名上需按 Appearance 分别绑定，不可简单反转。

### 2.2 `ui/theme.go` → M3E `ColorScheme` 完整映射表

| `ui/theme.go` Token | Light 值 | Dark 值 | M3E `ColorScheme` / 扩展角色 | 用途说明 |
|---|---|---|---|---|
| `App` | `#f7f7f5` | `#191a1c` | `background` / `surface` | 页面底层背景与阅读器底色 |
| `Sidebar` | `#f1f1ee` | `#1f2023` | `surfaceContainerLow` | `ModalBottomSheet` 容器、代码块底色；悬浮底栏使用 `surfaceContainer` + `outlineVariant` 描边 |
| `Surface` | `#ffffff` | `#25272b` | `surfaceContainerLowest` (Light) / `surfaceContainer` (Dark) | 视频卡片、RSS 行、设置分组容器、`AlertDialog` / `HorizontalFloatingToolbar` 底色 |
| `SurfaceAlt` | `#f5f5f3` | `#2c2e33` | `surfaceContainer` (Light) / `surfaceContainerHigh` (Dark) | 搜索框、频道摘要卡、引用块、禁用按钮底色、状态说明盒 |
| *(派生)* | `#ebebea` | `#33363c` | `surfaceContainerHigh` (Light) / `surfaceContainerHighest` (Dark) | 占位缩略图、骨架屏条、按钮 hover 状态底色 |
| `Border` | `#d9d9d4` | `#3a3d43` | `outline` | 描边按钮边框、输入框边框、Sheet 拖拽手柄 |
| `BorderSoft` | `#e8e8e4` | `#303237` | `outlineVariant` | 卡片细边、列表分隔线、`HorizontalDivider` |
| `Text` | `#1f2023` | `#f2f2f3` | `onBackground` / `onSurface` | 标题、正文、主图标前景 |
| `Muted` | `#666970` | `#a8acb3` | `onSurfaceVariant` | 次要文案、时间戳、元数据、未激活导航图标 |
| `Faint` | `#6f7278` | `#9a9ea6` | `ExtendedColors.faint` | **仅用于禁用态控件标签**（浅色 `Surface` `#ffffff` 上 `4.82:1`，但 `SurfaceAlt` `#f5f5f3` 上仅 `4.42:1`；禁用描边按钮底色须用 `Surface`）。可读弱提示（如 `All earlier videos loaded`）改用 `Muted` |
| `Accent` | `#2f6699` | `#7fb1e8` | `primary` | 主按钮填充、未看圆点、选中边框、链接、Wavy 进度条 |
| `AccentText` | `#ffffff` | `#101820` | `onPrimary` | `primary` 填充上的文字与图标 |
| `AccentSoft` | `#e7f0f8` | `#26384c` | `primaryContainer` / `secondaryContainer` | 导航激活胶囊指示器、选中 `FilterChip`、`SmartFeed` 选中卡 |
| *(派生)* | `#173a5c` | `#d5e7fa` | `onPrimaryContainer` / `onSecondaryContainer` | `AccentSoft` 容器上的高对比前景（确保 ≥ 4.5:1） |
| `Danger` | `#a94b4b` | `#e78a8a` | `error` | 错误图标、校验失败边框与文字、破坏性操作 |
| *(派生)* | `#f9ebeb` | `#3c2224` | `errorContainer` (on: `Danger`) | 错误横幅与错误图标容器底色 |
| `Warning` | `#8a6224` | `#d4ab6a` | `ExtendedColors.warning` | 配额暂停横幅、离线状态图标、星标高亮 |
| *(派生)* | `#fbf3e4` | `#382d1d` | `ExtendedColors.warningContainer` | 警告横幅与离线图标容器底色 |
| `Success` | `#397a5b` | `#8dc7a9` | `ExtendedColors.success` | API Key 有效标记、同步成功提示 |
| *(派生)* | `#e8f4ee` | `#1d3328` | `ExtendedColors.successContainer` | 成功状态容器底色 |
| `Focus` | `#2f6699` | `#9cc7f5` | `ExtendedColors.focusRing` | 键盘/D-Pad 焦点环（外接键盘场景） |
| `ModalScrim` | `rgba(0,0,0,0.32)` | `rgba(0,0,0,0.44)` | `scrim` (M3E 标准 32% / Dark 44%) | `ModalBottomSheet` 与 `AlertDialog` 遮罩 |
| `WorkspaceVideo` | `#ff0033` | `#ff5b74` | `ExtendedColors.workspaceVideo` | Videos 图标专属品牌色（深色微提亮，依据 `ui/theme.go` L87） |
| `WorkspaceRSS` | `#2bb24c` | `#2bb24c` | `ExtendedColors.workspaceRss` | RSS 图标专属品牌色（浅/深保持 `#2bb24c`；白字 monogram 占位须改用 `#1d7a34` 以满足 ≥ 4.5:1） |
| `WorkspaceDockIdle` | `#7a7a7a` | `#919294` | `ExtendedColors.navIdle` | 仅作桌面 Dock 历史值记录；Android 悬浮底栏未选中态**必须**使用 `Muted`（`onSurfaceVariant`），因 `#7a7a7a` 在浅色 `Sidebar` 上仅 `3.79:1` |

### 2.3 实测对比度矩阵（WCAG 2.1 AA 算术核验）

| 前景 / 背景色对 | Light 实测 | Dark 实测 | 判定与绑定约束 |
|---|---|---|---|
| `Text` on `App` / `Sidebar` / `Surface` / `SurfaceAlt` | `15.19` / `14.39` / `16.29` / `14.92:1` | `15.57` / `14.56` / `13.37` / `12.14:1` | 全部 ≥ 4.5:1，通过 |
| `Muted` on `App` / `Sidebar` / `Surface` / `SurfaceAlt` | `5.13` / `4.86` / `5.50` / `5.04:1` | `7.64` / `7.15` / `6.57` / `5.96:1` | 全部 ≥ 4.5:1，通过（可用于底栏未选中态与已读 RSS 标题） |
| `Faint` on `Surface` vs `SurfaceAlt` | `4.82:1` / **`4.42:1`** | `5.57` / `5.06:1` | 浅色 `SurfaceAlt` 低于 `4.5:1`，`Faint` 仅限禁用态标签 |
| `WorkspaceDockIdle` on `Sidebar` | **`3.79:1`** | `5.23:1` | 浅色不达标，Android 底栏禁用此值，改用 `Muted` |
| `Accent` on `Surface` / `App` / `AccentSoft` | `6.03` / `5.62` / `5.23:1` | `6.67` / `7.76` / `5.34:1` | 全部 ≥ 4.5:1，通过 |
| `OnAccentSoft` on `AccentSoft` | `10.14:1` | `9.50:1` | 通过 |
| `Danger` on `DangerSoft` / `Warning` on `WarningSoft` / `Success` on `SuccessSoft` | `4.77` / `4.94` / `4.53:1` | `5.81` / `6.30` / `6.99:1` | 全部 ≥ 4.5:1，通过 |
| `#ffffff` on `WorkspaceRSS` (`#2bb24c`) vs `#1d7a34` | **`2.77:1`** / `5.40:1` | — | `#2bb24c` 仅作图标填充色，白字 RSS monogram 须用 `#1d7a34` |

---

## 3. 排版与形状 (Typography & Shape)

### 3.1 排版体系（M3E 30 槽位 + `ui/typography.go` 映射）

- **字体族**：Android 系统默认 `FontFamily.SansSerif`（Roboto + 系统 Noto Sans CJK SC，不加载第三方展示字体），代码与文件路径使用 `FontFamily.Monospace`（对应 `ui/typography.go` `SFFont` / `MonoFont`）。
- **自定义阅读字体**：设置页通过系统文件夹选择器（SAF `OpenDocumentTree`）让用户一次性授权 `Download/Fonts/`，持久保存文件夹授权；字体文件（`.ttf` / `.otf`）复制到应用私有目录后注入文章 WebView 的 `@font-face`，与内置 Geist 默认字体、中文回落和正文两端对齐设置兼容，授权丢失时可重新读取或重新授权。
- **单位与字重硬约束**：
  - 所有字号与行高必须使用 **`sp`**（禁止 `dp` 或固定 `px`），确保响应系统字体缩放（遵循 Android Accessibility 字体缩放规范）。
  - 字重仅限 **`Normal (400)` / `Medium (500)` / `SemiBold (600)`**，禁止 `Light (300)` 或 `Thin (100)`（依据 `ui/typography.go` L12–14）。
  - 最小字号软下限 `11sp`，绝对底线 `10sp`（依据 `ui/typography.go` L29）。
  - 计数、时长、时间戳、配额数字必须开启 `fontFeatureSettings = "tnum"`（等宽数字，`Tabular: true`）。

| `ui/typography.go` 角色 | M3E `Typography` 槽位 | 建议值 (`size / lineHeight / weight`) | 适用场景 |
|---|---|---|---|
| `ToolbarTitle` (AppBar) | `titleLarge` / `titleLargeEmphasized` | `20–22sp / 28sp / SemiBold` | 顶栏大标题（Videos, RSS, Settings） |
| `DetailTitle` / `EmptyTitle` | `titleMedium` / `titleMediumEmphasized` | `16sp / 22–24sp / SemiBold` | 频道页标题、Sheet 标题、空/错/离线主标题 |
| `CardTitle` / `SectionHeader` | `titleSmall` / `titleSmallEmphasized` | `14sp / 20sp / SemiBold` | 16:9 视频卡标题（最多 2 行）、RSS 条目标题、设置分组头 |
| `Body` / `Control` / `EmptyBody` | `bodyMedium` | `14sp / 20sp / Normal` | 设置行标签、空状态说明句、对话框正文 |
| `Secondary` / `PopoverBody` | `bodySmall` | `12sp / 16sp / Normal` | 频道副标题、横幅说明、表单辅助提示 |
| `Metadata` (`tnum`) | `labelMedium` (`tnum`) | `12sp / 16sp / Medium` | 时长角标、未读计数、相对时间、`All earlier videos loaded` |
| `Helper` / `SidebarGroupLabel` | `labelSmall` | `11sp / 16sp / SemiBold` | 分组大写/加粗小标题、Sheet 分组标签、校验错误提示 |
| `MonospacePath` | `bodySmall` (`Monospace`) | `11.5–12sp / 16sp / Normal` | API Key 掩码、同步目录路径 |
| **阅读器 3 档字号阶梯** (`ArticleType`) | `ArticleTitle` / `Heading1..4` / `ArticleBody` / `ArticleQuote` / `ArticleCode` | **Small**: 正文 `13/21sp`、标题 `21/27sp`<br>**Default (M)**: 正文 `15/24sp`、标题 `21/27sp`、`H1–H4` `22/20/18/16sp`<br>**Large**: 正文 `17/27sp`、标题 `27/34sp`、`H1–H4` `24/22/20/18sp` | 全屏 RSS 阅读器正文（`1.6×` 行高，代码比正文小 1 档，依据 `ui/typography.go` L165–217） |

### 3.2 M3E 8 档形状阶梯 (`ShapeTokens`)

依据 Material 3 Expressive (`material3 1.5.0`) `Shapes` Token 定义与 `ui/theme.go` 圆角规范：

| M3E Shape Token | 圆角值 | `ui/theme.go` 对应 | 组件落地规则 |
|---|---|---|---|
| `CornerNone` | `0dp` | — | `TopAppBar`、全屏阅读器底层（顶栏不可带圆角）；悬浮底栏为胶囊形，不属于此层 |
| `extraSmall` | `4dp` | `RadiusCheck (3)` | 视频时长角标、RSS 源小图标 (`24dp`)、骨架屏文本条、`Snackbar`、`PlainTooltip` |
| `small` | `8dp` | `RadiusNotice (8)` | 未选中 `FilterChip`、紧凑列表缩略图 (`96×54dp`)、阅读器引用块与代码块、输入框 (`OutlinedTextField`) |
| `medium` | `12dp` | `RadiusWindow (12)` | 紧凑 RSS/视频行容器、Smart Feed 卡片、Sheet 列表行、方形按钮 (`XS/S`) |
| `large` | `16dp` | — | **Videos 16:9 主卡片**、选中态 `FilterChip`（M3E 选中形变）、内联警告/错误横幅、设置分组卡片、频道摘要卡 |
| `largeIncreased` | `20dp` | — | 四态中心图标容器（`56×56dp`） |
| `extraLarge` | `28dp` | — | `AppBarWithSearch` 搜索胶囊、`AlertDialog` 容器、`ModalBottomSheet` 仅顶部圆角（`CornerExtraLargeTop`） |
| `extraLargeIncreased` | `32dp` | — | 预留大容器过渡态 |
| `extraExtraLarge` | `48dp` | — | 预留近圆形容器 |
| `CircleShape` (`CornerFull`) | `50%` | 头像与未看点 | 频道头像、未看圆点 (`7dp`)、悬浮底栏激活胶囊与自定标签胶囊、Round 按钮、`HorizontalFloatingToolbar`、IconButton |

---

## 4. 间距节奏 (Spacing Rhythm)

### 4.1 4pt 基准 9 档网格 (`ui/theme.go`)

沿用 `ui/theme.go` `Space(n) = 4 * n` 基准网格，与 Material 3 Expressive 8dp 自适应布局系统（4dp 微距辅助网格）对齐：

| 档位 | 值 | 语义名称 (`ui/theme.go`) | 典型用途 |
|---|---|---|---|
| `Space(1)` | `4dp` | `inline` | 图标与角标微距、Chip 内部图标间距、TopAppBar 首尾留白 (`LeadingSpace`) |
| `Space(2)` | `8dp` | `tight` | **触控目标最小间距 (`≥ 8dp`)**、Chip 间横向间距、紧凑行上下间距、Smart Feed 格间间距 |
| `Space(3)` | `12dp` | `item` | 视频卡之间垂直间距、卡片内部 `video-meta` 内边距、头像与标题间距、标准 `ButtonGroup` 间距 |
| `Space(4)` | `16dp` | `panel` | **所有屏幕标准左右页面边距 (`16dp`，原型按 0.89x 呈 `14px`)**、阅读器段落间距 (`BlockGap`) |
| `Space(5)` | `20dp` | `section` | 阅读器正文章节前距、Large 字号下 `BlockGap` |
| `Space(6)` | `24dp` | `block` | 阅读器右侧避让（为 Section Rail 留出空间）、分组标题上方留白 |
| `Space(8)` | `32dp` | `margin` | 四态中心容器（Empty/Error/Offline）外边距 |
| `Space(10)` | `40dp` | `large` | `Button` 默认 S 档高度 (`40dp`) |
| `Space(12)` | `48dp` | `wide` | **最小可触控尺寸 (`48×48dp`)**、设置列表行最小高度 (`48dp`)、`LoadingIndicator` 容器 (`48×48dp`) |

### 4.2 每屏关键间距

- **Videos / RSS 列表页**：左右内容边距 `16dp`；Videos 直接由 `TopAppBar` 进入双列网格，列间距与行间距 `12dp`；RSS 为 `TopAppBar` 到搜索框 `0–4dp`、搜索框底部 `12dp`、`FilterChip` 行底部 `12dp`、紧凑行间 `8dp`。悬浮底栏放在 `Scaffold` 的 `bottomBar` 槽中，由 `innerPadding` 统一避让底栏与系统手势条，不再在列表尾部重复叠加底栏高度。
- **ModalBottomSheet（Screen 1B）**：顶部留白 `12dp`（含 `32×4dp` 手柄）；行高 `≥ 48dp`；组标题上 `12dp` 下 `4dp`；底部 `navigationBars` inset 自动避让。
- **Channel Page（Screen 2）**：频道摘要卡内边距 `16dp`，底部 `12dp`；回溯控制区上边距 `16dp`（带 `1dp` `outlineVariant` 顶部分隔线）。
- **RSS Reader（Screen 4）**：悬浮 `HorizontalFloatingToolbar` 距状态栏 `8dp`；字号切换栏左右 `16dp`；正文左 `16dp`、右 `28–32dp`（给 `22dp` 宽 `SectionRail` 留位）；底部 `contentPadding` 含 `navigationBars` inset + `24dp`。

### 4.3 实测体量、极端内容排版与阅读器长文降级契约（绑定层）

在 `390×844dp`（可用内容高约 `782dp`）下以 **40 条视频**、**100 条未读 RSS** 与 **20 个 H2 长文** 实测后的绑定规则：

1. **一屏密度与实测高度**：
   - **Videos 双列 16:9 卡**：顶栏 `64dp` + 芯片行 `48dp` + 搜索栏 `56dp` + 底栏 `84dp`（含外边距）后，列表可视区约 `544dp`。`390dp` 屏左右边距 `16dp`、列间距 `12dp` 后每卡宽 `173dp`：`16:9` 缩略图高 `97.3dp` + 标题 `40dp`（2 行 `titleSmall`）+ 元信息行 `20dp` + 内边距与间距约 `20dp`，单卡约 `178dp`；一屏可见约 **3 行（约 5–6 张卡，第 3 行底部略超出）**。
   - **RSS 紧凑两行**：顶栏 `64dp` + Smart Feeds `72dp` + 芯片行 `48dp` + 底栏 `64dp` 后，列表可视区 `534dp`。单行标题行高 **`58dp`**（双行 `78dp`，含 `8dp` 间距步长 `66–86dp`），一屏稳定可见 **6–8 条**。
2. **截断与极端内容处理（禁止顶乱版式或出现半行）**：
   - **中英混排长标题 / 无空格长词 / URL**：Videos 标题与 RSS 标题统一 **`maxLines = 2`**、`overflow = TextOverflow.Ellipsis`、`14sp / 20sp`（整数倍行高避免半行裁切），并启用 `LineBreak.Paragraph` 软断行；`Row` 内文字父容器必须带 `Modifier.weight(1f)`（或 `minWidth = 0`），禁止长单词撑出屏幕。
   - **超长频道名 / Feed 名**：元信息行内频道名/源名设置 `Modifier.weight(1f, fill = false)` + `maxLines = 1` + `TextOverflow.Ellipsis`；相对时间（`· 2h ago`）设为独立 `Text(softWrap = false)`，**永不截断或被挤出**。
   - **缩略图异常（缺图 / 竖图 9:16 / 方图 1:1 / 超宽 21:9 / 加载失败）**：统一锁定 `aspectRatio(16f / 9f)` + `ContentScale.Crop` 居中裁切；缺图或失败时渲染 `surfaceContainerHigh` 底色 + 居中 `24dp` `PlayArrow` 图标，时长角标（`tnum`）固定右下角 `8dp`。
   - **Emoji 与全角标点**：行高 `20sp`（`1.43×`）预留足够上下行距，混排 Emoji（如 `🚀`、`👨‍👩‍👧‍👦`）时不裁切上沿或下沿。
   - **已读/未读与星标快扫**：**禁止**用 `opacity` 降低已读行对比度；未读行用 `7dp` `Accent` 圆点 + `SemiBold (600)` `Text` 标题；已读行无圆点 + `Normal (400)` `Muted` 标题；**仅已星标条目**显示 `Warning` 实心星标，未星标不显示空心星标。
3. **长文阅读器与 `SectionRail` 降级**：
   - **阅读列宽与行高**：`390dp` 屏下正文列宽 `346dp`（`16dp` 左、`28dp` 右）；3 档字号实测行高比分别为 Small `13/21sp` (`1.615×`)、Default `15/24sp` (`1.60×`)、Large `17/27sp` (`1.588×`)。
   - **`SectionRail` 降级规则**：仅映射 `H2`（忽略 `H3/H4`）；`< 2` 个 `H2` 时隐藏；`2–12` 个 `H2` 时 `1:1` 显示；**`> 12` 个 `H2`（如 20–40 节）时上限封顶 `12` 个均匀采样圆点**，按滚动进度映射激活态。`SectionRail` 为非交互视觉指示器，避免在系统右侧返回区放置 `< 48dp` 小热区。
   - **代码块与媒体**：代码块强制不折行 + 容器内 `horizontalScroll`；超宽图 `fillMaxWidth()` + `heightIn(max = 360.dp)` + `ContentScale.Fit`；图片加载失败显示 `surfaceContainer` 占位卡（`8dp` 圆角）+ `BrokenImage` + 最多 2 行 `alt` + `48dp` 触控区 `"Open original image"` 按钮。

---

## 5. 组件清单（按屏）(Component Inventory by Screen)

> **版本与弃用约束**：所有组件必须使用 `androidx.compose.material3:material3:1.5.0` 正式 M3E API。严禁使用在 Material 3 Expressive 1.5.0 中已弃用、重命名或不再推荐的基线组件。

| 屏幕 | 使用的 M3E 正式组件 | 取代的已弃用/旧组件 | 规范来源 |
|---|---|---|---|
| **全局导航外壳** | 悬浮胶囊底栏 `FloatingPillSurface`（`surfaceContainer`、圆形胶囊、`64dp` 高、`shadowElevation 6dp`）+ 自排四项标签（Filled/Outlined 图标 + `labelSmall`、`primaryContainer` 激活胶囊、按压缩放）+ `TopAppBar` 右上角设置齿轮；设置内「自定义底栏」使用 `ReorderableRow` / `ReorderableItem`（`sh.calvin.reorderable`，长按拖动 + 触感反馈） | 固定 3 项 `ShortNavigationBar`（`Settings` 底栏标签移除） | 2026-12-18 Android 重设计第一阶段版面与 `MotionScheme.expressive()` |
| **1A. Videos 工作区** | `TopAppBar`（`pinnedScrollBehavior`；搜索 / 收藏 / 分组 / 刷新 / 设置五个 48dp `IconButton`，搜索态原位切换为返回箭头 + `BasicTextField` + 清除按钮）<br>`ModalBottomSheet`（`All` / `All Unwatched` / `Favorites` / 分组 / 频道）<br>`OutlinedCard` / `Card`（16:9 主卡片，`16dp` 圆角）<br>`Surface`（内联配额警告横幅） | `MediumTopAppBar` / `LargeTopAppBar`<br>`TopSearchBar`（已移除）<br>常驻 `OutlinedTextField` 与 `FilterChip` 行（已移除） | Material 3 Expressive 1.5.0 App Bars & Containers |
| **1B. 分组与频道抽屉** | `ModalBottomSheet`（`SheetDefaults.DragHandle()` `32×4dp`）<br>`FilledTonalButton`（`+ Add`）<br>`ListItem`（`≥ 48dp` 触控） | `ModalNavigationDrawer` / `PermanentNavigationDrawer` / `DismissibleNavigationDrawer` | Material 3 Expressive 1.5.0 Bottom Sheets |
| **2. 频道页与历史回溯** | `TopAppBar`（`Icons.AutoMirrored.Filled.ArrowBack`）<br>`Surface`（`surfaceContainer`，频道摘要卡）<br>`OutlinedCard` / `ListItem`（紧凑视频行）<br>`OutlinedButton`（`BackfillControl`，`40dp` S 档高、`16dp` 水平内边距，严禁 Primary 填充） | 48dp 固定高度旧按钮；24dp 小按钮内边距 | Material 3 Expressive 1.5.0 Buttons；`ui/backfill.go` L16–18 |
| **3. RSS 时间线** | `TopAppBar`<br>3 格 `Card` / `OutlinedCard`（Smart Feeds）<br>`FilterChip`<br>`OutlinedCard` / `ListItem`（紧凑两行）<br>`Badge`（6dp 未看圆点） | 传统分隔线堆砌列表 | Material 3 Expressive 1.5.0 Cards & Badges |
| **4. RSS 全屏阅读器** | `HorizontalFloatingToolbar`（6 图标悬浮胶囊）<br>Connected `ButtonGroup`（`FlowRow` + `ToggleButton` + `connected*ButtonShapes()`，用于 `S/M/L` 字号）<br>右侧自绘 `SectionRail`（非交互进度指示，需 `≥ 24dp` 避让） | `BottomAppBar`（80dp，已淘汰）<br>`SegmentedButton` / `SingleChoiceSegmentedButtonRow`（已淘汰） | Material 3 Expressive 1.5.0 Floating Toolbar & Button Groups |
| **5. 添加订阅对话框** | `AlertDialog` / `BasicAlertDialog`<br>`OutlinedTextField`（`isError` + `supportingText` 行内校验）<br>`OutlinedButton`（否定/取消放左）+ `Button`（确认放右） | 弹窗内再套弹窗报错；模糊的确认按钮顺序 | Material 3 Expressive 1.5.0 Dialogs |
| **6. 设置页** | `TopAppBar`（返回箭头 + 标题）<br>`Surface` + `HorizontalDivider`（分组设置卡）<br>`ListItem`（`≥ 48dp`，含「自定义底栏」入口）<br>`FilterChip` / `ExposedDropdownMenuBox`（间隔/主题/语言，使用 1.5.0 签名）<br>`FilledTonalButton`（更改同步目录） | `ExposedDropdownMenu` 旧导入路径 | Material 3 Expressive 1.5.0 Lists & Menus |
| **7A. Empty（空态）** | `Surface`（居中 `320dp` 限宽列）+ `Icon`（`32dp`）+ `Button`（主操作） | 插画/假卡片占位 | `ui/states.go` L15–17, L410–446 |
| **7B. Loading（加载态）** | `LinearWavyProgressIndicator()`（不确定态，无参数）+ 静态 12 张 `SkeletonCard`（无脉冲动画） | `WavyProgressIndicator`（已重命名） | Material 3 Expressive 1.5.0 Progress Indicators；`ui/states.go` L21–26, L32–33 |
| **7C. Error（错误态）** | 内联 `Surface`（`semantics { liveRegion = LiveRegionMode.Polite }`）+ `Button`（`Open Settings`）+ `OutlinedButton`（`Retry`） | 阻塞式 `AlertDialog`（仅配额暂停等不可逆/全局故障才用弹窗） | `ui/states.go` L27–29, L373–393 |
| **7D. Offline（离线态）** | 内联警告横幅 / 居中 `OfflinePane` + 禁用 `Button(enabled = false)`（保留 `"Retry"` 文案与说明） | 隐藏重试按钮导致用户不知恢复路径 | `ui/states.go` L30–31, L249–252, L346–361 |

---

## 6. 动效系统 (Motion System)

### 6.1 主题级配置与物理模型

- 根主题必须使用 `MaterialExpressiveTheme(motionScheme = MotionScheme.expressive())`（Material 3 Expressive 1.5.0 弹簧物理方案）。
- 业务组件通过 **`MaterialTheme.motionScheme`** 读取动画规范（**禁止**使用已移除的 `LocalMotionScheme`）。
- **核心物理原则**（遵循 Material 3 Expressive 弹簧物理模型）：
  - **禁止用固定时长截断弹簧**：绝不将 `spring` 包裹在 `tween(300)` 中，也不为弹簧人为添加 `delay`。手势被打断时由弹簧物理自动继承初速度（velocity handoff）。
  - **仅在多步精确编排或非物理退化场景**（如旧版兼容性/微弱闪烁保护）才允许引用固定时长（参考 M3 `Short1–Short4` `50–200ms`、`Medium1–Medium4` `250–400ms`，或 `ui/theme.go` `MotionInteraction = 120ms` / `MotionPopover = 180ms` / `MotionLayout = 240ms`）。

### 6.2 动效分类与 `MotionScheme` 规格映射

依据 Material 3 Expressive 1.5.0 `MotionScheme` 与 Jetpack Compose Animation 选型规范：

| 动效类别 | 涉及属性 | 指定 `MotionScheme` Spec | Compose API 选用 | 典型场景 |
|---|---|---|---|---|
| **Spatial（空间位移/尺寸/形变）**<br>*允许轻微过冲回弹（低阻尼弹簧）* | 位置、缩放、高度、圆角形变 | `fastSpatialSpec<T>()` | `animateDpAsState` / `Modifier.animateContentSize` | `FilterChip` 选中圆角切换（`8dp ↔ 16dp`）、`ButtonGroup` 按压形变、`ToggleButton` |
| **Spatial（局部覆盖）** | 弹层展开/收起、列表重排 | `defaultSpatialSpec<T>()` | `ModalBottomSheet` 内部驱动、`AnimatedVisibility` | `ModalBottomSheet` 展开/拖拽吸附、`HorizontalFloatingToolbar` 显隐 |
| **Spatial（全屏级转场）** | 页面入场/退场、预测性返回 | `slowSpatialSpec<T>()` | Navigation Compose + `PredictiveBackHandler` | 视频/RSS 列表 → 全屏 RSS 阅读器、频道页转场 |
| **Effects（颜色与透明度）**<br>*严格无回弹（临界阻尼 `dampingRatio = 1.0`）* | `Color`、`alpha` | `fastEffectsSpec<T>()` | `animateColorAsState` / `animateFloatAsState` | 按钮 hover/press 颜色层、未看点淡出、星标激活着色 |
| **Effects（大面积内容切换）** | 跨状态交叉淡入淡出 | `defaultEffectsSpec<T>()` / `slowEffectsSpec<T>()` | `AnimatedContent`（必须指定 `contentKey`）/ `Crossfade` | 四态切换（Loading → Content / Empty / Error）、语言切换 |

### 6.3 Reduce Motion 退化行为

依据 Material 3 Expressive 无障碍动效规范与 `ui/states.go` L32：
- 当系统开启“移除动画 / Reduce Motion”（`LocalMotionDurationScale` 或系统 `ANIMATOR_DURATION_SCALE == 0f`）时：
  1. **Spatial 位移、缩放、形变与 `LinearWavyProgressIndicator` 波浪振幅动画**：立即关闭或降级为**瞬时切换（instant snap）**，不执行弹簧回弹。
  2. **Effects 颜色与透明度**：允许保留极短的平滑过渡或直接 Crossfade，避免生硬闪烁（对齐 `ui/theme.go` L25–26：跳过位移与宽度动画，保留色彩平滑）。
  3. **Loading 骨架屏**：本身即为静态中性卡片（**无脉冲/扫光动画**），在 Reduce Motion 下保持完全静止（`ui/states.go` L32–33）。

---

## 7. 四态、空/错/离线布局与双语对照表

### 7.1 状态决策与布局契约 (`ui/states.go` & `ui/backfill.go`)

1. **状态优先级**（`ContentPaneState(in PaneInput)`）：
   - `!HasAPIKey || ChannelCount == 0` → `PaneEmpty`（`EmptySetup` / `EmptyImportChannels`）
   - `Refreshing && LibraryVideos == 0` → `PaneLoading`（顶部取消按钮 + `LinearWavyProgressIndicator` + 12 张静态骨架卡，无障碍标签为 `LoadingGridLabel`）
   - `VisibleVideos > 0` → `PaneContent`（**已缓存内容永远优先**，即使处于离线或后台刷新失败，也不遮挡列表，仅在顶部/状态栏提示）
   - `DestinationVideos > 0`（被搜索/筛选过滤为空）→ `PaneEmpty`（`EmptyFiltered`）
   - `LibraryVideos == 0 && !Online` → `PaneOffline`
   - `LibraryVideos == 0 && Failure != ""` → `PaneError`
   - 否则 → `PaneEmpty`（`EmptyFavorites` / `EmptyChannel` / `EmptyNoVideos`）
2. **居中状态容器几何**（`statePane`）：
   - 水平居中，最大内容宽度 **`320dp`**（防止句子在横屏或大字体下撑满全宽），外边距 `32dp`，元素垂直间距 `12dp`。
   - 结构顺序：`56×56dp` 图标容器（`20dp` 圆角，内部 `24–32dp` 图标，标记 `RoleNone` 装饰性）→ 主标题 → 说明句 → 可选错误原因盒（最多 3 行）→ 操作按钮区（Error 态使用 `FlowRow(8.dp)` 居中排布 `Open Settings` + `Retry`，确保 `font_scale = 1.3` 下自动折行不裁切）。
3. **频道历史回溯控制**（`ui/backfill.go`）：
   - 仅使用 `OutlinedButton`（`Load 50 earlier videos`），下方附 `11–12sp` 配额说明（`Reads 50 earlier uploads for 2 quota units`）。
   - 加载中保持占位并禁用（`Loading earlier videos…`）；全部加载完毕后在同一高度占位替换为静态文案（`All earlier videos loaded`），避免列表末尾跳动。

### 7.2 双语对照表（English 默认 / 简体中文）

| 类别 / Key | English (Default) | 简体中文 | 来源 |
|---|---|---|---|
| **底部导航** | `Videos` / `RSS` / `Read Later` / `WeRead` | `视频` / `RSS` / `稍后读` / `微信读书` | 第一阶段悬浮底栏与 `title_*` 词条 |
| **自定义底栏** | `Customize bottom bar` / `Shown` / `Hidden` / `At least one tab must stay visible.` / `Tap a tab to show or hide it. Long-press and drag to reorder.` | `自定义底栏` / `显示` / `隐藏` / `至少保留一个可见标签。` / `点按标签可显示或隐藏。长按并拖动可调整顺序。` | `BottomBarCustomizeScreen` |
| **稍后读** | `Read Later` / `All` / `Starred` / `Raindrop` / `RSS` / `Manual` / `Highlights` / `Add link` / `Import file` / `Search titles, sites, or URLs` / `Cached offline` | `稍后读` / `全部` / `星标` / `Raindrop` / `RSS` / `手动` / `划线` / `添加链接` / `导入文件` / `搜索标题、网站或链接` / `已缓存正文` | `ReadLaterScreen` |
| **正文刻度条与划线** | `Article outline` / `Progress and highlights` / `Highlights & Notes` / `Highlight` / `Add note` / `Edit note` / `Jump` / `Delete` / `Synced` | `文章大纲` / `进度与划线` / `划线与笔记` / `划线` / `记笔记` / `编辑笔记` / `跳转` / `删除` / `已同步` | `ReadingTickRails`、`WebHighlighter`、`HighlightsSheet` |
| **微信读书** | `Today` / `Review` / `Shelf` / `Stats` / `Sync` / `Log in with web cookie` | `今日` / `回顾` / `书架` / `统计` / `同步` / `网页版 Cookie 登录` | `WereadScreen`、`workspace_weread_ui.go` |
| **频道抽屉** | `Channels & Groups` / `All` / `All Unwatched` / `Favorites` / `Add` | `频道与分组` / `全部` / `全部未看` / `收藏夹` / `添加` | `design-spec.md` §1.1、`VideosScreen` |
| **搜索与筛选** | `Search` / `Clear search` / `Back` | `搜索` / `清除搜索` / `返回` | `VideosScreen`、`strings.xml` |
| **Smart Feeds** | `Today` / `All Unread` / `Starred` | `今日` / `全部未读` / `星标` | `prototype.html` |
| **Empty: Setup** | `Set up folio` / `Add a YouTube Data API key in Settings to start following channels.` / `Open Settings…` | `配置 folio` / `在设置中添加 YouTube Data API key 以开始订阅频道。` / `打开设置…` | `ui/states.go` L175–180 |
| **Empty: Add Channels (v1)** | `Add your channels` / `Add a YouTube channel by link or handle to get started.` / `Add channel…` | `添加你的频道` / `通过频道链接或 handle 添加 YouTube 频道以开始使用。` / `添加频道…` | `platform-mapping.md` L66（v1 延后 OPML） |
| **Empty: No Videos** | `No videos yet` / `Refresh to check your subscriptions for new videos.` / `Refresh now` | `暂无视频` / `刷新以检查订阅频道的新视频。` / `立即刷新` | `ui/states.go` L187–192 |
| **Empty: Favorites** | `No favorites yet` / `Choose Favorite on a video to keep it here.` / `Browse videos` | `暂无收藏` / `在视频上点击收藏即可保留在这里。` / `浏览视频` | `ui/states.go` L193–198 |
| **Empty: Filtered** | `No videos match your filters` / `Clear the search and filters to see every video here.` / `Clear filters` | `没有符合筛选条件的视频` / `清除搜索与筛选条件以查看全部视频。` / `清除筛选` | `ui/states.go` L199–204 |
| **Empty: Channel** | `No recent videos from this channel` / `This channel has not uploaded lately. Load its history to see earlier videos.` / `Load history videos` | `该频道近期无更新` / `这个频道最近没有上传。可以载入它的历史视频，查看更早的内容。` / `立即抓取历史视频` | `ui/backfill.go` L65–83 |
| **Loading** | `Loading videos` (a11y) / `Cancel` | `正在加载视频` (a11y) / `取消` | `ui/states.go` L238–242 |
| **Offline** | `You are offline` / `Videos you loaded before stay available. Reconnect to refresh.` / `Retry` (disabled) | `当前处于离线状态` / `已加载的视频仍可离线观看，恢复网络连接后可刷新。` / `重试` (禁用) | `ui/states.go` L244–252 |
| **Error: Refresh** | `Could not refresh subscriptions` / `Check your connection, then try again.` / `Retry` | `无法刷新订阅` / `请检查网络连接后重试。` / `重试` | `ui/states.go` L275–287 |
| **Error: Rejected Key** | `The YouTube API rejected the key. Check it in Settings, then try again.` | `YouTube API 拒绝了当前密钥。请在设置中检查后重试。` | `ui/states.go` L279 |
| **Error: Quota** | `YouTube API quota reached. Try again after the pause ends.` | `YouTube API 配额已用尽，暂停结束后再试。` | `ui/states.go` L281 |
| **Backfill** | `Load %d earlier videos` / `Reads %d earlier uploads for 2 quota units` / `Loading earlier videos…` / `All earlier videos loaded` | `载入更早视频 (%d 条)` / `载入 %d 条更早的视频，消耗 2 个配额单位` / `正在抓取历史视频…` / `已载入全部历史视频` | `ui/backfill.go` L61–87 |
| **添加对话框** | `Add YouTube Channel` / `Channel URL or @handle` / `Channel not found. Check the @handle or URL.`<br>`Add RSS Feed` / `Unavailable while offline. Reconnect to validate feed.` | `添加 YouTube 频道` / `频道链接或 @handle` / `未找到该频道，请检查 @handle 或链接。`<br>`添加 RSS 订阅源` / `离线状态下不可用，联网后才能校验订阅源。` | `prototype.html` |
| **设置页** | `Refresh Interval` / `Theme` / `Language` / `Sync Directory` / `Change` / `Valid` | `刷新间隔` / `主题` / `界面语言` / `同步目录` / `更改` / `有效` | `prototype.html` |

---

## 8. 每屏的 Inset 与触控要求 (Insets, Touch Targets & Predictive Back)

### 8.1 全局 Edge-to-Edge 基线（依据 Android Edge-to-Edge 官方指南）

1. **Activity 初始化**：`onCreate` 中必须在 `setContent` 之前调用 `enableEdgeToEdge()`。
2. **Manifest 键盘模式**：所有包含输入（搜索、添加订阅）的 Activity 必须设置 `android:windowSoftInputMode="adjustResize"`，禁止使用已弃用的 `SOFT_INPUT_ADJUST_RESIZE`。
3. **系统栏图标与对比度**：
   - 浅色模式设置 `isAppearanceLightStatusBars = true`、`isAppearanceLightNavigationBars = true`；深色模式设为 `false`（`ComponentActivity.enableEdgeToEdge()` 默认自动处理，若用 `WindowCompat` 需在主题 `SideEffect` 中显式同步）。
   - 使用悬浮底栏的页面必须设置 `window.isNavigationBarContrastEnforced = false`（API 29+），防止系统在三键/手势导航栏下方强加半透明遮罩破坏底栏观感。
4. **触控下限**：所有按钮、图标按钮（含顶部栏与悬浮 6 图标胶囊 `HorizontalFloatingToolbar`）、Chip、设置行、BottomSheet 行，触控热区必须 **`≥ 48×48dp`**，相邻热区间距 **`≥ 8dp`**（视觉图标可为 `20–24dp`，通过 `minimumInteractiveComponentSize()` 或容器尺寸补足）。

### 8.2 分屏 Inset 与手势契约

| 屏幕 | 顶部 `statusBars` / `displayCutout` | 底部 `navigationBars` | 键盘 `IME` | 预测性返回 / 边缘手势 |
|---|---|---|---|---|
| **1A / 3 / 4（主 Tab 页）** | `TopAppBar` 自动消费顶部 inset；滚动列表不加顶 padding | 悬浮底栏在 `Scaffold` `bottomBar` 槽内自行消费 `navigationBars` inset，页面通过 `innerPadding` 避让 | 搜索展开时容器使用 `Modifier.fitInside(WindowInsetsRulers.Ime.current)`（优先于 `imePadding()`，避免 jank） | 顶级 Tab 间切换直接响应；设置/自定义页返回回到上一主页面；返回按系统默认退出/回主 Tab |
| **1B. ModalBottomSheet** | 半屏/全展开时 `ModalBottomSheet` 自动避让 `statusBars` | `ModalBottomSheet` 默认管理 `navigationBars` 底部安全区，内容末尾额外加 `16dp` | 若内含搜索，使用 `WindowInsetsRulers.Ime` | 支持向下拖拽关闭 + 系统预测性返回预览收起 |
| **2. Channel Page** | `TopAppBar` 处理顶部 inset | `LazyColumn` `contentPadding` 消费底部 `navigationBars` inset | 无输入框 | **启用系统预测性返回**：边缘左/右滑预览缩放并退回 Videos 时间线 |
| **4. RSS 全屏阅读器** | 悬浮 `HorizontalFloatingToolbar` 使用 `windowInsetsPadding(WindowInsets.statusBars.union(WindowInsets.displayCutout))` | 阅读正文 `LazyColumn` / `verticalScroll` `contentPadding` 包含 `navigationBars.asPaddingValues()` | 无输入框 | **启用系统预测性返回**。**硬性安全区**：右侧 `SectionRail` 仅作非交互视觉进度/章节指示，禁止拦截边缘水平滑动手势，且需留足内边距避免与系统右侧返回热区冲突 |
| **5. 添加订阅弹窗** | 若全屏 Dialog 需设 `decorFitsSystemWindows = false`（标准 `AlertDialog` 由系统居中） | 同上 | 弹窗内容容器必须挂载 `Modifier.fitInside(WindowInsetsRulers.Ime.current)` 或 `imePadding()`，确保输入出错提示不被软键盘遮挡 | 返回手势关闭弹窗并归还焦点 |

---

## 9. 实现陷阱与禁止清单 (Implementation Guardrails & Anti-Patterns)

1. **禁止使用已弃用/不推荐的 M3 组件**：
   - 严禁生成 Material 3 Expressive 1.5.0 中已弃用或重命名的基线组件：`NavigationBar`、`NavigationDrawer`、`NavigationRail`（基线）、`SegmentedButton`、`Single/MultiChoiceSegmentedButtonRow`、`BottomAppBar`、`MediumTopAppBar`、`LargeTopAppBar`、`SmallFloatingActionButton`（40dp）、`TopSearchBar`、`SplitButton(...)`、`LocalMotionScheme`、`WavyProgressIndicator`。
2. **禁止自创颜色与硬编码色值**：
   - Composable 内严禁出现 `Color(0xFF...)` 字面量；所有颜色必须通过 `MaterialTheme.colorScheme.*` 或 `LocalExtendedColors.current.*` 读取。
3. **禁止错误传递 Insets 导致双重 Padding 或裁切**：
   - 严禁对 `LazyColumn` 的父容器使用 `Modifier.padding(innerPadding)`（会裁切滚动内容，无法滑入系统栏背后，遵循 Android Edge-to-Edge 列表规范）；必须将 `innerPadding` 传给 `LazyColumn(contentPadding = innerPadding)` 并配合 `consumeWindowInsets(innerPadding)`。
   - 严禁在使用 `contentWindowInsets = WindowInsets.safeDrawing` 的 `Scaffold` 内再叠加 `Modifier.imePadding()`（会导致 IME 双倍留白）。
4. **禁止硬编码 LTR 方向**：
   - 严禁使用 `padding(left = ..., right = ...)`，必须使用 `start` / `end`；方向性图标必须使用 `Icons.AutoMirrored.*`（遵循 Android RTL 布局规范）。
5. **列表与状态切换必须稳定 Key**：
   - `LazyColumn` / `LazyRow` 必须为每项提供稳定且唯一的 `key`（如 `video.id`、`entry.id`、`channel.id`）。
   - `AnimatedContent` 在切换不同条目或状态时，不得将不同条目折叠为同一个 `contentKey`，渲染 lambda 必须读取入参 `targetState` 而非外部变量（遵循 Jetpack Compose `AnimatedContent` 状态规范）。
6. **进度条 Lambda 陷阱**：
   - Material 3 1.3+ / 1.5.0 中确定进度必须写 `LinearWavyProgressIndicator(progress = { value })`，写 `progress = value` 会编译失败。
7. **性能与状态所有权陷阱**：
   - 严禁在 Composition 阶段直接读取帧率级变化的滚动/动画 `State`；动画颜色/偏移必须下沉至 `drawBehind` / `graphicsLayer`（遵循 Jetpack Compose 性能与动画阶段分离规范）。
   - 严禁将 `LazyListState`、`SheetState` 等 Compose 运行时对象放进 ViewModel / 业务 StateHolder；每个页面必须拆分出无依赖、可 `@Preview` 的纯渲染 Composable（遵循 Jetpack Compose 状态提升规范）。
8. **禁止用 Unicode 符号或 Emoji 充当图标系统**：
   - 不得用 `⚙`、`←`、`★` 等字符代替图标，必须使用统一描边与字重的 Material Symbols 矢量图标。

---

## 10. 保真度声明与验收方式

### 10.1 保真度声明

Android 客户端 UI 实现必须严格遵守本契约第 1 节「三层契约」：**绑定层**条款为强制交付标准，任何偏离均视为契约违背；**参考层**按 M3E 1.5.0 Token 体系落地；**不要求层**允许使用真实数据与原生资源替换。

### 10.2 验收方式（Verification Protocol）

实现完成后，必须在 **`390×844dp`**（Compact Phone 基准尺寸，真机或模拟器）下执行以下视觉与交互核验：

1. **四维矩阵逐屏截图**：使用 `adb exec-out screencap -p` 采集全部 7 屏（1A, 1B, 2, 3, 4, 5, 6）及四态（7A–7D），覆盖以下 4 组完整组合（切换深色命令：`adb shell cmd uimode night yes/no`）：
   - `Light × English`
   - `Light × 简体中文`
   - `Dark × English`
   - `Dark × 简体中文`
2. **大字体与无障碍压测**：执行 `adb shell settings put system font_scale 1.3` 后复检关键列表、设置行、底部导航标签与对话框，确认无截断、无重叠（验收后恢复原 `font_scale`）。
3. **原型逐屏对照与差异说明**：将上述截图与 `docs/android/design/prototype.html` 逐屏并排比对；**每一处视觉或布局差异必须逐条书面解释**（说明属于参考层微调还是实现偏差，实现偏差须在验收前修复）。

---

## Open questions

1. **视频点击后的播放/详情体验（Videos 跳转目标）**：`prototype.html` 完整定义了 Videos 列表、频道页与 RSS 阅读器，但尚未定义在 Android 上点击某张 16:9 视频卡片后的目标页（是跳转外部 YouTube App / 系统浏览器，还是应用内全屏视频详情页 + 简介/标记已看/收藏 + 内嵌播放器）。需在编写 Android 视频详情页前定稿。
2. **Android 12+ Dynamic Color（壁纸取色）策略**：本契约 v1 绑定 `ui/theme.go` 固定色板以保持双端品牌一致，未启用 `dynamicLightColorScheme` / `dynamicDarkColorScheme`；后续是否要在设置页提供「跟随壁纸配色 / Material You」开关（默认关闭）？
3. **同步目录在 Android 上的存储语义**：设置页第 5 项为 `Sync Directory`（原型示意 `/Documents/YouTubeReader`），在 Android Scoped Storage 下需明确是通过 SAF 选择授权目录（`OpenDocumentTree`）还是仅展示应用私有/云同步状态。

---

## 11. `impeccable` 复审记录

按 `impeccable` Critique Rubric 与 Craft Floor 逐条核验本轮规范与 `prototype.html`：

- **Cognitive Load Checklist**：`0` 项失败（单屏单一焦点、分组 `≤ 4`、明确主次层级、`ModalBottomSheet` 渐进披露）。
- **Nielsen 10 Heuristics**：系统状态可见性 `4/4`、贴合现实语言 `4/4`、用户控制与自由 `4/4`、一致性与标准 `4/4`、防错 `4/4`、识别而非回忆 `4/4`、使用效率 `3/4`（键盘快捷键留待平板/v2）、极简美学 `4/4`、错误恢复 `4/4`、帮助与提示 `3/4`。
- **Craft Floor 修复项**：
  1. 修复底栏未选中态浅色对比度不足（`#7a7a7a` `3.79:1` → `Muted #666970` `4.86:1`）。
  2. 修复已读 RSS 行透明降对比（移除 `opacity: 0.78`，改为字重 `400` + `Muted` `5.50:1`）。
  3. 修复原型第 2–5 节最终手机界面中绿色 RSS monogram 白字对比度（`#2bb24c` `2.77:1` → `#1d7a34` `5.40:1`）。
  4. 移除 RSS 未星标行低对比 `☆`（`1.42:1`），并将原型第 2–5 节的最终手机界面中全部 UI 符号（`★`/`✓`/`▾`/`⚙`）替换为统一描边 SVG / Material Symbols；Q1–Q4 决策看板仅作选项示意，不在此约束内。
  5. 补齐原型第 2–5 节最终手机界面中所有按钮、`FilterChip`、阅读器 `S/M/L` `ButtonGroup` 触控热区至 `≥ 48×48dp`，移除搜索栏内嵌套小芯片，将 `SectionRail` 定为非交互指示器。
- **保留不修项与理由**：
  - 原型看板外框保留章节编号（`1.`–`5.`）：属于设计规范看板的工程索引（非 App 内部 UI），保留以维持规范与原型一一对应；App 手机界面内部零 kicker/编号。
