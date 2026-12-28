import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { cancelDownloadMock, openFileLocationMock, toastAddMock } = vi.hoisted(
	() => ({
		cancelDownloadMock: vi.fn(),
		openFileLocationMock: vi.fn(),
		toastAddMock: vi.fn(),
	}),
)

vi.mock('@/components/ui/toast', () => ({
	toast: { add: (...args: unknown[]) => toastAddMock(...args) },
}))
vi.mock('../../bindings/local/puffpin/internal/service/fileservice', () => ({
	CancelDownload: (...args: unknown[]) => cancelDownloadMock(...args),
	OpenFileLocation: (...args: unknown[]) => openFileLocationMock(...args),
	StartDownload: startDownload,
	ListDownloads: listDownloads,
}))

const { subscribe, listDownloads, startDownload } = vi.hoisted(() => ({
	startDownload: vi.fn(),
	subscribe: vi.fn(),
	listDownloads: vi.fn(),
}))

vi.mock('@wailsio/runtime', () => ({ Events: { On: subscribe } }))

import {
	applyChatDownloadEvent,
	cancelChatDownload,
	openChatDownloadLocation,
	startChatDownload,
	startChatDownloadEvents,
} from './chat-download'
import { useChatFileStore } from './chat-file-store'

describe('applyChatDownloadEvent', () => {
	beforeEach(() => {
		useChatFileStore.setState({ uploads: [], downloads: {} })
	})

	it('按 url 写入下载进度、完成和失败状态', () => {
		applyChatDownloadEvent({
			url: 'http://192.168.1.10:12138/api/chat/files/a/content',
			taskId: 'task',
			sequence: 1,
			state: 'downloading',
			received: 1024,
			total: 4096,
		})
		expect(
			useChatFileStore.getState().downloads[
				'http://192.168.1.10:12138/api/chat/files/a/content'
			],
		).toMatchObject({
			state: 'downloading',
			received: 1024,
			total: 4096,
			taskId: 'task',
		})

		applyChatDownloadEvent({
			url: 'http://192.168.1.10:12138/api/chat/files/a/content',
			sequence: 2,
			state: 'failed',
			received: 2048,
			total: 4096,
			message: '下载中断：boom',
		})
		expect(
			useChatFileStore.getState().downloads[
				'http://192.168.1.10:12138/api/chat/files/a/content'
			],
		).toMatchObject({ state: 'failed', message: '下载中断：boom' })

		applyChatDownloadEvent({
			url: 'http://192.168.1.10:12138/api/chat/files/a/content',
			sequence: 3,
			state: 'done',
			received: 4096,
			total: 4096,
			path: '/Users/z/Downloads/a.bin',
		})
		expect(
			useChatFileStore.getState().downloads[
				'http://192.168.1.10:12138/api/chat/files/a/content'
			],
		).toMatchObject({
			state: 'done',
			path: '/Users/z/Downloads/a.bin',
			message: undefined,
		})
	})

	it('忽略字段缺失或未知状态的负载', () => {
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
		applyChatDownloadEvent({ state: 'downloading', received: 1, total: 2 })
		applyChatDownloadEvent({
			url: 'http://example.test/a',
			state: 'paused',
			received: 1,
		})
		applyChatDownloadEvent('not-an-object')
		expect(useChatFileStore.getState().downloads).toEqual({})
		expect(warn).toHaveBeenCalledTimes(3)
		warn.mockRestore()
	})

	it('cancelled 事件清除匹配任务的下载状态', () => {
		const url = 'http://192.168.1.10:12138/api/chat/files/a/content'
		useChatFileStore.setState({
			downloads: {
				[url]: {
					state: 'downloading',
					received: 1,
					total: 2,
					taskId: 'task-1',
				},
			},
		})

		applyChatDownloadEvent({
			url,
			taskId: 'task-1',
			sequence: 4,
			state: 'cancelled',
			received: 1,
			total: 2,
		})

		expect(useChatFileStore.getState().downloads[url]).toBeUndefined()
	})

	it('旧任务的 cancelled 事件不清除新下载任务', () => {
		const url = 'http://192.168.1.10:12138/api/chat/files/b/content'
		useChatFileStore.setState({
			downloads: {
				[url]: {
					state: 'downloading',
					received: 1,
					total: 2,
					taskId: 'task-2',
				},
			},
		})

		applyChatDownloadEvent({
			url,
			taskId: 'task-1',
			sequence: 4,
			state: 'cancelled',
			received: 1,
			total: 2,
		})

		expect(useChatFileStore.getState().downloads[url]).toMatchObject({
			state: 'downloading',
			taskId: 'task-2',
		})
	})
})

it('重载时先订阅，快照不能覆盖更新的终态或恢复已取消的任务', async () => {
	vi.stubGlobal('hasWails', true)
	useChatFileStore.setState({ downloads: {} })
	try {
		const active = {
			url: 'active',
			name: '测试.zip',
			taskId: 'a',
			state: 'downloading',
			sequence: 1,
			received: 3,
			total: 8,
		}
		const done = { ...active, url: 'done', taskId: 'b', sequence: 2 }
		const cancelled = { ...active, url: 'cancelled', taskId: 'c', sequence: 3 }
		const failure = new Error('快照读取失败')
		const errorLog = vi.spyOn(console, 'error').mockImplementation(() => {})
		try {
			listDownloads.mockRejectedValueOnce(failure)
			await startChatDownloadEvents()
			expect(errorLog).toHaveBeenCalledWith('chat: 恢复下载状态失败', failure)
			const onEvent = subscribe.mock.calls[0][1]
			onEvent({ data: { ...active, url: 'live', sequence: 6 } })
			expect(useChatFileStore.getState().downloads.live.received).toBe(3)
		} finally {
			errorLog.mockRestore()
		}
		listDownloads.mockImplementationOnce(async () => {
			const onEvent = subscribe.mock.calls[0][1]
			onEvent({
				data: {
					...done,
					state: 'done',
					received: 8,
					sequence: 4,
					path: '/tmp/测试.zip',
				},
			})
			onEvent({ data: { ...cancelled, state: 'cancelled', sequence: 5 } })
			return [active, done, cancelled]
		})
		await Promise.all([startChatDownloadEvents(), startChatDownloadEvents()])
		expect(subscribe).toHaveBeenCalledTimes(1)
		const downloads = useChatFileStore.getState().downloads
		expect(downloads.active).toMatchObject({
			name: '测试.zip',
			state: 'downloading',
			taskId: 'a',
			received: 3,
		})
		expect(downloads.done).toMatchObject({
			state: 'done',
			path: '/tmp/测试.zip',
			received: 8,
		})
		expect(downloads.cancelled).toBeUndefined()
		startDownload.mockResolvedValueOnce({ TaskID: '' })
		await startChatDownload({
			url: 'done',
			name: '测试.zip',
			size: 8,
			mime: '',
		})
		expect(startDownload).toHaveBeenCalledWith('done', '测试.zip')
		expect(useChatFileStore.getState().downloads.done).toMatchObject({
			state: 'done',
			path: '/tmp/测试.zip',
		})
	} finally {
		vi.unstubAllGlobals()
	}
})

it('只保留最近 20 条终态，进行中不占名额，迟到的旧终态不会挤掉新记录', () => {
	useChatFileStore.setState({ downloads: {} })
	applyChatDownloadEvent({ url: 'running', state: 'downloading', sequence: 1 })
	for (let i = 21; i > 0; i--) {
		applyChatDownloadEvent({
			url: `file-${i}`,
			state: i % 2 ? 'done' : 'failed',
			sequence: i,
		})
	}
	const items = useChatFileStore.getState().downloads
	expect(items.running.state).toBe('downloading')
	expect(items['file-1']).toBeUndefined()
	expect(items['file-2'].state).toBe('failed')
	expect(items['file-21'].state).toBe('done')
	expect(Object.keys(items)).toHaveLength(21)
})

it('淘汰旧终态后不恢复已取消任务，仍接收其他活跃任务的乱序进度', () => {
	useChatFileStore.setState({ downloads: {} })
	applyChatDownloadEvent({ url: 'long', state: 'downloading', sequence: 1 })
	for (let i = 0; i < 100; i++) {
		applyChatDownloadEvent({
			url: `cancel-${i}`,
			state: 'cancelled',
			sequence: 100 + i,
		})
	}
	applyChatDownloadEvent({
		url: 'cancel-0',
		state: 'downloading',
		sequence: 99,
	})
	applyChatDownloadEvent({
		url: 'long',
		state: 'downloading',
		sequence: 2,
		received: 42,
	})
	const downloads = useChatFileStore.getState().downloads
	expect(downloads['cancel-0']).toBeUndefined()
	expect(downloads.long.received).toBe(42)
})

describe('cancelChatDownload', () => {
	beforeEach(() => {
		useChatFileStore.setState({ uploads: [], downloads: {} })
		cancelDownloadMock.mockReset()
	})

	it('用下载状态里的 taskId 调用 Wails binding', async () => {
		vi.stubGlobal('hasWails', true)
		const url = 'http://192.168.1.10:12138/api/chat/files/a/content'
		useChatFileStore.setState({
			downloads: {
				[url]: {
					state: 'downloading',
					received: 1,
					total: 2,
					taskId: 'task-1',
				},
			},
		})

		await cancelChatDownload({ name: 'a.bin', size: 2, mime: '', url })

		expect(cancelDownloadMock).toHaveBeenCalledWith('task-1')
		vi.unstubAllGlobals()
	})
})

describe('openChatDownloadLocation', () => {
	beforeEach(() => {
		openFileLocationMock.mockReset()
		toastAddMock.mockReset()
	})
	afterEach(() => {
		vi.unstubAllGlobals()
		vi.restoreAllMocks()
	})

	it('在 Wails 里用保存路径打开文件位置', async () => {
		vi.stubGlobal('hasWails', true)
		openFileLocationMock.mockResolvedValue(undefined)

		await openChatDownloadLocation('/Users/z/Downloads/a.bin')

		expect(openFileLocationMock).toHaveBeenCalledWith(
			'/Users/z/Downloads/a.bin',
		)
		expect(toastAddMock).not.toHaveBeenCalled()
	})

	it('打开文件位置失败时提示错误', async () => {
		vi.stubGlobal('hasWails', true)
		openFileLocationMock.mockRejectedValue(new Error('open failed'))
		const errorLog = vi.spyOn(console, 'error').mockImplementation(() => {})

		await openChatDownloadLocation('/Users/z/Downloads/a.bin')

		expect(errorLog).toHaveBeenCalled()
		expect(toastAddMock).toHaveBeenCalledWith({
			type: 'error',
			title: 'open failed',
		})
	})
})
