# 同频文件消息预览设计

状态：已实施（2026-12-19）

2026-12-20 更新：文本预览弹层去掉文件名、类型/大小、下载操作和下载状态，只显示正文；加载、失败重试、1 MiB 截断提示和关闭按钮保留。

2026-12-20 媒体说明区更新：图片、视频气泡按内容收窄（最宽 82%），说明行按「文件名 → 类型 · 大小 → 下载按钮」紧凑单行排列；自己的消息靠右、对方的消息靠左，文件名过长才截断；下载进度和失败文案占同一宽度。

## 意图

同频（`/tools/chat`）的文件消息现在只有下载。图片、PDF、纯文本、音频和视频需要能直接在消息里看或播，不改变发送、上传和下载流程。消息仍只在本次运行的内存里保留最近 200 条。

## 目标

1. 按文件扩展名识别预览类型：图片、PDF、纯文本、音频、视频；不信任发送方填写的 MIME。
2. 图片：气泡显示缩略图，点击进入 react-photo-view 灯箱；可切换当前时间线里的所有图片，支持上一张、下一张和键盘 ↑/↓、←/→。
3. 视频：气泡里直接渲染原生 `<video controls>`；音频：文件卡片里直接渲染原生 `<audio controls>`；都不自动播放。
4. 纯文本：弹层显示前 1 MiB，加载、截断和失败都有就地状态。
5. PDF：新增只读预览响应，以 PDF 类型 inline 返回；Wails 里交给系统默认浏览器，普通浏览器里打开新标签页。
6. 文件气泡按已选方案 A：图片、视频是内容气泡；音频和文档仍是纸/墨卡片；沿用现有颜色、间距和密度 token。

## 非目标

- Office、iWork、RTF、压缩包的页面内预览。
- Markdown 渲染、HTML 渲染、文本编码转换；这些都只按纯文本显示。
- 历史消息或持久化、上传与下载协议改动、拖拽或粘贴。
- 自研图片缩放旋转界面；灯箱的缩放、旋转和手势用 react-photo-view 自带能力。
- 视频、音频的转码、字幕、播放列表或自定义播放器。
- 权限、鉴权、加密；继续沿用「同网段任何人都能进」的信任模型。

## 现状与约束

- `frontend/src/tools/chat/file-kind.ts` 现在把 27 个扩展名分成 pdf、image、archive、doc、other；这批分类继续用于文件类型签，预览判断另加一层。
- `file-bubble.tsx` 所有文件都渲染成「类型签 + 文件名 + 大小 + 下载」卡片；文件消息独立成气泡，与文本消息共用同一时间线。
- `GET /api/chat/files/:id/content` 对所有文件都返回 `Content-Disposition: attachment` 和 `X-Content-Type-Options: nosniff`，支持 Range。直接把地址交给浏览器只会触发下载。
- 文件消息的 `file` 只有 `name`、`size`、`mime`、`url` 四个字段；`url` 指向 `/api/chat/files/:id/content`。这次不增加字段。
- 前端发起的请求走 `frontend/src/lib/http.ts`，不能绕开它的超时、取消和错误信封处理直接散落 `fetch`。
- 三端都要跑：Wails macOS（WKWebView）、Wails Windows（WebView2）和普通浏览器。Wails 的运行时 API 只在 `hasWails` 分支里动态 import。
- 新增依赖 `react-photo-view`（当前 npm 版本 1.2.7），在入口引入它的样式。不用自研灯箱组件。
- 界面只用语义颜色和 spacing/text 工具类；`input` 之外的新控件同样要有可访问名称。等待态、失败态不能缺。

## 方案取舍

已看过两套气泡方案：

- **A（已选）**：媒体自己当气泡，文档保留卡片。图片显示缩略图，视频显示播放器，音频在纸/墨卡片里放原生播放器，PDF 和文本在文档卡片上多一个操作。图片、视频更醒目；媒体和文档的气泡轮廓分别处理。
- B：所有文件统一包在现有卡片里，图片显示小缩略图。轮廓统一，但图片多一层边框和内边距，视觉主次弱。未选。

## 设计

### 预览分类

在 `file-kind.ts` 增加一个只按扩展名判断的函数（暂名 `filePreviewKind`，返回 `image | pdf | text | audio | video | null`）。只看文件名的最后一段扩展名，转小写；未知扩展名返回 `null`，即使 MIME 写着图片或 PDF 也不预览。现有 `fileKind` 和类型签不变。

| 预览类型 | 扩展名 |
|---|---|
| image | png、jpg、jpeg、gif、webp、svg、bmp、heic |
| pdf | pdf |
| text | txt、md、csv、json、jsonl、log、yaml、yml、xml、ini、toml、conf，以及常见源码：js、mjs、cjs、jsx、ts、mts、cts、tsx、css、scss、html、htm、go、py、rb、java、kt、c、h、cc、cpp、hpp、cs、rs、swift、php、lua、sh、bash、zsh、ps1、sql |
| audio | mp3、wav、m4a、ogg |
| video | mp4、webm、mov |

heic、mov 等能否真正显示或播放取决于三端的解码能力；加载失败时走对应失败态，不承诺所有设备都能预览。分类之外的扩展名保持现有文件卡片和下载操作。

### 气泡

统一规则：

- 自己发的仍在右侧、别人仍在左侧，沿用 `Bubble` 的 own/other 对齐和分组尾角。
- 媒体块内部的交叉轴对齐也跟着 own 走：自己的缩略图/播放器贴右，别人的贴左，避免外层靠右但内部内容仍贴左。
- 图片、视频用 `Bubble` 的无底色变体，媒体表面只保留一圈 `border-border` 的边框和圆角；媒体列按内容收窄（最宽 82%），下面一行紧凑排列文件名、`类型签 · 大小`、下载按钮，自己的消息靠右、对方的消息靠左；文件名过长才截断并带 `title`，整行用 `text-xs text-muted-foreground`。
- 媒体气泡的文件名、大小和下载行不放进带底色的 BubbleContent；own/other 的颜色反转不能带到这行，避免暗色主题下对比度出问题。
- 音频和文档沿用现有纸/墨卡片：类型签、文件名、大小、操作区。音频卡片下方再放原生 `<audio controls>`，放在中性背景区域上，避免浏览器原生控件和纸/墨底色打架。
- 下载状态继续用 `chat-file-store` 按 `file.url` 索引，Wails 的下载按钮、进度、已保存、重试、失败文案不重写；浏览器下载入口是在新标签页打开地址的 `<a target="_blank">`。媒体气泡只把这块状态放到自己的下载行下面，进度和失败文案占满说明区同宽。
- 可点击的媒体触发器是真正的 `<button type="button">`，有焦点 ring 和可访问名称；不要把下载按钮嵌在触发器里面。
- 所有媒体都限制最大宽高，长文件名不能撑破布局；具体尺寸用 spacing 类并跟随密度。图片不在消息列表里铺满整屏。

**图片**：缩略图直接作为消息内容，`<img>` 带 `loading="lazy"` 和异步解码。加载中给占位，加载失败退回普通文件卡片并提供下载，不显示坏图标。点击缩略图打开灯箱，灯箱用 `react-photo-view` 的受控 `PhotoSlider`，从被点击的那张开始。当前时间线里所有 image 文件消息都进同一个灯箱列表，包括自己发的和别人发的；最多 200 条消息内的图片。

灯箱保留库自带的缩放、旋转和关闭交互。顶部叠加当前文件名、序号（如 `3 / 8`）和下载操作，颜色只用语义 token。列表按消息 id 区分条目，不按 `file.url` 去重：同一文件可以被发送两次，灯箱里就是两张，当前项和序号也以消息 id 为准，不用下标记，新消息进来时下标漂移不会跳错图；当前项从时间线消失时关闭灯箱。库自带 ←/→ 键切换；另外在灯箱打开时监听 ↑/↓ 调 `onIndexChange`，到边界是否循环沿用库的 `loop` 设置。打开和加载失败分别给 `loadingElement`、`brokenElement`，不重写手势。

Wails macOS 下，灯箱顶栏左侧让出 80px、高度设为 56px，避开窗口红绿灯并与 AppHeader 对齐；浏览器和 Windows 不加这段留白。

**视频**：`<video controls playsInline preload="metadata">` 直接放在媒体气泡里，不自动播放；加载中先用占位，拿到尺寸后按原始比例显示；`onError` 时显示「无法播放」并保留文件名、大小和下载。画面限制最大宽高，竖向视频不能超出视口。

**音频**：`<audio controls preload="metadata">` 放在音频卡片下方，不自动播放；`onError` 时显示「无法播放」并保留下载。不用自定义进度条或播放按钮。

**文档卡片**：PDF 多一个外部打开图标，文本多一个预览图标，都在下载按钮旁边，带 `aria-label` 和 `title`。Office、iWork、RTF、压缩包和其他未知文件不增加操作。

图片和视频加载完成后会把消息列表撑高。`MessageScroller` 在这个高度变化上沿用贴底规则：用户在看底部时保持贴底，用户已经往上翻时不抢滚动位置。不能因为缩略图或元数据晚到，就把最新消息顶出可视区。

### 文本弹层

用已有的 `components/ui/dialog`，只显示可选中的等宽文本正文，保留空白并允许滚动；文件名只作为无障碍标题，右上角关闭。打开时才读取，关闭、切换文件或组件卸载时用 `AbortController` 取消在途读取。

- 读取上限 1 MiB。达到上限就停止读流并显示一条「仅显示前 1 MiB」；完整文件仍可从消息里的文件卡片下载；不因为文件大就拒绝预览。
- 用流式 `TextDecoder('utf-8')` 解码，按字节截断时不能把一个多字节字符解成乱码。非 UTF-8 编码的文本不在这一版处理。
- 文本一律作为 React 文本节点渲染在 `<pre>` 里，不渲染 Markdown、HTML 或任何富文本。
- 等待时显示骨架或转圈；读取失败显示错误文案和「重试」，不弹 toast；空文件显示空内容区，不写介绍性文案。
- 在 `frontend/src/lib/http.ts` 增加非 JSON 响应的文本读取帮助函数，复用超时、外部 signal 和错误信封解析，调用方传 URL 和字节上限；不让预览组件自己拼裸 `fetch`。

### PDF 在浏览器打开

新增只读端点 `GET /api/chat/files/:id/preview`（同时注册 HEAD）：

- 复用现有 `Service.Open(id)` 和 Range 校验。只有文件名扩展名（忽略大小写）为 `.pdf` 的记录可以走这条路由，其他类型返回 415 `file_preview_unsupported`；记录不存在、未就绪、源文件变化沿用 `file_not_found`、`file_gone`。
- 成功响应强制 `Content-Type: application/pdf`，`Content-Disposition: inline; filename=...; filename*=UTF-8''...`，`X-Content-Type-Options: nosniff`，`Accept-Ranges: bytes`，再由 `http.ServeContent` 提供 GET/HEAD、Range 和条件请求。现有 `/content` 的 attachment 行为和测试不变。
- 新错误码 `file_preview_unsupported` 要登记到 `api/protocol.go`、`api/protocol_test.go` 的错误码表和触发用例；新路由登记到 `apiEndpoints`。前端只在文件是 `.pdf` 且 `url` 路径以 `/content` 结尾时显示外部打开按钮。
- 不修改文件消息 DTO。前端从 `file.url` 的路径末尾把 `/content` 换成 `/preview` 得到预览地址，沿用前面按 `API_BASE` 拼好的主机和端口。
- 普通浏览器用真实的 `<a href={previewURL} target="_blank" rel="noopener noreferrer">` 打开新标签页，由浏览器决定是否拦截弹窗，不根据 `window.open` 的返回值猜失败；被拦截时不弹错误 toast。Wails 里用 `hasWails` 分支动态 import `Browser` 调 `Browser.OpenURL`，交给系统默认浏览器；绑定调用失败用 error toast，成功不弹提示，调用期间按钮禁用避免连点。

### 组件与状态

- `file-kind.ts`：增加预览类型判断；`file-kind.test.ts` 补大小写、未知扩展名、MIME 不参与判断和音视频/文本扩展名的用例。
- `file-bubble.tsx`：按预览类型分派：图片、视频进媒体气泡，音频/文档走卡片；PDF 和文本加对应操作。可以拆成同目录的媒体气泡和下载操作组件，但不要把逻辑塞进 `message-list.tsx`。
- 新增 `file-preview-dialog.tsx`（文本弹层）和图片灯箱组件；灯箱由 `message-list.tsx` 持有，因为只有它拿得到整条时间线。图片列表从当前 `items` 的 file 消息里派生，不新增全局 store。
- 视频和音频用 ref 在 `useEffect` 里直接监听 `loadedmetadata`/`error` 并补查 `readyState`/`error`。实测 WKWebView 里只靠 React 的媒体事件会出现状态不更新（加载态不消失、失败态不触发），原生监听后正常。
- 新增按消息 id 建立图片列表和 `file-preview-url` 工具函数的小单测（同 URL 两条消息要产生两个灯箱条目）；新增文本读取帮助函数的单测：成功、超过 1 MiB 截断、非 2xx 错误信封、取消。
- 不改 `chat-store`、`chat-session`、上传队列、下载任务表、Wails 绑定和 HTTP 文件消息 DTO。

### 安全

- 渲染器只按扩展名白名单选；发送方提供的 `mime` 不决定用哪种渲染器。
- 文本用节点渲染，HTML 源码只当文本；SVG 只走 `<img>`，不内联进页面 DOM；灯箱也不把 SVG 当 HTML。
- PDF 路由固定返回 `application/pdf`，不按消息里的 MIME 或文件名外的内容类型猜；非 PDF 不会得到 inline 响应。现有 `/content` 仍一律 attachment。
- 新标签页用 `noopener,noreferrer`，Wails 的浏览器调用只在 `hasWails` 下动态 import。媒体标签不加 `crossOrigin`，不用 canvas 读取跨源像素。

## 测试与验证

- Go：`/preview` 的 PDF inline 头、强制类型、Range、HEAD、非 PDF 的 415 错误码、找不到记录和源文件失效；协议测试的路由和错误码表；`go test ./...`、`go vet ./...`。
- 前端：分类、预览地址、文本读取上限与错误分支的单测；`cd frontend && pnpm typecheck && pnpm test && pnpm format && pnpm build`。
- 构建：`wails3 package`、`wails3 build GOOS=windows GOARCH=amd64`，确认无告警。
- 手工过三端：图片缩略图和灯箱上一张/下一张及 ↑/↓、←/→；视频/音频播放；文本加载、截断、错误、关闭后重开；PDF 在普通浏览器新标签和 Wails 系统浏览器中显示；失败态都能下载。Windows 实机与 Wails 默认浏览器调用要单独标出验证结果，不能只靠构建通过。

## 验证结果（2026-12-19）

- 前端：`pnpm format`、`pnpm typecheck`、`pnpm test`（23 个测试文件、162 个用例全部通过）、`pnpm build` 通过，无告警。
- Go：`go test ./api`、`go vet ./api` 通过。`go test ./...` 通过；直接运行时根包测试二进制会因 `go test` 未继承构建任务的部署目标而输出 25 条 `ld: warning: object file ... built for newer 'macOS' version (27.3) than being linked (11.0)`。使用本机部署目标 `MACOSX_DEPLOYMENT_TARGET=27.3 CGO_CFLAGS='-mmacosx-version-min=27.3' CGO_LDFLAGS='-mmacosx-version-min=27.3' go test ./...` 重跑为 0 warning、全部通过；`go vet ./...` 通过。
- 构建：`wails3 package` 生成 `bin/unfurl.app`，`wails3 build GOOS=windows GOARCH=amd64` 生成 x86-64 的 `bin/unfurl.exe`，两次构建无告警。
- 浏览器手工验证（headless Chrome，端口 12151 的隔离副本）：2 张和 3 张图时灯箱的上一张/下一张、↑/↓、←/→、边界和可见画面都正确（从第 2/3 张按 ↑ 到第 1 张画面不再错位或空白）；文本加载态、1.2 MB 文件的 1 MiB 截断（显示 759,315 字符）、404 错误与重试、关闭后重开；视频和音频能播放；坏视频、坏音频显示「无法播放」并保留下载；15 个下载操作；无横向溢出；内容撑高时贴底，上翻后不会被拉回；PDF 通过新标签页打开，响应为 `Content-Disposition: inline` 和 `Content-Type: application/pdf`。
- Wails macOS 手工验证（隔离副本，Wails MCP 驱动）：灯箱 3 张图的键盘切换（含从第 3 张按 ↑ 两次到第 1 张）、文本弹层、音视频播放与失败退路、滚动行为通过；PDF 按钮实际调起系统默认浏览器后，Chrome 历史记录出现了预览 URL；窗口里有 15 个下载按钮。验证中发现 WKWebView 的媒体事件状态问题，已按上面的原生监听方式修复并复测。
- 未验证：Windows 实机（只做了 x86-64 交叉编译）；HEIC、MOV 等依赖平台的编解码；Wails 系统保存框里的下载进度实际展示（会弹出原生保存框，没有走完），但文本弹层和灯箱已接入同一个下载状态组件。
- 后续修复（2026-12-19）：Wails macOS 灯箱顶栏左侧 80px 避让红绿灯、高度 56px 与 AppHeader 对齐；在运行中的开发窗口里验证了 `PhotoView-Slider__BannerWrap` 的计算样式为 `padding-left: 80px; height: 56px`。
- 后续续改（2026-12-19）：滚动区换成 `MessageScroller`，Wails macOS 窗口复测贴底跟随、上翻计数、Activity 隐藏后恢复滚动位置和隐藏期间新消息计数；浏览器和 Windows 实机未重跑。

## 已确认的决定

1. 第一版覆盖图片、PDF、纯文本、音频和视频；Office、iWork、RTF、压缩包不预览。图片、视频、音频的外层交互和纯文本弹层按上面的方案。
2. 图片灯箱用 react-photo-view，要能切换上一张和下一张；视频、音频直接渲染原生标签；PDF 不在应用内渲染，交给浏览器打开。
3. 气泡选方案 A：图片和视频是内容气泡，音频、PDF、文本和其他文档保留纸/墨卡片。
4. 按扩展名白名单判定预览类型，不信任 MIME。PDF 的 inline 权限只落在新的只读 `/preview` 路由，原下载接口保持 attachment。
