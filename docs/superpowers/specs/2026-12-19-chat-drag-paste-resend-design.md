# 同频拖放、粘贴上传与消息拖动重发设计

状态：已实施（2026-12-19）

2026-12-20 拖柄更新：文字、文件、图片和视频消息的拖柄统一紧贴气泡左侧（图片、视频贴着画面左侧），文字消息的复制按钮在拖柄外侧；悬停消息时显隐，气泡内只保留预览、下载等操作。

## 意图

同频窗口里可以直接把文件拖进来或粘贴进来发送；拖入/粘贴的文件先进入确认列表，确认后才开始上传。自己发送的每条消息（文字和文件）都可以通过一个小拖柄拖回窗口，重新发送一条新消息。

参考 goseph 的拖放、粘贴和消息拖回发送交互；goseph 的 `FileLink` 只让文件消息可拖，这里按需求扩展到所有自己的消息。

## 范围

- 只在同频页可见时接管整个窗口的拖放和粘贴；切换到其他工具页后不拦截。
- 拖放/粘贴只接收文件；纯文本粘贴保持原样。确认框打开时忽略新的拖入/粘贴。
- 不改变现有回形针文件选择和 Wails 原生文件选择的流程，它们不弹确认。
- 不改变上传队列、分片、秒传、进度、取消和重试逻辑。
- 不做触屏上的消息拖动；拖柄使用原生 HTML5 拖放，面向桌面窗口。

## 文件拖入与粘贴

- 监听窗口的 `dragenter` / `dragover` / `dragleave` / `drop` 和 `paste`。拖入文件时显示全窗口提示层「松开选择文件」，拖出或放下后清除；提示层不接收指针事件。
- 拖入的文件从 `dataTransfer.files` 取。粘贴时优先取 `clipboardData.files`，为空时从 `clipboardData.items` 里取 `kind === 'file'` 的项；有文件就阻止默认粘贴，只有文字时不处理。
- 连接不是 `open` 时不弹确认框，也不创建上传任务；文件拖放的默认浏览器行为仍要阻止，避免窗口被文件导航走。
- 拖入或粘贴后把 `File` 对象暂存在页面内存里，打开确认对话框：标题「上传文件？」，列出每个文件的名称和大小，过长文件名截断并带 `title`，列表过长可滚动；底部「取消」「上传」。
- 只有点「上传」才逐个调用现有 `uploadChatFile(file)`，关闭对话框并让现有上传任务列表显示进度。取消、Esc、点遮罩都只丢弃待确认文件，不创建任务、不发消息。

## 消息拖动重发

- 每条自己发送的消息都有一个独立拖柄；不是整条气泡可拖，也不是按消息组拖。拖柄只在悬停或聚焦时出现，触屏/粗指针下保持可见，带 `aria-label` 和 `title`。拖柄一律紧贴气泡左侧：文字消息在复制按钮右侧（更靠近气泡），文件消息在气泡或画面左侧；悬停消息时显隐。
- 拖柄使用原生 `draggable`，`dragstart` 时只把消息 id 写入自定义 MIME（例如 `application/x-unfurl-chat-message`），不改 `text/plain`。整条消息仍可正常划词、点预览/播放/下载按钮。
- 拖柄同时是按钮：点击或按 Enter/Space 也会触发同样的重发；`aria-label` 带消息文字或文件名的摘要。
- 拖动消息时显示全窗口提示层「松开重新发送」，不要误显示成文件上传提示；拖柄的 `dragend`、窗口的 `drop` 和离开窗口都要清理提示层。
- 窗口的 `drop` 按消息 id 在当前 `entries` 中查找，只有 `from.id === selfId` 的消息才能重发；找不到或不是自己的消息直接忽略。每次拖回都发一条新消息，允许重复，不覆盖原消息。
- 文字消息走 `sendChatMessage(message.text)`；文件消息从 `file.url` 的 `/api/chat/files/:id/content` 路径取原 fileId，再走 `sendChatFile(fileId)`，不重新上传。新的消息 id 和时间由服务端回显。
- 发送函数返回 false（连接已断开）时给错误 toast，不发成功提示。文件记录已失效时沿用服务端错误帧在输入区状态行显示，不另加提示。
- 拖柄和重发逻辑复用一份消息 id 读写与 fileId 提取工具，纯函数加单测。

## 实现落点

- 新增 `frontend/src/tools/chat/message-drag.ts`：自定义 MIME、消息 id 读写、从文件 URL 提取 fileId，及单测。
- 新增 `frontend/src/tools/chat/message-drag-handle.tsx`：小拖柄组件。
- 新增 `frontend/src/tools/chat/chat-upload-confirm-dialog.tsx`：文件确认列表。
- 新增 `frontend/src/tools/chat/chat-drop-target.tsx`：窗口级拖放/粘贴监听、提示层和确认状态；提示层使用虚线投放区和主色图标卡片。
- 改 `chat-page.tsx`：接入拖放层并实现消息重发。
- 改 `message-list.tsx` 及 `message-text.tsx`、`file-bubble.tsx`、`file-document-bubble.tsx`、`file-media-bubble.tsx`：把每条自己的消息的拖柄放在气泡外的左侧操作位。
- 不改后端、上传 API 和文件消息格式。

## 拖拽入口

每条自己的消息加独立拖柄，而不是整条消息 `draggable` 或自写 pointer 拖拽。这样保留文字划词、文件操作和音视频控件，也避免触屏与滚动的额外状态。

## 验证

- `pnpm format`、`pnpm typecheck`、`pnpm test`（24 个测试文件、174 个用例）、`pnpm build` 通过；`go test ./api -count=1` 通过；`wails3 package` 和 `wails3 build GOOS=windows GOARCH=amd64` 通过。
- Wails macOS 隔离实例：构造 `DataTransfer`/`File` 的 drop 和 paste 均弹出确认框并列出名称和大小；取消和 Escape 后无上传任务、无新消息；确认后出现上传任务并发出自己的文件消息；纯文本拖放/粘贴不拦截；确认框打开时第二次 drop 被忽略；切到触摸板后 drop 不再被窗口接管。
- Wails macOS 隔离实例：通过 Wails MCP `mouse_drag` 拖文字/文件消息拖柄，均生成新消息并保留原消息；重复拖动可重复发送；别人的消息没有拖柄；伪造他人 message id 或已不存在的 id 不发送。拖柄与文件预览按钮并存，文本预览仍可打开。
- Wails macOS 隔离实例：拖入/消息拖动提示层分别显示「松开选择文件」「松开重新发送」，drop 或 dragend 后消失；修复了拖动过程中收到新消息导致提示层卡住的边界（监听改用 ref 读最新状态，不再因 `onResendMessage` 变化重挂）。
- headless Chrome：发送自己的文字消息、拖入两个文件并确认上传、粘贴文件并确认上传、拖文字和文件拖柄重发均通过；重发前后文件消息的下载 URL 相同。
- headless Chrome：点击拖柄重发成功；文字消息的拖柄显隐类与复制按钮一致。打开文件确认框后用同 id WebSocket 顶替连接，进入 `chat_replaced` 后确认框自动关闭、待确认文件清空，断线时新拖入仍阻止默认行为但不弹确认框。

未验证：Windows 实机（只做交叉编译）；从 Finder 实际拖入和从系统剪贴板实际复制文件（本次用页面构造的 `DataTransfer`/`File` 事件验证同一处理路径）；音频/视频消息上的控件未逐个复测。
