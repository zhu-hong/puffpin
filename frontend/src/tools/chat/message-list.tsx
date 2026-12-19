import { useMemo, useRef, useState } from 'react'
import { BubbleGroup } from '@/components/ui/bubble'
import {
	Message,
	MessageAvatar,
	MessageContent,
	MessageFooter,
	MessageGroup,
} from '@/components/ui/message'
import {
	MessageScrollerContent,
	MessageScrollerItem,
} from '@/components/ui/message-scroller'
import {
	Tooltip,
	TooltipContent,
	TooltipTrigger,
} from '@/components/ui/tooltip'
import { UserAvatar } from '@/components/user'
import { FileBubble } from './file-bubble'
import { buildImagePreviewItems } from './file-preview'
import { ChatImagePreview } from './image-preview'
import { MessageDragHandle } from './message-drag-handle'
import { TextMessage } from './message-text'
import type { MessageGroupItem } from './messages'
import { formatDivider, stableGroupKeys } from './messages'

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

	return (
		<>
			<MessageScrollerContent
				className="gap-5"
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
								<Message align={own ? 'end' : 'start'}>
									{!own && (
										<Tooltip>
											<TooltipTrigger
												render={
													<MessageAvatar
														aria-label={item.from.name}
														tabIndex={0}
														className="rounded-md bg-transparent"
													>
														<UserAvatar
															id={item.from.id}
															name={item.from.name}
															size={24}
															className="rounded-md"
															decorative
														/>
													</MessageAvatar>
												}
											/>
											<TooltipContent side="top">
												{item.from.name}
											</TooltipContent>
										</Tooltip>
									)}
									<MessageContent>
										<BubbleGroup className="w-full">
											{item.messages.map((message, index) => {
												const tail = index === item.messages.length - 1
												const label = (
													message.kind === 'text'
														? message.text
														: message.file.name
												)
													.replace(/\s+/g, ' ')
													.trim()
												const labelChars = Array.from(label)
												const dragHandle = own ? (
													<MessageDragHandle
														messageId={message.id}
														label={
															labelChars.length > 40
																? `${labelChars.slice(0, 40).join('')}…`
																: label
														}
														onResend={() => onResendMessage(message.id)}
														className={
															message.kind === 'file'
																? 'text-current'
																: undefined
														}
													/>
												) : undefined

												return message.kind === 'file' ? (
													<FileBubble
														key={message.id}
														file={message.file}
														own={own}
														tail={tail}
														onPreviewImage={() => setActiveImageId(message.id)}
														dragHandle={dragHandle}
													/>
												) : (
													<TextMessage
														key={message.id}
														message={message}
														own={own}
														tail={tail}
														dragHandle={dragHandle}
													/>
												)
											})}
										</BubbleGroup>
										<MessageFooter className="gap-1.5 px-1 text-xs font-normal tabular-nums">
											{!own && (
												<>
													<span className="font-sans font-medium">
														{item.from.name}
													</span>
													<span aria-hidden="true">·</span>
												</>
											)}
											<time dateTime={new Date(lastTs).toISOString()}>
												{formatDivider(lastTs)}
											</time>
										</MessageFooter>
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
