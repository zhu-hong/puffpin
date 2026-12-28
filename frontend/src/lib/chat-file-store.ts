import { create } from 'zustand'

export type UploadState =
	'waiting' | 'hashing' | 'uploading' | 'finishing' | 'ready' | 'failed'

export type UploadTask = {
	id: string
	uploadId: string | null
	name: string
	size: number
	mime: string
	lastModified: number
	state: UploadState
	// 当前阶段已处理字节：读取中/上传中为已读或已发字节，校验中为文件大小。
	loaded: number
	error?: string
}

export type DownloadState = 'starting' | 'downloading' | 'done' | 'failed'

export type DownloadTask = {
	name?: string
	sequence?: number
	state: DownloadState
	received: number
	total: number
	path?: string
	message?: string
	// Wails 下载任务的 id；取消下载要靠它找到后台任务。
	taskId?: string
}

type ChatFileStore = {
	// 多文件上传任务；完成并发出消息后移除，失败/待发送时保留供重试。
	uploads: UploadTask[]
	// 下载状态按 file.url 索引，多条同 URL 的消息共享一个状态。
	downloads: Record<string, DownloadTask>
	addUpload: (task: UploadTask) => void
	patchUpload: (id: string, patch: Partial<UploadTask>) => void
	removeUpload: (id: string) => void
	setDownload: (url: string, patch: Partial<DownloadTask> | null) => void
}

export const useChatFileStore = create<ChatFileStore>((set) => ({
	uploads: [],
	downloads: {},
	addUpload: (task) => set((state) => ({ uploads: [...state.uploads, task] })),
	patchUpload: (id, patch) =>
		set((state) => {
			const index = state.uploads.findIndex((task) => task.id === id)
			if (index === -1) return state
			const uploads = state.uploads.slice()
			uploads[index] = { ...uploads[index], ...patch }
			return { uploads }
		}),
	removeUpload: (id) =>
		set((state) => ({
			uploads: state.uploads.filter((task) => task.id !== id),
		})),
	setDownload: (url, patch) =>
		set((state) => {
			if (patch === null) {
				const next = { ...state.downloads }
				delete next[url]
				return { downloads: next }
			}
			const current: DownloadTask = state.downloads[url] ?? {
				state: 'starting',
				received: 0,
				total: 0,
			}
			const downloads = { ...state.downloads, [url]: { ...current, ...patch } }
			if (patch.state === 'done' || patch.state === 'failed') {
				let count = 0
				let oldest: string | undefined
				for (const key in downloads) {
					const task = downloads[key]
					if (task.state !== 'done' && task.state !== 'failed') continue
					count++
					if (
						oldest === undefined ||
						(task.sequence ?? 0) <= (downloads[oldest].sequence ?? 0)
					) {
						oldest = key
					}
				}
				if (count > 20 && oldest !== undefined) delete downloads[oldest]
			}
			return { downloads }
		}),
}))

export function addUploadTask(task: UploadTask): void {
	useChatFileStore.getState().addUpload(task)
}

export function removeUploadTask(id: string): void {
	useChatFileStore.getState().removeUpload(id)
}

export function setDownloadTask(
	url: string,
	patch: Partial<DownloadTask>,
): void {
	useChatFileStore.getState().setDownload(url, patch)
}

export function clearDownloadTask(url: string): void {
	useChatFileStore.getState().setDownload(url, null)
}
