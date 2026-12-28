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
// 取消后任务从界面移除，仍要拦住迟到的进度和快照。
const lastSequence = new Map<string, number>()

// applyChatDownloadEvent 把 Wails 事件负载写进按 url 索引的下载状态。
// 负载来自绑定层，逐字段校验类型，坏数据只记录不写 store。
export function applyChatDownloadEvent(raw: unknown): void {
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
	if (sequence <= (lastSequence.get(url) ?? 0)) return
	lastSequence.set(url, sequence)
	if (state === 'cancelled') {
		const taskId = typeof payload.taskId === 'string' ? payload.taskId : ''
		const current = useChatFileStore.getState().downloads[url]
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
	const unsubscribe = Events.On('chat:download', (event) => {
		applyChatDownloadEvent(event.data)
	})
	try {
		for (const item of (await ListDownloads()) ?? []) {
			applyChatDownloadEvent(item)
		}
	} catch (cause) {
		unsubscribe()
		throw cause
	}
}

export function startChatDownloadEvents(): Promise<void> | undefined {
	if (typeof hasWails === 'undefined' || !hasWails) return
	eventsReady ??= restoreDownloads().catch((cause) => {
		eventsReady = undefined
		console.error('chat: 恢复下载状态失败', cause)
		toast.add({ type: 'error', title: '恢复下载状态失败' })
	})
	return eventsReady
}

// 保存框打开前先合并已有任务，避免重载时重复启动同一文件。
export async function startChatDownload(file: ChatFile): Promise<void> {
	if (typeof hasWails === 'undefined' || !hasWails) return
	await startChatDownloadEvents()
	if (!eventsReady) return
	const current = useChatFileStore.getState().downloads[file.url]
	if (current && current.state !== 'failed') {
		return
	}
	setDownloadTask(file.url, {
		state: 'starting',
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
		if (!started.TaskID) {
			if (current) setDownloadTask(file.url, current)
			else clearDownloadTask(file.url)
			return
		}
		// 事件通常在返回前就到了；没有事件时先进入下载态。
		const after = useChatFileStore.getState().downloads[file.url]
		if (after && after.state === 'starting') {
			setDownloadTask(file.url, {
				state: 'downloading',
				received: 0,
				total: file.size,
				taskId: started.TaskID,
			})
		} else if (after && !after.taskId) {
			// 事件可能先于 StartDownload 返回到达；taskId 由返回值补上，
			// 取消按钮才有可用的 id。
			setDownloadTask(file.url, { taskId: started.TaskID })
		}
	} catch (cause) {
		console.error('chat: 启动下载失败', cause)
		if (current) setDownloadTask(file.url, current)
		else clearDownloadTask(file.url)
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
