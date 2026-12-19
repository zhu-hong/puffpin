# Unfurl

macOS 与 Windows 的局域网小工具集：聊天与文件传输、IPTV 订阅、去广告播放、手机当触摸板、内置播放器。Wails v3 + Go 后端，React 19 + TypeScript + Vite 前端。

## 开发

需要 Go、Node、pnpm 与 `wails3` CLI。

```sh
wails3 dev                              # 开发窗口，Vite 端口 9245，服务端口 12138
cd frontend && pnpm install             # 首次安装前端依赖
```

## 构建

```sh
wails3 package                          # macOS: bin/unfurl.app
wails3 build GOOS=windows GOARCH=amd64  # Windows: bin/unfurl.exe（x86-64 便携版）
```

macOS 最低 26.0。Windows 只用系统自带的 WebView2 运行时，产物只有便携 exe，不出安装包。

## 检查

```sh
wails3 task check
cd frontend && pnpm typecheck && pnpm test && pnpm format
```

`check` 任务在 macOS 上给 `go vet` 和 `go test` 传入 `build/darwin` 同款的 `-mmacosx-version-min=26.0`，避免原生链接器告警。

架构、接口协议、样式与文案约定见 [AGENTS.md](AGENTS.md)；已实施的设计文档在 [docs/superpowers/specs](docs/superpowers/specs/)。
