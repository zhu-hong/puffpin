import { GripVertical } from 'lucide-react'
import type { DragEvent } from 'react'
import { Button } from '@/components/ui/button'
import { writeDraggedMessageId } from './message-drag'

type MessageDragHandleProps = {
	messageId: string
	label: string
	onResend: () => void
}

// 每条自己的消息单独一个拖柄，避免整条气泡可拖后妨碍划词和媒体控件。
export function MessageDragHandle({
	messageId,
	label,
	onResend,
}: MessageDragHandleProps) {
	const onDragStart = (event: DragEvent<HTMLButtonElement>) => {
		writeDraggedMessageId(event.dataTransfer, messageId)
		event.stopPropagation()
	}

	return (
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			draggable
			data-slot="message-drag-handle"
			aria-label={`重新发送：${label}`}
			title="拖动或点击重新发送"
			className="shrink-0 cursor-grab rounded-full text-muted-foreground opacity-0 transition-opacity duration-200 group-hover/resend:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100 active:cursor-grabbing motion-reduce:transition-none"
			onDragStart={onDragStart}
			onClick={onResend}
		>
			<GripVertical aria-hidden="true" />
		</Button>
	)
}
