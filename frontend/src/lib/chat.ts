import { API_BASE } from '@/config/app'
import { getUser } from '@/lib/user'

export const CHAT_TEXT_LIMIT = 2000
const RECONNECT_MIN_MS = 1000
const RECONNECT_MAX_MS = 10000
const HEARTBEAT_INTERVAL_MS = 15000
const HEARTBEAT_MISSED_LIMIT = 2
// 服务端顶替旧连接时用的关闭码，见 usecase/chat 的 CloseReplaced。
const REPLACED_CLOSE_CODE = 4002

export type ChatState = 'connecting' | 'open' | 'reconnecting' | 'closed'

export type ChatMember = {
	id: string
	name: string
}

export type ChatFile = {
	name: string
	size: number
	mime: string
	url: string
}

// 消息按 kind 分两种；渲染方按 kind 分支，不猜字段。
export type ChatMessage =
	| { id: string; from: ChatMember; ts: number; kind: 'text'; text: string }
	| { id: string; from: ChatMember; ts: number; kind: 'file'; file: ChatFile }

export type ChatError = {
	code: string
	message: string
}

export type ChatOptions = {
	name: string
	onMessage: (message: ChatMessage) => void
	onMembers: (members: ChatMember[]) => void
	onState: (state: ChatState, error?: ChatError) => void
}

export type ChatHandle = {
	send: (text: string) => boolean
	sendFile: (fileId: string) => boolean
	rename: (name: string) => void
	close: () => void
}

// 服务端下发的帧。error 只出现在连接内的协议错误，握手失败仍是 HTTP 信封。
type ServerFrame =
	| { type: 'welcome'; self: ChatMember; members: ChatMember[] }
	| { type: 'members'; members: ChatMember[] }
	| {
			type: 'message'
			kind: 'text'
			id: string
			from: ChatMember
			text: string
			ts: number
	  }
	| {
			type: 'message'
			kind: 'file'
			id: string
			from: ChatMember
			file: ChatFile
			ts: number
	  }
	| { type: 'pong' }
	| { type: 'error'; code: string; message: string }

function parseFrame(raw: string): ServerFrame | null {
	try {
		return JSON.parse(raw) as ServerFrame
	} catch (error) {
		console.warn('chat: 无法解析服务端帧', error, raw)
		return null
	}
}

// 文件消息只带相对路径；用接收端自己的 API_BASE 拼完整地址，避免把发送端的
// http/https 和主机带给别人（HTTPS 页面收到 http 链接会被浏览器拦截）。
export function resolveChatFileURL(url: string, base = API_BASE): string {
	try {
		return new URL(url, base).toString()
	} catch (error) {
		console.warn('chat: 无法解析文件地址', error, url)
		return url
	}
}

// createChat 维护一条到 /api/chat/ws 的连接：建连、心跳、退避重连、收发回调。
// 它不渲染任何东西，也不弹提示，所有结果都通过回调交给调用方。
export function createChat(options: ChatOptions): ChatHandle {
	const clientId = getUser().id
	// 昵称只随连接建连时提交，改名在现有连接上发帧，别断线重连。
	let currentName = options.name

	let socket: WebSocket | null = null
	let state: ChatState = 'closed'
	let closed = false
	let stoppedByServer = false
	let retryDelay = RECONNECT_MIN_MS
	let retryTimer: ReturnType<typeof setTimeout> | null = null
	let heartbeatTimer: ReturnType<typeof setInterval> | null = null

	const setState = (next: ChatState, error?: ChatError) => {
		state = next
		options.onState(next, error)
	}

	const stopHeartbeat = () => {
		if (heartbeatTimer !== null) {
			clearInterval(heartbeatTimer)
			heartbeatTimer = null
		}
	}

	// 服务端每 30s 发 WS ping，浏览器自动回 pong，JS 看不到；这里用应用层
	// ping/pong 让前端也能发现服务端或链路已经死了。
	// 后台标签页的定时器会被浏览器节流，回调可能晚几十秒才来，不能拿墙钟
	// 间隔判断连接死了；只统计连续漏回 pong 的 ping 次数，收到任何帧都清零。
	const startHeartbeat = (ws: WebSocket) => {
		stopHeartbeat()
		let missedPongs = 0

		heartbeatTimer = setInterval(() => {
			if (socket !== ws || ws.readyState !== WebSocket.OPEN) {
				return
			}
			if (missedPongs >= HEARTBEAT_MISSED_LIMIT) {
				// 关闭会走 onclose，由它按退避重连。
				ws.close()
				return
			}
			missedPongs += 1
			try {
				ws.send(JSON.stringify({ type: 'ping' }))
			} catch (error) {
				console.warn('chat: 心跳发送失败', error)
				ws.close()
			}
		}, HEARTBEAT_INTERVAL_MS)

		return () => {
			missedPongs = 0
		}
	}

	const connect = (retry = false) => {
		if (closed) {
			return
		}

		// 重试时保持「重连中」，否则状态会在连接中/重连中之间来回闪。
		if (!retry) {
			setState('connecting')
		}

		const base = API_BASE.replace(/^http/, 'ws')
		// 建连时先把名字定下来；握手期间改了名，就在 open 后补一帧 rename。
		const nameForURL = currentName
		const url = `${base}/api/chat/ws?id=${encodeURIComponent(clientId)}&name=${encodeURIComponent(nameForURL)}`
		const current = new WebSocket(url)
		socket = current

		const markAlive = startHeartbeat(current)

		current.onopen = () => {
			markAlive()
			if (currentName !== nameForURL) {
				sendRename(currentName)
			}
		}

		current.onmessage = (event) => {
			markAlive()
			if (typeof event.data !== 'string') {
				return
			}
			const frame = parseFrame(event.data)
			if (!frame) {
				return
			}

			switch (frame.type) {
				case 'welcome':
					retryDelay = RECONNECT_MIN_MS
					setState('open')
					options.onMembers(frame.members)
					break
				case 'members':
					options.onMembers(frame.members)
					break
				case 'message':
					options.onMessage(
						frame.kind === 'file'
							? {
									id: frame.id,
									from: frame.from,
									ts: frame.ts,
									kind: 'file',
									file: {
										...frame.file,
										url: resolveChatFileURL(frame.file.url),
									},
								}
							: {
									id: frame.id,
									from: frame.from,
									ts: frame.ts,
									kind: 'text',
									text: frame.text,
								},
					)
					break
				case 'pong':
					break
				case 'error':
					if (frame.code === 'chat_full') {
						stoppedByServer = true
						setState('closed', { code: frame.code, message: frame.message })
					} else {
						// 服务端回完错误帧还会继续读，连接没断，别把它报成已关闭。
						setState(state, { code: frame.code, message: frame.message })
					}
					break
			}
		}

		current.onclose = (event) => {
			stopHeartbeat()
			if (socket === current) {
				socket = null
			}
			if (closed || stoppedByServer) {
				return
			}

			// 同一身份在另一个窗口连上会把这条顶掉；再重连只会互相踢，停下来。
			if (event.code === REPLACED_CLOSE_CODE) {
				stoppedByServer = true
				setState('closed', {
					code: 'chat_replaced',
					message: '同一身份已在另一个窗口连接',
				})
				return
			}

			setState('reconnecting')
			retryTimer = setTimeout(() => {
				retryTimer = null
				connect(true)
			}, retryDelay)
			retryDelay = Math.min(retryDelay * 2, RECONNECT_MAX_MS)
		}

		// 浏览器不暴露握手状态和原因，细节只能等 onclose；这里只留下原始事件。
		current.onerror = (event) => {
			console.warn('chat: 连接出错', event)
		}
	}

	const send = (text: string): boolean => {
		const trimmed = text.trim()
		if (trimmed === '' || [...trimmed].length > CHAT_TEXT_LIMIT) {
			return false
		}
		if (!socket || socket.readyState !== WebSocket.OPEN) {
			return false
		}
		try {
			socket.send(
				JSON.stringify({ type: 'message', kind: 'text', text: trimmed }),
			)
			return true
		} catch (error) {
			console.warn('chat: 发送失败', error)
			return false
		}
	}

	const sendRename = (name: string) => {
		if (!socket || socket.readyState !== WebSocket.OPEN) {
			return
		}
		try {
			socket.send(JSON.stringify({ type: 'rename', name }))
		} catch (error) {
			console.warn('chat: 改名发送失败', error)
		}
	}

	// sendFile 只发文件 id；文件元数据和局域网 URL 由服务端查文件表后生成。
	const sendFile = (fileId: string): boolean => {
		if (fileId === '' || !socket || socket.readyState !== WebSocket.OPEN) {
			return false
		}
		try {
			socket.send(JSON.stringify({ type: 'message', kind: 'file', fileId }))
			return true
		} catch (error) {
			console.warn('chat: 发送文件消息失败', error)
			return false
		}
	}

	// 没连上时只记下名字，下次建连或 open 时再提交。
	const rename = (name: string) => {
		currentName = name
		sendRename(name)
	}

	const close = () => {
		if (closed) {
			return
		}
		closed = true

		if (retryTimer !== null) {
			clearTimeout(retryTimer)
			retryTimer = null
		}
		stopHeartbeat()
		socket?.close()
		socket = null

		setState('closed')
	}

	connect()

	return { send, sendFile, rename, close }
}
