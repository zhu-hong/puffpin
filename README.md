# Puffpin

macOS 与 Windows 的局域网小工具集：聊天与文件传输、手机当触摸板、运动跟练、IPTV 订阅、去广告播放、内置播放器。Wails v3 + Go 后端，React 19 + TypeScript + Vite 前端。

## 开发

需要 Go 1.26.10 或更高版本、Node.js、pnpm 和 `wails3` CLI。在仓库根目录执行：

```sh
pnpm --dir frontend install             # 首次安装前端依赖
wails3 dev                              # 开发窗口，Vite 端口 9245
```

应用启动后，浏览器可访问 `http://localhost:12138`。局域网设备使用运行 Puffpin 的电脑的 IP 地址。HTTP 和 HTTPS 共用 12138 端口，证书和 HTTPS 地址见设置页。

## 构建

```sh
wails3 package                          # macOS: bin/puffpin.app
wails3 build GOOS=windows GOARCH=amd64  # Windows: bin/puffpin.exe（x86-64 便携版）
```

macOS 最低 26.0。Windows 只用系统自带的 WebView2 运行时，产物只有便携 exe，不出安装包。

## 检查

```sh
wails3 task check
pnpm --dir frontend typecheck
pnpm --dir frontend test
pnpm --dir frontend build
```

`check` 任务在 macOS 上给 `go vet` 和 `go test` 传入 `build/darwin` 同款的 `-mmacosx-version-min=26.0`，避免原生链接器告警。

`pnpm --dir frontend format` 会直接改写文件，前端改动后单独执行。

## 维护入口

[main.go](main.go) 串起启动和退出流程。入口代码都在根目录的 `main` 包中：

- [desktop.go](desktop.go)：前端资源、窗口、菜单和托盘。
- [services.go](services.go)：构造业务服务，注册 Wails 绑定。
- [http.go](http.go)：组装路由和 TLS 证书。具体路由见 [api/router.go](api/router.go)。
- [paths.go](paths.go)：订阅、共享文件和证书的存储路径。
- [shutdown.go](shutdown.go)：按顺序停止下载、关闭连接和服务、清理暂存目录。

前端工具入口见[工具注册表](frontend/src/tools/registry.ts)，开发约定见 [AGENTS.md](AGENTS.md)。

## 设计文档
- 网络：[HTTP 响应协议](docs/superpowers/specs/2026-12-05-api-response-protocol-design.md)、[接口登记与测试](api/protocol_test.go)、[局域网 HTTPS](docs/superpowers/specs/2026-12-19-lan-https-design.md)。
- 小天地
  - 传纸条：[连接与协议](docs/superpowers/specs/2026-12-09-chat-design.md)、[消息与滚动](docs/superpowers/specs/2026-12-13-chat-ui-design.md)、[视觉与动效](docs/superpowers/specs/2026-12-19-chat-signal-field-design.md)。
  - 传纸条附件：[传输与缓存](docs/superpowers/specs/2026-12-19-chat-file-transfer-design.md)、[磁盘文件名](docs/superpowers/specs/2026-12-19-chat-blob-original-name-design.md)、[拖放、粘贴和重发](docs/superpowers/specs/2026-12-19-chat-drag-paste-resend-design.md)、[预览](docs/superpowers/specs/2026-12-19-chat-file-preview-design.md)。
  - 触摸板：[连接与控制权](docs/superpowers/specs/2026-12-27-trackpad-session-design.md)。
- 动一动：[提肛与踮脚尖跟练](docs/superpowers/specs/2026-12-29-movement-design.md)。
- 视频：[IPTV](docs/superpowers/specs/2026-12-07-iptv-tool-design.md)、[订阅](docs/superpowers/specs/2026-12-05-fengbao-subscription-design.md)、[订阅排序](docs/superpowers/specs/2026-12-09-subscription-drag-order-design.md)、[IINA 与内置播放器](docs/superpowers/specs/2026-12-07-iina-fallback-player-design.md)。
