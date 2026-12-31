# UI 设计稿一致性回归测试与门禁

这份运行手册把前两轮 1:1 还原中漏检的问题固化成自动化门禁。每轮 UI 还原或修复都必须按这里的流程取证；证据不通过 `Scripts/validate-parity-evidence.py` 就不算完成，也不得上合并卡。

设计稿原件是唯一真相源，本目录不改动 `docs/design/folio-clean-prototypes/` 下的原型与素材。

## 前两轮漏检根因与门禁对应

| 漏检问题 / 根因 | 现在的自动化保护 |
| --- | --- |
| 只抽查主界面、靠目测判读整体布局，漏掉小控件 | `docs/design/parity/prototype-checklist.json` 锁定两个平台 162 条视口/状态/弹层/主题/动效（macOS 76、Android 86、动效 21 含 9 条 Android 手势动效、Android 例外 1）；`TestPrototypeChecklistCoversHighFrequencyRegressions` 校验分类计数与必查条目，`TestPrototypeChecklistSelectorsExistInPrototypeHTML` 校验每条选择器钩子在原型 DOM 中仍存在 |
| RSS / 稍后读正文左侧的 9 档进度与划线刻度轨两轮漏检，0.28 透明度的 2 px 左轨不在目测清单里 | Go `TestReaderProgressTickRailMatchesPrototypeGeometry` 直接扫描绘制像素，钉死 9 个刻度、108 pt 轨道、56% 垂直位置、8 px / 13 px 刻度宽度、无整高竖线；`TestRSSReaderDrawsLeftProgressTickRail` 与 `TestReadLaterReaderDrawsLeftProgressTickRailAndHeaderLayout` 验证两个阅读器都画了 `left = body.X + 10` 的 24 pt 左轨；Android `ReadingTickRailRegressionTest` 钉死 `DEFAULT_TICK_COUNT = 9`、刻度映射与 0.08 高亮容差 |
| 阅读器顶栏自动隐藏 / 上滑恢复与顶栏布局回归 | Go `TestReadLaterHeaderAutoHideAndPeekRules` 覆盖 12 个隐藏/显示/顶部重置/悬停窥视边界，`TestReadLaterReaderHeaderHidesOnScrollAndReturnsOnUp` 在真实滚动状态里验证隐藏、顶部窥视恢复、上滑恢复；`TestReadLaterReaderDrawsLeftProgressTickRailAndHeaderLayout` 校验 42 pt 顶栏、左侧操作组、居中 host · 阅读时长、右侧最大化/还原切换；Android `TopBarScrollBoundaryTest` 覆盖 18/28/14/8 dp 阈值、方向翻转清零、搜索展开、嵌套滚动连接与 `reset` |
| 空态、静默态、加载态、错误态与离线态没有逐状态覆盖 | 清单的 macOS / Android「六态覆盖」分组共 20 条固定条目（loading / 四种 empty / quiet / error / offline），选择器必须在原型里命中；`TestPrototypeHighFrequencyTrapsArePinnedInPrototypes` 钉住 `.state-banner.offline`、`.inline-banner`、`.quiet-card`、`.skel`、`setViewState`、`state-pane` 等原型钩子 |
| Toast、菜单栏弹层、popover、底部 sheet、确认弹层容易漏截图 | 清单固定 `mac-toast`、`and-toast`、菜单栏 / `mb-popover`、`mac-popover-aa`、原生菜单、`mac-modal-cmd`、Android 9 个 sheet 与 3 个下拉菜单条目；原型钩子 `mac-toast-stack`、`snackbar`、`openSheet`、`showToast` 被反向钉住 |
| 主题色板、阅读主题、语言、字体缩放与 Reduce Motion 覆盖不全 | 清单固定 macOS 7 套配色、4 套阅读主题、中英切换、Reduce Motion；Android 7 套配色、4 套阅读主题、3 套 Material 风格、AMOLED 深浅色、语言、1.3x 字体、Reduce Motion |
| 动效只看终态截图，没有 0%/50%/100% 三连帧与 Reduce Motion 对照 | `Scripts/validate-parity-evidence.py` 对每个动效行强制检查录屏文件、0%/50%/100% 三帧均存在且可读、三帧不全相同、Reduce Motion 证据文件存在；清单还单独固定 `mac-motion-*` / `and-motion-*` 与 `and-motion-slowmo-035x`（唯一 `excluded_for_android` 例外）。手势动效行（清单带 `gesture` 字段的 `and-motion-refresh` 与 `and-motion-gesture-*`，覆盖双击、滑动、拖拽与系统返回）还必须由 `GestureMotionRegressionTest` 这类 Compose instrumented 测试通过 `performTouchInput` 驱动（固定时长动画冻结 `mainClock` 在 0%/50%/100% 断点采样）：校验器要求行矩阵的 `motion.gesture` 与清单 `gesture` 一致，且填写 `instrumented_test` 指向覆盖测试 |
| 证据矩阵字段不统一、差异项/待办被当作已核对混过去 | 校验器兼容 `status` / `verdict` / `result` 字段名，只接受 `verified`、`verified_live`、`verified_live_pair`、`verified_live_paired`、`consistent`；拒绝 `blocked`、未解决 `follow_up*`、矩阵级 `open_followups` / `blocked_count`、未在清单标记的 `excluded` 行、缺失行、重复行 |
| 全行标一致却仍带 `diff_count`、非空 `diffs`/`findings` 或所有行复制同一句模板 `notes`，差异被通过状态掩盖 | 通过类行（以及矩阵顶层）不得出现矛盾差异记录：`diff` 不能为 true、`diffs` / `findings` 必须为空、`diff_count` 必须为 0 且与 `diffs` 长度一致；同时任一 `status` / `verdict` / `result` 非通过值即阻断。每个通过行必须有非空 `notes`，且不能所有行复用同一句（仅空白差异视为同一句）模板备注 |
| 矩阵行截图指向缺失或与 manifest 不匹配的文件，行数/动效数被悄悄缩水 | 行内 `design_image` / `actual_image` 必须存在且可解码，`design_image` 的 MD5 必须与 manifest 对应截图一致；矩阵必须覆盖清单全部非例外条目（当前 R3 为 161 行）及全部非例外动效行（当前 R3 为 20 行），清单 `counts` 与实际条目计数不一致也会被拒绝 |
| 并排图重复使用同一张截图冒充多项 | 清单 manifest 与矩阵并排图分别做全量 MD5 去重；校验器同时检查 manifest 文件存在、MD5 / 字节数 / 宽高一致，并拒绝「并排图等于单张设计稿截图」的假并排 |
| 不可触发状态没有稳定夹具，截图只能靠手工偶遇 | 清单的 `trigger` 列记录每个状态的触发方式；原型侧用 `setViewState('empty'|'quiet'|'loading'|'error'|'offline')`、`openSheet(...)`、`setTopbarHidden` 等钩子驱动；Android 调试夹具通过 `MainActivity` 的 `debug_state` intent extra 进入 `DebugStatePreview`（如 `empty_rl`、`ai_stream`），取证时逐条按 trigger 执行而不是手点碰运气 |

## 每轮取证与阻断流程

### 1. 渲染原型

1. 读取 `docs/design/parity/prototype-checklist.json` 的全部条目，按 `platform` 打开对应原型：`docs/design/folio-clean-prototypes/folio-macos-clean.html` 或 `folio-android-clean.html`。
2. 按每条的 `trigger` 把原型驱动到目标状态，用 `selector` 定位控件，按固定窗口/主题/数据/裁切截图。不得只截启动图或少量代表页面代替逐条并排对照；设计原型必须真实渲染，不能用旧规范或单元测试绿灯代替。
3. 输出 `manifest.json` 到该轮证据目录，字段至少包含：

   ```json
   {
     "items": [
       {
         "id": "mac-rl-all",
         "platform": "macOS",
         "section": "工作区与主视图",
         "name": "稍后读 · 全部未读",
         "trigger": "点击左侧导航 rail 的稍后读入口",
         "selector": ".sb-row[data-rdest=all]",
         "file": "screenshots/mac-rl-all.png",
         "md5": "…",
         "bytes": 123456,
         "width": 1280,
         "height": 808,
         "is_motion": false,
         "excluded_for_android": false,
         "exclusion_reason": ""
       }
     ],
     "totals": { "all": 162, "macos": 76, "android": 86, "motion_total": 21, "unique_md5": 162, "duplicate_groups": 0, "missing_files": 0 }
   }
   ```

   `id` 必须与 `prototype-checklist.json` 完全一致；任何清单条目缺失、平台/分区/动效标记不一致都会被校验器拒绝。`excluded_for_android` 的条目必须在清单中带 `exclusion_reason`，目前只有 `and-motion-slowmo-035x`。

### 2. 逐行并排核对与行矩阵

1. 对清单中的每条（除 manifest 标记 `excluded_for_android` 的条目外）渲染与设计稿并排对照图，写入证据目录，例如 `pairs/mac-rl-all-pair.png`。
2. 生成行矩阵 JSON（单个文件或多文件均可，放在证据目录内），每行至少包含：

   ```json
   {
     "id": "mac-rl-all",
     "platform": "macOS",
     "status": "verified_live_pair",
     "pair_image": "pairs/mac-rl-all-pair.png",
     "design_image": "screenshots/mac-rl-all.png",
     "motion": {
       "recording": "motion/mac-toast.mov",
       "frames": {
         "0": "motion/mac-toast-00.png",
         "50": "motion/mac-toast-50.png",
         "100": "motion/mac-toast-100.png"
       },
       "reduce_motion": "motion/mac-toast-rm.png"
     }
   }
   ```

   规则：
   - 每个非例外清单条目必须恰好有一行；不允许缺失行、重复 `id` 或清单之外的行。
   - `status` 只能是 `verified` / `verified_live` / `verified_live_pair` / `verified_live_paired` / `consistent`；`差异`、`待验证`、`blocked` 等一律阻断；同时存在多个 `status` / `verdict` / `result` 字段时，任一字段不是通过类值也会阻断。
   - 通过类行不得自相矛盾：`diff` 不能为 true，`diffs` / `findings` 必须为空，`diff_count` 必须为 0 且与 `diffs` 长度一致；矩阵顶层出现同类差异字段也会被拒绝。
   - 每个通过类行必须带非空 `notes`（字符串或字符串列表），且不允许所有行复用同一句模板备注（仅空白/大小写差异视为同一句）。
   - 不允许未解决的 follow-up：行上的 `follow_up` / `follow_up_task` / `blocked_reason` / `follow_ups` / `blocked: true`，以及矩阵级 `open_followups` / `blocked_count` / `counts.blocked` 都会失败。
   - 例外条目只有在 manifest 的 `excluded_for_android` 为真且行标记 `excluded` 或 `status: excluded` 时允许缺省并排图与动效证据。
   - 每行并排图必须存在、可解码为 PNG/JPEG，且 MD5 在全矩阵内唯一；同时提供 `design_image` 或 `actual_image` 时，该文件必须存在且可解码，`design_image` 的 MD5 必须与 manifest 中该条目的截图一致，并排图不得与它们字节相同。
   - 矩阵必须覆盖清单全部非例外条目（当前 R3 共 162 条、1 条 Android 例外，因此 161 行）以及全部非例外动效行（当前 R3 共 21 条动效、含 1 条例外，因此 20 行动效）；清单 `counts` 与条目实际计数不一致时同样阻断。
   - 动效行（manifest `is_motion: true`）必须有录屏、0%/50%/100% 三帧与 Reduce Motion 证据文件，三帧不能全相同。
   - 手势动效行（清单条目的 `gesture` 非空）还必须在 `motion` 对象里写 `"gesture"`（`double_click` / `long_press` / `swipe_left` / `swipe_right` / `swipe_up` / `swipe_down` / `drag` / `scroll` / `back`，与清单一致）和 `"instrumented_test"`（覆盖它的 Compose androidTest 方法名，例如 `GestureMotionRegressionTest.readLaterSwipeRightTogglesReadAndSwipeLeftDeletes`）；缺任意一项或 gesture 不一致都会被校验器拒绝。

### 3. 运行门禁

```bash
make parity-evidence MANIFEST=<evidence>/manifest.json MATRIX=<evidence>/parity-matrix.json
```

等价命令：

```bash
python3 Scripts/validate-parity-evidence.py \
  --manifest <evidence>/manifest.json \
  --matrix <evidence>/parity-matrix.json \
  --evidence-root <evidence>
```

- `--matrix` 可以重复传多个文件，也可以传证据目录自动扫描其中的矩阵 JSON（没有 `rows` 的文件会被忽略）。
- `--manifest-only` 只校验 manifest 与清单一致性。
- 退出码 `0` 且输出 `OK:` 才能继续；任意 `ERROR:` 都是阻断项，修复实现或重新取证后重跑，不能带病合并。
- 校验器只依赖 Python 3 标准库。

任何一项阻断都必须回到实现/取证：UI 与原型不一致就改 UI；遗漏截图或动效证据就补渲染与并排图；原型本身发生变化则先更新 `prototype-checklist.json` 与对应测试，再重新出证据。

### 4. 仓库测试与 CI

```bash
make test
```

`go vet ./...` 与 `go test ./...` 会运行：

- `prototype_checklist_test.go`：清单计数/必查条目、全部选择器钩子对原型 DOM 的校验、原型本地素材与字体存在性、前两轮高发陷阱钩子的反向钉住。
- `parity_evidence_test.go`：通过真实子进程调用 `Scripts/validate-parity-evidence.py`，先验证完整夹具通过，再逐项注入违规（缺行、差异状态、blocked、follow-up、并排图重复/缺失/假并排、动效缺帧/帧相同/缺录屏/缺 Reduce Motion、manifest 缺条目/截图重复/尺寸不符/缺文件/汇总不符、非法例外行、清单外行、通过行矛盾 `diff`/`diffs`/`findings`/`diff_count`/`verdict`、缺失或空白 `notes`、所有行复用同一句模板 `notes`、缺失或与 manifest 不匹配的 `design_image`/`actual_image`、清单计数不符）确认每种违规都被拒绝。
- `ui_parity_regression_test.go`：macOS 阅读器左刻度轨像素级回归、RSS 与稍后读双阅读器左轨存在性与位置、阅读器顶栏 42 pt 布局与最大化切换、自动隐藏/上滑恢复/顶部窥视。

Android 侧：

```bash
cd android
./gradlew --no-daemon lint testDebugUnitTest assembleDebug
```

已有 `TopBarScrollBoundaryTest` 与 `ReadingTickRailRegressionTest`，分别覆盖滚动隐藏顶栏阈值边界与 9 档刻度轨/高亮容差。

手势与交互动效的回归测试在 `android/app/src/androidTest/kotlin/com/simon/youtubereader/ui/GestureMotionRegressionTest.kt`，通过 `MainActivity` 的 `debug_state` 预览夹具（`gesture_dock`、`gesture_videos`、`gesture_readlater`、`gesture_readlater_confirm`、`gesture_dock_customize`、`gesture_reader_rails`、`gesture_motion`、`gesture_press`）在真实应用组件上注入 `performTouchInput` 的 `doubleClick` / `longClick` / `swipeLeft` / `swipeRight` / `swipeUp` / `swipeDown` 与拖拽，覆盖当前代码实际存在的手势：

- 底部胶囊 `FloatingBottomBar`：自建 `pointerInput` 手势在抬手时立即触发单击切换（不等双击超时），同时保留双击、长按与滑动取消（`onDoubleTap` / `onLongPress`）；选中 pill 指示器的 `animateDpAsState` 280ms 滑动（Reduce Motion 下即时跳转）与 340ms `dockIconBounce` 关键帧，按压缩放在 Reduce Motion 下保留。代码里没有“视频卡片双击点赞”，双击实际命中底栏 tab。
- 视频/RSS `HorizontalPager`：左右滑动切换“全部 / 未看 / 收藏”分页，顶栏下方 tab 指示器跟随 `currentPageOffsetFraction` 移动；本次 instrumented 用例驱动视频分页，RSS 复用同一 `HorizontalPager` 结构。
- 列表滚动隐藏/恢复顶栏（`FolioCollapsibleTopChrome` + `FolioTopBarScrollState`）：视频网格 `swipeUp` 超过 18dp 积累与 28dp 偏移后 200ms 折叠隐藏，`swipeDown` 超过 14dp 恢复；RSS 与稍后读列表共用同一实现。
- 稍后读 `SwipeToDismissBox`：右滑（`StartToEnd`）切换已读，左滑（`EndToStart`）按 `confirmSwipeDelete` 打开删除确认或走 220ms 收起后删除；`PullToRefreshBox` 在列表顶部下拉触发刷新；删除确认 `ModalBottomSheet` 通过下滑关闭且不删除。稍后读、视频、RSS 与微信读书列表统一用 `folioStaggeredEnter` 错峰入场（0–166ms 延迟、280ms 位移、210ms 淡入；Reduce Motion 为 140ms 淡入、无位移无错峰）。
- 底栏自定义 `ReorderableColumn` 的拖拽手柄（`draggableHandle` / `longPressDraggableHandle`）上下拖动重排四项底栏。
- 阅读器双侧 `ReadingTickRails` 的 `pointerInput` 按住拖动跳转进度/大纲。
- 视频顶栏搜索展开时按系统返回键（`BackHandler`）关闭搜索；设置子页返回与根级预测返回沿用同一套 `BackHandler` / `PredictiveBackHandler` 机制。

其中列表顶栏折叠与 Reduce Motion 退出在测试里冻结 `mainClock`，分别在 0ms / 100ms / 220ms（折叠 200ms tween 的 0%/50%/100%）与 0ms / 60ms / 140ms（淡出 120ms 的 0%/50%/100%）采样 `folio-top-bar` 高度与存在性，断言起始、中间态与终态；其余用例在手势结束后断言中间状态（例如滑动不改变选中项、确认弹层出现前不删除、下拉刷新回调计数、底部表下滑关闭不删除）与回调结果/终态。`reduceMotionStillAllowsVideosSwipeHideAndRestore` 用 `debug_reduce_motion=true` 复测 Reduce Motion 下仍能滑动隐藏并恢复。

真机运行（例如已连接的 Redmi K30 Pro 96313987）：

```bash
cd android
ANDROID_SERIAL=96313987 ./gradlew --no-daemon connectedDebugAndroidTest
```

CI 的 `android-instrumented` job 是独立 job，启动 API 31 x86_64 emulator 运行同一套 `connectedDebugAndroidTest`，保持动画开关打开，不改变必需 `android` job 的 lint / 单测 / 打包路径，也不会让它等待模拟器。`verify`（`go vet ./...` + `go test ./...` + 打包）、`android`（`lint testDebugUnitTest assembleDebug`）与 `android-instrumented` 三个检查互不依赖并各自在 PR 上报告；把 `android-instrumented` 加入分支保护的必需检查后，任何动效回归都会阻断合并。Go 测试需要 `python3` 可执行文件，缺失时测试会明确失败而不是静默跳过。

## 例外与维护规则

- 新增原型视图、弹层、主题或动效时，必须同步更新 `docs/design/parity/prototype-checklist.json` 的条目与 `counts`，并让 `TestPrototypeChecklistCoversHighFrequencyRegressions` 与 `TestPrototypeHighFrequencyTrapsArePinnedInPrototypes` 按新设计稿重新确认。禁止为了过测试而删除既有分类或放宽必查条目。
- 设计稿选择器改名后，先跑 `go test -run 'TestPrototypeChecklist' .`，按失败列表更新清单的 `selector` 与必要测试，再开始渲染。
- 证据截图、录屏、矩阵只放证据目录，不提交进仓库；仓库只保存清单、校验器、测试与本手册。
- 证据与报告不得包含 Cookie、API Key、笔记正文或任何密钥；诊断只写字段名和数量。
