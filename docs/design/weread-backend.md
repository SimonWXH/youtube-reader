# 微信读书接入：网页版 Cookie 与一次性配对

本文是微信读书数据源与登录链路的权威说明。早期“只用官方 Skill 网关”的说法已经作废；网关代码保留为历史兼容路径，但默认数据源是网页版 Cookie。

## 1. 当前主链路：web_cookie

数据源为 `https://weread.qq.com` 的网页版接口，由 `core/weread_web.go` 与 `core/weread_web_store.go` 实现：

| 用途 | 端点 | 说明 |
| --- | --- | --- |
| 书架 | `/web/shelf/sync` | 分类取主分类，书籍含封面 URL |
| 有笔记的书 | `/api/user/notebook` | 决定需要逐书取详情的集合 |
| 阅读时长与每日明细 | `/web/book/readinfo` | 统计页的日柱状图、时长、Top 3 与分类偏好来源 |
| 划线 | `/web/book/bookmarklist` | 按书取，带类型与 rune 区间 |
| 想法 | `/web/review/list` | 个人想法/书评，非公开书评 |
| 热门划线 | `/web/book/bestbookmarks` | 书架详情中的热门划线 |

Cookie 只保存在本机：macOS 写入 SQLite `meta.weread_web_cookie`，Android 写入 `noBackupFilesDir` 下的私有缓存。它不进仓库、日志、测试夹具、同步文件或任何对外可见的输出；诊断只允许字段名与数量，不打印 Cookie、token、划线或笔记正文。遇到 `errcode -2012` / `-2010` 时返回 `ErrWereadCookieExpired`，界面提示重新登录，已缓存的书籍和笔记保持可读、不被清空。

四标签界面在两端都是 **今日 / 回顾 / 书架（含书籍详情）/ 统计**，取值 `today | review | shelf | stats`。同步写入 `weread_last_synced_at`，书架元数据进同步文件，正文类敏感数据留在各自设备。

## 2. macOS 登录面板：扫码、手动与配对

`weread_qr_login.go` 提供三个标签（`wereadLoginTab = qr | manual | pair`）：

- **扫码（qr）**：用 `mygo.NewEphemeralSession` 打开 `https://weread.qq.com/`，内嵌临时 WebView，每 1500 ms 轮询会话 Cookie；`wr_skey` 与 `wr_vid` 都非空才算完整，随后合成一条 Cookie 头写回本机存储。扫码完成后销毁临时会话与子窗口。
- **手动（manual）**：粘贴完整 Cookie 头，字段级校验同上。
- **配对（pair）**：启动一次性局域网服务，把 Mac 已登录的 Cookie 交给 Android，详见下一节。

二维码登录面板宽度 480 pt、手动面板 460 pt，内嵌 WebView 高 380 pt，独立子窗口 520×640。这三个尺寸只影响登录面板，不属于正文阅读规格。

## 3. 一次性局域网配对协议

实现在 `core/weread_pair.go`，UI 在 `weread_pair_ui.go`（Mac）与 `WereadPairingPanel.kt`（Android）。

- 生命周期：临时 HTTP 服务监听回环与局域网地址，生命周期 **120 秒**（`WereadPairTTL`），屏幕显示 **6 位十进制码**（`WereadPairCodeLength`）。码过期、被领取或被撤销后立即失效，内存中的 Cookie 被擦除。
- 二维码载荷：`folio-pair://v1?addr=<ip:port>&id=<token>&code=<6 位码>&exp=<Unix 秒>`，只含地址、会话 id、码与过期时间，不含 Cookie。
- 局域网发现的 mDNS 广播只用于让手机找到 Mac；二维码里的地址可由用户在面板中切换（含 `127.0.0.1` 回环候选）。
- 两个端点：`GET /pair/info` 返回会话元信息（含过期时间、码状态），`POST /pair/claim` 领取。领取使用客户端临时 **X25519 公钥**（URL-safe base64），Mac 用临时密钥把 Cookie 加密后交给客户端，客户端解密后写入本机私有存储。除这两个路径外一律 404。
- 领取是一次性的：成功后码不可再用，服务关闭并清空内存副本；失败或超时不改动已存 Cookie。
- 配对只传登录态。划线、想法、书架与统计仍由各自设备用 web_cookie 接口同步；两端 Cookie 互不写回对方设备以外的地方。

## 4. 历史兼容路径：官方 Skill 网关

早期方案只用 `Tencent/WeChatReading` Skill 的 Agent API Gateway（`POST https://i.weread.qq.com/api/agent/gateway`，`Authorization: Bearer $WEREAD_API_KEY`，Key 形如 `wrk-…`）。当时选择它是因为只读、不模拟客户端、不爬 HTML，不会触发风控；阅读时长、分类与热门划线超出该接口范围，是改用网页版 Cookie 的原因。

该路径的代码保留在 `core/weread_fetch.go`、`core/weread_parse.go`、`core/weread_model.go` 与 `core/weread_store.go`，解析层不读 Key、不发网络请求；模型、解析与存储层不持有密钥。保留仅为兼容旧数据与回读，不再作为默认数据源，新功能不应扩展它。

## 5. 模块与验证边界

- macOS：`core/weread_web.go`、`core/weread_web_store.go`、`core/weread_pair.go`、`weread_qr_login.go`、`weread_pair_ui.go`、`workspace_weread_ui.go`。
- Android：`data/WereadWebParser.kt`、`data/WereadRepository.kt`、`data/WereadLocalStore.kt`、`data/WereadPairingClient.kt`、`ui/weread/*`。
- 测试只用假 Cookie、`httptest` 与本地临时目录；不得写入真实 Cookie、token、划线或笔记正文，也不得打印响应正文。
- 真机登录态、扫码与配对属于人工验收：由船长在设备上完成登录与扫码，程序只证明字段与状态正确，不把凭据带进 PR、日志或截图。
