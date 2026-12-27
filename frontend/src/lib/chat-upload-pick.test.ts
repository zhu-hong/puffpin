import { describe, expect, it, vi } from 'vitest'
import {
	pickFilesMock,
	sendChatFileMock,
	toastAddMock,
} from '@/lib/chat-upload.fixtures'
// 先注册夹具中的模拟依赖，再加载上传模块。
import { pickAndSendFiles } from './chat-upload'

function pickedFile(id: string, name: string, size: number) {
	return { ID: id, Name: name, Size: size, Mime: 'text/plain' }
}

describe('chat-upload-pick', () => {
	it('Wails 选择多个文件时按顺序逐个发送', async () => {
		vi.stubGlobal('hasWails', true)
		pickFilesMock.mockResolvedValue([
			pickedFile('file-1', 'a.txt', 1),
			pickedFile('file-2', 'b.txt', 2),
		])

		await pickAndSendFiles()

		expect(pickFilesMock).toHaveBeenCalledTimes(1)
		expect(sendChatFileMock.mock.calls).toEqual([['file-1'], ['file-2']])
		expect(toastAddMock).not.toHaveBeenCalled()
	})

	it('Wails 多选后中途发送失败只提示一次并停止发送后续文件', async () => {
		vi.stubGlobal('hasWails', true)
		pickFilesMock.mockResolvedValue([
			pickedFile('file-1', 'a.txt', 1),
			pickedFile('file-2', 'b.txt', 2),
			pickedFile('file-3', 'c.txt', 3),
		])
		sendChatFileMock.mockImplementation((id: string) => id !== 'file-2')

		await pickAndSendFiles()

		expect(sendChatFileMock.mock.calls).toEqual([['file-1'], ['file-2']])
		expect(toastAddMock).toHaveBeenCalledTimes(1)
		expect(toastAddMock).toHaveBeenCalledWith({
			type: 'error',
			title: '文件未发送：连接已断开',
		})
	})

	it.each([null, []])(
		'Wails 取消多选返回 %j 时不发送文件也不提示错误',
		async (result) => {
			vi.stubGlobal('hasWails', true)
			pickFilesMock.mockResolvedValue(result)

			await pickAndSendFiles()

			expect(sendChatFileMock).not.toHaveBeenCalled()
			expect(toastAddMock).not.toHaveBeenCalled()
		},
	)
})
