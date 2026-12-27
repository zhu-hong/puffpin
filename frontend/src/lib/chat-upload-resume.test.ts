import { describe, expect, it } from 'vitest'
import {
	chunkIndex,
	defaultRequestHandler,
	hashFileMock,
	ID,
	installStorage,
	makeFile,
	mockPut,
	mockRequest,
	NEW_ID,
	putUploadBlobMock,
	READY_ID,
	requestMock,
	sendChatFileMock,
	uploadingStatus,
	waitFor,
} from '@/lib/chat-upload.fixtures'
import { useChatFileStore } from './chat-file-store'
// 先注册夹具中的模拟依赖，再加载上传模块。
import { uploadChatFile } from './chat-upload'

describe('chat-upload-resume', () => {
	it('刷新后重选同一文件会重新哈希，由服务端返回缺失分片', async () => {
		const storage = installStorage()
		const file = makeFile()
		mockRequest(
			defaultRequestHandler({
				'POST /api/chat/files': () => uploadingStatus({ receivedChunks: [2] }),
			}),
		)
		const putIndexes: number[] = []
		mockPut((path) => {
			putIndexes.push(chunkIndex(path))
		})

		uploadChatFile(file)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)

		expect(hashFileMock).toHaveBeenCalledTimes(1)
		expect(putIndexes.sort()).toEqual([0, 1])
		expect(sendChatFileMock).toHaveBeenCalledWith(ID)
		expect(storage.size).toBe(0)
	})

	it('服务端已有内容时不传分片，再次选同一文件仍重新哈希并请求秒传', async () => {
		const storage = installStorage()
		const file = makeFile('again.bin', '0123456789ab')
		const ids = [READY_ID, NEW_ID]
		mockRequest(
			defaultRequestHandler({
				'POST /api/chat/files': () => {
					const id = ids.shift() ?? READY_ID
					return uploadingStatus({
						id,
						name: file.name,
						state: 'ready',
						receivedChunks: [0, 1, 2],
					})
				},
			}),
		)

		uploadChatFile(file)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)
		expect(hashFileMock).toHaveBeenCalledTimes(1)
		expect(sendChatFileMock.mock.calls).toEqual([[READY_ID]])
		expect(putUploadBlobMock).not.toHaveBeenCalled()
		expect(storage.size).toBe(0)

		uploadChatFile(file)
		await waitFor(() => hashFileMock.mock.calls.length === 2)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)

		expect(hashFileMock).toHaveBeenCalledTimes(2)
		expect(
			requestMock.mock.calls.filter(
				([, init]) =>
					(init as RequestInit | undefined)?.method === 'POST' &&
					(init as RequestInit | undefined)?.body
						?.toString()
						.includes('"hash"'),
			),
		).toHaveLength(2)
		expect(putUploadBlobMock).not.toHaveBeenCalled()
		expect(sendChatFileMock.mock.calls).toEqual([[READY_ID], [NEW_ID]])
		expect(storage.size).toBe(0)
	})

	it('清理旧版本的 chat:upload localStorage 记录', async () => {
		const storage = installStorage({
			'chat:upload:old.bin\n5\n1': '{"uploadId":"old","hash":"old"}',
			'chat:other': 'keep',
		})
		const file = makeFile('legacy.bin', '0123456789ab')

		uploadChatFile(file)
		expect(storage.has('chat:upload:old.bin\n5\n1')).toBe(false)
		expect(storage.get('chat:other')).toBe('keep')
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)
		expect(hashFileMock).toHaveBeenCalledTimes(1)
	})

	it('上传中的历史会话通过 Create 的 receivedChunks 恢复，不使用本地索引', async () => {
		const storage = installStorage({
			'chat:upload:a.bin\n12\n17000000000':
				'{"uploadId":"stale","hash":"stale"}',
		})
		const file = makeFile()
		mockRequest(
			defaultRequestHandler({
				'POST /api/chat/files': () =>
					uploadingStatus({ receivedChunks: [0, 2] }),
			}),
		)
		const putIndexes: number[] = []
		mockPut((path) => {
			putIndexes.push(chunkIndex(path))
		})

		uploadChatFile(file)
		await waitFor(() => useChatFileStore.getState().uploads.length === 0)

		expect(hashFileMock).toHaveBeenCalledTimes(1)
		expect(putIndexes).toEqual([1])
		expect(storage.size).toBe(0)
		expect(sendChatFileMock).toHaveBeenCalledWith(ID)
	})
})
