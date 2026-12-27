# folio 双端 1:1 设计稿逐项差距审计报告

- **审计日期**：2026-12-27
- **对照基线（设计稿）**：`/Users/simon/Downloads/folio-clean-prototypes-handoff.zip`
  - `folio-macos-clean.html`（5,663 行，约 358 KiB，对应 v12 清理版）
  - `folio-android-clean.html`（6,899 行，约 424 KiB，对应 v24 清理版）
  - `交接文档.md` + `assets/`（29 个共享本地资源：1 应用图标、3 字体、19 书籍封面、6 缩略图）
- **对照基线（代码）**：`main` @ `ca7e2f5`（`v0.1.0-beta.1`）
- **审计范围**：本阶段只输出审计文档，不修改应用源码、资源、依赖，不运行真实应用或真机。

---

## 0. 核心结论（先说结果）

此前 `YOR-166` 至 `YOR-191` 的实施策略是**“在旧界面基础上逐点打补丁、补功能、调 token”**，而不是**“把干净 HTML 原型当作最终交付成品做 1:1 像素级重建”**。因此虽然大部分功能和数据结构已经接通，但视觉骨架、色彩派生数学模型、微交互动效、阴影/层次质感与细节完成度仍明显停留在旧版形态，与设计稿存在系统性差距。

要达到你要求的 **1:1 还原**，需要从“局部修补”切换为“按原型分模块重建 UI 层并保留既有后端/数据层”。

---

## 1. YOR-166 至 YOR-191 实际进展与现状盘点

基于任务记录 `v_tasks_v1` 与 `git log` 核查，相关 26 个任务（不含 3 个项目设置变更 `YOR-17/18/19`）的真实状态如下：

| 任务号 | 标题 | 状态 | 实际完成性质 | 说明 |
| --- | --- | --- | --- | --- |
| YOR-166 | macOS 基础色板、阅读主题与本地偏好模型 | done (merged) | **基座补齐（近似）** | 新增 `ui/palettes.go`、`ui/reading_themes.go`、`core.Settings` 本地字段与 6 条贝塞尔曲线；但仍用 HSL 派生与 sRGB 静态色表，未做原型级视觉重构 |
| YOR-167 | Android 主题 token、手势偏好与微交互基座 | done (merged) | **基座补齐（近似）** | 补齐 `Motion.kt`（160ms/190ms 非对称退场、`lockDuringTransition`、`pressFeedback`）与 `ExtendedColors` 品牌色；但 `ColorSchemeGenerator.kt` 仍非纯 OKLch 实时派生 |
| YOR-168 | macOS 批量已读、AI 流式输出与删除撤销后端 | done (merged) | **后端能力（达标）** | 批量已读、SSE 流式回调、软删除撤销窗口均已落库 |
| YOR-169 | Android AI 流式、摘要字段与微信读书统计聚合 | done (merged) | **后端能力（达标）** | 数据层与流式接口已到位 |
| YOR-170 | macOS 统一主壳、⌘K 命令面板与设置 7 面板 | done (merged) | **旧界面局部改造** | 在既有 `toolbar.go`/`rail.go`/`sidebar.go` 上补齐 7 面板与 ⌘K；窗口外框、顶栏、导航轨选中态、弹窗阴影与原型的精致感仍有差距 |
| YOR-171 | Android 悬浮底栏手势、离线横幅与二级设置页 | done (merged) | **旧界面局部改造** | 补齐底栏与离线横幅组件，但未按原型重做完整视觉比例与阴影层次 |
| YOR-172 | macOS 视频网格卡片增强与微信读书脉冲热力图 | done (merged) | **旧界面局部改造** | 增加卡片细节与热力图，但卡片入场动画、悬停抬升与热力图交互未 1:1 对齐 |
| YOR-173 | macOS RSS 与稍后读阅读器、Aa 面板及流式 AI | done (merged) | **功能接通（局部改造）** | 接通 Aa 排版弹窗、流式 AI 总结卡与稍后读润色；但排版细节、AI 流式吐字动画、高亮细节与原型有差距 |
| YOR-174 | Android 视频 Pager/管理面板与稍后读滑删撤销 | done (merged) | **功能接通（局部改造）** | 功能在，但转场动画与抽屉视觉比例非 1:1 |
| YOR-175 | Android RSS 阅读器重构与微信读书书架/统计页 | done (merged) | **功能接通（局部改造）** | 书架网格、统计与阅读器已具备，但卡片排版、柱状/散点切换动画、封面翻页感未 1:1 对齐 |
| YOR-176 | 同步 folio 双端设计规范文档 | done (superseded) | **被取代** | 由 YOR-185 接手完成 |
| YOR-177~179 | 3 个 Code Review 任务 | done (finished) | **审查流程** | 对 YOR-166/168/169 的审查完成 |
| YOR-180~181 | 准备并发布 `v0.1.0-beta.1` | done (merged/released) | **发布工程** | 与 UI 1:1 无关 |
| YOR-182 | 修复顶栏全部标为已读按钮只弹提示不写入 | done (merged) | **缺陷修复** | 接线到真实批量已读 |
| YOR-183 | Android 阅读双轨无障碍标签左右颠倒 | done (merged) | **缺陷修复** | 修正 TalkBack 标签 |
| YOR-184 | Android 内联离线横幅与静态骨架未接入工作区 | done (merged) | **缺陷修复** | 将已有组件接到工作区 |
| YOR-185 | 接手完成设计文档同步 (PR #170) | done (merged) | **文档同步** | 更新 `docs/` 规范描述 |
| YOR-186 | 补齐 macOS 外观/关于设置面板、tooltip 预热与悬停退订 | done (merged) | **补丁修复** | 补全漏掉的设置页与细节 |
| YOR-187 | 接线 Android 底栏手势开关与双击/长按动作 | done (merged) | **补丁修复** | 接线已有偏好开关 |
| YOR-188 | 将外观偏好与减少动效接入 macOS 主窗口 | done (merged) | **补丁修复** | 接线本地偏好到主窗口 |
| YOR-189 | 本地化 Android 视频频道与分组抽屉硬编码中文 | done (merged) | **补丁修复** | 修复 i18n |
| YOR-190 | 修复侧栏状态卡英文单复数显示 | done (merged) | **补丁修复** | 文案修复 |
| YOR-191 | 修复主窗口 `ui.Themed` 导致 tooltip 测试失败 | done (merged) | **补丁修复** | 测试与作用域修复 |

**总结**：后端与数据层（YOR-168、169、182、187、188）已基本可用；UI 层（YOR-166、167、170~175、184、186）**全部属于“在旧代码上增量改造”**，没有一个工作区是按干净 HTML 原型 1:1 从视觉层完整重做的。

---

## 2. 设计稿 vs 当前实现逐项差距

### 2.1 macOS 端（`folio-macos-clean.html` vs Go/MyGo 代码）

| 维度 | 设计稿标准（`folio-macos-clean.html`） | 当前实现与证据位置 | 差距说明 |
| --- | --- | --- | --- |
| **窗口骨架与材质** | 统一 `40 pt` 顶栏、`48 pt` 竖排导航轨、`260 pt` 可拖宽边栏；外框描边 `0.5px`/`1px` + 内高光 `rgba(255,255,255,0.72)` + 双层大阴影 | `toolbar.go:22` (`toolbarHeight = 40`)、`rail.go:48` (`railWidth = 48`) | 尺寸骨架一致，但缺乏窗口内高光与原型的层次感；顶栏为纯 `t.Sidebar` 平铺色块 |
| **色彩系统与派生** | 99 个 CSS 变量：`--bg: #f7f7f5`、`--sidebar: #f1f1ee`、`--surface: #ffffff`、`--primary: #4F7A8A`、`--primary-container: #e3edf1`；支持 8 色板 × 4 风格动态推导 | `ui/theme.go`、`ui/palettes.go`（HSL 转换 `hslToColor`） | 静态基础色已对齐，但 HSL 推导与原型感知亮度/表面微染有细微偏差；且未接系统动态语义色（见第 3 节） |
| **导航轨（Rail）** | 选中项仅品牌色着色图标（视频 `#ff0033`、RSS `#2bb24c`、稍后读 `#f46b26`、微信读书 `#35a8ff`）；悬停/按下为精细 `1px` 轮廓 | `rail.go:166-168`（绘制 `t.Surface` 底板 + 左侧 `2.5px` 竖条指示器）、`rail.go:221-223` | **明显差异**：原型是干净的图标着色与细轮廓；当前代码额外画了 `t.Surface` 背景块和左侧竖条 |
| **阴影与海拔（Elevation）** | `--l1-shadow: 0 0 0 0.5px rgba(0,0,0,0.12), 0 14px 34px -10px rgba(24,26,28,0.24)`；`--l2-shadow` 双层阴影 | `rail.go:275` (`Shadow(0, 2, 8, 0, ...)`)、`rail.go:471` (`ElevationBlur`) | **明显差异**：当前 MyGo 仅支持单层投影，无法直接表达 `0.5px` 环边 + 负 spread 双层弥散阴影 |
| **字体与排版** | `Geist`（Regular/Medium/SemiBold）本地 woff2，中文回退系统字体；表格等宽数字 | `ui/fonts.go`、`ui/typography.go` | 已内置 Geist 字体，但字距、行高、中文回退混排的光学对齐需逐屏核对 |
| **动效体系** | 20 个 `@keyframes`：`aiPanelIn`、`barGrowX/Y`、`caretBlink`、`checkStrokeDraw`、`dotPulse`、`errShake`、`favPop`、`hmPop`、`macBtnSpin`、`macCardIn`、`macProgress`、`numRollUp/Down`、`ringConfirm`、`sbChildIn`、`tokFade`、`wsEnter/wsFade` | `ui/theme.go:28-72`（仅定义了 `Fade`、`Layout` 与 6 条 `CubicBezier` 曲线） | **严重差距**：大量精细状态动效（数字滚动、勾画路径绘制、收藏弹跳、错误抖动、热力图弹出、流式 token 淡入）未在视图层完整实现 |
| **四大工作区与六态** | 视频/RSS/稍后读/微信读书 × `content`/`loading`/`empty`/`quiet`/`error`/`offline` | `workspace.go`、`workspace_rss.go`、`workspace_weread_ui.go`、`read_later_ui.go`、`ui/states.go` | 结构与六态文案已具备，但卡片密度、留白比例、悬停退订过渡与空态视觉层次仍是旧版样式 |
| **双语与交互** | 中英即时切换、菜单栏同步弹层、⌘K 命令面板、边栏拖宽、稍后读沉浸模式（Esc 退出） | `settings.go`、`toolbar.go`、`rail.go` | 功能主路径已通，部分边缘文案与长列表滚动细节仍需逐屏复查 |

### 2.2 Android 端（`folio-android-clean.html` vs Kotlin/Compose 代码）

| 维度 | 设计稿标准（`folio-android-clean.html`） | 当前实现与证据位置 | 差距说明 |
| --- | --- | --- | --- |
| **色彩系统（OKLch）** | 66 个 CSS 变量，全面使用 `oklch()` 感知均匀色彩空间派生 `--surface-lowest` 至 `--surface-highest`、`--primary-container`、`--outline-variant` | `ui/ColorSchemeGenerator.kt`、`ui/Theme.kt`（RGB/HSL/M3 方案，含 AMOLED 纯黑开关） | **明显差异**：当前未按纯 OKLch 参数数学公式推导，部分深浅模式层级对比度与原型色感不同 |
| **排版与字体** | `Geist` woff2 + 系统中文；支持 `1.3×` 字号开关 | `ui/ReadingFontFamily.kt`、内置 `assets/fonts/` | 字体已内置，但各工作区字号阶梯、行高与字重需逐屏按原型 `390×844` 核对 |
| **悬浮底栏胶囊** | 精细胶囊比例、阴影、双击打开管理、长按弹出批量已读确认、长按拖动排序、选中图标跟随主题色开关 | `ui/FloatingBottomBar.kt`、`ui/BottomBarConfig.kt` | 手势逻辑在 YOR-187 已接通，但胶囊内外边距、图标弹性弹跳（`dockIconBounce`）与背景层次需 1:1 对齐 |
| **动效体系** | 25 个 `@keyframes`：`aiDotPulse`、`aiThinkDot`、`barGrowX/Y`、`cardAlpha`、`cardShift`、`coverTurn`、`ddFadeIn/ScaleIn`、`detailFade`、`dockIconBounce`、`errShake`、`iconPop`、`m3LinearIndeterminate`、`numRollUp/Down`、`quoteSwap`、`ringConfirm`、`streamAlpha/LineY/Spatial`、`tokFadeIn` | `ui/Motion.kt`（定义了 `FolioAcceleratedExitEasing`、`160ms/190ms`、`lockDuringTransition`、`pressFeedback`、`holdToConfirm` 等） | **明显差距**：基础曲线和锁点击已到位，但工作区内部专属动效（如旧句重逢封面翻页 `coverTurn`、引号切换 `quoteSwap`、流式行位移动画 `streamLineY`、数字滚动 `numRollUp/Down`）尚未逐一落地 |
| **四大工作区与六态** | 视频 Pager+筛选+管理、RSS 三态刻度轨+阅读器+AI 内联胶囊、稍后读左滑删除+摘要、微信读书书架四列网格+柱状/散点切换 | `ui/videos/`、`ui/rss/`、`ui/readlater/`、`ui/weread/` | 核心功能与离线/骨架组件（YOR-184）已接入，但组件比例、封面圆角/阴影、卡片内间距与原型仍有肉眼可见差距 |

---

## 3. 当前做不到的细节或样式（平台/框架/API/数据约束）

以下项目**不是偷懒**，而是受当前框架、平台 API 或本地数据条件限制，无法原样 1:1 复刻；每项都给出了原因与可行替代方案：

| # | 端 | 原型细节/样式 | 做不到的原因 | 可行替代方案 |
| --- | --- | --- | --- | --- |
| 1 | macOS | 系统动态语义色（`labelColor`、`separatorColor`、`windowBackgroundColor`、`keyboardFocusIndicatorColor`、`NSColor` 动态对象） | **MyGo v0.10.0 限制**（已在 `ui/theme.go:9-21` 明确记录）：无公开动态语义色 API，`ui.Color` 仅为静态 sRGB 字节 | 维持按原型精确校准的静态 sRGB hex 色表，并在主题切换时统一重算；如必须接系统语义色，需单独开发原生 Objective-C/AppKit 桥接模块或等待框架升级 |
| 2 | macOS | CSS `box-shadow` 双层阴影 + `0.5px` spread 环边 + 负 spread（`--l1-shadow`、`--l2-shadow`） | **MyGo 渲染 API 限制**：当前元素 `.Shadow(x, y, blur, spread, color)` 仅支持单层投影 | 用“外层 1pt/0.5pt 极淡描边 (`Stroke`) + 单层柔光弥散 `Shadow`”组合近似模拟 L1/L2 悬浮面板质感 |
| 3 | macOS | 菜单栏与标题栏实时毛玻璃（`backdrop-filter: blur()` / `NSVisualEffectView`） | **MyGo v0.10.0 限制**：无原生毛玻璃材质容器导出 | 使用与原型一致的半透明纯色底叠加细底边线，或通过原生模块补 `NSVisualEffectView` |
| 4 | macOS | 复杂 CSS `@keyframes`（如 SVG `stroke-dashoffset` 勾画动画、数字滚动 `numRollUp/Down`、流式逐 token 淡入） | **MyGo 布局/动画模型限制**：框架内置 `ElementTransition` 主要覆盖颜色与宽度变化，缺少声明式关键帧与矢量路径描边动画引擎 | 简单状态改用 `ui.CubicBezier` + 定时重绘帧插值；过于复杂的纯装饰动画优先保留关键视觉反馈（如缩放/淡入），在文档中标明差异 |
| 5 | Android | 纯 CSS `oklch()` 原生渲染 | **Android Compose 限制**：`androidx.compose.ui.graphics.Color` 无原生 CSS `oklch()` 构造器 | 在 `ColorSchemeGenerator.kt` 中手写完整的 OKLch → OKLab → Linear sRGB → sRGB 转换函数（含 gamut clamp），即可做到数学级 1:1 色彩一致 |
| 6 | 双端 | 原型内的演示图片、封面与实时流式 AI/配对数据 | **数据约束**：原型 `assets/` 的 19 张书籍封面和 6 张缩略图仅为演示素材；实际应用读取本地库、网络订阅源、真实 AI API 与真实微信读书 Cookie | UI 布局与占位比例严格按原型 1:1 实现，数据层继续使用真实本地库与空态/骨架屏；不得把演示数据提交进生产代码 |
| 7 | macOS/Android | 原型中 HTML/CSS `subpixel` 0.5px 边框与 Web 字体光栅化差异 | **平台渲染引擎差异**：Chromium Skia 文本/边框抗锯齿与 CoreText / Android HWUI 渲染略有不同 | 在各自平台按逻辑像素（macOS pt / Android dp）1:1 对齐，边框使用平台最小清晰线宽（1x/2x/3x `Hairline`） |

---

## 4. 按 1:1 重做双端的任务拆分、依赖、并行与验收标准

为避免再走“旧代码打补丁”的老路，建议按 **“视觉层按原型重建、数据/后端层零回归复用”** 的原则拆分：

### 阶段 1：基座对齐（可双端并行）
1. **macOS 视觉基座重建（P1）**：对照 `folio-macos-clean.html` 逐个核对并锁定 `ui/theme.go`、`ui/palettes.go`、`ui/reading_themes.go`、`ui/typography.go` 的全部 token、L1/L2 近似阴影封装与 8 态控件组件（`ControlFace`）。
2. **Android OKLch 色彩与动效基座重建（P1）**：在 `ColorSchemeGenerator.kt` 补齐标准 OKLch → sRGB 转换，对齐 66 个 CSS 变量；在 `Motion.kt` 补齐原型定义的全部过渡曲线与关键状态动画原语。

### 阶段 2：外壳与导航重建（依赖阶段 1，可双端并行）
3. **macOS 主壳重建（P2）**：对照原型重做 `toolbar.go`、`rail.go`（去掉多余底板/左侧竖条，还原纯品牌色图标与细轮廓）、`sidebar.go`、⌘K 命令面板与 7 面板设置页。
4. **Android 悬浮底栏与壳层重建（P2）**：对照原型重做 `FloatingBottomBar.kt`、`AppRoot.kt`、离线横幅与二级设置页视觉比例。

### 阶段 3：四大工作区逐屏 1:1 重建（依赖阶段 2，按端并行）
5. **macOS 视频与微信读书工作区**（`workspace.go`、`workspace_weread_ui.go`）
6. **macOS RSS 与稍后读工作区**（`workspace_rss.go`、`read_later_ui.go`）
7. **Android 视频与稍后读工作区**（`ui/videos/`、`ui/readlater/`）
8. **Android RSS 与微信读书工作区**（`ui/rss/`、`ui/weread/`）

### 阶段 4：像素级验收与回归（依赖阶段 3）
- **macOS 验收**：每完成一个阶段，启动应用并使用本地已有数据截取各工作区窗口图（浅/深 × 中/英 × 六态），与 `folio-macos-clean.html` 浏览器截图并排对比；`make test` 全绿。
- **Android 验收**：`390×844` 逐屏截图对照 `folio-android-clean.html`（浅/深 × 中/英四组全覆盖），`./gradlew lint testDebugUnitTest assembleDebug` 全绿。
- **红线**：不允许仅凭“单测通过”或“功能能点”宣称 1:1 完成；未附并排对比图的页面不标记通过。

---

## 5. 待船长审阅确认的事项

1. 对于第 3 节中 macOS **MyGo v0.10.0 框架限制**（无原生毛玻璃、无双层 spread 阴影、无系统动态语义色），请确认是否接受使用“静态色表 + 描边加单层柔光阴影”的近似方案，还是愿意投入额外工作编写原生 Objective-C 桥接。
2. 审阅通过本报告后，我们将从 **阶段 1（基座对齐）** 开始按上述拆分逐批推进，不再走局部补丁模式。
