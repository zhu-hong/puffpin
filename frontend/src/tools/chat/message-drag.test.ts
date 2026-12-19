import { describe, expect, it, vi } from 'vitest'
import {
	CHAT_MESSAGE_DRAG_MIME,
	chatDragKind,
	chatFileIdFromURL,
	filesFromTransfer,
	readDraggedMessageId,
	writeDraggedMessageId,
} from './message-drag'

describe('chatDragKind', () => {
	it('把 Files 识别为文件拖入', () => {
		expect(chatDragKind(['Files'])).toBe('files')
	})

	it('自定义 MIME 优先于 Files', () => {
		expect(chatDragKind([CHAT_MESSAGE_DRAG_MIME, 'text/plain'])).toBe('message')
		expect(chatDragKind([CHAT_MESSAGE_DRAG_MIME, 'Files'])).toBe('message')
	})

	it('纯文本和其他类型不算拖入文件或消息', () => {
		expect(chatDragKind(['text/plain'])).toBeNull()
		expect(chatDragKind(null)).toBeNull()
		expect(chatDragKind(undefined)).toBeNull()
	})
})

describe('消息拖拽数据', () => {
	it('写入自定义 MIME 并允许复制', () => {
		const setData = vi.fn()
		const transfer = {
			effectAllowed: 'uninitialized',
			setData,
		} as unknown as Pick<DataTransfer, 'setData' | 'effectAllowed'>

		writeDraggedMessageId(transfer, 'message-1')

		expect(setData).toHaveBeenCalledWith(CHAT_MESSAGE_DRAG_MIME, 'message-1')
		expect(transfer.effectAllowed).toBe('copy')
	})

	it('只从自定义 MIME 读取并 trim 消息 id', () => {
		const getData = vi.fn((type: string) =>
			type === CHAT_MESSAGE_DRAG_MIME ? ' message-1 ' : 'other',
		)
		const transfer = {
			getData,
		} as unknown as Pick<DataTransfer, 'getData'>

		expect(readDraggedMessageId(transfer)).toBe('message-1')
		expect(getData).toHaveBeenCalledWith(CHAT_MESSAGE_DRAG_MIME)
	})

	it('空内容或没有 transfer 时返回 null', () => {
		expect(
			readDraggedMessageId({
				getData: () => '   ',
			} as unknown as Pick<DataTransfer, 'getData'>),
		).toBeNull()
		expect(readDraggedMessageId(null)).toBeNull()
	})
})

describe('chatFileIdFromURL', () => {
	it('从文件消息的 content URL 取 id', () => {
		expect(
			chatFileIdFromURL(
				'http://192.168.1.10:12138/api/chat/files/abc123/content?x=1',
			),
		).toBe('abc123')
	})

	it('解码 id', () => {
		expect(
			chatFileIdFromURL(
				'http://192.168.1.10:12138/api/chat/files/abc%20123/content',
			),
		).toBe('abc 123')
	})

	it('不是文件 content URL 时返回 null', () => {
		expect(
			chatFileIdFromURL('http://example.test/api/chat/files/abc/preview'),
		).toBeNull()
		expect(
			chatFileIdFromURL('http://example.test/api/chat/files//content'),
		).toBeNull()
		expect(
			chatFileIdFromURL('http://example.test/api/chat/files/abc/extra/content'),
		).toBeNull()
		expect(chatFileIdFromURL('not a url')).toBeNull()
	})
})

describe('filesFromTransfer', () => {
	it('优先返回 files', () => {
		const first = new File(['a'], 'a.txt', { type: 'text/plain' })
		expect(filesFromTransfer({ files: [first] })).toEqual([first])
	})

	it('files 为空时从 items 的 file 项取文件并跳过 null', () => {
		const file = new File(['b'], 'b.txt', { type: 'text/plain' })
		expect(
			filesFromTransfer({
				files: [],
				items: [
					{ kind: 'string', getAsFile: () => null },
					{ kind: 'file', getAsFile: () => file },
					{ kind: 'file', getAsFile: () => null },
				],
			}),
		).toEqual([file])
	})

	it('空 transfer 返回空数组', () => {
		expect(filesFromTransfer(null)).toEqual([])
		expect(filesFromTransfer({ files: [] })).toEqual([])
	})
})
