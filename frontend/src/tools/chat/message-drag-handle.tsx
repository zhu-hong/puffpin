import { cn } from 'cn'
import { GripVertical } from 'lucide-react'
import type { DragEvent } from 'react'
import { Button } from '@/components/ui/button'
import { writeDraggedMessageId } from './message-drag'

type MessageDragHandleProps = {
	messageId: string
	label: string
	onResend: () => void
	className?: string
}

// 每条自己的消息单独一个拖柄，避免整条气泡可拖后妨碍划词和媒体控件。
export function MessageDragHandle({
	messageId,
	label,
	onResend,
	className,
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
			className={cn(
				'shrink-0 cursor-grab rounded-full opacity-0 transition-opacity duration-200 group-hover/text:opacity-100 group-hover/bubble:opacity-100 group-hover/media:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100 active:cursor-grabbing motion-reduce:transition-none',
				className ?? 'text-muted-foreground',
			)}
			onDragStart={onDragStart}
			onClick={onResend}
		>
			<GripVertical aria-hidden="true" />
		</Button>
	)
}
