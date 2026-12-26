import { cn } from 'cn'
import { memo, useCallback, useMemo, useRef, useState } from 'react'
import { BubbleGroup } from '@/components/ui/bubble'
import {
	Message,
	MessageAvatar,
	MessageContent,
	MessageGroup,
	MessageHeader,
} from '@/components/ui/message'
import {
	MessageScrollerContent,
	MessageScrollerItem,
} from '@/components/ui/message-scroller'
import { UserAvatar } from '@/components/user'
import type { ChatMessage } from '@/lib/chat'
import { CHAT_COLUMN_CLASS } from './chat-column'
import { FileBubble } from './file-bubble'
import { buildImagePreviewItems } from './file-preview'
import { ChatImagePreview } from './image-preview'
import { MessageDragHandle } from './message-drag-handle'
import { TextMessage } from './message-text'
import type { MessageGroupItem } from './messages'
import { formatDivider, stableGroupKeys } from './messages'

type MessageBubbleProps = {
	message: ChatMessage
	own: boolean
	tail: boolean
	onResendMessage: (messageId: string) => void
	onPreviewImage: (messageId: string) => void
}

// 单条消息的 props 引用稳定时跳过重渲染：新消息到达只改变最后一条的 tail，
// 其余气泡不用重算 label、重建闭包。
const MessageBubble = memo(function MessageBubble({
	message,
	own,
	tail,
	onResendMessage,
	onPreviewImage,
}: MessageBubbleProps) {
	const label = (message.kind === 'text' ? message.text : message.file.name)
		.replace(/\s+/g, ' ')
		.trim()
	const labelChars = Array.from(label)
	const dragHandle = own ? (
		<MessageDragHandle
			messageId={message.id}
			label={
				labelChars.length > 40 ? `${labelChars.slice(0, 40).join('')}…` : label
			}
			onResend={() => onResendMessage(message.id)}
		/>
	) : undefined

	return message.kind === 'file' ? (
		<FileBubble
			file={message.file}
			own={own}
			tail={tail}
			onPreviewImage={() => onPreviewImage(message.id)}
			dragHandle={dragHandle}
		/>
	) : (
		<TextMessage
			message={message}
			own={own}
			tail={tail}
			dragHandle={dragHandle}
		/>
	)
})

type MessageListProps = {
	items: MessageGroupItem[]
	selfId: string
	onResendMessage: (messageId: string) => void
}

export function MessageList({
	items,
	selfId,
	onResendMessage,
}: MessageListProps) {
	const keyLookupRef = useRef<Map<string, string>>(new Map())
	const [activeImageId, setActiveImageId] = useState<string | null>(null)
	const groupKeys = useMemo(() => {
		const next = stableGroupKeys(items, keyLookupRef.current)
		keyLookupRef.current = next.lookup
		return next.keys
	}, [items])
	const imagePreviewItems = useMemo(
		() => buildImagePreviewItems(items),
		[items],
	)
	const onPreviewImage = useCallback((messageId: string) => {
		setActiveImageId(messageId)
	}, [])

	return (
		<>
			<MessageScrollerContent
				className={cn(CHAT_COLUMN_CLASS, 'gap-6 pt-6 pb-3')}
				aria-label="消息"
				aria-live="polite"
			>
				{items.map((item, index) => {
					const own = item.from.id === selfId
					const lastTs = item.messages[item.messages.length - 1].ts
					const messageId = item.messages[item.messages.length - 1].id

					return (
						<MessageScrollerItem key={groupKeys[index]} messageId={messageId}>
							<MessageGroup>
								<Message align={own ? 'end' : 'start'} className="gap-2.5">
									<MessageAvatar className="size-8 self-start bg-background">
										<UserAvatar
											id={item.from.id}
											name={item.from.name}
											size={32}
											decorative
										/>
									</MessageAvatar>
									<MessageContent className="gap-1.5">
										<MessageHeader className="gap-2 px-0">
											<span className="min-w-0 truncate text-foreground">
												{own ? '我' : item.from.name}
											</span>
											<time
												className="shrink-0 font-normal tabular-nums"
												dateTime={new Date(lastTs).toISOString()}
											>
												{formatDivider(lastTs)}
											</time>
										</MessageHeader>
										<BubbleGroup className="w-full">
											{item.messages.map((message, index) => (
												<MessageBubble
													key={message.id}
													message={message}
													own={own}
													tail={index === item.messages.length - 1}
													onResendMessage={onResendMessage}
													onPreviewImage={onPreviewImage}
												/>
											))}
										</BubbleGroup>
									</MessageContent>
								</Message>
							</MessageGroup>
						</MessageScrollerItem>
					)
				})}
			</MessageScrollerContent>
			<ChatImagePreview
				items={imagePreviewItems}
				activeId={activeImageId}
				onActiveIdChange={setActiveImageId}
			/>
		</>
	)
}
