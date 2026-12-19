import { cn } from 'cn'
import { Check, ChevronDown, ChevronUp, Copy, Loader2 } from 'lucide-react'
import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { Bubble, BubbleContent } from '@/components/ui/bubble'
import { Button } from '@/components/ui/button'
import { toast } from '@/components/ui/toast'
import type { ChatMessage } from '@/lib/chat'
import { copyText } from '@/lib/clipboard'
import { shouldFoldText } from './messages'
import { useMessageEnterClass } from './use-message-enter'

type TextMessageProps = {
	message: Extract<ChatMessage, { kind: 'text' }>
	own: boolean
	tail: boolean
	dragHandle?: ReactNode
}

export function TextMessage({
	message,
	own,
	tail,
	dragHandle,
}: TextMessageProps) {
	const textId = useId()
	const foldable = shouldFoldText(message.text)
	// 能折起的消息默认收起，点「展开全文」再看完整内容。
	const [folded, setFolded] = useState(foldable)
	const enterClass = useMessageEnterClass()

	return (
		<div
			className={cn(
				'group/text group/resend flex w-full min-w-0 items-end gap-1.5',
				own ? 'justify-end' : 'justify-start',
			)}
		>
			{own && <CopyMessageButton text={message.text} />}
			{own && dragHandle}
			<Bubble
				align={own ? 'end' : 'start'}
				variant={own ? 'ink' : 'paper'}
				className={cn(enterClass, 'max-w-[82%]')}
			>
				<span
					aria-hidden="true"
					data-slot="bubble-fold"
					className="pointer-events-none absolute top-0 right-0 z-10 size-7"
				>
					<span className="absolute inset-0 bg-background [clip-path:polygon(0_0,100%_0,100%_100%)]" />
					<span
						className={cn(
							'absolute inset-0 [clip-path:polygon(0_0,100%_100%,0_100%)]',
							own ? 'chat-fold-ink' : 'chat-fold-paper',
						)}
					/>
				</span>
				<BubbleContent
					className={cn(
						'rounded-3xl px-4 py-2.5 pr-7 text-base leading-[1.78]',
						'rounded-tr-none',
						tail && (own ? 'rounded-br-sm' : 'rounded-bl-sm'),
					)}
				>
					<div
						id={textId}
						className={cn(
							'whitespace-pre-wrap',
							folded && 'line-clamp-2 overflow-hidden',
						)}
					>
						{message.text}
					</div>
					{foldable && (
						<Button
							type="button"
							variant="ghost"
							size="xs"
							data-slot="message-fold-toggle"
							aria-expanded={!folded}
							aria-controls={textId}
							className="mt-1.5 h-auto justify-start gap-1 px-0 py-0 text-xs text-inherit underline-offset-4 hover:bg-transparent hover:text-inherit hover:underline aria-expanded:bg-transparent aria-expanded:text-inherit"
							onClick={() => setFolded((value) => !value)}
						>
							{folded ? (
								<ChevronDown aria-hidden="true" />
							) : (
								<ChevronUp aria-hidden="true" />
							)}
							{folded ? '展开全文' : '折起来'}
						</Button>
					)}
				</BubbleContent>
			</Bubble>
			{!own && <CopyMessageButton text={message.text} />}
		</div>
	)
}

type CopyMessageButtonProps = {
	text: string
}

function CopyMessageButton({ text }: CopyMessageButtonProps) {
	const [copying, setCopying] = useState(false)
	const [copied, setCopied] = useState(false)
	const timerRef = useRef<number | null>(null)

	useEffect(() => {
		return () => {
			if (timerRef.current !== null) {
				window.clearTimeout(timerRef.current)
			}
		}
	}, [])

	const copy = async () => {
		if (copying) {
			return
		}
		setCopying(true)
		setCopied(false)
		try {
			await copyText(text)
			setCopied(true)
			if (timerRef.current !== null) {
				window.clearTimeout(timerRef.current)
			}
			timerRef.current = window.setTimeout(() => setCopied(false), 1500)
		} catch (cause) {
			console.error('复制文字消息失败', cause)
			toast.add({ type: 'error', title: '复制失败，请手动选中文字' })
		} finally {
			setCopying(false)
		}
	}

	return (
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			disabled={copying}
			aria-label={copied ? '已复制' : '复制文字消息'}
			className={cn(
				'shrink-0 rounded-full text-muted-foreground transition-opacity duration-200 group-hover/text:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100 motion-reduce:transition-none',
				copying || copied ? 'opacity-100' : 'opacity-0',
			)}
			onClick={() => void copy()}
		>
			{copying ? (
				<Loader2 className="animate-spin motion-reduce:animate-none" />
			) : copied ? (
				<Check />
			) : (
				<Copy />
			)}
		</Button>
	)
}
