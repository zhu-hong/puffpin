import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
	createTrackpadConnection,
	TRACKPAD_AWAKE,
	type TrackpadConnectionError,
	type TrackpadSocket,
	type TrackpadSocketOptions,
} from './connection'

class FakeSocket implements TrackpadSocket {
	readyState = 0
	onopen: (() => void) | null = null
	onmessage: ((event: { data: unknown }) => void) | null = null
	onclose: ((event: { code: number; reason: string }) => void) | null = null
	onerror: ((event: unknown) => void) | null = null
	sent: string[] = []
	closedWith: { code?: number; reason?: string } | null = null

	send(data: string): void {
		if (this.readyState !== 1) {
			throw new Error('socket is not open')
		}
		this.sent.push(data)
	}

	close(code?: number, reason?: string): void {
		this.closedWith = { code, reason }
		this.readyState = 3
	}

	open(): void {
		this.readyState = 1
		this.onopen?.()
	}

	message(frame: unknown): void {
		this.onmessage?.({
			data: typeof frame === 'string' ? frame : JSON.stringify(frame),
		})
	}

	serverClose(code = 1006, reason = ''): void {
		this.readyState = 3
		this.onclose?.({ code, reason })
	}
}

function setup(extra: Partial<TrackpadSocketOptions> = {}) {
	const sockets: FakeSocket[] = []
	const urls: string[] = []
	const options: TrackpadSocketOptions = {
		...extra,
		createSocket: (url) => {
			urls.push(url)
			const socket = new FakeSocket()
			sockets.push(socket)
			return socket
		},
	}
	const connection = createTrackpadConnection(
		'ws://test/api/trackpad/ws',
		options,
	)
	connection.setActive(true)
	return { connection, sockets, urls }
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

beforeEach(() => {
	vi.useFakeTimers()
	vi.setSystemTime(new Date(0))
})

afterEach(() => {
	vi.restoreAllMocks()
	vi.useRealTimers()
})

describe('createTrackpadConnection', () => {
	it('连接后发送输入并等待 typed/keyed 确认', async () => {
		const { connection, sockets, urls } = setup()
		expect(urls).toEqual(['ws://test/api/trackpad/ws'])
		expect(connection.snapshot().state).toBe('connecting')
		const socket = sockets[0]

		expect(connection.send({ type: 'click', button: 'left' })).toBe(false)
		socket.open()
		expect(connection.send({ type: 'click', button: 'left' })).toBe(false)
		socket.message({ type: 'control', state: 'granted' })
		expect(connection.send({ type: 'click', button: 'left' })).toBe(true)
		expect(JSON.parse(socket.sent[0])).toEqual({
			type: 'click',
			button: 'left',
		})

		const typed = connection.sendText('你好')
		expect(JSON.parse(socket.sent[1])).toEqual({ type: 'text', text: '你好' })
		socket.message({ type: 'typed', chars: 2 })
		await expect(typed).resolves.toBe(2)

		const keyed = connection.sendKey('enter')
		expect(JSON.parse(socket.sent[2])).toEqual({
			type: 'key',
			key: 'enter',
		})
		socket.message({ type: 'keyed', key: 'enter' })
		await expect(keyed).resolves.toBeUndefined()

		const backspace = connection.sendKey('backspace')
		expect(JSON.parse(socket.sent[3])).toEqual({
			type: 'key',
			key: 'backspace',
		})
		socket.message({ type: 'keyed', key: 'backspace' })
		await expect(backspace).resolves.toBeUndefined()
	})

	it('网络断开按退避时间重连', () => {
		const { connection, sockets } = setup()
		sockets[0].open()
		sockets[0].serverClose(1006)
		expect(connection.snapshot().state).toBe('reconnecting')
		expect(sockets).toHaveLength(1)

		vi.advanceTimersByTime(999)
		expect(sockets).toHaveLength(1)
		vi.advanceTimersByTime(1)
		expect(sockets).toHaveLength(2)
		expect(connection.snapshot().state).toBe('reconnecting')

		sockets[1].serverClose(1006)
		vi.advanceTimersByTime(1699)
		expect(sockets).toHaveLength(2)
		vi.advanceTimersByTime(1)
		expect(sockets).toHaveLength(3)

		sockets[2].open()
		expect(connection.snapshot().state).toBe('open')
	})

	it('错误帧停止自动重连，手动重连后重新建连', () => {
		const { connection, sockets } = setup()
		const socket = sockets[0]
		socket.open()
		socket.message({
			type: 'error',
			code: 'trackpad_input_failed',
			message: '输入注入失败',
		})

		expect(connection.snapshot()).toEqual({
			state: 'closed',
			error: { code: 'trackpad_input_failed', message: '输入注入失败' },
		})
		expect(socket.closedWith).not.toBeNull()
		vi.advanceTimersByTime(10000)
		expect(sockets).toHaveLength(1)

		connection.reconnect()
		expect(connection.snapshot().state).toBe('connecting')
		expect(sockets).toHaveLength(2)
	})

	it('消息格式错误只拒绝当前请求，不关闭连接', async () => {
		const rejected: TrackpadConnectionError[] = []
		const { connection, sockets } = setup({
			onMessageRejected: (error) => rejected.push(error),
		})
		const socket = sockets[0]
		socket.open()
		socket.message({ type: 'control', state: 'granted' })
		const pending = connection.sendKey('enter')

		socket.message({
			type: 'error',
			code: 'trackpad_bad_message',
			message: '消息格式不对',
		})

		await expect(pending).rejects.toMatchObject({
			code: 'trackpad_bad_message',
			message: '消息格式不对',
		})
		expect(rejected).toEqual([
			{ code: 'trackpad_bad_message', message: '消息格式不对' },
		])
		expect(connection.snapshot()).toEqual({ state: 'open', control: 'granted' })
		expect(socket.closedWith).toBeNull()

		const backspace = connection.sendKey('backspace')
		expect(JSON.parse(socket.sent[1])).toEqual({
			type: 'key',
			key: 'backspace',
		})
		socket.message({ type: 'keyed', key: 'backspace' })
		await expect(backspace).resolves.toBeUndefined()
	})

	it('收到 awake 时通知界面、拒绝待确认请求并保持连接', async () => {
		const { connection, sockets } = setup()
		const socket = sockets[0]
		let awakeCount = 0
		const unsubscribe = connection.subscribeAwake(() => {
			awakeCount += 1
		})
		socket.open()

		socket.message({ type: 'control', state: 'granted' })
		socket.message({ type: 'awake' })
		expect(awakeCount).toBe(1)
		expect(connection.snapshot()).toEqual({ state: 'open', control: 'granted' })

		const pending = connection.sendText('保留草稿')
		socket.message({ type: 'awake' })
		await expect(pending).rejects.toMatchObject({ code: TRACKPAD_AWAKE })
		expect(awakeCount).toBe(2)
		expect(connection.snapshot()).toEqual({ state: 'open', control: 'granted' })
		expect(socket.closedWith).toBeNull()

		unsubscribe()
		socket.message({ type: 'awake' })
		expect(awakeCount).toBe(2)

		const keyed = connection.sendKey('enter')
		socket.message({ type: 'keyed', key: 'enter' })
		await expect(keyed).resolves.toBeUndefined()
	})

	it.each([
		[4004, 'trackpad_permission_required'],
		[1011, 'trackpad_input_failed'],
		[1008, 'trackpad_protocol_error'],
	])('关闭码 %i 停止自动重连', (code, expectedCode) => {
		const { connection, sockets } = setup()
		sockets[0].open()
		sockets[0].serverClose(code, 'server reason')

		expect(connection.snapshot().state).toBe('closed')
		expect(connection.snapshot().error?.code).toBe(expectedCode)
		vi.advanceTimersByTime(10000)
		expect(sockets).toHaveLength(1)
	})

	it('占用时不轮询，手动接管复用连接且断线重连不再次接管', () => {
		const { connection, sockets } = setup()
		const first = sockets[0]
		first.open()
		first.message({ type: 'control', state: 'occupied' })
		vi.advanceTimersByTime(10000)
		expect(first.sent).toEqual([])
		connection.takeover()
		connection.takeover()
		expect(first.sent).toEqual(['{"type":"takeover"}'])
		first.message({ type: 'control', state: 'granted' })
		expect(connection.snapshot().control).toBe('granted')
		first.serverClose()
		vi.advanceTimersByTime(1000)
		expect(sockets).toHaveLength(2)
		sockets[1].open()
		sockets[1].message({ type: 'control', state: 'occupied' })
		expect(sockets[1].sent).toEqual([])
		expect(connection.snapshot().control).toBe('occupied')
	})

	it('控制者切页保留连接，后台失权后仅回到前台才申请空闲控制权', () => {
		const { connection, sockets } = setup()
		const socket = sockets[0]
		socket.open()
		socket.message({ type: 'control', state: 'available' })
		socket.message({ type: 'control', state: 'available' })
		connection.setActive(false)
		connection.setActive(true)
		expect(socket.sent).toEqual(['{"type":"acquire"}'])
		socket.message({ type: 'control', state: 'granted' })
		connection.setActive(false)
		expect(connection.send({ type: 'click', button: 'left' })).toBe(false)
		connection.setActive(true)
		expect(connection.snapshot().control).toBe('granted')
		connection.setActive(false)
		socket.message({ type: 'control', state: 'occupied', reason: 'takeover' })
		socket.message({ type: 'control', state: 'available' })
		expect(socket.sent).toHaveLength(1)
		connection.setActive(true)
		expect(socket.sent).toEqual(['{"type":"acquire"}', '{"type":"acquire"}'])
		expect(socket.closedWith).toBeNull()
		expect(sockets).toHaveLength(1)
	})

	it('前台失权时拒绝待确认输入，只有收到空闲事件才申请', async () => {
		const { connection, sockets } = setup()
		const socket = sockets[0]
		socket.open()
		socket.message({ type: 'control', state: 'granted' })
		const pending = connection.sendText('保留草稿')
		socket.message({ type: 'control', state: 'occupied', reason: 'takeover' })
		await expect(pending).rejects.toThrow('控制权')
		expect(socket.sent).toHaveLength(1)
		socket.message({ type: 'control', state: 'available' })
		expect(socket.sent[1]).toBe('{"type":"acquire"}')
	})

	it('后台重连只观察，回到前台才申请', () => {
		const { connection, sockets } = setup()
		connection.setActive(false)
		sockets[0].serverClose()
		vi.advanceTimersByTime(1000)
		sockets[1].open()
		sockets[1].message({ type: 'control', state: 'available' })
		expect(sockets[1].sent).toEqual([])
		connection.setActive(true)
		expect(sockets[1].sent).toEqual(['{"type":"acquire"}'])
	})

	it('心跳发送 ping，连续漏回 pong 后关闭连接', () => {
		const { sockets } = setup()
		const socket = sockets[0]
		socket.open()

		vi.advanceTimersByTime(15000)
		expect(socket.sent).toEqual(['{"type":"ping"}'])

		socket.message({ type: 'pong' })
		vi.advanceTimersByTime(30000)
		expect(socket.closedWith).toBeNull()

		vi.advanceTimersByTime(15000)
		expect(socket.closedWith).not.toBeNull()
	})

	it('心跳回调被后台定时器节流延迟 43s 后，收到 pong 不误断', () => {
		const { sockets } = setup()
		const intervals = captureHeartbeatIntervals()
		const socket = sockets[0]
		socket.open()

		vi.advanceTimersByTime(15000)
		intervals[0]()
		expect(socket.sent).toEqual(['{"type":"ping"}'])
		socket.message({ type: 'pong' })

		// 后台标签页的定时器被节流：时钟走了 43s，心跳回调只被调用这一次。
		vi.advanceTimersByTime(43000)
		intervals[0]()
		expect(socket.closedWith).toBeNull()
		expect(socket.sent).toEqual(['{"type":"ping"}', '{"type":"ping"}'])
	})

	it('连接断开时拒绝等待确认的请求', async () => {
		const { connection, sockets } = setup()
		sockets[0].open()
		sockets[0].message({ type: 'control', state: 'granted' })
		const pending = connection.sendText('hello')
		sockets[0].serverClose(1006)
		await expect(pending).rejects.toThrow('连接已断开')

		await expect(connection.sendKey('enter')).rejects.toThrow('还未连接')
	})

	it('同一时间只允许一个文字或按键请求', async () => {
		const { connection, sockets } = setup()
		sockets[0].open()
		sockets[0].message({ type: 'control', state: 'granted' })
		const first = connection.sendText('a')
		await expect(connection.sendKey('enter')).rejects.toThrow(
			'上一条输入还没完成',
		)
		sockets[0].message({ type: 'typed', chars: 1 })
		await expect(first).resolves.toBe(1)
	})

	it('close 取消待执行的重连', () => {
		const { connection, sockets } = setup()
		sockets[0].serverClose(1006)
		expect(connection.snapshot().state).toBe('reconnecting')
		connection.close()
		vi.advanceTimersByTime(10000)
		expect(sockets).toHaveLength(1)
		expect(connection.snapshot()).toEqual({ state: 'closed' })
	})

	it('订阅能立即收到当前状态和后续变化', () => {
		const { connection, sockets } = setup()
		const states: string[] = []
		const unsubscribe = connection.subscribe((snapshot) => {
			states.push(snapshot.state)
		})
		sockets[0].open()
		unsubscribe()
		sockets[0].serverClose(1006)

		expect(states).toEqual(['connecting', 'open'])
	})
})
