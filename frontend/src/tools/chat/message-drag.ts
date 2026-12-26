export const CHAT_MESSAGE_DRAG_MIME = 'application/x-puffpin-chat-message'

export type ChatDragKind = 'files' | 'message'

export function chatDragKind(
	types: ArrayLike<string> | null | undefined,
): ChatDragKind | null {
	if (!types) {
		return null
	}
	const list = Array.from(types)
	if (list.includes(CHAT_MESSAGE_DRAG_MIME)) {
		return 'message'
	}
	if (list.includes('Files')) {
		return 'files'
	}
	return null
}

export function writeDraggedMessageId(
	transfer: Pick<DataTransfer, 'setData' | 'effectAllowed'>,
	messageId: string,
): void {
	transfer.setData(CHAT_MESSAGE_DRAG_MIME, messageId)
	transfer.effectAllowed = 'copy'
}

export function readDraggedMessageId(
	transfer: Pick<DataTransfer, 'getData'> | null,
): string | null {
	if (!transfer) {
		return null
	}
	const messageId = transfer.getData(CHAT_MESSAGE_DRAG_MIME).trim()
	return messageId === '' ? null : messageId
}

export function chatFileIdFromURL(url: string): string | null {
	let pathname: string
	try {
		pathname = new URL(url, 'http://localhost').pathname
	} catch (cause) {
		console.warn('聊天文件地址无法解析', url, cause)
		return null
	}
	const prefix = '/api/chat/files/'
	const suffix = '/content'
	if (!pathname.startsWith(prefix) || !pathname.endsWith(suffix)) {
		return null
	}
	const rawId = pathname.slice(prefix.length, -suffix.length)
	if (rawId === '' || rawId.includes('/')) {
		return null
	}
	try {
		const fileId = decodeURIComponent(rawId)
		return fileId === '' || fileId.includes('/') ? null : fileId
	} catch (cause) {
		console.warn('聊天文件 ID 无法解码', rawId, cause)
		return null
	}
}

type FileTransfer = {
	files: ArrayLike<File>
	items?: ArrayLike<{
		kind: string
		getAsFile(): File | null
	}>
}

export function filesFromTransfer(transfer: FileTransfer | null): File[] {
	if (!transfer) {
		return []
	}
	if (transfer.files.length > 0) {
		return Array.from(transfer.files)
	}
	if (!transfer.items) {
		return []
	}
	const files: File[] = []
	for (let index = 0; index < transfer.items.length; index += 1) {
		const item = transfer.items[index]
		if (item?.kind !== 'file') {
			continue
		}
		const file = item.getAsFile()
		if (file) {
			files.push(file)
		}
	}
	return files
}
