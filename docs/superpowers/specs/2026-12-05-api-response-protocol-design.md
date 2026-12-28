# 本机 HTTP 响应协议设计

日期：2026-12-05
状态：已实施（2026-12-05）

## 1. 调用入口

Wails 窗口通过回环地址访问本机服务，浏览器使用当前页面的 origin。主应用的 JSON 请求走 `request<T>`，独立播放器复用 `http-core.ts`，不依赖主应用的 toast。

## 2. 协议边界

成功响应直接返回业务对象。失败响应提供稳定的 `code`，调用方不解析 `message`。`/api` 下的 404、405 也遵守错误协议，不能回退到前端页面。

协议不规定鉴权、幂等键或分页方式。前后端同包发布，不做版本协商；破坏性变更使用新路径。

## 3. 设计取舍

- 播放列表和文件下载保留各自的业务路径，不用路径前缀判断响应类型。测试按端点登记预期类型。
- 业务错误码带域前缀，避免多个工具都使用 `bad_url` 一类的通用名称。
- JSON 请求默认超时 35 秒，为两次各 15 秒的上游播放列表请求留出余量。
- CORS 中间件在路由分派前处理 OPTIONS，避免已注册路径的预检被当作方法不匹配而返回 405。

## 4. 响应规则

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
| `search_upstream_error` | 502 | 暴风资源搜索请求失败或响应无效 |
| `daily_upstream_error` | 502 | 每日推荐更新失败且没有可用缓存 |
| `subscription_bad_url` | 400 | 不是暴风资源详情页链接 |
| `subscription_duplicate` | 409 | 同一资源已订阅，包括镜像站链接 |
| `subscription_not_found` | 404 | 订阅 ID 不存在 |
| `subscription_upstream_error` | 502 | 官方采集接口请求失败 |
| `subscription_invalid_page` | 422 | 资源信息无效或没有可用的 bfzym3u8 播放列表 |
| `internal_error` | 500 | 未分类的内部错误，不透传原始 err.Error() |
| `forbidden_origin` | 403 | Origin 不在可信来源内 |
| `forbidden_host` | 403 | Host 不是本机地址或 IP 字面量 |

本表列出部分错误码，完整清单以 `api/protocol_test.go` 的 `protocolCodes` 为准。

前端也用 `ApiError` 表示本地错误：`network_error`（网络失败）、`timeout`（超过设定时限）、`aborted`（主动取消）、`protocol_error`（响应不符合协议）、`unknown_error`（错误信封缺 `code`）。

### 4.4 例外端点

以下端点成功时不返回 JSON，完整清单以 `api/protocol_test.go` 的 `apiEndpoints` 为准：

- `GET /api/bf/adblock/playlist`：去广告播放列表，`application/vnd.apple.mpegurl`。
- `GET /api/bf/search/:id/playlist.m3u`：搜索结果的临时播放列表，`audio/x-mpegurl`，不创建订阅。
- `GET /api/bf/subscriptions/:id/playlist.m3u`：已订阅的播放列表，`audio/x-mpegurl`，默认下载，`inline=1` 时直接播放。
- `GET`/`HEAD /api/chat/files/:id/content` 与 `/preview`：文件内容和预览。
- `GET /api/https/ca.crt`：CA 证书。

例外规则：

- 成功时直接返回相应格式的内容，不套 JSON 信封。播放列表交给播放器，订阅下载交给浏览器，文本预览按字节上限读取。
- **非 2xx 时仍然返回 JSON 错误信封**。上游挂了就是 502 + `adblock_upstream_error`，播放器拿到非 2xx 自行处理。错误路径不留口子，否则同一个端点有两个失败格式。
- 例外在 `apiEndpoints` 中登记，不在生产代码中维护另一份清单。

`GET /api/chat/ws` 是 WebSocket 例外：成功时返回 101 Switching Protocols，既不是 2xx 也不是错误信封。握手阶段的失败中，缺 `Upgrade` 头、`id` 或 `name` 不合法返回 400 + 错误信封；`websocket.Accept` 自己拒掉的握手（缺 `Sec-WebSocket-Key` 等）由库写纯文本响应，不套信封；升级之后的错误走 WS 的 `error` 帧，不套 HTTP 协议。满员在升级后发 `chat_full` 帧再用 4001 关闭，因为浏览器的 WebSocket API 读不到握手响应的状态码。

`GET /api/trackpad/ws` 不带查询参数或令牌。浏览器读不到握手响应状态码，触控页先调用 `POST /api/trackpad/check`，确认已授权且服务运行后才连接。握手前，服务未运行返回 403 + `trackpad_permission_required`，缺 `Upgrade` 头返回 400 + `bad_request`，Origin 不允许返回 403 + `forbidden_origin`。

升级后，服务端通过 `control` 推送[控制权状态](2026-12-27-trackpad-session-design.md)。客户端用 `acquire` 申请空闲控制权，用 `takeover` 手动接管。占用和接管都不关闭连接。无效帧返回 `trackpad_bad_message` 并忽略；显示器全部睡眠时只唤醒，返回 `awake`，不注入输入。注入失败返回 `trackpad_input_failed` 并以 1011 关闭。退出用 1001，权限失效用 4004，控制通知队列满或写入失败用 1013。

### 4.5 路由层

- 全局中间件依次是 `recoveryMiddleware`、`hostGuardMiddleware`、`corsMiddleware`。Recovery 写协议信封；Host 白名单只接受 `localhost`、`*.localhost` 和 IP 字面量；CORS 只对可信 Origin（`wails://`、`localhost` / `*.localhost`、回环 IP，或与请求 Host 同源）回显 `Access-Control-Allow-Origin` 和 `Vary: Origin`，非法来源返回 403 `forbidden_origin`，非法 Host 返回 403 `forbidden_host`。OPTIONS 预检在路由分派前直接返回 204。
- `engine.HandleMethodNotAllowed = true`，`engine.NoMethod` 返回 405 + `method_not_allowed`。
- `registerWebRoutes` 的 `NoRoute` 先判断 API 前缀：路径等于 `/api` 或以 `/api/` 开头时返回 404 + `not_found`，其余交给前端处理器。
- `engine.Use` 注册的中间件会组合进 `NoRoute` 和 `NoMethod` 的 handler 链，所以这两条路径同样带 CORS、Host 校验和 Recovery。

### 4.6 前端拦截器

[`http-core.ts`](../../../frontend/src/lib/http-core.ts) 定义 `ApiError`，处理请求、取消和响应解析。[`http.ts`](../../../frontend/src/lib/http.ts) 的 `request<T>(path, init?, options?)` 拼接服务地址并管理错误提示。第三个参数可设置 `silent`、`timeoutMs` 和 `signal`。

| 阶段 | 行为 |
| --- | --- |
| 失败且未传 `silent` | 弹 `type: 'error'` 的 toast（title 用 message），再抛出 `ApiError`；`silent: true` 或 `code === 'aborted'` 时不弹 |
| fetch 被拒（连不上） | 抛 `ApiError('network_error', '无法连接本机服务，请确认 Puffpin 正在运行')` |
| 超过 35 秒（或 `timeoutMs`） | `AbortController` + `setTimeout` 中止，抛 `ApiError('timeout', '请求超时')` |
| 外部 `signal` 取消 | 抛 `ApiError('aborted', '请求已取消')`，不弹 toast |
| 非 2xx + 可解析错误信封 | 抛 `ApiError(code, message, status)`；信封缺字段时用 `unknown_error` 和 `请求失败（HTTP n）` |
| 非 2xx + body 不是 JSON | 抛 `ApiError('protocol_error', '请求失败（HTTP n）', status)` |
| 204 | 返回 `undefined` |
| 2xx + `application/json` | 返回解析值 |
| 2xx + 非 JSON | 抛 `ApiError('protocol_error', ...)`，不静默返回 Response |

`analyse` 传 `{ silent: true }`，由页面就地显示错误。超时使用 `AbortController` 和定时器，不要求 WebView 支持 `AbortSignal.timeout`。JSON 请求在收到响应头后停止计时；文本预览的计时覆盖正文读取。

## 5. 测试与验证

- `go test ./api` 检查 `apiEndpoints` 与 `engine.Routes()` 是否一一对应，并覆盖成功响应、错误信封、错误方法、预检和 Host/Origin 拒绝。
- 前端 `pnpm test` 覆盖 `frontend/src/lib/http-core.test.ts` 的解析、超时与取消语义。

## 6. 约束与已知风险

- 协议靠一张测试登记表守住，不是靠类型系统。登记表与 `engine.Routes()` 一一对应，新加路由不登记会让测试红；但"这个端点该不该返回 JSON"仍要人判断，测试只能检查登记过的结论。
- 现有 `message` 是英文（`invalid url`、`upstream request failed` 等），而界面是中文，toast 直接展示会中英混排。本设计不规定语言，只规定"可直接展示"；把 adblock 文案改成中文要动 `internal/usecase/adblock` 的字符串断言，还没做。
- 35 秒超时是按最坏两次 15 秒上游拉取估的。如果以后 analyse 增加第三次拉取，前端超时要跟着调。
- 不加版本头意味着前端必须和后端同包发布。这是 Wails 应用的现状，不是限制。
