import { describe, expect, it } from 'vitest'
import {
	chunkIndex,
	completeMeta,
	defaultRequestHandler,
	HASH,
	hashFileMock,
	ID,
	installStorage,
	makeFile,
	mockPut,
	mockRequest,
	putUploadBlobMock,
	SIZE,
	sendChatFileMock,
	uploadingStatus,
	waitFor,
} from '@/lib/chat-upload.fixtures'
import { useChatFileStore } from './chat-file-store'
// 先注册夹具中的模拟依赖，再加载上传模块。
import { uploadChatFile } from './chat-upload'

describe('chat-upload', () => {
	it('计算哈希后并发上传分片，进度汇总并完成', async () => {
		const storage = installStorage()
		const states: string[] = []
		const unsubscribe = useChatFileStore.subscribe((state) => {
			for (const upload of state.uploads) {
				const label = `${upload.state}:${upload.loaded}`
				if (states[states.length - 1] !== label) {
					states.push(label)
				}
			}
		})
		hashFileMock.mockImplementation(
			async (
				_slices: unknown,
				options?: { onProgress?: (loaded: number, total: number) => void },
			) => {
				options?.onProgress?.(6, SIZE)
				return HASH
			},
		)
		let createBody: Record<string, unknown> | null = null
		let completePath = ''
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				createBody = JSON.parse(String(init?.body)) as Record<string, unknown>
				return uploadingStatus()
			}
			if (path.endsWith('/complete') && method === 'POST') {
				completePath = path
				return completeMeta(ID)
			}
			throw new Error(`unexpected ${method} ${path}`)
		})
		const started: number[] = []
		const pending = new Map<
			number,
			{
				resolve: () => void
				onProgress: (loaded: number, total: number) => void
			}
		>()
		mockPut(
			(path, _blob, options) =>
				new Promise((resolve) => {
					const index = chunkIndex(path)
					started.push(index)
					pending.set(index, {
						resolve,
						onProgress: (loaded, total) => options?.onProgress?.(loaded, total),
					})
				}),
		)

		const file = makeFile()
		const id = uploadChatFile(file)
		await waitFor(() => started.length === 3)

		// All three chunks start before any of them finishes.
		expect([...started].sort()).toEqual([0, 1, 2])
		pending.get(0)?.onProgress(2, 4)
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === id)
					?.loaded === 2,
		)
		pending.get(1)?.resolve()
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === id)
					?.loaded === 6,
		)
		pending.get(0)?.resolve()
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === id)
					?.loaded === 8,
		)
		pending.get(2)?.resolve()

		await waitFor(() => useChatFileStore.getState().uploads.length === 0)
		unsubscribe()

		expect(createBody).toMatchObject({
			name: 'a.bin',
			size: SIZE,
			mime: 'application/octet-stream',
			hash: HASH,
		})
		expect(completePath).toBe(`/api/chat/files/${ID}/complete`)
		expect(sendChatFileMock).toHaveBeenCalledWith(ID)
		expect(states.some((state) => state.startsWith('waiting:'))).toBe(true)
		expect(states.some((state) => state.startsWith('hashing:'))).toBe(true)
		expect(states.some((state) => state.startsWith('uploading:'))).toBe(true)
		expect(states.some((state) => state.startsWith('finishing:'))).toBe(true)
		expect(storage.size).toBe(0)
	})

	it('receivedChunks 的重复索引只计一次进度', async () => {
		installStorage()
		const file = makeFile()
		mockRequest(
			defaultRequestHandler({
				'POST /api/chat/files': () =>
					uploadingStatus({ receivedChunks: [0, 0, 2] }),
			}),
		)
		let finish: (() => void) | undefined
		mockPut(
			() =>
				new Promise<void>((resolve) => {
					finish = resolve
				}),
		)
		const id = uploadChatFile(file)
		await waitFor(() => finish !== undefined)
		const task = useChatFileStore
			.getState()
			.uploads.find((entry) => entry.id === id)
		expect(task?.loaded).toBe(8)
		finish?.()
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)
	})

	it('多文件队列最多三个任务活跃，其余等待', async () => {
		const files = [0, 1, 2, 3].map((index) =>
			makeFile(`f${index}.bin`, `0123456789ab`),
		)
		const resolvers: Array<(hash: string) => void> = []
		hashFileMock.mockImplementation(
			() =>
				new Promise<string>((resolve) => {
					resolvers.push(resolve)
				}),
		)
		mockRequest(
			defaultRequestHandler({
				'POST /api/chat/files': (_path, init) => {
					const body = JSON.parse(String(init?.body)) as {
						name: string
						hash: string
					}
					return uploadingStatus({
						id: body.name === 'f0.bin' ? ID : `id-${body.name}`,
						name: body.name,
						state: 'ready',
						hash: body.hash,
						receivedChunks: [0, 1, 2],
					})
				},
			}),
		)

		const ids = files.map((file) => uploadChatFile(file))
		await waitFor(() => hashFileMock.mock.calls.length === 3)
		const before = useChatFileStore.getState().uploads
		expect(before.filter((task) => task.state === 'hashing')).toHaveLength(3)
		expect(before.filter((task) => task.state === 'waiting')).toHaveLength(1)
		expect(before.find((task) => task.state === 'waiting')?.id).toBe(ids[3])

		resolvers[0]?.(HASH)
		resolvers[1]?.(HASH)
		resolvers[2]?.(HASH)
		await waitFor(() => hashFileMock.mock.calls.length === 4)
		resolvers[3]?.(HASH)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)
		expect(sendChatFileMock).toHaveBeenCalledTimes(4)
	})

	it('空文件不上传分片，只创建并完成', async () => {
		const file = makeFile('empty.bin', '')
		let createdSize = -1
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				const body = JSON.parse(String(init?.body)) as { size: number }
				createdSize = body.size
				return uploadingStatus({
					id: ID,
					name: 'empty.bin',
					size: 0,
					chunks: 0,
					receivedChunks: [],
				})
			}
			if (path.endsWith('/complete')) {
				return completeMeta(ID)
			}
			throw new Error(`unexpected ${method} ${path}`)
		})

		uploadChatFile(file)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)

		expect(createdSize).toBe(0)
		expect(putUploadBlobMock).not.toHaveBeenCalled()
		expect(sendChatFileMock).toHaveBeenCalledWith(ID)
	})
})
