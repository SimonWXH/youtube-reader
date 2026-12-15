# 微信读书笔记后端接入（YOR-49）

## 接入方法结论（不被封号）

- 只用官方 `Tencent/WeChatReading` Skill 的 Agent API Gateway（`POST https://i.weread.qq.com/api/agent/gateway`），`Authorization: Bearer $WEREAD_API_KEY`。它只读数据、不写微信读书，不模拟客户端、不爬 HTML，因此不会触发账号风控。
- API Key 格式 `wrk-xxxxxxxx`，从 Secrets 以 `weread` / `api-key` 读取；每次真机调用仍需船长批准。本层代码不持有 key、不做网络调用。
- 安装：`npx skills add Tencent/WeChatReading -g`（Snyk 有 CRITICAL 2 个，仅作说明；仅使用其文档接口，不执行 skill 代码）。

## 本层范围

- `core/weread_model.go`：WereadBook / WereadNote / WereadSyncConfig 及计数规则。
- `core/weread_parse.go`：脱敏 JSON 解析（notebooks / bookmarklist / review list/mine），按 Skill 文档字段。
- `core/weread_store.go`：SQLite 建表与 upsert/查询/同步周期/离线可读。
- `core/store.go`：weread_books、weread_notes 建表与迁移。
- `core/testdata/weread/`：脱敏夹具。
- `core/weread_*_test.go`：单测。

## 明确不做

- 真实抓取、网络客户端、key 读取、界面、Android、RSS 同步段。
- `review/list` 公开书评未接入（个人笔记只读 `/review/list/mine`）。

## 后续（需船长批准）

- 真实抓取层（core/weread_fetch.go），周期默认启动时同步。
- UI 三页：书架/收藏/统计 + 按书列表，按需加载。
- 跨端同步段（sync.json weread 元数据）。
