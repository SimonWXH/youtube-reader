# 未建工作区的意图（船长确认版）

> 由 YOR-46 第一期产出。代码证据段落记录占位现状；"船长确认的意图"段落记录船长的原话需求。VISION.md 只收价值观，本文件收页面规格。

## 代码证据（占位现状）

- `workspace.go:18-20` 定义四个顶级工作区常量：`WorkspaceVideos`、`WorkspaceRSS`、`WorkspaceReadLater`、`WorkspaceWeChatNotes`。后两页在 macOS 与 Android v1 都只是占位。
- `workspace.go:24-30` `DefaultWorkspaceOrder` 已把两页排进 dock 顺序，说明它们是一等对象。
- `workspace.go:32-36` `isValidWorkspace` 接受两页 id，路由/持久化层已预留。
- `workspace.go:153-154` 两页各自持有 `WorkspaceState{Selected: "all"}`，与视频/RSS 同构。
- `workspace.go:318-333` dock 元数据已配图标与双语标题。
- `workspace.go:448-490` 两页 sidebar 是空占位。
- `workspace.go:1083-1128` 两页主区是空状态占位。
- `detail.go:257-261`、`sidebar.go:86-89`、`toolbar.go:528-533` 按工作区分发渲染，两页走占位分支。
- Android：`SettingsScreen.kt:104-109` 两页只在设置里以占位条目出现；`parity.md:6,243` 明确 v1 排除两页。

## 船长确认的意图

### 稍后读（read_later）

**来源（多来源，均保存为独立条目）：**

1. Raindrop 的一个 public link。
2. RSS 文章阅读器内某一篇文章——在 RSS 文章阅读器里设计"发送到稍后读"按钮。
3. 直接输入一个网址（可能是 Substack 页面、个人博客、或普通网址）——需要具备解析网页正文的能力。

**存储与阅读：**

- 条目保存在本地，离线可读，按需加载。
- 不区分归档/已读状态。
- 需要有加星（star）与删除功能。
- 需要与手机端同步。

### 微信读书笔记（wechat_notes）

**数据来源与同步：**

- 需要一个不会被封号的方法实现；围绕微信读书 skill 页面实现。
- 同步划线、想法、书评。
- 可设置自动同步周期，默认每次启动程序时获取最新数据。
- 抓取后本地保存，后续离线可读。

**页面结构：**

- 默认置顶标签页：书架、收藏、统计。
- 下方列出每本在微信读书里的相关书籍。
- 按需加载。

**注意：** 微信读书 key 通过 Secrets 流程获取，不在文档或 PR 中写入。

### 两页共享

- 分栏布局，至少两栏：左栏放列表/目录，点击具体文章或书籍后在右栏打开。
- 与视频/RSS 共用"本地库是唯一权威 + 跨端同步"模型。
- 数据在手机与电脑端共享；先做 macOS 端落地，Android 端后续跟进，但数据模型不挡另一端。
