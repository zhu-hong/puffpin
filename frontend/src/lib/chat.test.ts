import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type ChatState, createChat, resolveChatFileURL } from './chat'

// config/app 在模块加载时读 hasWails 与 window.location，测试入口要先垫上。
vi.hoisted(() => {
	;(globalThis as { hasWails?: boolean }).hasWails = false
	;(globalThis as { window?: unknown }).window = {
		location: { origin: 'http://localhost:9245' },
	}
	const stored = new Map<string, string>()
	;(globalThis as { localStorage?: unknown }).localStorage = {
		getItem: (key: string) => stored.get(key) ?? null,
		setItem: (key: string, value: string) => stored.set(key, value),
		removeItem: (key: string) => stored.delete(key),
	}
})

type RecordedState = { state: ChatState; code?: string }

class FakeSocket {
	static readonly CONNECTING = 0
	static readonly OPEN = 1
	static readonly CLOSING = 2
	static readonly CLOSED = 3
	static instances: FakeSocket[] = []

	readonly url: string
	readyState = FakeSocket.CONNECTING
	sent: string[] = []
	closed = 0
	onopen: (() => void) | null = null
	onmessage: ((event: { data: unknown }) => void) | null = null
	onclose: ((event: { code: number; reason: string }) => void) | null = null
	onerror: ((event: unknown) => void) | null = null

	constructor(url: string) {
		this.url = url
		FakeSocket.instances.push(this)
	}

	send(data: string): void {
		if (this.readyState !== FakeSocket.OPEN) {
			throw new Error('socket is not open')
		}
		this.sent.push(data)
	}

	close(): void {
		this.closed += 1
		this.readyState = FakeSocket.CLOSED
	}

	open(): void {
		this.readyState = FakeSocket.OPEN
		this.onopen?.()
	}

	receive(frame: unknown): void {
		const data = typeof frame === 'string' ? frame : JSON.stringify(frame)
		this.onmessage?.({ data })
	}

	serverClose(code: number, reason = ''): void {
		this.readyState = FakeSocket.CLOSED
		this.onclose?.({ code, reason })
	}
}

function welcome(): Record<string, unknown> {
	return {
		type: 'welcome',
		self: { id: 'me', name: '甲' },
		members: [{ id: 'me', name: '甲' }],
	}
}

// 接管心跳的 setInterval，让测试能模拟后台标签页里「时钟走了很久，回调才被调用一次」的节流。
function captureHeartbeatIntervals(): (() => void)[] {
	const intervals: (() => void)[] = []
	vi.spyOn(globalThis, 'setInterval').mockImplementation(((
		callback: () => void,
	) => {
		intervals.push(callback)
		return 1_000_000 + intervals.length
	}) as unknown as typeof globalThis.setInterval)
	return intervals
}

function create(options: { name?: string } = {}) {
	const states: RecordedState[] = []
	const messages: unknown[] = []
	const members: unknown[] = []
	const chat = createChat({
		name: options.name ?? '甲',
		onMessage: (message) => messages.push(message),
		onMembers: (list) => members.push(list),
		onState: (state, error) => states.push({ state, code: error?.code }),
	})
	const socket = FakeSocket.instances[FakeSocket.instances.length - 1]
	return { chat, socket, states, messages, members }
}

beforeEach(() => {
	vi.useFakeTimers()
	FakeSocket.instances = []
	vi.stubGlobal('WebSocket', FakeSocket)
})

afterEach(() => {
	vi.restoreAllMocks()
	vi.useRealTimers()
	vi.unstubAllGlobals()
})

describe('chat 状态机', () => {
	it('welcome 后进入 open，send 发送文本并拒绝空消息和超长文本', () => {
		const { chat, socket, states, members } = create()

		expect(socket.url).toContain('/api/chat/ws?id=')
		expect(socket.url).toContain('name=%E7%94%B2')
		expect(states[0]).toEqual({ state: 'connecting' })

		socket.open()
		socket.receive(welcome())
		expect(states.at(-1)).toEqual({ state: 'open' })
		expect(members).toHaveLength(1)

		expect(chat.send(' 你好 ')).toBe(true)
		expect(JSON.parse(socket.sent[0])).toEqual({
			type: 'message',
			kind: 'text',
			text: '你好',
		})
		expect(chat.send('   ')).toBe(false)
		expect(chat.send('a'.repeat(2001))).toBe(false)

		expect(chat.sendFile('abc')).toBe(true)
		expect(JSON.parse(socket.sent[1])).toEqual({
			type: 'message',
			kind: 'file',
			fileId: 'abc',
		})
		expect(chat.sendFile('')).toBe(false)
	})

	it('断开后按 1s 起翻倍退避重连，welcome 后重置', () => {
		const { socket, states } = create()
		socket.open()
		socket.receive(welcome())

		socket.serverClose(1006)
		expect(states.at(-1)).toEqual({ state: 'reconnecting' })
		vi.advanceTimersByTime(999)
		expect(FakeSocket.instances).toHaveLength(1)
		vi.advanceTimersByTime(1)
		expect(FakeSocket.instances).toHaveLength(2)

		const second = FakeSocket.instances[1]
		second.serverClose(1006)
		vi.advanceTimersByTime(1999)
		expect(FakeSocket.instances).toHaveLength(2)
		vi.advanceTimersByTime(1)
		expect(FakeSocket.instances).toHaveLength(3)

		FakeSocket.instances[2].open()
		FakeSocket.instances[2].receive(welcome())
		FakeSocket.instances[2].serverClose(1006)
		vi.advanceTimersByTime(1000)
		expect(FakeSocket.instances).toHaveLength(4)
	})

	it('chat_full 后停止重连', () => {
		const { socket, states } = create()
		socket.open()
		socket.receive(welcome())
		socket.receive({ type: 'error', code: 'chat_full', message: '房间已满' })
		expect(states.at(-1)).toEqual({ state: 'closed', code: 'chat_full' })

		socket.serverClose(4001)
		vi.advanceTimersByTime(60_000)
		expect(FakeSocket.instances).toHaveLength(1)
	})

	it('4002 顶替后停止重连并提示同一身份已在另一窗口连接', () => {
		const { socket, states } = create()
		socket.open()
		socket.receive(welcome())
		socket.serverClose(4002, 'replaced')

		expect(states.at(-1)).toEqual({ state: 'closed', code: 'chat_replaced' })
		vi.advanceTimersByTime(60_000)
		expect(FakeSocket.instances).toHaveLength(1)
	})

	it('握手期间改名，open 后补发 rename 帧', () => {
		const { chat, socket } = create()
		chat.rename('新名')
		expect(socket.sent).toHaveLength(0)

		socket.open()
		expect(JSON.parse(socket.sent[0])).toEqual({
			type: 'rename',
			name: '新名',
		})
	})

	it('心跳 15s 发 ping，收到 pong 清零；连续两次漏回 pong 后才 close', () => {
		const { socket } = create()
		socket.open()
		socket.receive(welcome())
		socket.sent = []

		vi.advanceTimersByTime(15_000)
		expect(socket.sent).toContain(JSON.stringify({ type: 'ping' }))
		socket.receive({ type: 'pong' })

		vi.advanceTimersByTime(15_000)
		expect(socket.sent).toHaveLength(2)
		socket.receive({ type: 'pong' })

		vi.advanceTimersByTime(15_000)
		expect(socket.sent).toHaveLength(3)
		// 第一次漏回 pong 只计数，第二次心跳仍然发 ping；再下一次 tick 才关闭。
		vi.advanceTimersByTime(15_000)
		expect(socket.closed).toBe(0)
		expect(socket.sent).toHaveLength(4)
		vi.advanceTimersByTime(15_000)
		expect(socket.closed).toBe(1)
	})

	it('心跳回调被后台定时器节流延迟 43s 后，收到 pong 不误断', () => {
		const intervals = captureHeartbeatIntervals()
		const { socket } = create()
		socket.open()
		socket.receive(welcome())
		socket.sent = []

		vi.advanceTimersByTime(15_000)
		intervals[0]()
		expect(socket.sent).toEqual(['{"type":"ping"}'])
		socket.receive({ type: 'pong' })

		// 后台标签页的定时器被节流：时钟走了 43s，心跳回调只被调用这一次。
		vi.advanceTimersByTime(43_000)
		intervals[0]()
		expect(socket.closed).toBe(0)
		expect(socket.sent).toHaveLength(2)
	})

	it('close 清理定时器，不再重连或发心跳', () => {
		const { chat, socket, states } = create()
		socket.open()
		socket.receive(welcome())
		socket.sent = []

		chat.close()
		expect(states.at(-1)).toEqual({ state: 'closed' })
		vi.advanceTimersByTime(60_000)
		expect(socket.sent).toHaveLength(0)
		expect(FakeSocket.instances).toHaveLength(1)
	})
})

describe('chat 文件地址', () => {
	it('收到文件消息时把相对地址按当前 API_BASE 拼成完整地址', () => {
		const { socket, messages } = create()
		socket.open()
		socket.receive(welcome())
		socket.receive({
			type: 'message',
			kind: 'file',
			id: 'message-1',
			from: { id: 'peer', name: '乙' },
			file: {
				name: 'a.txt',
				size: 3,
				mime: 'text/plain',
				url: '/api/chat/files/abc/content',
			},
			ts: 1,
		})

		expect(messages[0]).toMatchObject({
			kind: 'file',
			file: { url: 'http://localhost:9245/api/chat/files/abc/content' },
		})
	})

	it('按传入的 API_BASE 解析文件地址', () => {
		expect(
			resolveChatFileURL(
				'/api/chat/files/abc/content',
				'https://192.168.1.10:12138',
			),
		).toBe('https://192.168.1.10:12138/api/chat/files/abc/content')
		expect(
			resolveChatFileURL(
				'/api/chat/files/abc/content',
				'http://127.0.0.1:12138',
			),
		).toBe('http://127.0.0.1:12138/api/chat/files/abc/content')
	})
})
