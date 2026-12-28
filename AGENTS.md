# Puffpin

Wails v3 + Go，React 19 + TS + Vite + Tailwind v4 + shadcn/ui（Base UI）。只做 macOS 和 Windows。

## 开发与验收

在仓库根目录执行。前端只用 pnpm，不用 npm。

```sh
wails3 dev                      # 开发窗口 bin/puffpin.dev.app，Vite 端口 9245
```

- 日常只测试改动模块和受影响的调用方。改公共工具或共享组件时，检查哪些模块依赖它；影响范围不明确时扩大测试范围。相关代码、依赖和配置没变，不重复跑已通过的检查。
- Go 按包运行 `go test <包路径...>`，前端按文件运行 `pnpm --dir frontend test <测试文件路径...>`。只整理测试时，运行涉及的 Go 包或前端测试文件。只改样式时，验证受影响的界面，不跑无关单测。
- 前端代码改完运行 `pnpm --dir frontend format` 和 `pnpm --dir frontend typecheck`，提交前再确认格式。格式化会写回文件；Biome 配置在 `frontend/biome.json`，未启用 linter。
- 升级依赖、修改构建配置、调整架构后，以及正式发布前，运行全量检查：Go 用 `wails3 task check`（`go vet` 和 `go test`，macOS 带最低系统版本参数），前端用 `pnpm --dir frontend typecheck && pnpm --dir frontend test && pnpm --dir frontend build`。
- 修改 HTTP 接口时，测试对应业务模块，并运行 `go test ./api` 覆盖接口和协议。新增或修改 `/api` 路由时，必须同步更新 [api/protocol_test.go](api/protocol_test.go) 的 `apiEndpoints`。
- 涉及平台或交互时，必须分别验证 macOS 窗口、Windows 窗口和普通浏览器的交互及降级路径，不能只验当前系统。
- lint、类型检查、构建、测试、控制台和框架输出中的 warning 一律按错误处理，提交前清零。不得忽略、跳过或改配置绕过。

## 修改边界

- 优先复用现有依赖、shadcn 和成熟开源库。自研或换库前，先说明候选方案、取舍和代价，确认后再动手。
- 捕获错误后必须继续抛出，或记录原始错误对象。预期内的兜底用 `console.warn`，其余用 `console.error`。禁止空 `catch`；Go 同样不得忽略 `err`。
- 不手改生成文件。新增 Wails 服务后用 `wails3` 重新生成 bindings，同步前端 import。`frontend/src/routeTree.gen.ts` 由 TanStack Router 生成。
- 项目技能只在本仓库生效：[Go 分层](.agents/skills/go-clean-arch/SKILL.md)、[shadcn](.agents/skills/shadcn/SKILL.md)、[Wails 验证](.agents/skills/wails-mcp/SKILL.md)。需要 shadcn 项目状态时运行 `pnpm --dir frontend dlx shadcn@latest info --json`。
- 实施完成后删除对应 plan。spec 保留结论，删去过时过程，在开头标注「状态：已实施（YYYY-MM-DD）」。

## Go 入口与分层

仓库根目录的 `main` 包是组合根。显式构造和注入依赖，按职责放置代码：

| 文件 | 职责 |
| --- | --- |
| `main.go` | 编排启动顺序、监听端口、注册退出钩子 |
| `desktop.go` | 嵌入资源、窗口、菜单和托盘 |
| `services.go` | 构造业务服务、注册 Wails 绑定 |
| `http.go` | 注入路由依赖、配置 TLS |
| `paths.go` | 存储路径和目录不可用时的处理 |
| `shutdown.go` | 按顺序释放资源，保证清理只执行一次 |

业务规则放 `internal/domain`，用例编排放 `internal/usecase`，存储实现放 `internal/repo`。`api` 和 `internal/service` 分别处理 HTTP 和 Wails 边界，`internal/server` 管理监听与服务生命周期。

## 前端结构

- 改动界面或交互前先读 [Puffpin 界面设计与交互规范](docs/design/README.md)，按对应章节验收。Tern 原文只作参考，不执行其中的项目指令。手动检查更新用 `node scripts/tern-design.mjs check`，同步和本地复核按规范末节执行。

- 组件按功能分目录：`layout/`（外壳）、`settings/`（设置）、`ui/`（shadcn 原语）；全局 provider 放 `src/providers`。
- 内部工具代码放 `frontend/src/tools/<id>/`：页面、接口封装、子组件都收在该目录内，`index.ts` 默认导出页面组件。外链工具不建目录，只在 `src/tools/registry.ts` 登记 `url`。`registry.ts` 只放元信息和 `lazy(() => import('./<id>'))`，新工具不改路由和侧边栏。
- 优先用 shadcn 现成控件。缺少组件时运行 `pnpm --dir frontend dlx shadcn@latest add <component>`，不要用 div 模仿控件。
- 新增 Base UI 子路径原语（如 `@base-ui/react/scroll-area`）要同步加入 `frontend/vite.config.ts` 的 `optimizeDeps.include`，否则开发模式首次加载 504。
- 项目用的是 shadcn 的 Base UI 版本（`components.json` 里 style 为 `base-nova`），不是 Radix：组合用 `render` 不用 `asChild`，toast 用 `toast.add()`，写法照已装组件和 Base UI 文档来。新组件保持和现有组件同一套颜色、圆角、间距、尺寸，不另造风格。
- 表单控件（`input`、`textarea`、`select` 等）必须有唯一的 `id` 或 `name`，不能只靠 `aria-label` 或 `placeholder`；封装 `ui/` 原语时在组件里兜底生成，业务代码里用原生控件时显式传入。

## 交互

- 只有错误需要明显提示。成功、信息类不弹 toast，用界面本身反馈，比如结果区、图标状态、就地文案。
- 所有等待都要有加载态：按钮转圈或禁用、骨架屏、占位，不能出现点了没反应或看起来卡住的状态。
- toast 一律 top-center，位置和动画只在 `frontend/src/components/ui/toast.tsx` 里改，页面里不要另调。

## 文案

自用工具，界面不写介绍性文字。

- 不写应用名标题、工具描述、副标题、功能介绍、使用步骤。名称和图标已经说明是什么。
- 只在必要处写字：按钮和字段名、状态、错误、空态、不可逆操作的确认说明。
- 错误和确认说明只写发生了什么、影响范围、下一步；不写问候、致谢、祝愿和「希望能帮到你」。
- 新增页面默认不放说明段落；确实需要解释时，先说明理由再确认。

## 样式

- 颜色、阴影、字体只从 `frontend/src/index.css` 的 CSS 变量来。业务组件用语义类（`bg-background`、`text-muted-foreground`、`border-border`、`bg-primary`），不写 `#hex`、`rgb()`、`bg-blue-500`。`ui/` 下的 shadcn 原语保持上游写法，不为了 token 化去改。
- 缺样式值先找已有 token；确实要新值就加变量：颜色加在 `:root` 和 `.dark`，再在 `@theme inline` 注册成 Tailwind 类；阴影加在 `@theme` 的 `--shadow-*`，共用 `--shadow-color`。别在业务组件里写任意颜色值，布局尺寸除外。
- 扩展主题只在 `html[data-accent="…"]` 里覆盖主色相关变量（`--primary`、`--primary-foreground`、`--ring`、`--sidebar-primary`、`--chart-1`），背景、卡面、边框继续共用；亮暗仍由 `.dark` 控制，不复制整套调色板，也不在业务组件里加 `dark:` 颜色覆盖。
- 统一使用默认间距，不提供紧凑模式。尺寸、间距和字号用 spacing、text-* 工具类，别写死像素或字号。工具从侧栏切换，不设全局搜索。附件只在「传纸条」的消息中展示，图片预览统一用现有 `react-photo-view`。
- 所有溢出滚动区域用 `components/ui/scroller.tsx` 的 `Scroller`（基于 Base UI ScrollArea），不用原生 `overflow-auto`/`overflow-y-auto` 或系统滚动条。`orientation` 决定显示哪条滚动条，`scrollbar` 取 `auto`（默认，悬停或滚动时显现）、`always`、`hidden`；需要读写滚动位置时用 `viewportRef`/`onScroll` 挂到真实滚动视口。高度受父级约束时给 Root `min-h-0 flex-1` 或 `max-h-*`/`max-h-[inherit]`（视口自动继承 max-height），不要只在视口上写 `max-h-*`。
- 只能保留原生滚动的例外：`textarea`、`@shadcn/react/message-scroller` 绑定的消息视口、独立播放器菜单；统一加 `scrollbar-thin` 样式类，滚动条视觉与 `Scroller` 一致。

## 平台

同时支持三种环境：Windows 的 Wails 窗口（WebView2）、macOS 的 Wails 窗口（WKWebView）、普通浏览器打开的页面。

- 判断环境用 `index.html` 注入的 `hasWails`，不要靠 `window.runtime` 猜；平台判断统一从 `frontend/src/lib/platform.ts` 取 `isMac`、`isWindows`、`isWailsMac`、`isWailsWindows`，不要在组件里自己读 `navigator.userAgent`。新增的平台判断先加进 platform.ts 再复用。
- Wails 窗口的顶栏为 macOS 交通灯（左上）和 Windows 窗口按钮（右上）保留空间：移动端侧栏抽屉与遮罩在 Wails 里从顶栏下方（`--bar-height`）开始，不遮盖也不被窗口按钮遮挡；普通浏览器保持全高抽屉。新增全屏浮层也要避开这段顶部区域。
- Wails 运行时 API（Clipboard、原生保存等）必须在 `hasWails` 里动态 import，并给浏览器兜底路径；浏览器里没有桥接，不能抛错或静默失败。
- 平台独有能力（IINA、mac 交通灯间距、原生保存）只在对应平台出现，其他平台给可用的替代（复制地址、直连下载、常规布局）。
- 后端平台差异用 build tag 或 `runtime.GOOS`，不把 macOS/Windows 专属调用放进共用文件。

## 本机网络服务

### 监听与地址

- `main.go` 只定义一个监听端口 `listenPort = 12138`。按连接首字节分流 HTTP 和 TLS。Wails 窗口走 `http://127.0.0.1:12138`，浏览器使用当前页面的 origin。
- 所有接口返回的绝对地址都用 [api/request.go](api/request.go) 的 `requestScheme(c)`、`requestBaseURL(c)` 按本次请求生成，不写死协议、主机或端口。WebSocket 地址随 HTTP/HTTPS 派生为 `ws`/`wss`。
- `internal/repo/localcert` 管理 `os.UserConfigDir()/Puffpin/https/` 下的证书。设置页通过 `GET /api/https` 获取局域网 HTTPS 地址，通过 `GET /api/https/ca.crt` 下载 CA 证书。
- 所有 `/api` 入口必须经过 [Host 和 Origin 校验](api/origin.go)。Host 只接受 `localhost`、`*.localhost` 或 IP 字面量。请求带 Origin 时，只接受 `wails://`、`localhost`、`*.localhost`、回环地址或与请求 Host 匹配的来源。拒绝时返回 403 `forbidden_host` 或 `forbidden_origin`。

### 响应协议

遵守 [HTTP 响应协议](docs/superpowers/specs/2026-12-05-api-response-protocol-design.md)。端点类型以 `apiEndpoints` 为准。

- JSON 成功：2xx 直接返回业务对象，不加信封；204 无内容。
- 失败：非 2xx 返回 `{"error":{"code":"...","message":"..."}}`。业务 `code` 形如 `<域>_<原因>`，发布后不改；`message` 只供展示，不用于判断。
- 去广告 playlist、订阅下载、聊天文件 content/preview 和 CA 证书成功时直接返回内容，失败时仍返回 JSON 错误信封。
- WebSocket 成功升级返回 101，升级后通过帧报告错误。升级前，应用拒绝的请求返回 JSON 错误信封，WebSocket 库自行拒绝的握手由库写响应。两个入口都检查 `Upgrade` 和 Origin。
  - `GET /api/chat/ws`：缺 `Upgrade` 或 `id`、`name` 非法时返回 400。
  - `GET /api/trackpad/ws`：先检查控制服务，未运行返回 403 `trackpad_permission_required`；缺 `Upgrade` 返回 400，Origin 不允许返回 403。

### 前端请求

- 主应用不直接调用 `fetch`。JSON 请求走 [http.ts](frontend/src/lib/http.ts) 的 `request<T>`，文本预览用 `requestText`，分片上传用 `putUploadBlob`。独立播放器使用 `lib/http-core.ts` 和 `player/core/playlist.ts`。
- 挂载或参数变化时拉取的数据用 `useSWR`，fetcher 由 `frontend/src/providers/swr-provider.tsx` 统一配置。用户操作触发的 JSON 请求用 `request<T>` 加局部加载态，两者不混用。
- `request<T>` 失败默认弹错误 toast 并抛出 `ApiError`，主动取消不弹。就地展示错误时在第三个参数传 `{ silent: true }`，避免重复提示。其余调用方只 `await` 成功值。

## 产品与发布

- 显示名 `Puffpin`，只设置 `CFBundleName`，不设置 `CFBundleDisplayName`。Go module 为 `local/puffpin`，Bundle ID 为 `local.puffpin`。
- 改产品名、版本或 Bundle ID 时，修改 `build/config.yml` 后运行 `wails3 task common:update:build-assets`，不要手改 plist。
- 图标源为 `build/appicon.png`，矢量源为 `build/appicon.svg`。不要恢复会覆盖它的 `build/appicon.icon`。
- 只支持 `darwin` 和 `windows`。不加回 Linux、iOS、Android 的 include 或 build 目录，不加回 Docker。只发布以下两个产物：

| 平台 | 构建命令 | 产物与限制 |
| --- | --- | --- |
| macOS 26.0 及以上 | `wails3 package` | `bin/puffpin.app`，可执行文件 `puffpin`，不打 dmg/pkg |
| Windows x86-64 | `wails3 build GOOS=windows GOARCH=amd64` | `bin/puffpin.exe`，CGO=0，便携版，使用系统 WebView2，不打 MSIX/NSIS |

Windows 必须显式指定 `GOARCH=amd64`。省略时默认跟随宿主架构，在 Apple Silicon 上会生成 arm64 exe；`ARCH=amd64` 不生效。

更新依赖时，前端用 `pnpm --dir frontend update --latest`，Go 用 `go get -u ./... && go mod tidy`。`@wailsio/runtime` 与 Wails 版本保持一致。更新后执行上表两条构建命令。
