# 本机 HTTP 响应协议设计

日期：2026-12-05
状态：已实施（2026-12-05）

## 1. 意图与原因

Unfurl 的前端通过本机 HTTP 服务调用后端：Wails 窗口走回环，浏览器页面用它自己的 origin，不走 Wails bindings。所有 JSON 请求经 `frontend/src/lib/http.ts` 的 `request<T>`，统一处理超时、错误信封和错误提示。

早期版本的约定写在 `frontend/src/tools/bf-adblock/api.ts` 里，code 被丢掉，`/api` 下的 404、405 还会落进前端资源处理器。本协议是为消除这些缺口而定的。

## 2. 目标 / 非目标 / 反目标

目标

- 一份写在 `api` 包里、能被测试守住的响应协议。
- 前端一个 `request<T>` 覆盖所有 JSON 端点，`code` 能带出去供调用方分支。
- 例外端点（如 playlist）有明确规则和登记，不靠口口相传。
- `/api` 下的 404、405 也返回 JSON 错误信封。
- 前端拦截器加超时，不再无限等上游。

非目标

- 不做 API 版本协商、不做鉴权、不做幂等键、不做分页规范。
- 不把前端改成 Wails bindings。
- 不给成功响应加统一信封。
- 不引入 axios 之类的 HTTP 库。

反目标（实现了也算失败）

- 为了"统一"给每个 handler 套三层 `{code,message,data}`，前端每个调用点多一层解包。
- 例外端点只靠"开发者记得"，没有测试护栏，下一个新接口静默逃过协议。
- 前端 catch 之后只拿到一句拼出来的中文文案，想按错误类型做不同处理时只能去正则匹配 message。

## 3. 已确认的决策

| 决策 | 结论 | 谁定的 |
| --- | --- | --- |
| 成功响应形状 | 裸业务对象，不加信封；2xx 即成功，204 表示无内容 | 用户（2026-12-05，三选一里选了裸对象） |
| playlist 等流端点的区分方式 | 不改路由结构，留在 `/api/bf/adblock/playlist`；例外在测试里登记，不引入路径前缀体系 | 用户（原话："不需要特殊路由来区分，前端开发者知道即可"） |
| 错误码是否加域前缀 | 加，`adblock_bad_url` 这种形式 | 我（前端还没消费 code，现在改零成本；多工具后无前缀的 `bad_url` 会撞） |
| 协议版本 | 不加版本头、不做协商；破坏性变更直接换路径（如 `/api/v2/`） | 我（前后端同包发布，版本协商没有消费方） |
| 前端超时 | 35 秒 | 我（analyse 最坏两次上游拉取，每次 15 秒，见 `main.go` 的 `playlistTimeout`） |
| OPTIONS 预检 | `corsMiddleware` 提到 `engine.Use`，在路由分派前应答 | 我（gin 开启 405 后，`OPTIONS /api/bf/subscriptions` 会精确命中已注册路径、被判方法不匹配直接返回 405，`NoRoute` 里的预检分支执行不到，跨源 POST 当场失败。实测确认） |

## 4. 设计

### 4.1 适用范围

协议覆盖 `/api/**` 下的所有响应，不绑定具体主机。

协议不覆盖：`/healthz`（200 空 body，给启动检查用）、`/favicon.ico`、前端页面资源、`NoRoute` 落给前端处理器的非 API 路径。

### 4.2 成功响应

| 情况 | 状态 | Content-Type | body |
| --- | --- | --- | --- |
| 有数据 | 200（或 201） | `application/json` | 业务对象本身 |
| 无数据 | 204 | 无 | 空 |

判定只看状态码。2xx 之外的任何响应都不得被调用方当成业务数据。

### 4.3 错误响应

所有非 2xx 的 JSON 端点统一返回：

```json
{"error":{"code":"adblock_bad_url","message":"url must be http(s)://..."}}
```

- `code` 是稳定标识，调用方按它分支。命名 `<域>_<原因>`，发布后不改。
- `message` 是给人看的一句话，调用方可直接展示。**不保证稳定**，不要拿它做判断。
- `message` 可以带诊断信息（上游状态码、重定向次数），因为这个服务的消费方就是本机用户本人。
- 空 body 的非 2xx 视为协议违规，调用方使用兜底文案。

错误码表：

| code | HTTP | 场景 |
| --- | --- | --- |
| `not_found` | 404 | `/api` 下未注册的路径 |
| `method_not_allowed` | 405 | 路径存在但方法不对 |
| `bad_request` | 400 | body 不是合法 JSON、缺必填字段 |
| `adblock_bad_url` | 400 | url 为空或不满足 http/https |
| `adblock_invalid_playlist` | 422 | 上游内容不是可解析的 m3u8 |
| `adblock_unsupported` | 422 | 直播流、分离音轨等无法改写的形式 |
| `adblock_upstream_error` | 502 | 上游非 2xx、超时、重定向超限 |
| `subscription_bad_url` | 400 | 订阅链接不是 http(s) |
| `subscription_duplicate` | 409 | 同一详情页已订阅 |
| `subscription_not_found` | 404 | 订阅 ID 不存在 |
| `subscription_upstream_error` | 502 | 详情页抓取失败 |
| `subscription_invalid_page` | 422 | 详情页里没有 bfzym3u8 播放列表 |
| `subscription_save_failed` | 500 | Wails 原生保存写文件失败 |
| `internal_error` | 500 | 未分类的内部错误，不透传原始 err.Error() |
| `forbidden_origin` | 403 | Origin 不在可信来源内 |
| `forbidden_host` | 403 | Host 不是本机地址或 IP 字面量 |

本表只列协议提出时已有的 adblock、subscription 和 internal 域错误码；后续加入的 chat、chatfile、trackpad 等域的错误码在 `api/protocol_test.go` 的 `protocolCodes` 中登记，以那里为准。

前端还会产生四个 code，它们不来自服务端，但拦截器用同一套 `ApiError` 抛出去：`network_error`（连不上服务）、`timeout`（超过 35 秒）、`protocol_error`（响应不符合本协议）、`unknown_error`（错误信封存在但缺 `code`）。

### 4.4 例外端点

body 的 Content-Type 不是 `application/json` 的端点属于例外：`GET /api/bf/adblock/playlist`（`application/vnd.apple.mpegurl`，IINA 直接取）、`GET /api/bf/subscriptions/:id/playlist.m3u`（`audio/x-mpegurl`，浏览器按链接下载）、`GET`/`HEAD /api/chat/files/:id/content` 与 `/preview`（文件字节和预览）、`GET /api/https/ca.crt`（CA 证书）。以 `api/protocol_test.go` 的 `apiEndpoints` 登记为准。

例外规则：

- 前端不解析、不套错误信封，需要时把原始 `Response` 交出去。playlist 的消费方是 IINA，前端根本不请求它；订阅下载的消费方是浏览器，前端只把 URL 交给用户。
- **非 2xx 时仍然返回 JSON 错误信封**。上游挂了就是 502 + `adblock_upstream_error`，播放器拿到非 2xx 自行处理。错误路径不留口子，否则同一个端点有两个失败格式。
- 例外在测试里显式登记（见 5.7），不写进生产代码的运行时判断。

`GET /api/chat/ws` 是 WebSocket 例外：成功时返回 101 Switching Protocols，既不是 2xx 也不是错误信封。握手阶段的失败中，缺 `Upgrade` 头、`id` 或 `name` 不合法返回 400 + 错误信封；`websocket.Accept` 自己拒掉的握手（缺 `Sec-WebSocket-Key` 等）由库写纯文本响应，不套信封；升级之后的错误走 WS 的 `error` 帧，不套 HTTP 协议。满员在升级后发 `chat_full` 帧再用 4001 关闭，因为浏览器的 WebSocket API 读不到握手响应的状态码。

`GET /api/trackpad/ws` 是同类 WebSocket 例外，普通连接不带查询参数，只有显式接管才带 `takeover=1`，没有令牌。服务未运行（辅助功能权限未授予）时在握手前返回 403 + `trackpad_permission_required`；缺 `Upgrade` 头返回 400 + `bad_request`；Origin 不在允许范围返回 403 + `forbidden_origin`（与其它 `/api` 路由共用 `originAllowed`）。升级后无效帧通过 `trackpad_bad_message` 错误帧通知并忽略，连接保持；显示器全部睡眠时，输入命令回 `awake` 帧并只唤醒显示器，不注入操作；输入注入失败通过 `trackpad_input_failed` 错误帧通知再以 1011 关闭；应用主动关闭使用 1001（退出）、4003（被新控制器接管）、4004（权限失效）、4005（控制权被占用）。浏览器读不到握手响应状态码，触控页先调用 `POST /api/trackpad/check`，信任且运行时才连接。

### 4.5 路由层

- 全局中间件依次是 `recoveryMiddleware`、`hostGuardMiddleware`、`corsMiddleware`。Recovery 写协议信封；Host 白名单只接受 `localhost`、`*.localhost` 和 IP 字面量；CORS 只对可信 Origin（`wails://`、`localhost` / `*.localhost`、回环 IP，或与请求 Host 同源）回显 `Access-Control-Allow-Origin` 和 `Vary: Origin`，非法来源返回 403 `forbidden_origin`，非法 Host 返回 403 `forbidden_host`。OPTIONS 预检在路由分派前直接返回 204。
- `engine.HandleMethodNotAllowed = true`，`engine.NoMethod` 返回 405 + `method_not_allowed`。
- `registerWebRoutes` 的 `NoRoute` 先判断 API 前缀：路径等于 `/api` 或以 `/api/` 开头时返回 404 + `not_found`，其余交给前端处理器。
- `engine.Use` 注册的中间件会组合进 `NoRoute` 和 `NoMethod` 的 handler 链，所以这两条路径同样带 CORS、Host 校验和 Recovery。

### 4.6 前端拦截器

新文件 `frontend/src/lib/http.ts`：

```ts
export class ApiError extends Error {
  readonly code: string
  readonly status?: number
  constructor(code: string, message: string, status?: number)
}

export type RequestOptions = {
  // 调用方就地展示错误，request 不再弹 toast
  silent?: boolean
  timeoutMs?: number
  // 调用方取消请求；取消（code 为 aborted）不弹 toast
  signal?: AbortSignal
}

export async function request<T>(
  path: string,
  init?: RequestInit,
  options?: RequestOptions,
): Promise<T>
```

`request<T>` 行为：

| 阶段 | 行为 |
| --- | --- |
| 失败且未传 `silent` | 弹 `type: 'error'` 的 toast（title 用 message），再抛出 `ApiError`；`silent: true` 或 `code === 'aborted'` 时不弹 |
| fetch 被拒（连不上） | 抛 `ApiError('network_error', '无法连接本机服务，请确认 Unfurl 正在运行')` |
| 超过 35 秒（或 `timeoutMs`） | `AbortController` + `setTimeout` 中止，抛 `ApiError('timeout', '请求超时')` |
| 外部 `signal` 取消 | 抛 `ApiError('aborted', '请求已取消')`，不弹 toast |
| 非 2xx + 可解析错误信封 | 抛 `ApiError(code, message, status)`；信封缺字段时用 `unknown_error` 和 `请求失败（HTTP n）` |
| 非 2xx + body 不是 JSON | 抛 `ApiError('protocol_error', '请求失败（HTTP n）', status)` |
| 204 | 返回 `undefined` |
| 2xx + `application/json` | 返回解析值 |
| 2xx + 非 JSON | 抛 `ApiError('protocol_error', ...)`，不静默返回 Response |

错误提示默认由 `request` 统一弹出。调用方要就地展示错误时传 `{ silent: true }`，不要两处同时提示；超时、取消和最长等待时间也在第三个参数里设置。

超时用 `AbortController` + `setTimeout`，不用 `AbortSignal.timeout`：少依赖一个 WebView 版本特性，行为也好写测试。

`frontend/src/tools/bf-adblock/api.ts` 只保留业务类型和 `analyse`，从 `@/lib/http` 引 `request`。播放走 Wails binding，不再走 HTTP。`bf-adblock.tsx` 的 catch 只清理页面状态，不再弹 toast。

## 5. 测试与验证

- `go test ./...` 全绿；`api/protocol_test.go` 的 `apiEndpoints` 登记表与 `engine.Routes()` 一一对应，覆盖成功/失败信封、错误方法、预检、Host/Origin 拒绝和每个错误码的触发路径。
- 前端 `pnpm test` 覆盖 `frontend/src/lib/http-core.test.ts` 的解析、超时与取消语义。

## 6. 约束与已知风险

- 协议靠一张测试登记表守住，不是靠类型系统。登记表与 `engine.Routes()` 一一对应，新加路由不登记会让测试红；但"这个端点该不该返回 JSON"仍要人判断，测试只能检查登记过的结论。
- 现有 `message` 是英文（`invalid url`、`upstream request failed` 等），而界面是中文，toast 直接展示会中英混排。本设计不规定语言，只规定"可直接展示"；把 adblock 文案改成中文要动 `internal/usecase/adblock` 的字符串断言，还没做。
- 35 秒超时是按最坏两次 15 秒上游拉取估的。如果以后 analyse 增加第三次拉取，前端超时要跟着调。
- 不加版本头意味着前端必须和后端同包发布。这是 Wails 应用的现状，不是限制。
