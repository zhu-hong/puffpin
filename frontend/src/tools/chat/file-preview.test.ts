import { describe, expect, it, vi } from 'vitest'
import type { ChatFile, ChatMessage } from '../../lib/chat'
import {
	buildImagePreviewItems,
	chatFilePreviewURL,
	TEXT_PREVIEW_LIMIT_BYTES,
} from './file-preview'
import type { MessageGroupItem } from './messages'

const pdf: ChatFile = {
	name: '合同.PDF',
	size: 10,
	mime: 'application/octet-stream',
	url: 'http://192.168.1.10:12138/api/chat/files/abc/content',
}

describe('chatFilePreviewURL', () => {
	it('把 PDF 的 content 路径换成 preview，保留主机和端口', () => {
		expect(chatFilePreviewURL(pdf)).toBe(
			'http://192.168.1.10:12138/api/chat/files/abc/preview',
		)
	})

	it('保留查询串和片段', () => {
		expect(
			chatFilePreviewURL({
				...pdf,
				url: 'https://192.168.1.10:12138/api/chat/files/abc/content?x=1#y',
			}),
		).toBe('https://192.168.1.10:12138/api/chat/files/abc/preview?x=1#y')
	})

	it('非 PDF 或路径不符时返回 null', () => {
		expect(chatFilePreviewURL({ ...pdf, name: 'a.txt' })).toBeNull()
		expect(
			chatFilePreviewURL({
				...pdf,
				url: 'http://x.test/api/chat/files/abc/other',
			}),
		).toBeNull()
	})

	it('非法地址只打 warn，不抛错', () => {
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
		expect(chatFilePreviewURL({ ...pdf, url: 'not a url' })).toBeNull()
		expect(warn).toHaveBeenCalledOnce()
		warn.mockRestore()
	})

	it('文本预览上限是 1 MiB', () => {
		expect(TEXT_PREVIEW_LIMIT_BYTES).toBe(1024 * 1024)
	})
})

describe('buildImagePreviewItems', () => {
	it('按消息顺序收集图片，同一个 URL 也不去重', () => {
		const image: ChatFile = {
			name: '截图.png',
			size: 100,
			mime: 'image/png',
			url: 'http://192.168.1.10:12138/api/chat/files/abc/content',
		}
		const fileMessage = (id: string, file: ChatFile): ChatMessage => ({
			id,
			from: { id: 'u1', name: 'A' },
			ts: 1,
			kind: 'file',
			file,
		})
		const textMessage: ChatMessage = {
			id: 't1',
			from: { id: 'u1', name: 'A' },
			ts: 4,
			kind: 'text',
			text: 'hi',
		}
		const groups: MessageGroupItem[] = [
			{
				key: 'g1',
				from: { id: 'u1', name: 'A' },
				messages: [
					fileMessage('m1', pdf),
					fileMessage('m2', image),
					fileMessage('m3', image),
				],
			},
			{
				key: 'g2',
				from: { id: 'u1', name: 'A' },
				messages: [textMessage],
			},
		]

		const items = buildImagePreviewItems(groups)
		expect(items.map((item) => item.id)).toEqual(['m2', 'm3'])
		expect(items.map((item) => item.file.url)).toEqual([image.url, image.url])
	})
})
