import type { ReactNode } from 'react'
import type { ChatFile } from '@/lib/chat'
import { FileDocumentBubble } from './file-document-bubble'
import { filePreviewKind } from './file-kind'
import {
	AudioFileBubble,
	ImageFileBubble,
	VideoFileBubble,
} from './file-media-bubble'

type FileBubbleProps = {
	file: ChatFile
	own: boolean
	tail: boolean
	onPreviewImage?: () => void
	dragHandle?: ReactNode
}

// FileBubble 按预览类型选择媒体气泡或纸/墨文件卡片。
export function FileBubble({
	file,
	own,
	tail,
	onPreviewImage,
	dragHandle,
}: FileBubbleProps) {
	switch (filePreviewKind(file.name)) {
		case 'image':
			return (
				<ImageFileBubble
					file={file}
					own={own}
					tail={tail}
					onPreviewImage={onPreviewImage}
					dragHandle={dragHandle}
				/>
			)
		case 'video':
			return (
				<VideoFileBubble
					file={file}
					own={own}
					tail={tail}
					dragHandle={dragHandle}
				/>
			)
		case 'audio':
			return (
				<AudioFileBubble
					file={file}
					own={own}
					tail={tail}
					dragHandle={dragHandle}
				/>
			)
		default:
			return (
				<FileDocumentBubble
					file={file}
					own={own}
					tail={tail}
					dragHandle={dragHandle}
				/>
			)
	}
}
