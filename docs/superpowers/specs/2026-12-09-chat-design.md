# 局域网聊天：传输层设计

状态：已实施（2026-12-09）

## 意图

Unfurl 的局域网聊天使用同一个单房间 WebSocket：同一网段的设备连接 `ws://<本机IP>:12138/api/chat/ws`，互发文字和文件消息。本文规定传输、成员和连接生命周期；页面行为见聊天 UI 文档，文件上传见文件传输文档。

## 目标

- 后端提供完整可用的单房间 WS 端点，多人连上能实时收发文本，能看到成员上下线。
- 前端连接模块负责建连、断线重连、收发回调和状态回调；聊天页与右下角连接状态点共用这份状态。
- 后端把 `coder/websocket` 提为直接依赖；前端只新增 `nanoid`，因为局域网 `http://` 不是安全上下文，`crypto.randomUUID` 不存在。
- 服务端收到消息就广播，不留任何副本：不落盘、不缓存、不回放。重启、重连、断线期间的消息都看不到；客户端仅在本次运行保留最近 200 条。

## 非目标

- 不做完整成员页；成员只出现在右下角状态点的面板里。
- 连接在应用入口建立，所以每个打开的页面都是一个成员、占一个名额；没有退出入口（要断只能关页面）。
- 不支持多房间、私聊、历史消息、已读回执、设备发现（mDNS）；文件传输由独立设计规定。
- 不做账号体系。身份是前端生成的 ID，昵称只是显示名，同网段任何人都能进。

## 约束

- 复用现有 `:12138` 服务与 gin 路由。`http.Server` 只有 `ReadHeaderTimeout`，不要加 `ReadTimeout`/`WriteTimeout`，否则 WS 长连接会被掐断。
- WS 不走 CORS，`api/cors.go` 对握手无效；Origin 校验由 `coder/websocket` 的 `Accept` 自己做。
- 新增 `/api` 路由必须登记进 `api/protocol_test.go` 的 `apiEndpoints`。
- 连接来自 `http.Server` hijack，`Shutdown` 不会关闭它们，退出时必须显式关闭 Hub。
- gin 的 `recoveryMiddleware` 在连接升级后写不出 500，WS handler 内部要自己 recover。
- 前端连接和消息处理使用 Vitest 覆盖，不依赖临时调试脚本作为长期验证手段。

## 依赖

WebSocket 使用 `coder/websocket`，具体版本以 `go.mod` 为准；前端身份 ID 使用 `nanoid`。消息使用 JSON text frame。

## 实现决定

### 传输

- 端点：`GET /api/chat/ws?id=<ID>&name=<昵称>`，挂在 `api/ws.go`，由 `registerChatRoutes` 注册。
- `id` 是身份，由前端生成并缓存：`8..64` 位，只允许字母、数字和 `-`，不合法返回 400。服务端不生成、不替换，身份只认前端给的这个值。
- `name` 是显示名：`1..24` 个字符（按 rune 计），首尾空白裁掉后为空则拒绝。
- WebSocket 的 Origin 校验与其它 `/api` 路由共用 `api/origin.go` 的 `originAllowed`；Wails 窗口的 origin 与请求 Host 不同源（macOS 是 `wails://`，Windows 是 `http://wails.localhost`），通过白名单放行后才交给 `Accept`。Host 也必须是本机地址或 IP 字面量，否则在路由前被拒。
- 读上限 `8 KiB`，文本上限 `2000` rune，超长的连接由库以 `StatusMessageTooBig` 断开。
- 心跳：每条连接一个 goroutine，每 30s `conn.Ping(ctx)`，超时 5s；失败立即 `Leave` 并关闭连接。
- 握手阶段的失败用现有协议信封：没有 `Upgrade` 头或名字非法返回 400 `CodeBadRequest`。满员不在握手阶段拒绝——浏览器的 WebSocket API 拿不到握手响应的状态码，400 和 503 在页面里都只是 `error` 加 `close 1006`。所以先 `Accept`，再发一条 `chat_full` 错误帧并 `Close(4001)`，前端才能把「满员」和「网络断了」分开。

### 消息协议

服务端 → 客户端：

```json
{"type":"welcome","self":{"id":"a1b2","name":"张三"},"members":[{"id":"a1b2","name":"张三"}]}
{"type":"members","members":[...]}
{"type":"message","kind":"text","id":"...","from":{"id":"a1b2","name":"张三"},"text":"你好","ts":1765300000000}
{"type":"message","kind":"file","id":"...","from":{"id":"a1b2","name":"张三"},"file":{"name":"截图.png","size":184320,"mime":"image/png","url":"/api/chat/files/abc/content"},"ts":1765300000000}
{"type":"pong"}
{"type":"error","code":"chat_full","message":"房间已满"}
```

客户端 → 服务端三种：

```json
{"type":"message","kind":"text","text":"你好"}
{"type":"message","kind":"file","fileId":"..."}
{"type":"ping"}
{"type":"rename","name":"新名"}
```

`kind` 是消息类型：下行有 `text` 和 `file`，上行接受 `text` 与 `file`，其他值回 `chat_bad_message`。

`rename` 只改现有连接的显示名：服务端校验 1–24 字，更新 Hub 里这条连接的名字并广播新的成员表；不重连、不新建连接。改完之后这条连接发出的消息和成员表都用新名字。已被顶替的旧连接改名无效。

文件消息的形状是 `{"kind":"file","file":{"name","size","mime","url"}}`：`name` 是原始文件名，`size` 是字节数，`mime` 是上传时的类型，`url` 是下载地址。字段约束和分片上传协议见 `2026-12-19-chat-file-transfer-design.md`。

`id`、`from`、`ts` 一律由服务端生成，不信任客户端。`ts` 是 `UnixMilli`。

### Hub

`internal/usecase/chat.Hub`：

- `map[string]*peer` 加 `sync.Mutex`，`Join`、`Leave`、`Broadcast`、`Members`、`Close`。
- 身份是 ID，不是连接，也不是昵称。同一个 ID 重连时顶替旧连接：旧连接收到 `Close(4002, "replaced")`，成员表里始终只有一条，消息里的 `from.id` 也不变。
- Hub 只记 `id → (Conn, 名称)`，`Conn` 是 `Send`/`Close` 两个方法的接口。每条连接的发送队列（cap 32）、写 goroutine 和 5s 写超时都在 `api` 层的 `wsConn` 里，Hub 不 import 任何 WS 库。
- 广播持锁复制成员快照，对每个成员做非阻塞发送；队列满说明对方卡住，直接断开并移出，不阻塞其他人，关闭码用标准码 `1008`。消息本身不存副本，广播完就丢。
- 读循环跑在 handler goroutine 里，读出错就 `Leave` 并关闭连接。
- 昵称只用于显示，后端原样广播，不去重、不加后缀。昵称可以重复，区分靠 ID；改昵称走 `rename` 帧，不重连。
- 连接数上限 20，按 `id` 计。局域网小工具，上限是防误连，不是防攻击。
- 心跳失败立即 `Leave` 并关闭连接，不留要等三十多秒才消失的幽灵成员。

### 与现有分层

- `internal/domain/chat`：`Member` 和 ID、昵称的校验规则，无 IO、无框架引用。帧类型（DTO）留在 `api` 层。
- `internal/usecase/chat`：Hub 和 `Conn` 接口，只依赖 domain；它把 `Member`、`ValidID`、`ValidName` 重新导出，`api` 只 import 这一个包。
- `api/ws.go`：升级、参数解析、JSON 编解码、错误码映射。`api.Deps` 增加 `Chat *chat.Hub`。
- `main.go`：创建 Hub，传给 `api.NewRouter`，`shutdownHTTP` 里先 `hub.Close()`，留 100ms 让关闭帧发出，再 `httpServer.Shutdown`。

### 前端连接模块

两个文件，都不依赖 React、不渲染任何东西：

- `frontend/src/lib/chat.ts`：`createChat` 工厂，一条连接的全部状态机。
- `frontend/src/lib/chat-session.ts`：应用级单例，`startChat()` 在 `main.tsx` 启动时调用一次，和当前路由无关；对外提供 `sendChatMessage`、`sendChatFile`、`startChat`、`restartChat`。
- `frontend/src/lib/chat-store.ts`：zustand store，保存 `state`、`error`、`members` 和 `entries`，状态点和聊天页共读这一份。
- `frontend/src/components/layout/chat-status.tsx`：右下角状态点，挂在 `AppShell` 里。

```ts
export type ChatState = 'connecting' | 'open' | 'reconnecting' | 'closed'
export type ChatMember = { id: string; name: string }
export type ChatFile = { name: string; size: number; mime: string; url: string }
export type ChatMessage =
  | { id: string; from: ChatMember; ts: number; kind: 'text'; text: string }
  | { id: string; from: ChatMember; ts: number; kind: 'file'; file: ChatFile }
export type ChatError = { code: string; message: string }

export function createChat(options: {
  name: string
  onMessage: (message: ChatMessage) => void
  onMembers: (members: ChatMember[]) => void
  onState: (state: ChatState, error?: ChatError) => void
}): { send: (text: string) => boolean; sendFile: (fileId: string) => boolean; rename: (name: string) => void; close: () => void }
```

- URL：`API_BASE.replace(/^http/, 'ws')`，拼 `/api/chat/ws`，`id` 和 `name` 都 `encodeURIComponent`。`API_BASE` 已经区分 Wails 回环与浏览器 `location.origin`，不要另写。
- `id` 用 `nanoid` 的自定义字母表生成 12 位小写字母数字，存在 `localStorage` 的 `user:id`，跨会话稳定。不用 `crypto.randomUUID()`：局域网用 `http://<IP>:12138` 打开时不是安全上下文，那个 API 不存在。
- 默认昵称 `设备-` 加 ID 前 4 位，存在 `user:name`；昵称在设置里改，`rename` 帧只改显示名，ID 不变。
- `rename(name)`：更新本地记录，连接打开时发 `rename` 帧；没连上只改本地，下次建连用新名字。
- 重连：1s 起，翻倍，封顶 10s，不设次数上限，一直试到成功；只有收到 `chat_full` 错误帧或关闭码 `4002`（同一身份在别处连上）才停止并把状态置为 `closed`，由调用方决定是否重试。非 `chat_full` 的错误帧只更新错误，不改连接状态——服务端回完错误帧不会断连。
- 心跳：每 15s 发一条 `{"type":"ping"}`，收到任何帧把漏回计数清零；连续两次漏回 pong 才主动 `close()`，交给重连逻辑。不能用墙钟超时判断：后台标签页的定时器会被浏览器节流，回调可能晚几十秒才来。服务端的 30s WS ping 浏览器会自动回 pong，JS 看不到，所以应用层心跳单独存在。
- 错误不弹 toast：连接异常全部经 `onState` 交给调用方，预期的底层异常（存储不可写、帧解析失败、发送失败）用 `console.warn` 带原始错误记录，模块本身不带交互。
- 组件卸载式关闭：`close()` 主动断开、取消重连定时器、状态置 `closed`，不再重连。

### 右下角状态点

固定右下角 `fixed right-3 bottom-3`，只渲染一个 `size-2` 的圆点，不写任何文字：

- 已连接：绿色（`--status-online`）。
- 连接中：灰色（`--muted-foreground`）。
- 重连中：警告色（`--status-warning`），整个退避重试期间保持这个颜色，不会在连接中/重连中之间闪。
- 已断开：危险色（`--destructive`）。

点击圆点打开 Popover：状态文案、「其余成员」和人数、错误原因，以及 `closed` 时的「重新连接」按钮。自己不出现在列表里，状态行也不显示自己的昵称。不弹 toast，状态变化只体现在颜色上。

### 页面边界

- 不做完整成员页；成员只出现在状态点面板里。
- 不做局域网 IP 清单展示和服务端消息持久化。
- 非回环访问时隐藏侧边栏或其他工具不属于聊天传输范围。

## 客户端与文件消息

- 客户端消息写入 store，本次运行保留最近 200 条；连接模块不再保留订阅器。
- `members` 帧只携带成员快照，不追加「加入了聊天 / 离开了聊天」系统提示。
- 上行文件消息使用 `kind: "file"` + `fileId`，`createChat` 句柄提供 `sendFile(fileId)`。
- 下行 `file.url` 只发 `/api/chat/files/<id>/content` 相对路径，前端按当前 `API_BASE` 拼完整地址，避免 HTTPS 页面拿到发送端的 http 地址。
- `/api/chat/ws` 成功升级为 101；握手前的错误使用 JSON 错误信封，升级后的错误走 WS 帧。
