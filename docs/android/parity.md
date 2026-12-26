# Android 行为与同步契约

本文是 Android 客户端的平台无关行为规格，与 macOS 的 Go/MyGo 实现逐条对照。它只规定“必须做到什么”；视觉 tokens 见 [`design/design-spec.md`](design/design-spec.md)，端口映射见 [`design/platform-mapping.md`](design/platform-mapping.md)。

> 范围：手机形态；四个工作区（Videos / RSS / Read Later / WeRead）均已功能完整。两端只共享用户选定的 SAF 目录中的 `youtube-reader-sync.json`，以及微信读书同步元数据；凭据、Cookie 与正文类敏感数据绝不共享。每条断言都带 macOS 来源与 Android 差异。

## 1. YouTube 数据面

- **频道解析**：`channels.list` 支持频道 ID、handle、旧用户名与视频链接；裸名称先试 handle，再回退旧用户名；空标题视为未找到。
- **上传列表**：`playlistItems.list` 每次最多 50 条；刷新最多 3 页并以 30 天为界；`videos.list` 只为缺失时长的视频补水，并保留回填标记。
- **配额**：403/429 或含 `quota` 的错误映射为配额错误；命中后暂停 24 小时，期间自动与手动刷新都被阻断；错误消息中的 Key 必须脱敏。
- **Shorts**：竖屏或时长 ≤ 180 秒视为 Shorts，刷新与回填都过滤；默认隐藏，设置可开启（macOS）。
- **Android 差异**：相同 API 序列、批量、30 天窗口、24 小时暂停与 Shorts 规则；Key、上次刷新与暂停时间只存本机。

## 2. 刷新与保留

- 无 Key、间隔未到、配额暂停时跳过网络调用；单频道非配额错误记录后继续其余频道。
- 去重按 Video ID，保留较新的发布时间并按时间倒序；保留窗口 30 小时 / 400 条，未读、收藏与回填视频豁免。
- `CommitRefresh` 在**一个事务**里提交频道、视频、删除列表、通知记录与 revision；系统通知只在提交成功后发送。
- **Android 差异**：Room `@Transaction` 完成同一提交边界，通知在事务后发出。

## 3. 历史回填

- 每次一页 50 条、不看 30 天窗口、2 个配额单位；上传播放列表由频道 ID 推导。
- 先提交视频再写游标，失败不推进游标，重试不重复、不改已读/收藏；耗尽后按钮退化为静态说明。
- 回填视频带 `isBackfilled`，豁免保留窗口与条数上限；进行中禁止重复点击，离线或暂停时不触发。
- **Android 差异**：`ChannelHistory.kt` 存每频道游标，`YouTubeVideoStore` 保留回填行；空状态插画卡与网格末尾按钮共用同一控制。

## 4. RSS 抓取与解析

- 支持直接 feed URL 与网页 `<link>` 发现；URL 规范化处理 `feed://` / `feed:http(s)://`、去跟踪参数与 fragment。
- 条件请求用 `If-None-Match` / `If-Modified-Since`；304 不重解析、不写库，只更新抓取时间与清空失败计数。
- 支持 RSS 2.0 / Atom / JSON Feed（macOS）；Android 解析 RSS 2.0 / RDF / Atom，JSON Feed 识别为不支持并提示。
- feed id 为 `feed:` + 规范 URL 的 sha256 前 8 字节；文章 id 为 `art:` + feed id + 去重键 sha256 前 8 字节；保存时保留已读/星标时间戳。
- 失败记录 `FailureCount` 与 `LastError`，侧栏显示可见错误标记；成功或 304 清空。
- **Android 差异**：`RssFetcher` / `RssRepository` 从 `rss.feeds` 自行抓取并缓存文章；全文提取由读者显式触发（`FullTextQueue` 在 macOS 后台运行，Android 不静默抓全文）；每 feed 的默认全文开关只存本机。

## 5. 已读、Smart Feeds 与星标

- 任一设备已读即全局已读；同步合并单调吸收只读 `true`，永远不写“未读”。
- Smart Feeds 定义一致：Today 为滚动 24 小时内的未读；All Unread 为全部未读；Starred 为全部星标。
- 批量已读在一个事务内完成、只刷新一次计数，并记录本机已读避免回灌；作用范围是当前可见列，不是整个库。顶栏「全部标为已读」按当前工作区（视频 / RSS）落库并发布同步，视频与分组右键另有确认弹窗。
- **Android 差异**：`RssScreen` 三标签 HorizontalPager 与 macOS Smart Feeds 同语义；底栏长按手势（开启 `longPressVideosMarkRead` / `longPressRssMarkRead` 时）先弹确认框，再单事务批量标记对应未读视频或缓存文章已读；`AiCacheStore`、模型选择与摘要缓存只存本机。

## 6. 分组与排序

- 频道/feed 至多属于一个分组；移动时同时更新两端成员关系。
- 标题排序忽略大小写，CJK/符号按码点；新分组重名加 `" 2"` / `" 3"` 后缀。
- 分组顺序、未分组顺序、折叠状态都是本机 UI 偏好，不进同步文件。
- **Android 差异**：跨容器拖动改为 `Move to group…` 选择器与长按重排，保持单成员与排序规则。

## 7. 收藏与通知

- 收藏按视频 ID 合并，保留较新的 `UpdatedAt`；取消订阅时永久保留收藏视频。
- 通知按频道默认关闭；一次刷新每个开启频道最多一条，且只对新视频；已读/已通知的视频不再提醒。
- 通知点击路由到对应频道视图；通知偏好与已提醒记录只存本机。
- **Android 差异**：`WorkManager` 周期性刷新（系统最小 15 分钟），`POST_NOTIFICATIONS` 运行时权限，点击深链到频道。

## 8. 同步契约（`youtube-reader-sync.json`）

### 8.1 载荷

两端必须无损读写同一形状；缺失的可选段按空处理，未知段不得视为变更：

```json
{
  "schemaVersion": 1,
  "deviceID": "<string>",
  "updatedAt": 0,
  "groups": { "<groupID>": { "id": "", "name": "", "channelIDs": [], "updatedAt": 0 } },
  "channels": { "<channelID>": { "id": "", "title": "", "groupIDs": [], "avatarURL": "", "uploadedAt": "", "updatedAt": 0 } },
  "readStates": { "<videoID>": { "<deviceID>": { "videoID": "", "deviceID": "", "read": true, "updatedAt": 0 } } },
  "favorites": { "<videoID>": { "videoID": "", "favoritedAt": 0, "video": {}, "updatedAt": 0 } },
  "rss": {
    "schemaVersion": 1,
    "deviceId": "<string>",
    "updatedAt": 0,
    "feeds": { "<feedID>": { "id": "", "title": "", "feedUrl": "", "updatedAt": 0, "deleted": false, "deletedAt": 0 } },
    "readStates": { "<articleID>": { "<deviceID>": { "read": true, "updatedAt": 0 } } },
    "favorites": { "<articleID>": { "articleId": "", "favoritedAt": 0, "updatedAt": 0, "deleted": false, "deletedAt": 0 } }
  },
  "readLater": {
    "schemaVersion": 1,
    "updatedAt": 0,
    "items": { "later:<hash>": { "url": "", "title": "", "source": "raindrop|rss|manual", "starred": false, "starredAt": 0, "createdAt": 0, "updatedAt": 0, "deleted": false, "deletedAt": 0 } },
    "highlights": { "hl:<hash>": { "itemId": "", "ranges": [], "quote": "", "updatedAt": 0, "deleted": false, "deletedAt": 0 } }
  }
}
```

### 8.2 合并与原子性

- SQLite 库、设置、YouTube/AI Key 与模型、微信读书 Cookie、配对临时数据、通知偏好、窗口/面板尺寸、锁、队列与日志**从不进同步文件**。
- `groups` / `channels` / `favorites` 按 `updatedAt` 取新；已读单调吸收；`rss.feeds`、`rss.readStates`、`rss.favorites`、`readLater.items/highlights` 按记录自身的 `updatedAt` 取新，时间戳相等时 tombstone 胜出；过期副本不能复活已删除项。
- `rss.feeds` 是发布式订阅清单：macOS 在订阅、重命名、OPML 导入、抓到标题时立即发布，退订写 tombstone；只在已发布字段变化时推进该记录的 `updatedAt`，抓取与本机偏好不得推进，避免旧副本复活退订。Android 按同一规则发布与合并，只抓 live 记录，读对端清单不会替用户订阅或退订。
- macOS 写入用同目录临时文件 → `chmod 0600` → `fsync` → 原子 rename → 目录 `fsync`；`*.sync-conflict-*` 在加载时合并，成功后清理。本机 `flock` 只协调同机进程，不跨设备。
- Android 在 SAF 目录内没有跨进程 `flock` 与原子 rename：`SyncRepository` 用进程内 `Mutex` 串行化所有读-合并-写周期；每次写前重读主文件与所有冲突副本，合并本地 pending 变更；写入失败保留 dirty 标记并按新读到的文件重试；冲突副本只在合并写入成功后删除；`deviceID` 安装时生成一次并持久保存。

### 8.3 完成状态

| 契约 | 状态 |
| --- | --- |
| 视频已读/收藏、频道分组、回填豁免 | 双端已落地 |
| RSS 订阅清单与已读/星标同步 | 双端已落地 |
| Read Later 条目与划线同步（含 Raindrop 导入、软删除撤销窗口） | 双端已落地 |
| 微信读书元数据同步与一次性扫码/码配对 | 双端已落地（Cookie 本机） |
| Android 视频顶栏原位搜索与频道抽屉、三标签 HorizontalPager | 已落地 |
| Android RSS 三标签 HorizontalPager 与底栏手势开关配置 | 已落地（全部 5 个手势开关已在 `BottomBarCustomizeScreen` 暴露并持久化，并在 `AppRoot.kt` 完整接线） |
| 四 AI 服务商（OpenCode Go / DeepSeek / OpenAI / Gemini）、逐服务商模型选择与 SSE 流式/停止 | 双端已落地（密钥与模型本机） |
| 双端对称双轨（左进度+划线 / 右大纲） | Android 已落地；macOS RSS 左进度+右 H2 刻度轨，稍后读左划线+右大纲（共用 24 pt 刻度几何） |
| `Aa` 排版、4 套阅读主题、SAF 字体授权、简中跳过翻译 | 双端已落地 |
| macOS 统一主侧栏、⌘K 命令面板、7 面板设置与 1.5 s 长按确认 | 已落地 |
| Android 内联离线横幅（`OfflineBanner`）与静态骨架（`LoadingSkeleton`） | 已落地（视频/RSS/稍后读保留缓存并显示内联琥珀重试横幅，首次加载用静态骨架） |
| RSS 短文默认不自动总结 | 双端已落地 |
| OPML 导入/导出、后台全文队列在 Android 上 | 仍延后（见下） |

## 9. 范围外与延后

- 手机形态以外（平板/折叠屏/车机/手表/电视）不在本契约内。
- 桌面专属：菜单栏、全局快捷键、窗口几何与多窗格持久化、用户安装的 LaunchAgent helper；Android 用 `WorkManager`。
- Android 延后：OPML 导入/导出与后台静默全文队列；读者显式抓全文与 per-feed 默认开关已落地。
- 外观偏好（色板、风格、主题模式、阅读主题、Reduce Motion、底栏跟随主题色、1.3× 字号）与底栏手势开关只存本机，不进同步文件。
- 任何凭据、Cookie、配对令牌、划线与笔记正文都不得进入同步文件、日志、测试夹具或对外输出。
