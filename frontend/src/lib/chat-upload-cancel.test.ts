import { describe, expect, it } from 'vitest'
import {
	chunkIndex,
	ID,
	makeFile,
	mockPut,
	mockRequest,
	putUploadBlobMock,
	type Status,
	sendChatFileMock,
	uploadingStatus,
	waitFor,
} from '@/lib/chat-upload.fixtures'
import { useChatFileStore } from './chat-file-store'
// 先注册夹具中的模拟依赖，再加载上传模块。
import { cancelChatUpload, uploadChatFile } from './chat-upload'
import { ApiError } from './http-core'

describe('chat-upload-cancel', () => {
	it('取消上传中止分片并发送 DELETE', async () => {
		const file = makeFile()
		let deletePath = ''
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				return uploadingStatus()
			}
			if (method === 'DELETE') {
				deletePath = path
				return undefined
			}
			throw new Error(`unexpected ${method} ${path}`)
		})
		const started: number[] = []
		let aborted = 0
		mockPut(
			(path, _blob, options) =>
				new Promise((_resolve, reject) => {
					started.push(chunkIndex(path))
					options?.signal?.addEventListener('abort', () => {
						aborted += 1
						reject(new ApiError('aborted', '请求已取消'))
					})
				}),
		)

		const taskId = uploadChatFile(file)
		await waitFor(() => started.length === 3)
		cancelChatUpload(taskId)
		await waitFor(() => aborted === 3)
		await waitFor(() => deletePath !== '')

		expect(useChatFileStore.getState().uploads).toHaveLength(0)
		expect(deletePath).toBe(`/api/chat/files/${ID}`)
		expect(sendChatFileMock).not.toHaveBeenCalled()
	})

	it('创建请求进行中取消，响应到达后删除服务端记录', async () => {
		const file = makeFile()
		let createStarted = false
		let resolveCreate: (value: Status) => void = () => {}
		const createResponse = new Promise<Status>((resolve) => {
			resolveCreate = resolve
		})
		let deletePath = ''
		mockRequest(async (path, init) => {
			const method = init?.method ?? 'GET'
			if (path === '/api/chat/files' && method === 'POST') {
				createStarted = true
				return createResponse
			}
			if (method === 'DELETE') {
				deletePath = path
				return undefined
			}
			throw new Error(`unexpected ${method} ${path}`)
		})

		const taskId = uploadChatFile(file)
		await waitFor(() => createStarted)
		cancelChatUpload(taskId)
		expect(useChatFileStore.getState().uploads).toHaveLength(0)
		resolveCreate(uploadingStatus())
		await waitFor(() => deletePath !== '')

		expect(deletePath).toBe(`/api/chat/files/${ID}`)
		expect(putUploadBlobMock).not.toHaveBeenCalled()
		expect(sendChatFileMock).not.toHaveBeenCalled()
	})
})
