# 微信读书笔记后端接入（YOR-49）

## 接入方法结论（不被封号）

- 只用官方 `Tencent/WeChatReading` Skill 的 Agent API Gateway（`POST https://i.weread.qq.com/api/agent/gateway`），`Authorization: Bearer $WEREAD_API_KEY`。它只读数据、不写微信读书，不模拟客户端、不爬 HTML，因此不会触发账号风控。
- API Key 格式 `wrk-xxxxxxxx`，从 Secrets 以 `weread` / `api-key` 读取；每次真机调用仍需船长批准。模型、解析与存储层不持有 key、不做网络调用；抓取层只在获批调用时由上层注入 key 后访问网关。
- 安装：`npx skills add Tencent/WeChatReading -g`（Snyk 有 CRITICAL 2 个，仅作说明；仅使用其文档接口，不执行 skill 代码）。

## 本层范围

- `core/weread_model.go`：WereadBook / WereadNote / WereadSyncConfig 及计数规则。
- `core/weread_parse.go`：脱敏 JSON 解析（notebooks / bookmarklist / review list/mine），按 Skill 文档字段。
- `core/weread_store.go`：SQLite 建表与 upsert/查询/同步周期/离线可读。
- `core/store.go`：weread_books、weread_notes 建表与迁移。
- `core/testdata/weread/`：脱敏夹具。
- `core/weread_fetch.go`：只读网关客户端（YOR-58）。`/user/notebooks` 平铺 `count` + `lastSort` 翻页，按书取 `/book/bookmarklist` 与 `/review/list/mine`；key 由上层注入，core 不读 Secrets，测试用 httptest；成功落库后写 `weread_last_synced_at`。
- `core/weread_*_test.go`：单测。

## 明确不做

- 模型、解析与存储层不读取 key、不做网络调用；真实 key 抓取要等上层获批注入后调用抓取层，不在本层做。界面、Android、RSS 同步段不在本层。
- `review/list` 公开书评未接入（个人笔记只读 `/review/list/mine`）。

## 后续（需船长批准）

- macOS 微信读书页基础呈现（YOR-59）：书架/收藏/统计三页与按书笔记列表；同步入口先做手动按钮，启动自动同步待定。
- 真实 key 抓取链路验证（YOR-60）：由上层获批注入 key 后调用已实现的抓取层，核对落库与界面。
- 跨端同步段（sync.json weread 元数据）。

## 第三阶段更新（YOR-87，2026-12-18）

- 船长确认数据源改为 `web_cookie`（网页版 Cookie 登录），同时保留既有官方接口解析与数据（`core/weread_parse.go`、`core/weread_fetch.go` 不删除）。
- 新增 `core/weread_web.go` 与 `core/weread_web_store.go`：通过 `https://weread.qq.com` 的 Cookie 接口同步书架（`/web/shelf/sync`，分类取主分类）、有笔记书籍（`/api/user/notebook`）、逐书阅读时长与每日明细（`/web/book/readinfo`）、划线（`/web/book/bookmarklist`）、想法（`/web/review/list`）与热门划线（`/web/book/bestbookmarks`）。
- Cookie 只保存于本机 SQLite `meta`（`weread_web_cookie`），不写入仓库、日志、fixture 或同步文件；测试只用假 Cookie 与 `httptest`。过期（`errcode -2012/-2010`）返回 `ErrWereadCookieExpired`，不改动已存数据。
- macOS 界面按船长确认版（YOR-84 预览）重做为「今日 / 回顾 / 书架（含书籍详情）/ 统计」四标签 + 网页版 Cookie 登录面板；`WereadTab` 取值改为 `today | review | shelf | stats`。
