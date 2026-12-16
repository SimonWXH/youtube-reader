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
