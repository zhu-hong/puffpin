# 局域网 HTTPS 访问设计

状态：已实施（2026-12-19）

## 意图

Wails 窗口固定用 `http://127.0.0.1:12138` 调本机接口；局域网浏览器用 `http://<IP>:12138` 打开时不是安全上下文，`navigator.clipboard` 不存在，复制播放地址和下载链接会失败。在同一个 12138 端口上按连接首字节分流明文 HTTP 和 TLS，用应用自己的本地 CA 给局域网证书，让浏览器可以选择 `https://<IP>:12138` 入口。

## 目标

- 同一进程只在 `:12138` 上监听一个 TCP listener，同一个端口同时服务明文 HTTP 和 TLS，共用同一套路由和静态资源。
- 首次启动生成持久化的本地 CA，之后启动复用这个 CA。服务器证书由它签发，SAN 覆盖 `localhost`、`127.0.0.1`、`::1` 和当前的本机非回环 IP；运行中网络地址变化时重签。
- 设备安装并信任 CA 后，`https://<局域网 IP>:12138` 的页面、`/api`、WebSocket 和播放器页面都能用；页面请求、生成的绝对地址和 WebSocket 地址分别是 https 和 wss。原有的 `http://127.0.0.1:12138` 和 `http://<局域网 IP>:12138` 继续可用。
- 设置里有一个 HTTPS 分区，显示局域网 HTTPS 地址，并能下载 CA 证书。CA 私钥只留在本机磁盘，下载端只提供 CA 证书。

## 非目标

- 不把 12138 改成只支持 HTTPS，不改 Wails 窗口的 `http://127.0.0.1:12138`。
- 不做登录、鉴权、访问控制或 HTTPS 开关。
- 不接公共 CA、ACME、Tailscale 或反向代理，不用域名。
- 不改上游媒体协议。HTTPS 页面里直接播放 http 上游媒体会受浏览器混合内容限制，继续用 HTTP 页面可以。

## 证书

证书文件放在 `os.UserConfigDir()/Unfurl/https/`，和订阅文件同属 `Unfurl` 配置根。目录权限 0700，两个私钥文件（`ca.key`、`server.key`）权限 0600，证书文件（`ca.crt`、`server.crt`）0644。

- 证书算法用 ECDSA P-256。
- CA 有效期 10 年，`IsCA`、`KeyUsageCertSign`、`BasicConstraintsValid` 都设置，CN 为 `Unfurl Local CA`。只有 `ca.crt` 和 `ca.key` 都不存在时才生成新 CA；只缺一个、解析失败、证书和私钥不匹配都返回错误，启动失败。删掉整个 `https` 目录再启动可以重建 CA，这时设备要重新安装证书。
- 服务器证书有效期 365 天，CN 为 `Unfurl`，`ExtKeyUsageServerAuth`，SAN 来自 `localnet.TLSHosts()`。启动时复用现有服务器证书的条件是：能解析、与 `server.key` 匹配、由当前 CA 签发、距过期超过 30 天、SAN 包含当前主机集合里的每一项。否则用同一个 CA 重新签发并写盘。服务器证书或私钥损坏不阻止启动，重建即可。

`internal/platform/localnet` 新增 `TLSHosts() []string`：返回 `localhost`、`127.0.0.1`、`::1`，以及所有处于 Up 状态、非回环接口上的非链路本地地址，去重并排序。证书管理器 `internal/repo/localcert` 的 `LoadOrCreate(dir string) (*Authority, error)` 负责 CA；`Authority.CACertPEM() []byte` 给出下载用的 PEM；`Authority.ServerCertificate(hosts []string) (tls.Certificate, error)` 检查并签发服务器证书。

`server.NewRotatingCertificate(authority, localnet.TLSHosts)` 返回 `tls.Config.GetCertificate` 的回调：最多每 5 秒或主机列表变化时重新检查一次，IP 变化后用同一 CA 重签并替换内存里的证书，新的握手直接拿到新 SAN；旧连接不断开，已安装的 CA 不用重装。

## 服务与接口

- `internal/server` 新增 `NewTLS(addr string, handler http.Handler, tlsConfig *tls.Config) *Server`。`Start()` 对有 TLS 配置的实例用 `autoTLSListener` 包住 TCP listener：每个连接的分类在独立 goroutine 里读取首字节（10 秒超时，避免空闲连接挡住 `Accept`），`0x16` 走 `tls.Server`，其余按明文 HTTP 交给 `http.Server`，已经读到的首字节通过 `prefixConn` 原样还给后一层。`http.Server` 会把 `*tls.Conn` 的握手和 `Request.TLS` 填好。分类后的连接和 `Shutdown` 都通过关闭 `done` 与底层 listener 释放。
- `main.go` 只保留一个监听端口常量 `listenPort = 12138`。只创建一个 `server.NewTLS(":"+strconv.Itoa(listenPort), handler, tlsConfig)`，HTTPS 和 HTTP 共用这个 Server，绑定失败终止启动，退出时调用一次 `Shutdown`。`Deps` 增加 `HTTPSPort int`（传 `listenPort`）和 `CACertPEM []byte`。
- `api/request.go` 提取 `requestScheme(c)`（`Request.TLS != nil` 时为 https），`requestBaseURL` 用它。聊天文件消息只发相对路径，前端按当前 `API_BASE` 拼完整地址；HTTPS 页面里得到的是 `https://<主机>:<HTTPS 端口>`，不会被 Mixed Content 拦截。
- 新增 `GET /api/https`，返回 `{"url":"https://192.168.1.10:12138","caUrl":"/api/https/ca.crt"}`。`url` 用 `LANHost` 加 HTTPS 端口拼，取不到局域网地址时为空字符串；`caUrl` 是相对当前服务的路径。
- 新增 `GET /api/https/ca.crt`，返回 CA 证书 PEM，`Content-Type: application/x-x509-ca-cert`，`Content-Disposition: attachment; filename="unfurl-ca.crt"`。HTTP 和 HTTPS 入口都能访问。这两个路由都要登记进 `api/protocol_test.go` 的 `apiEndpoints`。

## 前端

设置新增 `https` 分区，图标用 `LockKeyhole`，不算 `wailsOnly`，Wails 窗口和浏览器都能看到。

- 左侧分区已经写了“HTTPS”，地址区不再显示标题。`SettingsGroup` 的 `title` 改成可选，传了才渲染标题。
- 组件通过 SWR 调 `GET /api/https`，失败沿用 `request<T>` 的报错，加载态用骨架。
- 内容顺序是先证书配置分组，再地址区；两个分组都没有标题，之间由外层 `flex flex-col gap-6` 留出间距。证书配置分组里是“下载 CA 证书”按钮和安装说明：“在访问设备上安装并信任 CA 证书后，打开 HTTPS 地址。macOS 需在钥匙串访问里把该 CA 设为「始终信任」；iOS 还需要在「证书信任设置」里开启完全信任。”
- 地址区不显示“局域网地址”标题，只有可换行的普通 URL 文本和一个紧挨在后面的 ghost 复制按钮（`flex items-center gap-0.5`），不说成输入框、也不加底色框。复制按钮用 `copyText` 写入剪贴板，成功时图标变对勾 1.5 秒，失败弹 error toast；没有地址时显示“未找到局域网地址”。
- 地址行下面用 `qrcode.react@4.2.0` 渲染内联 SVG 二维码，内容是同一个 `https://<IP>:12138`。不居中，按钮用 `self-start` 靠左，和上面的地址文本左边缘对齐。整块是按钮，点击在 Wails 里交给 `openExternal` 用系统浏览器打开，浏览器里打开新标签页。二维码固定白底黑码（`--qr-background` / `--qr-foreground`，亮暗主题各自重复声明，不反色），尺寸用 spacing 类 `size-40`，`marginSize` 为 0。按钮不再显示“在浏览器打开”的文字或图标，只有 `aria-label` 给读屏用。
- 按钮后面是一层 `bg-primary/20 blur-md` 的圆角柔光，带 `motion-safe:animate-pulse` 的缓慢呼吸；悬停时柔光加深到 `primary/30`，白色二维码卡片上移 0.5 并加阴影、边框变成 `ring/50`，鼠标指针显示为手型。卡片本身只有 1px 边框、白底和 `p-1.5`，不再叠第二圈边框。整个按钮有 `focus-visible` 焦点环；系统开启“减少动态效果”时柔光不动、卡片不位移。
- “下载 CA 证书”按钮用 `API_BASE + caUrl`。Wails 窗口里交给 `openExternal` 用系统浏览器打开，浏览器里直接打开这个地址。

## 涉及文件

- `internal/platform/localnet/addr.go`、`addr_test.go`
- 新增 `internal/repo/localcert/`（CA 与服务器证书）
- `internal/server/server.go`、`autotls.go`、`server_test.go`
- `api/https.go`、`api/https_test.go`、`api/protocol_test.go`、`api/request.go`、`api/ws.go`、相关测试与 `api/adblock_test.go` 的 Deps
- `main.go`
- `main_https_test.go`（同一套 handler 在 HTTPS Server 上的集成测试）
- 新增 `frontend/src/components/settings/sections/https-section.tsx`、`frontend/src/lib/https.ts`、`frontend/src/lib/https.test.ts`；修改 `frontend/src/components/settings/registry.tsx`、`frontend/src/components/settings/settings-group.tsx`（`title` 改为可选）、`frontend/src/index.css` 和前端依赖（`qrcode.react@4.2.0`）
- 本设计文档

## 验证结果

- 证书管理器单测覆盖首次生成、重复加载复用 CA、服务器证书复用、SAN 变化重签、临期重签、服务器证书损坏后重建、CA 文件缺失一半或证书与私钥不匹配时报错且不静默换 CA。
- TLS Server 测试用本地 CA 做根证书真实发起 HTTPS 请求成功，同时在同一地址上发明文 HTTP 也能进入 handler；有连接连上后不发送任何数据时，其他连接仍能正常完成请求。
- API 测试覆盖 `/api/https` 的地址拼装、无局域网地址时为空、CA 证书内容与响应头；`api/protocol_test.go` 的路由覆盖通过；TLS 请求下 `requestBaseURL` 为 https。
- `go test -count=1 ./...` 全部通过；`go vet ./...` 无输出；`go build ./...` 通过。macOS 链接器关于 deployment target 的 warning 是仓库原有基线。
- `wails3 package` 生成 `bin/unfurl.app`；`wails3 build GOOS=windows GOARCH=amd64` 生成 `bin/unfurl.exe`，都成功。
- `pnpm format`、`pnpm typecheck`、`pnpm test`、`pnpm build` 通过。
- 集成测试用真实 `localcert`、`api.NewRouter`、`server.NewTLS` 在临时端口起一个 Server：HTTPS 请求 `/api/https`、`/`、`/api/https/ca.crt` 成功，同一地址的明文 HTTP 请求 `/api/https` 也成功（`main_https_test.go`）。
- 在无头 Chrome 里打开开发服务器检查设置弹窗：桌面 1000×618 和 390×844 下 HTTPS 分区内容都不滚动，顺序是下载按钮、说明、地址、二维码，内容区没有“局域网地址”或“证书配置”标题；复制按钮紧贴 URL 右侧（间距 2px、垂直中心对齐），二维码左边缘与地址文本、内容区左边缘对齐（偏差 0）；对话框文本里没有“在浏览器打开”，按钮仍有 `aria-label`。柔光的脉冲动画名是 `pulse`（2s），模拟 `prefers-reduced-motion: reduce` 后动画名变为 `none`；用真实鼠标事件点复制按钮后，`aria-label` 变成“已复制 HTTPS 地址”，1.5 秒后恢复。二维码 SVG 正确渲染，尺寸为 128px（紧凑密度），`viewBox` 为 29 个模块。
- 重启后的 Unfurl 只在 12138 上监听，`/api/https` 返回 `https://192.168.2.100:12138`。真机安装 CA、iOS「证书信任设置」和手机浏览器交互未验证。
