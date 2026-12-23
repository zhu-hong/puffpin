# 局域网聊天 UI：设计与实施边界

状态：已实施（2026-12-13）

视觉与动效由 [同频「折角信号」聊天 UI 重构设计](2026-12-19-chat-signal-field-design.md) 规定；本文保留消息生命周期、分组、滚动和平台行为。

## 意图

`同频` 工具页把 `/api/chat/ws` 的文字和文件消息接入同一时间线；右下角圆点显示在线成员和连接状态。文件预览、拖放和重发分别由独立设计规定。

## 目标

- 文字消息双向收发，自己的消息右对齐，别人的消息带头像；发送人名称放在头像 tooltip。
- 聊天页不显示页头和在线行；连接圆点保持在右下角，和其他页面一致，点击后显示成员和连接状态。
- 连接中、重连中、已断开、协议错误都有就地反馈，断开时能给一个重新连接入口。
- 输入符合服务端约束：2000 字上限、空白不发、Enter 发送、Shift+Enter 换行、中文输入法组字期间不发送。
- 消息滚动跟随：贴底时自动跟到底，往上翻后出现「回到底部」。

## 非目标

- 语音消息；文件消息及其预览由独立设计规定。
- 消息落盘、历史回放、离线消息。
- 私聊、多房间、成员管理、改名 UI。
- 未读角标、系统通知、链接预览、消息搜索。
- 视觉系统以「折角信号」文档为准；颜色、字号、间距复用现有 token。

## 约束

- 后端不改。协议、帧格式、`createChat` 的签名保持 2026-12-09 的设计。
- 聊天行和气泡用 shadcn 的 `Message`、`Bubble`，滚动用 `MessageScroller`；输入用 `Textarea` 和 `Button`；头像用 `UserAvatar`。视觉细节见「折角信号」文档。
- 颜色只用 `index.css` 的语义变量；尺寸和字号用 spacing、text-*，跟随 `html[data-density]`。
- 界面不写介绍性文字；只有状态、错误、空态和输入提示。
- 只用文字和现有图标，不引入新依赖。

## 页面结构

聊天页使用 `layout: 'fill'`、`fullBleed` 和 `hideHeader`。滚动区由 shadcn `MessageScroller` 接管，铺满右侧内容区；消息列和输入区仍共用 `max-w-2xl` 居中列。贴底、回到底部和新消息跟随由 `MessageScroller` 负责，页面只保留计数和 Activity 复显需要的快照。

## 交互

### 消息来源与生命周期

- `chat-store` 增加 `entries`，由 `chat-session` 在收到消息帧时追加，保留最近 200 条。
- 生命周期是本次运行：切工具页不丢，刷新或退出就空。不落盘。
- 原因：`$toolId` 用 `Activity` 隐藏页面，隐藏时 effect 会暂停。如果由页面自己订阅，切到别的工具时收到的消息会漏掉。
- 服务端会把消息广播回发送者，所以不做本地乐观插入；气泡等回显，`id`、`ts` 都用服务端的。
- 文件帧进入 store 并渲染为文件气泡（`FileBubble`，按文件名分图片、视频、音频和文档），见 `2026-12-19-chat-file-preview-design.md`。

### 分组与时间

- 同一发送者、相邻消息间隔小于 5 分钟合为一组。
- 时间在组末元信息中显示：收到消息为「发送者 · 时间」，自己的消息只有时间；当天显示 `HH:mm`，跨天显示 `M月D日 HH:mm`。
- 别人只显示 24px 头像，发送人名称同时保留在头像 hover 的 tooltip 里；头像跟在每组最后一条气泡旁。
- 自己的组不显示头像，靠右对齐和纸墨关系区分。

### 滚动

- `MessageScrollerViewport` 铺满右侧内容区，滚动条在内容区最右边。`MessageScrollerContent` 和输入区共用 `CHAT_COLUMN_CLASS`（`mx-auto w-full max-w-2xl px-2`），维持原居中列宽和左右内边距；消息内容顶部和输入区底部各自保留内边距。`fullBleed` 只给聊天页开启，其它 `fill` 工具仍由 `$toolId` 外层限制列宽。
- 距底部小于 48px 视为贴底，传给 `MessageScrollerProvider` 的 `scrollEdgeThreshold`；贴底时新消息和内容高度变化由 `MessageScrollerProvider autoScroll` 跟随到底。
- 用户往上翻后不再抢滚动；底部右下角用 `MessageScrollerButton`（保留「N 条新消息」的文案，按最后一条消息 id 计数）。按钮自己滚动到末尾，`prefers-reduced-motion` 时用 `auto`。
- 页面被 `Activity` 隐藏再显示时，贴底的回到底部；用户自己翻上去的恢复原来的 `scrollTop`。Activity 隐藏会清理 effect：cleanup 保存 `{ top, atBottom }`，复显后等 `MessageScroller` 自动贴底和尺寸回调跑完，在 `requestAnimationFrame` 里恢复 `scrollTop`，并派发一次 `wheel` 用户滚动意图，让它退出 following-bottom，避免下一条消息又拉回底部。

### 输入

- 输入区按 signal-field 设计统一用 `InputGroup` 包裹：信号带在输入区上沿，左侧附件按钮、中间 `Textarea`、右侧发送按钮；输入框 `min-h-10 max-h-40`，随内容长高，超出在框内滚动。
- Enter 发送，Shift+Enter 换行；触屏设备（`pointer: coarse`）Enter 换行，用按钮发送。
- `compositionstart`/`compositionend` 期间不触发发送，避免中文候选词被当成提交。WebKit 会先派发 `compositionend` 再派发 Enter 的 `keydown`，此时 `isComposing` 已经归 false，所以还要看 `keyCode === 229` 和 `compositionend` 后 50ms 内的时间窗。
- 超过 1800 字显示 `当前字数 / 2000`，超过 2000 字禁用发送并标红。
- 连接未打开时输入框和发送按钮都禁用，已输入的草稿不清空。
- 发送成功清空输入；发送失败（例如刚好断线）保留草稿，等状态行反馈。

### 连接状态

输入区上方固定一行状态：

- `connecting`：转圈 + 「连接中…」
- `reconnecting`：转圈 + 「重连中…」
- `closed`：红色错误原因 + 「重新连接」按钮；没有错误时显示「已断开」
- `open` + 协议错误：红色错误原因，不改连接状态
- 正常已连接且没有错误：留空，保持行高稳定

### 页面顶部与状态点

- 聊天页不显示页头（图标 + 标题）和在线行。
- 圆点在所有页面统一放在右下角，点击后向上弹出面板，显示连接状态、其余成员和重连入口；聊天页不做位置或方向上的特殊处理。
- 重连中圆点本体做 2s 透明度脉冲（`animate-pulse` 1→0.5），外圈同时用 `animate-ping` 扩散，退避重试期间持续；系统开启减少动态效果时关闭。

### 空态

- 空态只显示放大的待机波（见 `2026-12-19-chat-signal-field-design.md`），不写文字和按钮。

## 视觉

视觉细节由 [同频「折角信号」聊天 UI 重构设计](2026-12-19-chat-signal-field-design.md) 规定：纸墨反转的文字气泡、组末元信息、折角、信号带、长消息默认收起和纯待机波空态。颜色只用语义 token；时间、计数用 `text-xs text-muted-foreground`，错误用 `text-destructive`；不铺卡片、不加阴影。

## 文件

- `frontend/src/tools/registry.ts`：登记 `chat` / `同频` / `近场` / `MessagesSquare` / `fill` / `fullBleed` / `hideHeader`。
- `frontend/src/tools/chat/index.ts`：默认导出页面。
- `frontend/src/tools/chat/chat-page.tsx`：页面结构、时间线、store 读取、滚动、输入区居中列和空态。
- `frontend/src/tools/chat/message-list.tsx`：分组、气泡、组末元信息和消息居中列。
- `frontend/src/tools/chat/chat-column.ts`：消息列和输入区共用的居中列宽 class。
- `frontend/src/tools/chat/composer.tsx`：输入、发送、状态行、字数。
- `frontend/src/tools/chat/messages.ts`：时间线、分组、时间、字数的纯函数；`messages.test.ts` 是单测。
- `frontend/src/lib/chat-buffer.ts`：消息截断；`chat-buffer.test.ts` 是单测。
- `frontend/src/routes/tools/$toolId.tsx`：`fill` 布局、`fullBleed` 分支和隐藏页头的分支。
- `frontend/src/lib/chat-store.ts`：`entries` 和 `appendMessage`。
- `frontend/src/lib/chat-session.ts`：把消息写入 store。
- `frontend/src/lib/chat.ts`：导出 `CHAT_TEXT_LIMIT`。
- `frontend/src/components/ui/message.tsx`、`bubble.tsx`、`empty.tsx`、`message-scroller.tsx`：shadcn 组件。

## 验收

- 两个客户端（Wails 窗口 + 浏览器或其他 WS 客户端）互发文字，双方都能看到，发送者只看到一条。
- 聊天页不显示页头和在线行；点击右下角圆点能弹出成员和连接状态面板。
- 空态只显示放大的待机波。
- 断线或同一身份被顶替后状态行出现错误和「重新连接」，点击后恢复。
- 切到别的工具页，另一客户端发消息，切回来能看到，并停在底部。
- 成员加入/离开只更新成员表，不在消息时间线追加提示。
- 2000 字边界：1999 字可发，2001 字禁用；中文输入法选词按 Enter 不误发。
- 375px 宽度下输入区可用，无横向溢出；圆点在右下角，和其他页面一致。
- 聊天页滚动区域铺满右侧内容区，滚动条贴内容区最右边；消息列和输入区保持居中且左右对齐；触摸板等其它全屏工具仍保持原来的居中列宽。

## 验证边界

Windows 实机和真实网络闪断未验证；断线状态与重连路径由同一身份顶替及自动化测试覆盖。

## 与既有设计的关系

传输层仍按 `2026-12-09-chat-design.md`：单房间、广播、不落盘、服务端生成 `id`/`ts`。这次只改客户端的消息去向（从「只转发给订阅者」改为「写入本次运行的 store」），以及聊天页的呈现。
