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
}

// FileBubble 按预览类型选择媒体气泡或纸/墨文件卡片。
export function FileBubble({
	file,
	own,
	tail,
	onPreviewImage,
}: FileBubbleProps) {
	switch (filePreviewKind(file.name)) {
		case 'image':
			return (
				<ImageFileBubble
					file={file}
					own={own}
					tail={tail}
					onPreviewImage={onPreviewImage}
				/>
			)
		case 'video':
			return <VideoFileBubble file={file} own={own} tail={tail} />
		case 'audio':
			return <AudioFileBubble file={file} own={own} tail={tail} />
		default:
			return <FileDocumentBubble file={file} own={own} tail={tail} />
	}
}
