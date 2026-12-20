# AGENTS.md

下面这些是本仓库已经定下来的决定，不是建议。照着做，不要重新推导，也不要与之相悖。

## 项目概览

- folio（原 YouTube Reader）是一个开源的双平台订阅阅读器，供个人日常使用：macOS 原生客户端用 Go/MyGo，Android 用原生 Kotlin/Jetpack Compose。
- 四个顶级工作区是 **视频（Videos）/ RSS / 稍后读（Read Later）/ 微信读书（WeRead）**，双端同构、数据同步；任何新功能不得挡住另一端或后续同步模型。
- 核心模型：本地优先，YouTube Data API v3 只处理标准长视频（过滤 Shorts），RSS 为可选补充数据源。
- 所有工作只发生在公开仓库 `SimonWXH/youtube-reader` 内。
- 默认双平台：功能可以计划明确时先上单端，但数据模型和交互必须能在另一端落地。

## 开工前：技能与隔离副本

- 隔离副本不携带本机第三方技能，开工前先从主克隆的 `.agents/skills/` 整个复制到副本的同一路径（派工方会给出主克隆完整路径），随后 `git status` 必须仍然干净。
- 只复制第三方技能；项目自写的技能（`youtube-reader-build-and-run`、`youtube-reader-android-design`）是跟踪文件，副本自带。

## 代码仓库布局

- 仓库根目录是 macOS 端的扁平 Go 包（`app.go`、`detail.go`、`addsubscription.go`、`app_rss.go`、`backfill.go`、`rail.go`、`toolbar.go` 等），入口与界面都在这一层；`ui/` 是共享 UI token、字体、图标与状态文案包。
- `core/`：数据模型、频道引用、收藏、回填、微信读书网页版 Cookie/配对、本地存储与平台相关的锁文件，可独立测试。
- `android/`：独立的 Gradle 工程（`:app`），构建命令必须在该目录内执行。
- `assets/`、`resources/darwin`：图标与打包资源；`dist/`：构建产物，不入库。
- `Scripts/`：签名、状态图标与火狐扩展打包脚本；`.github/workflows/`：`ci.yml`（macOS）、`android.yml`、`release.yml`。
- `docs/`：设计契约的唯一权威来源，导航见下节。

## 核心术语

- **频道 / 订阅**：一个 YouTube 频道及其本地订阅条目，是一等对象。
- **ChannelRef**：粘贴进来的频道引用，在询问 YouTube 之前可能是频道 ID、handle、旧式用户名，或指向频道主页的视频链接。
- **刷新**：只读取最近 30 天的上传，长期不发片的频道刷新后可能一无所获。
- **回填（backfill）**：按需向更早的历史继续翻页读取，每次 50 条、消耗 2 个配额单位，并写入本地库。
- **已读 / 收藏**：单条视频、RSS 文章在两个平台之间同步的阅读状态与收藏标记；任一设备已读即全局已读，不提供反向标记未读。
- **RSS 聚合**：Data API 之外的补充数据源；订阅清单经同步文件发布，另一端自行抓取。
- **稍后读**：本地保存链接并按需抓取正文、支持划词高亮与双刻度轨的阅读工作区。
- **微信读书**：网页版 Cookie 登录的四标签工作区（今日 / 回顾 / 书架 / 统计），Cookie 只存本机。
- **双语词条**：英文与简体中文成对存在，设置里切换，默认英文。

## 重要组件逻辑

- 抓取路径分两种：主动刷新只看近期上传；历史内容靠回填按页补。两条路径写同一个本地库，不能出现只存在于内存的中间状态。
- 本地库是唯一权威：界面读本地模型，网络结果先落库再反映到界面，断网时界面不应变空白。
- 同一时刻只允许一个实例写入本地库，macOS 用 `core/flock_*.go` 的文件锁保证；Android 用进程内串行化读写周期保证。
- 数据模型必须同时容纳双端；新增字段要考虑另一端读到旧数据时的行为。
- 刷新按钮严格按当前工作区分发：视频走 YouTube，RSS 抓全部订阅源，稍后读重载本地列表并重试失败正文，微信读书同步划线笔记。
- 本地库、设置、YouTube API Key、AI 服务商密钥与所选模型、微信读书 Cookie、配对临时数据、通知偏好与界面偏好都**不进**同步文件。

## UI 设计权威来源（唯一入口）

- 双端共用原则：[`docs/design/ui-principles.md`](docs/design/ui-principles.md)。
- macOS 界面规格：[`docs/macos/ui-spec.md`](docs/macos/ui-spec.md)。
- Android 设计契约：[`docs/android/design/design-spec.md`](docs/android/design/design-spec.md)、[`docs/android/design/platform-mapping.md`](docs/android/design/platform-mapping.md)、行为对照 [`docs/android/parity.md`](docs/android/parity.md)。
- 微信读书后端与配对：[`docs/design/weread-backend.md`](docs/design/weread-backend.md)。
- 愿景与价值观：[`VISION.md`](VISION.md)。旧的 `docs/design/unbuilt-workspaces.md` 与 `docs/android/design/prototype.html` 已删除，不得再作为参考。
- 设计问题以最新代码和船长批准的 1218 / 1219 / 1219-02 决定为准；UI 设计与仓库旧文档冲突时，以 1218 PDF 方向为准。

## 端到端测试流程

- 单测与静态检查是门槛：macOS 侧 `make test`，Android 侧 `lint testDebugUnitTest assembleDebug`；具体命令见 `youtube-reader-build-and-run` 技能。
- 打包验证由 CI 完成（`make dmg` 加 `hdiutil verify`），本地不重复，除非改动本身触及打包。
- 交付验收：装进 `/Applications` 后，用既有本地数据核对关键路径（订阅列表、详情、已读与收藏、刷新与回填的翻页、语言切换）。**不把“联网真实抓取一次订阅”列为必做步骤**；只有任务说明明确要求时才做，并写进交付说明。
- Android 侧验收：390×844 逐屏截图对照，浅色/深色 × 中/英四组全覆盖；标准见 `youtube-reader-android-design` 技能。
- 构建、打包、签名与本地安装的具体命令见 `youtube-reader-build-and-run` 技能。

## 开发约定与质量标准

- 商业级标准：虽然是个人使用，仍按商业级软件对待，UI/UX 水准高于同类工具，每个细节都必须对，而不仅是能用。
- 上线界面做到像素级完整：间距、对齐、边框、字体、深色模式、窗口缩放、按钮样式、状态弹层、详情面板、设置页，以及每个控件的悬停、按下、聚焦、激活、禁用、加载中、空状态、错误态。
- 界面双语：英文与简体中文，设置里提供语言开关，默认英文。
- 交付姿态：`no-mistakes +yolo`；每个 PR 都要通过 CI 报出必需的 `verify` 检查，纯 Markdown 改动跳过构建与测试但仍报 `verify`。交接或汇报 PR 时，要说清真实的检查结果与合并状态。
- 合并 PR 不等于交付：本地构建、安装、验证都完成才算，步骤见 `youtube-reader-build-and-run` 技能。
- Android 端的设计决策不得脱离 `youtube-reader-android-design` 技能的契约。
- 隐私边界：任何 Cookie、API Key、划线或笔记正文不得打印、写入日志、提交进仓库或放进测试夹具；诊断只允许字段名与数量。

### 提速约定（五条）

- 汇报只写三次：开工确认、PR 开出带检查结果、合并前，其余进场只一行进度。
- 构建与测试一次等到结束、不用 sleep 轮询。
- 同批文件衍生的小改动一个 PR 做完再合。
- 一个 PR 只审一轮，纯 Markdown 或只动文案且校验通过的小改动免独立审查。
- 实机证据在合并后统一做一次。

## 维护本文件

- 本文件只保留对以后几乎每个 agent 会话都有用的知识；不重复代码本身已说明的内容，指向权威文件、命令或技能即可。
- 只在特定任务类型才需要的操作步骤放进项目级技能，而不是堆在这里。
- 优先改写或删减已有条目，而不是不断追加。
