import { describe, expect, it, vi } from 'vitest'
import {
	CHUNK_SIZE,
	chunkIndex,
	completeMeta,
	hashFileMock,
	ID,
	installStorage,
	makeFile,
	mockPut,
	mockRequest,
	NEW_ID,
	putUploadBlobMock,
	requestMock,
	sendChatFileMock,
	uploadingStatus,
	waitFor,
} from '@/lib/chat-upload.fixtures'
import { useChatFileStore } from './chat-file-store'
// 先注册夹具中的模拟依赖，再加载上传模块。
import { retryChatUpload, uploadChatFile } from './chat-upload'
import { ApiError } from './http-core'

describe('chat-upload-retry', () => {
	it('单片网络失败自动重试后成功', async () => {
		const file = makeFile('retry.bin', '0123456789ab')
		const attempts = new Map<number, number>()
		mockPut(async (path) => {
			const index = chunkIndex(path)
			const count = (attempts.get(index) ?? 0) + 1
			attempts.set(index, count)
			if (index === 0 && count === 1) {
				throw new ApiError('network_error', '网络请求失败')
			}
		})

		uploadChatFile(file)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0, 4000)

		expect(attempts.get(0)).toBe(2)
		expect(sendChatFileMock).toHaveBeenCalledWith(ID)
	}, 8000)

	it('不可重试错误让任务失败，重试时只补缺失分片', async () => {
		const file = makeFile('resume.bin', '0123456789ab')
		let acceptAll = false
		let completeCalls = 0
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				return uploadingStatus({
					id: 'resume-id',
					chunks: 3,
					chunkSize: CHUNK_SIZE,
				})
			}
			if (method === 'GET' && path === '/api/chat/files/resume-id') {
				return uploadingStatus({
					id: 'resume-id',
					chunks: 3,
					chunkSize: CHUNK_SIZE,
					receivedChunks: [0],
				})
			}
			if (path.endsWith('/complete') && method === 'POST') {
				completeCalls += 1
				return completeMeta('resume-id')
			}
			if (method === 'DELETE') {
				return undefined
			}
			throw new Error(`unexpected ${method} ${path}`)
		})
		mockPut((path, _blob, options) => {
			const index = chunkIndex(path)
			if (acceptAll) {
				return
			}
			if (index === 0) {
				return
			}
			if (index === 1) {
				throw new ApiError('file_chunk_size_mismatch', '分片大小不对', 400)
			}
			return new Promise((_resolve, reject) => {
				options?.signal?.addEventListener('abort', () => {
					reject(new ApiError('aborted', '请求已取消'))
				})
			})
		})

		const taskId = uploadChatFile(file)
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === taskId)
					?.state === 'failed',
		)
		const failed = useChatFileStore.getState().uploads[0]
		expect(failed?.error).toBe('分片大小不对')
		expect(failed?.uploadId).toBe('resume-id')
		expect(sendChatFileMock).not.toHaveBeenCalled()
		expect(completeCalls).toBe(0)

		acceptAll = true
		const retried: number[] = []
		mockPut((path) => {
			retried.push(chunkIndex(path))
		})
		retryChatUpload(taskId)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)

		expect(retried.sort()).toEqual([1, 2])
		expect(completeCalls).toBe(1)
		expect(sendChatFileMock).toHaveBeenCalledWith('resume-id')
	})

	it('重试时上传记录已不在，会用已算哈希重新 POST', async () => {
		const storage = installStorage()
		const file = makeFile('gone.bin', '0123456789ab')
		let createCalls = 0
		let completeCalls = 0
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				createCalls += 1
				return uploadingStatus({
					id: createCalls === 1 ? ID : NEW_ID,
					name: file.name,
					chunks: 3,
					chunkSize: CHUNK_SIZE,
				})
			}
			if (method === 'GET' && path === `/api/chat/files/${ID}`) {
				throw new ApiError('file_upload_not_found', '上传记录不存在', 404)
			}
			if (path.endsWith('/complete') && method === 'POST') {
				completeCalls += 1
				if (completeCalls === 1) {
					throw new ApiError('file_upload_not_found', '上传记录不存在', 404)
				}
				return completeMeta(NEW_ID)
			}
			if (method === 'DELETE') {
				return undefined
			}
			throw new Error(`unexpected ${method} ${path}`)
		})

		const taskId = uploadChatFile(file)
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === taskId)
					?.state === 'failed',
		)
		expect(useChatFileStore.getState().uploads[0]?.uploadId).toBe(ID)
		expect(hashFileMock).toHaveBeenCalledTimes(1)

		retryChatUpload(taskId)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)

		expect(createCalls).toBe(2)
		expect(hashFileMock).toHaveBeenCalledTimes(1)
		expect(sendChatFileMock).toHaveBeenCalledWith(NEW_ID)
		expect(storage.size).toBe(0)
	})

	it('哈希校验失败后会删除旧会话，重试时重新计算哈希', async () => {
		const file = makeFile('mismatch.bin', '0123456789ab')
		const createdIDs = [ID, NEW_ID]
		let completes = 0
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				const id = createdIDs.shift() ?? NEW_ID
				return uploadingStatus({ id, chunks: 3, chunkSize: CHUNK_SIZE })
			}
			if (path.endsWith('/complete') && method === 'POST') {
				completes += 1
				if (completes === 1) {
					throw new ApiError('file_hash_mismatch', '文件校验失败，请重试', 422)
				}
				return completeMeta(NEW_ID)
			}
			if (method === 'DELETE') {
				return undefined
			}
			throw new Error(`unexpected ${method} ${path}`)
		})

		const taskId = uploadChatFile(file)
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === taskId)
					?.state === 'failed',
		)
		expect(useChatFileStore.getState().uploads[0]?.error).toBe(
			'文件校验失败，请重试',
		)
		expect(requestMock).toHaveBeenCalledWith(
			`/api/chat/files/${ID}`,
			{ method: 'DELETE' },
			{ silent: true },
		)
		expect(hashFileMock).toHaveBeenCalledTimes(1)

		retryChatUpload(taskId)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)
		expect(hashFileMock).toHaveBeenCalledTimes(2)
		expect(sendChatFileMock).toHaveBeenCalledWith(NEW_ID)
	})

	it('complete 网络失败会自动重试并完成', async () => {
		const file = makeFile()
		let completeCalls = 0
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				return uploadingStatus()
			}
			if (path.endsWith('/complete') && method === 'POST') {
				completeCalls += 1
				if (completeCalls === 1) {
					throw new ApiError('network_error', '网络请求失败')
				}
				return completeMeta(ID)
			}
			throw new Error(`unexpected ${method} ${path}`)
		})

		uploadChatFile(file)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0, 3000)
		expect(completeCalls).toBe(2)
		expect(sendChatFileMock).toHaveBeenCalledWith(ID)
	}, 8000)

	it('上传完成但 WS 断开时停在待发送，重试补发后移除任务', async () => {
		const file = makeFile()
		sendChatFileMock.mockReturnValue(false)
		const taskId = uploadChatFile(file)
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === taskId)
					?.state === 'ready',
		)

		sendChatFileMock.mockReturnValue(true)
		retryChatUpload(taskId)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)
		expect(sendChatFileMock).toHaveBeenCalledTimes(2)
	})

	it('哈希与上传共用同一组分片，重试不重新切文件', async () => {
		installStorage()
		const file = makeFile('reuse.bin', '0123456789ab')
		const sliceSpy = vi.spyOn(file, 'slice')
		let rejectChunk = true
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				return uploadingStatus({ id: 'reuse-id' })
			}
			if (method === 'GET' && path === '/api/chat/files/reuse-id') {
				return uploadingStatus({
					id: 'reuse-id',
					receivedChunks: [0, 2],
				})
			}
			if (path.endsWith('/complete') && method === 'POST') {
				return completeMeta('reuse-id')
			}
			throw new Error(`unexpected ${method} ${path}`)
		})
		mockPut((path) => {
			if (chunkIndex(path) === 1 && rejectChunk) {
				throw new ApiError('file_chunk_size_mismatch', '分片大小不对', 400)
			}
		})

		const taskId = uploadChatFile(file)
		await waitFor(
			() =>
				useChatFileStore.getState().uploads.find((task) => task.id === taskId)
					?.state === 'failed',
		)
		const hashed = hashFileMock.mock.calls[0]?.[0] as { chunks: Blob[] }
		expect(sliceSpy).toHaveBeenCalledTimes(3)
		expect(hashed.chunks).toHaveLength(3)

		rejectChunk = false
		retryChatUpload(taskId)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)

		expect(hashFileMock).toHaveBeenCalledTimes(1)
		expect(sliceSpy).toHaveBeenCalledTimes(3)
		for (const [, blob] of putUploadBlobMock.mock.calls) {
			expect(hashed.chunks).toContain(blob)
		}
	})
})
