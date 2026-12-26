import { toast } from '@/components/ui/toast'
import type { ChatFile } from './chat'
import {
	clearDownloadTask,
	type DownloadTask,
	setDownloadTask,
	useChatFileStore,
} from './chat-file-store'
import { errorMessage } from './error-message'

let eventsStarted = false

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
	if (
		url === '' ||
		(state !== 'downloading' &&
			state !== 'done' &&
			state !== 'failed' &&
			state !== 'cancelled')
	) {
		console.warn('chat: 下载事件缺少字段', raw)
		return
	}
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

// startChatDownloadEvents 在应用启动时订阅一次 Wails 下载事件。
export function startChatDownloadEvents(): void {
	if (typeof hasWails === 'undefined' || !hasWails || eventsStarted) {
		return
	}
	eventsStarted = true
	void (async () => {
		try {
			const { Events } = await import('@wailsio/runtime')
			Events.On('chat:download', (event) => {
				applyChatDownloadEvent(event.data)
			})
		} catch (cause) {
			eventsStarted = false
			console.error('chat: 订阅下载事件失败', cause)
		}
	})()
}

// startChatDownload 在 Wails 窗口里打开保存框并启动后台下载。
export async function startChatDownload(file: ChatFile): Promise<void> {
	if (typeof hasWails === 'undefined' || !hasWails) {
		return
	}
	// 订阅失败过时 eventsStarted 会被复位；发起下载前再试一次，避免进度一直卡住。
	startChatDownloadEvents()
	const current = useChatFileStore.getState().downloads[file.url]
	if (current && current.state !== 'failed') {
		return
	}
	setDownloadTask(file.url, {
		state: 'starting',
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
			clearDownloadTask(file.url)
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
		clearDownloadTask(file.url)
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
