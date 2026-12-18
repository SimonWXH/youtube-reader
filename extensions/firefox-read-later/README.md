# Firefox Read Later extension

一键把当前网页存入 YouTube Reader 的稍后读（仅 macOS 桌面端）。

## 工作方式

- 点击工具栏按钮，扩展把当前标签页的 `url` 与 `title` 以 JSON `POST` 发到本机回环地址 `http://127.0.0.1:17832/read-later`。
- YouTube Reader 启动时监听这个回环端口（`read_later_receiver.go`），把页面保存为稍后读条目并刷新界面；随后打开正文即可阅读。
- 应用未启动时扩展会弹出通知提示先打开 YouTube Reader。
- 可在扩展选项页修改接收地址并测试连接。

## 打包（未签名）

```bash
./Scripts/package-firefox-extension.sh
# 输出 dist/firefox-read-later.xpi
```

未签名的 XPI 只能临时加载（`about:debugging` → 临时载入附加组件），关闭 Firefox 后会失效。

## 已经签好的安装包

`signed/youtube-reader-read-later-1.0.0-signed.xpi` 已经通过 Mozilla 免费未上架渠道签名，可以直接拖入标准 Firefox 窗口（或 `about:addons` → 齿轮 → 从文件安装附加组件）永久安装；关闭浏览器后不会失效。升级时先在 `manifest.json` 里递增 `version`，重新签名并替换这个文件。

## 免费未上架签名（`unlisted_amo`）

1. 使用 Firefox 账号登录 <https://addons.mozilla.org/developers/addon/api/key/>，生成 AMO API key 与 secret。
2. 在终端运行：

```bash
export WEB_EXT_API_KEY='...'
export WEB_EXT_API_SECRET='...'
./Scripts/sign-firefox-extension.sh
```

3. 签名后的 XPI 位于 `dist/firefox-signed/`，脚本会检查文件里确实有 Mozilla 签名（缺少签名会直接报错）。把它拖入标准 Firefox 窗口（或 `about:addons` → 齿轮 → 从文件安装附加组件）即可永久安装。后续版本号递增后重复签名即可升级。

签名凭据只从环境变量读取，不写入仓库、日志或截图。
