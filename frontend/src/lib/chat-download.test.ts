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
	StartDownload: vi.fn(),
}))

import {
	applyChatDownloadEvent,
	cancelChatDownload,
	openChatDownloadLocation,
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
			state: 'cancelled',
			received: 1,
			total: 2,
		})

		expect(useChatFileStore.getState().downloads[url]).toBeUndefined()
	})

	it('旧任务的 cancelled 事件不清除新下载任务', () => {
		const url = 'http://192.168.1.10:12138/api/chat/files/a/content'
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
