import { toast } from '@/components/ui/toast'
import type { ChatFile } from './chat'
import {
	clearDownloadTask,
	type DownloadTask,
	setDownloadTask,
	useChatFileStore,
} from './chat-file-store'
import { errorMessage } from './error-message'

let eventsReady: Promise<void> | undefined
let subscribed = false
// 进行中的序号由 store 持有。终态只保留有限的去重记录，避免长期驻留时累积 URL。
const terminalSequences = new Map<string, number>()
const terminalLimit = 64
let retiredThrough = 0

function rememberTerminal(url: string, sequence: number) {
	terminalSequences.delete(url)
	terminalSequences.set(url, sequence)
	if (terminalSequences.size > terminalLimit) {
		const oldest = terminalSequences.entries().next().value
		if (oldest) {
			retiredThrough = Math.max(retiredThrough, oldest[1])
			terminalSequences.delete(oldest[0])
		}
	}
}

// applyChatDownloadEvent 把 Wails 事件负载写进按 url 索引的下载状态。
// 负载来自绑定层，逐字段校验类型，坏数据只记录不写 store。
export function applyChatDownloadEvent(raw: unknown): void {
	mergeDownload(raw, false)
}

function mergeDownload(raw: unknown, snapshot: boolean): void {
	if (!raw || typeof raw !== 'object') {
		console.warn('chat: 下载事件格式不对', raw)
		return
	}
	const payload = raw as Record<string, unknown>
	const url = typeof payload.url === 'string' ? payload.url : ''
	const state = payload.state
	const sequence = payload.sequence
	if (
		url === '' ||
		typeof sequence !== 'number' ||
		!Number.isSafeInteger(sequence) ||
		sequence <= 0 ||
		(state !== 'downloading' &&
			state !== 'done' &&
			state !== 'failed' &&
			state !== 'cancelled')
	) {
		console.warn('chat: 下载事件缺少字段', raw)
		return
	}
	const current = useChatFileStore.getState().downloads[url]
	if (
		sequence <=
		Math.max(current?.sequence ?? 0, terminalSequences.get(url) ?? 0)
	)
		return
	// 仅拒绝已经没有记录的过期事件；快照中的长时间停滞任务仍需恢复。
	if (!snapshot && !current && sequence <= retiredThrough) return
	if (state !== 'downloading') rememberTerminal(url, sequence)
	if (state === 'cancelled') {
		const taskId = typeof payload.taskId === 'string' ? payload.taskId : ''
		// 终态事件与进度事件走同一队列；迟到的旧任务取消事件不能清掉新任务。
		if (current && (!taskId || !current.taskId || current.taskId === taskId)) {
			clearDownloadTask(url)
		}
		return
	}
	const patch: Partial<DownloadTask> = {
		state,
		sequence,
		name: typeof payload.name === 'string' ? payload.name : undefined,
		received: typeof payload.received === 'number' ? payload.received : 0,
		total: typeof payload.total === 'number' ? payload.total : 0,
		path: typeof payload.path === 'string' ? payload.path : undefined,
		message: typeof payload.message === 'string' ? payload.message : undefined,
	}
	if (typeof payload.taskId === 'string' && payload.taskId !== '') {
		patch.taskId = payload.taskId
	}
	setDownloadTask(url, patch)
}

// 仅桌面加载 Wails。先订阅再取快照，两条路径共用后端序号去重。
async function restoreDownloads(): Promise<void> {
	const [{ Events }, { ListDownloads }] = await Promise.all([
		import('@wailsio/runtime'),
		import('../../bindings/local/puffpin/internal/service/fileservice'),
	])
	if (!subscribed) {
		Events.On('chat:download', (event) => applyChatDownloadEvent(event.data))
		subscribed = true
	}
	// 快照期间若有终态被淘汰，只对可能过期的记录重新取快照。
	// 旧的活跃任务可能长时间没有进度，不能直接按全局序号丢弃。
	const floor = retiredThrough
	const items = await ListDownloads()
	if (
		floor !== retiredThrough &&
		items?.some((item) => item.sequence <= retiredThrough)
	) {
		throw new Error('下载记录已更新，请重新获取')
	}
	for (const item of items ?? []) mergeDownload(item, true)
}

export function startChatDownloadEvents(): Promise<void> | undefined {
	if (typeof hasWails === 'undefined' || !hasWails) return
	eventsReady ??= restoreDownloads().catch((cause) => {
		eventsReady = undefined
		console.error('chat: 恢复下载状态失败', cause)
		toast.add({ type: 'error', title: '恢复下载状态失败' })
		if (typeof window !== 'undefined') {
			window.addEventListener('focus', retryRestore, { once: true })
		}
	})
	return eventsReady
}

function retryRestore() {
	void startChatDownloadEvents()
}

// 保存框打开前先合并已有任务，避免重载时重复启动同一文件。
export async function startChatDownload(file: ChatFile): Promise<void> {
	if (typeof hasWails === 'undefined' || !hasWails) return
	await startChatDownloadEvents()
	if (!subscribed) return
	const current = useChatFileStore.getState().downloads[file.url]
	if (current?.state === 'starting' || current?.state === 'downloading') {
		return
	}
	setDownloadTask(file.url, {
		state: 'starting',
		sequence: Math.max(current?.sequence ?? 0, retiredThrough),
		name: file.name,
		received: 0,
		total: file.size,
		path: undefined,
		message: undefined,
		taskId: undefined,
	})
	try {
		const { StartDownload } = await import(
			'../../bindings/local/puffpin/internal/service/fileservice'
		)
		const started = await StartDownload(file.url, file.name)
		const after = useChatFileStore.getState().downloads[file.url]
		if (after?.state !== 'starting') return
		if (!started.TaskID) {
			if (current) setDownloadTask(file.url, current)
			else clearDownloadTask(file.url)
			return
		}
		setDownloadTask(file.url, {
			state: 'downloading',
			received: 0,
			total: file.size,
			taskId: started.TaskID,
		})
	} catch (cause) {
		console.error('chat: 启动下载失败', cause)
		if (useChatFileStore.getState().downloads[file.url]?.state === 'starting') {
			if (current) setDownloadTask(file.url, current)
			else clearDownloadTask(file.url)
		}
		toast.add({ type: 'error', title: errorMessage(cause) })
	}
}

// cancelChatDownload 让 Wails 后台任务中止并删除未完成文件；界面由终态事件恢复。
export async function cancelChatDownload(file: ChatFile): Promise<void> {
	if (typeof hasWails === 'undefined' || !hasWails) {
		return
	}
	const taskId = useChatFileStore.getState().downloads[file.url]?.taskId
	if (!taskId) {
		return
	}
	try {
		const { CancelDownload } = await import(
			'../../bindings/local/puffpin/internal/service/fileservice'
		)
		await CancelDownload(taskId)
	} catch (cause) {
		console.error('chat: 取消下载失败', cause)
		toast.add({ type: 'error', title: errorMessage(cause) })
	}
}

// openChatDownloadLocation 在系统文件管理器里打开已保存文件所在的目录。
export async function openChatDownloadLocation(path: string): Promise<void> {
	if (typeof hasWails === 'undefined' || !hasWails) {
		return
	}
	try {
		const { OpenFileLocation } = await import(
			'../../bindings/local/puffpin/internal/service/fileservice'
		)
		await OpenFileLocation(path)
	} catch (cause) {
		console.error('chat: 打开文件位置失败', cause)
		toast.add({ type: 'error', title: errorMessage(cause) })
	}
}
