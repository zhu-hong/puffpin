# 审查问题落地 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 2026-12-19 代码审查里可落地的安全、性能、正确性、前端渲染和文档问题逐项修掉，并补上对应的回归测试。

**Architecture:** 不改既有分层：`api` 只做协议和来源校验，`internal/usecase` 管业务，`internal/repo` 管存储；前端只在现有组件边界内改订阅粒度和清理逻辑。安全改动集中在请求入口一个白名单，性能改动集中在锁粒度、缓存和打包拆分。

**Tech Stack:** Go 1.26 / gin / coder-websocket；React 19 + TypeScript + Vite 8 + SWR + zustand；vitest。

**Spec:** 无独立 spec，依据是 2026-12-19 的只读审查结论与仓库 `AGENTS.md`。

## Global Constraints

- 只做 macOS 与 Windows，不新增平台分支。
- 错误不忽略：继续抛，或 `console.warn`/`console.error` 带原始错误；Go 同理。
- `/api` 响应协议不变：成功 2xx + 业务对象，失败非 2xx + `{"error":{"code","message"}}`；新增错误码同步登记 `api/protocol_test.go` 的 `apiEndpoints`/`protocolCodes` 结构。
- 改前端代码后跑 `cd frontend && pnpm format`，并保证 `pnpm typecheck`、`pnpm test` 零告警。
- Go 改动跑 `go vet ./...` 与 `go test ./...`；告警当错误。
- 所有接口生成的绝对地址仍按请求主机派生，不写死地址。
- 本轮结束前完成一次全量验证并提交到 `quality-review-fixes` 分支。

## Review Focus

- 浏览器从 Wails 窗口、局域网 HTTP/HTTPS 页面、Vite 开发页三种入口请求 API，都应继续可用。
- 非法 Host 或 Origin 的请求在路由前被拒，且返回 JSON 错误信封。
- 并发上传分片时 `Status`/`Open` 不被磁盘写阻塞。
- 下载端对端存活但不发字节时，任务会失败并释放保存路径。
- 文档回写后，搜索旧签名/旧字段不应再命中过时结论。

---

### Task 1: 请求来源白名单（Host + Origin + CORS + WebSocket）

**Files:**
- Modify: `api/cors.go`、`api/router.go`、`api/ws.go`、`api/trackpad.go`、`api/protocol.go`
- Create: `api/origin.go`、`api/origin_test.go`
- Test: `api/router_test.go`、`api/adblock_test.go`、`api/trackpad_test.go`、`api/*_test.go`

**Interfaces:**
- `hostAllowed(host string) bool`：localhost、`*.localhost`、wails.localhost、或 IP 字面量。
- `originAllowed(r *http.Request) bool`：空 Origin 放行；`wails://`、loopback/localhost、`*.localhost`、或与 `r.Host` 同 host。
- `CodeForbiddenOrigin = "forbidden_origin"`、`CodeForbiddenHost = "forbidden_host"`。

- [ ] Step 1: 写 `api/origin_test.go` 表驱动测试：允许 loopback / LAN IP / `wails.localhost` 的 Host；拒绝 `evil.example`；`Origin: http://evil.example` 拒绝；`Origin: wails://wails` 放行；`Origin: http://localhost:9245` 放行；同 host 放行。
- [ ] Step 2: 跑 `go test ./api -run 'TestHostAllowed|TestOriginAllowed'`，确认测试先失败（函数未定义）。
- [ ] Step 3: 实现 `api/origin.go`，`corsMiddleware` 在 Origin 有值时回显 Origin + `Vary: Origin`，非法 Origin 返回 403 信封；新增 host 中间件挂到 `engine.Use` 最外层（recovery 之后）；chat WS 去掉 `InsecureSkipVerify` 的放行注释前先做 `originAllowed` 校验；trackpad 的 `websocketOriginAllowed` 委托 `originAllowed`。
- [ ] Step 4: 现有测试里 `httptest.NewRequest` 统一换成设置 `Host=127.0.0.1:12138` 的 helper；把期望 `Access-Control-Allow-Origin == "*"` 的断言改成回显 / 无 Origin 时为空；trackpad 外来源测试改期望 `forbidden_origin`。新增 router 级测试：合法 Origin 的 204 预检、非法 Origin 的 403、非法 Host 的 403。
- [ ] Step 5: 跑 `go test ./api`；提交 `fix(api): 收紧本机 API 的 Host 与 Origin 白名单`。

### Task 2: 文件上传并发与 blob 查找

**Files:**
- Modify: `internal/usecase/chatfile/service.go`、`api/chatfiles.go`、`api/subscriptions.go`、`internal/repo/filestore/store.go`
- Test: `internal/usecase/chatfile/service_test.go`、`internal/repo/filestore/store_test.go`、`api/chatfiles_test.go`

**Interfaces:**
- `uploadSession.writeMu sync.Mutex`；`WriteChunk` 锁顺序：`s.mu` 查会话 → 释放 → `session.writeMu.Lock()` → `s.mu` 复验 + 写前状态 → 释放 → `store.WriteUploadAt` → `s.mu` 提交 `Received[index]`。
- `readChunkBody(body, contentLength, limit)` 在 `ContentLength` 可用时预分配。
- `Store.blobMu sync.RWMutex` + `blobIndex map[string]string`，`findBlobPath` 命中缓存路径则 `os.Stat`，miss 时扫目录重建索引；`PromoteUpload`/`ClearBlobs`/`BlobUsage` 同步维护。
- JSON 请求体上限 1 MiB（`http.MaxBytesReader`）。

- [ ] Step 1: 写失败测试：`blockingWriteStore` 的 `WriteUploadAt` 阻塞到 channel 关闭，启动 `WriteChunk` 后 100ms 内 `Status` 必须返回；再写 `TestWriteChunkSurvivesConcurrentCancel`（写入中 Cancel，最终返回 ErrUploadNotFound、状态不脏）。filestore 写 `TestFindBlobPathRebuildsAfterClear`。
- [ ] Step 2: 跑 `go test ./internal/usecase/chatfile ./internal/repo/filestore`，确认新测试失败。
- [ ] Step 3: 实现上面的接口；`service_test.go` 的 `memStore` 加 `sync.Mutex` 保护（去掉全局锁后测试替身会被并发访问）；`api/chatfiles.go` 的 `io.ReadAll` 改用预分配读取；三个 `ShouldBindJSON` 前加 1 MiB 体限制。
- [ ] Step 4: `go test -race ./internal/usecase/chatfile ./internal/repo/filestore ./api`，再 `go test ./...`；提交 `perf(chatfile): 缩小上传锁粒度并索引 blob 路径`。

### Task 3: Vite 分包与设置分区懒加载

**Files:**
- Modify: `frontend/vite.config.ts`、`frontend/src/components/settings/registry.tsx`、`frontend/src/components/settings/settings-dialog.tsx`
- Test: 构建产物检查

**Interfaces:**
- 删除 `vendor` 兜底组与 `base-ui` 强制组；保留 `react`、`wails`、`tanstack`。
- `SettingsSection.component: ComponentType | LazyExoticComponent<ComponentType>`，四项改 `lazy(() => import('./sections/...'))`；内容区 `<Suspense fallback={<设置骨架/加载占位>}>`。

- [ ] Step 1: 先构建并记录现状：首屏 `index.html` 的 vendor 含 dnd-kit；改配置后重跑 `cd frontend && pnpm build`，确认 `index.html` 不再引用含 `DndContext`/`PhotoView`/`QRCode` 的分块。用 `grep -l` 核对。
- [ ] Step 2: 实现 lazy 分区 + Suspense 占位；`pnpm typecheck` 确认类型通过（类型不兼容就调整类型声明，不放宽 tsconfig）。
- [ ] Step 3: `pnpm test`、`cd frontend && pnpm format`；提交 `perf(web): 拆分首屏依赖并把设置分区改为按需加载`。

### Task 4: 去广告播放列表短期缓存 + singleflight

**Files:**
- Modify: `internal/usecase/adblock/service.go`、`main.go`、`main_test.go`
- Test: `internal/usecase/adblock/service_test.go`

**Interfaces:**
- `func New(source PlaylistSource, launcher Launcher, opts ...Option) *Service`；`func WithPlaylistCacheTTL(ttl time.Duration) Option`。
- `Service.filter` 包装为带 TTL 的结果缓存（`map[string]cacheEntry`，最多 32 条）+ 同一 URL 的并发合并（`inflight map[string]*call`，`done chan struct{}`）。
- main 组装传 `adblock.WithPlaylistCacheTTL(3 * time.Second)`；不传 option 的测试保持无缓存。

- [ ] Step 1: 写失败测试：同一 URL 连续两次 `Playlist` 只触发一次 `Fetch`（TTL 内）；TTL 过期后再次 Fetch；并发两次只 Fetch 一次。
- [ ] Step 2: 跑 `go test ./internal/usecase/adblock` 看失败。
- [ ] Step 3: 实现 Option、缓存、singleflight；缓存 key 用 `parseSourceURL` 规范化后的 URL；错误不缓存，等待者与发起者拿到同一个错误；`now` 可注入测试。
- [ ] Step 4: `go test ./internal/usecase/adblock ./api ./...`；提交 `perf(adblock): 合并并发抓取并缓存过滤后的播放列表`。

### Task 5: 关闭流程、Accept 重试与 IdleTimeout

**Files:**
- Modify: `main.go`、`internal/server/autotls.go`、`internal/server/server.go`
- Test: `internal/server/server_test.go`

**Interfaces:**
- `shutdownHTTP` 用 `sync.Once` 包住；`main` 在 `app.Run()` 返回错误时先 `shutdownHTTP()` 再 `log.Printf` + `os.Exit(1)`。
- `autoTLSListener.acceptLoop` 对 `net.Error.Temporary()` 指数退避（5ms 起、上限 1s）重试，其余错误维持现状。
- `http.Server.IdleTimeout = 120 * time.Second`。

- [ ] Step 1: 写失败测试：注入首轮返回 temporary 错误的 listener，`net.Dial` + 写 HTTP 请求后应收到响应（监听器没有被关掉）；断言 `New(...).httpServer.IdleTimeout == 120s`。
- [ ] Step 2: 跑 `go test ./internal/server` 确认失败。
- [ ] Step 3: 实现三处改动。
- [ ] Step 4: `go test ./internal/server .` 通过；提交 `fix(server): 修复退出清理并容忍瞬时 Accept 错误`。

### Task 6: 下载读空闲超时

**Files:**
- Modify: `internal/usecase/chatfile/download.go`
- Test: `internal/usecase/chatfile/download_test.go`

**Interfaces:**
- `downloadIdleTimeout = 60 * time.Second`（包级变量，测试可覆盖为几十毫秒）。
- 每个任务用 `context.WithCancel(d.ctx)`；`time.AfterFunc(downloadIdleTimeout, ...)` 看门狗，每读到字节就 `Reset`；到期取消请求，错误消息为「下载超时：长时间没有收到数据」；`Close` 仍显示「下载已取消」。

- [ ] Step 1: 写失败测试：fake source 返回的 body 一直阻塞到 ctx 取消，`downloadIdleTimeout` 设 50ms；等事件，断言 `failed` 且消息说明超时，`active` 路径被释放后可以再次 `Start` 同路径。
- [ ] Step 2: 跑 `go test ./internal/usecase/chatfile -run Download` 看失败。
- [ ] Step 3: 实现看门狗；读循环里每次 `n>0` 重置计时器；`ctx` 传入 `source.Get` 和读取；区分「下载已取消」与超时。
- [ ] Step 4: `go test ./internal/usecase/chatfile`；提交 `fix(chatfile): 下载长时间无数据时超时释放路径`。

### Task 7: 订阅存储持久化、并发 Add、M3U 转义

**Files:**
- Modify: `internal/repo/subscriptions/store.go`、`internal/usecase/subscription/service.go`
- Test: `internal/repo/subscriptions/store_test.go`、`internal/usecase/subscription/service_test.go`

**Interfaces:**
- `Store.write`：写临时文件后 `Sync()` 再 `Close`，再 `Rename`；失败清理临时文件。
- `subscription.Service` 增加 `addMu sync.Mutex`，`Add` 全程串行（查重 → fetch → Put 在同一把锁内）。
- 包级 `episodeNameReplacer = strings.NewReplacer("\r", " ", "\n", " ")`。

- [ ] Step 1: 写失败测试：并发两个 `Add` 同一 URL（fetch 用 channel 卡住第一个）只留下一条；`renderM3U` 对集名的换行结果不变。
- [ ] Step 2: 跑 `go test ./internal/usecase/subscription ./internal/repo/subscriptions` 看失败。
- [ ] Step 3: 实现三处；write 路径用现有测试覆盖失败分支。
- [ ] Step 4: `go test ./...`；提交 `fix(subscriptions): 串行化新增并保证写入落盘`。

### Task 8: 并发与锁的小修

**Files:**
- Modify: `internal/usecase/chat/hub.go`、`api/ws.go`、`internal/usecase/chatfile/service.go`、`internal/repo/filestore/store.go`、`internal/usecase/trackpad/service.go`
- Test: 对应 `_test.go`

**Interfaces:**
- 慢客户端被移出成员后，同一连接不能再广播（`Broadcast` 校验发送者仍是成员，或让发送方拿到 dropped 信号退出读循环）。
- `Complete` 校验结束重新加锁后若 `s.records[id]` 已不存在，返回 `ErrUploadNotFound`（其余记录照常收紧到 Ready）。
- `ClearBlobs` 只把删除成功的文件计入 freed；`entry.Info()` 错误进入 `errors.Join`。
- `trackpad.Service.Handle` 不在持 `s.mu` 时调用会 sleep 的输入注入（按会话锁与输入调用分离；`releaseAllLocked` 中 `MouseUp` 失败时保留 `pressed`）。

- [ ] Step 1: 分别写失败测试：慢客户端完成后新消息不再广播；`Complete` 校验中被 Cancel 返回 ErrUploadNotFound；`ClearBlobs` 部分失败时 freed 少于字节总和；`MouseUp` 失败后状态保留。
- [ ] Step 2: 跑对应包测试确认失败。
- [ ] Step 3: 实现四处小修（不扩大接口）。
- [ ] Step 4: `go test ./...`（含 `-race` 的相关包）；提交 `fix: 收紧并发路径的边界条件`。

### Task 9: 聊天前端渲染与侧栏拖拽

**Files:**
- Modify: `frontend/src/tools/chat/message-list.tsx`、`chat-page.tsx`、`message-text.tsx`、`file-media-bubble.tsx`、`composer.tsx`、`upload-row` 相关文件；`frontend/src/lib/chat-file-store.ts`；`frontend/src/components/layout/app-shell.tsx`
- Test: `pnpm typecheck`、`pnpm test`、现有 store 测试

**Interfaces:**
- 消息项按 `message.id` 为 key，`React.memo` 包住消息行；`resendMessage` 改用 `useChatStore.getState()` 取最新 entries，去掉 `entries` 依赖；每个 `UploadRow` 按 id 订阅 `uploads.find(t => t.id === id)`，Composer 只订阅 id 列表；`patchUpload` 对未变任务保持引用。
- 拖拽侧栏：pointermove 只更新 CSS 变量（`document.documentElement.style` 或 sidebar ref），`pointerup` 提交一次 `setSidebarWidth` + 写 localStorage；补 `setPointerCapture`、`pointercancel`、卸载清理。

- [ ] Step 1: 先写 stores 的单测（`patchUpload` 不改其它任务引用；`useChatFileStore.getState().uploads.filter` 只变目标）并跑失败。
- [ ] Step 2: 改消息列表 memo、resend 依赖、UploadRow 订阅。
- [ ] Step 3: 改 app-shell 拖拽为 DOM 写入 + 提交一次，补 pointercancel/capture/清理。
- [ ] Step 4: `pnpm typecheck && pnpm test`、`pnpm format`；提交 `perf(chat): 缩小消息与上传进度的重渲染范围`。

### Task 10: 触摸板与播放器的性能小修

**Files:**
- Modify: `frontend/src/tools/trackpad/glow-cursor.tsx`、`keyboard-sheet.tsx`、`frontend/src/player/menus/episode-menu.ts`
- Test: `pnpm typecheck`、`pnpm test`

**Interfaces:**
- `glow-cursor` 缓存 `getBoundingClientRect()`（ResizeObserver/scroll 时更新），在 `prefers-reduced-motion: reduce` 时停用动画（可保留 `enabled=false` 分支）。
- `useKeyboardViewport` 仅在 sheet 打开时挂监听。
- 选集菜单只在打开时构建池并按当前过滤结果增量隐藏（不改变「不截断」的 UX）。

- [ ] Step 1: 先写/改可测的小函数测试（`episode-selection` 保持结果一致；`prefers-reduced-motion` 用 stub 测试若抽成纯函数）。
- [ ] Step 2: 实现三处。
- [ ] Step 3: `pnpm typecheck && pnpm test`、`pnpm format`；提交 `perf(trackpad): 减少高频路径开销`。

### Task 11: 前端一致性小修

**Files:**
- Modify: `frontend/src/tools/bf-adblock/bf-adblock.tsx`、`bf-subscriptions/bf-subscriptions.tsx`、`frontend/src/lib/http.ts`、`frontend/src/components/settings/sections/https-section.tsx`、`frontend/index.html`、`frontend/src/tools/chat/message-drag.ts`、`frontend/src/hooks/use-mobile.ts`、`frontend/src/lib/chat-upload.ts`
- Test: `pnpm typecheck`、`pnpm test`

**Interfaces:**
- 两个 bf 工具改用 `lib/clipboard.ts` 的 `copyText`。
- `request` 的 `aborted` 不再弹 toast。
- https-section 改 silent + 就地错误。
- 空 catch 补 `console.warn(..., error)`；`useIsMobile` 用惰性初始化。
- 上传重试进度取历史最大值；complete 自动重试；`retryable` 排除 507。

- [ ] Step 1: 更新 `chat-upload.test.ts` 断言：进度不回退、complete 网络失败自动重试、507 不重试。
- [ ] Step 2: 实现各小修；`pnpm format`。
- [ ] Step 3: `pnpm typecheck && pnpm test`；提交 `fix(web): 统一兜底路径并修正提示与重试细节`。

### Task 12: 文档与配置回写

**Files:**
- Modify: `docs/superpowers/specs/*.md`、`README.md`、`AGENTS.md`、`build/windows/Taskfile.yml`、`Taskfile.yml`

**Interfaces:**
- 只改与已实现行为矛盾的内容；每份 spec 顶部「状态：已实施」保留。

- [ ] Step 1: 回写 chat 传输层（文件帧、文件 URL、删除「上传协议还没设计」）、API 协议（`request<T>` 三参 + silent、删过程内容、补 raw 端点例外清单）、订阅 spec（三参构造、分组名「暴风资源」、version 2、List 不排序）、chat-ui/signal-field/chunkSize/player 版本等事实错误。
- [ ] Step 2: 补 README 最小上手信息；修 AGENTS 三处失准；Windows `package` 任务不再默认产出 NSIS（与「只出便携 exe」对齐）。
- [ ] Step 3: `git diff --check`；提交 `docs: 回写已实施的设计并修正失准约定`。

### Task 13: 前端状态机测试补齐

**Files:**
- Create: `frontend/src/lib/chat.test.ts`、`frontend/src/lib/chat-hash.test.ts`
- Test: 上述两个文件

**Interfaces:**
- 用 fake timer + mock WebSocket 覆盖重连退避、心跳超时、4002 顶替、chat_full、握手期改名补帧、close 清理。
- 用 mock Worker 覆盖 `chat-hash` 取消与 onerror。

- [ ] Step 1: 写测试，先跑失败/覆盖当前行为（如已通过则记录为行为保护）。
- [ ] Step 2: 跑 `pnpm test`；提交 `test(web): 覆盖聊天连接状态机与哈希 worker`。

---

## 本轮不做的项目（需要产品决定或实测）

- 原图缩略图端点：文件预览 spec 明确 v1 不加字段/端点，要新增 API 与图片处理管线。
- 下载任务取消 UI：需要给下载事件补 taskId、改 store、wails3 重新生成 bindings，本轮只做读空闲超时。
- 动态重签 HTTPS 证书：需要网络变更监听与 cert 重签策略。
- 触摸板 WebGL 流体在真机上的开销：需要真机测量后再决定默认 quality。

## Final Verification

- `go vet ./... && go test ./...`
- `cd frontend && pnpm typecheck && pnpm test && pnpm format`
- `cd frontend && pnpm build`（核对首屏分块）
- 检查 `git status` 仅含本轮改动，`git diff --stat` 复核。
