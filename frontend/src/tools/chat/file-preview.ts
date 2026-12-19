import type { ChatFile } from '../../lib/chat'
import { filePreviewKind } from './file-kind'
import type { MessageGroupItem } from './messages'

export const TEXT_PREVIEW_LIMIT_BYTES = 1024 * 1024

export type ImagePreviewItem = {
	id: string
	file: ChatFile
}

// PDF 的下载地址换成只读 preview 地址；其他文件不走浏览器内嵌。
export function chatFilePreviewURL(file: ChatFile): string | null {
	if (filePreviewKind(file.name) !== 'pdf') {
		return null
	}
	let url: URL
	try {
		url = new URL(file.url)
	} catch (error) {
		console.warn('chat: 文件地址无法解析', error, file.url)
		return null
	}
	if (!url.pathname.endsWith('/content')) {
		return null
	}
	url.pathname = `${url.pathname.slice(0, -'/content'.length)}/preview`
	return url.toString()
}

// 按时间线顺序收集图片消息；同一文件发两次就是两个条目，id 用消息 id。
export function buildImagePreviewItems(
	groups: MessageGroupItem[],
): ImagePreviewItem[] {
	const items: ImagePreviewItem[] = []
	for (const group of groups) {
		for (const message of group.messages) {
			if (
				message.kind === 'file' &&
				filePreviewKind(message.file.name) === 'image'
			) {
				items.push({ id: message.id, file: message.file })
			}
		}
	}
	return items
}
