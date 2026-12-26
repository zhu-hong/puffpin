import { cn } from 'cn'
import { ArrowDown } from 'lucide-react'
import {
	type UIEvent,
	useCallback,
	useEffect,
	useMemo,
	useRef,
	useState,
} from 'react'
import { Empty, EmptyMedia } from '@/components/ui/empty'
import {
	MessageScroller,
	MessageScrollerButton,
	MessageScrollerProvider,
	MessageScrollerViewport,
	useMessageScroller,
	useMessageScrollerScrollable,
} from '@/components/ui/message-scroller'
import { toast } from '@/components/ui/toast'
import { sendChatFile, sendChatMessage } from '@/lib/chat-session'
import { useChatStore } from '@/lib/chat-store'
import { useUserStore } from '@/lib/user'
import { CHAT_COLUMN_CLASS } from './chat-column'
import { ChatDropTarget } from './chat-drop-target'
import { Composer } from './composer'
import { chatFileIdFromURL } from './message-drag'
import { MessageList } from './message-list'
import { buildTimeline, countAfterEntry } from './messages'
import { SignalBand } from './signal-band'

// 离底部小于这个距离就当作“在底部”，新消息继续跟随。
const STICK_THRESHOLD = 48

type ChatScrollSnapshot = {
	top: number
	atBottom: boolean
}

type ChatHiddenSnapshot = ChatScrollSnapshot & {
	anchorId: string | null
}

export function ChatPage() {
	return (
		<MessageScrollerProvider autoScroll scrollEdgeThreshold={STICK_THRESHOLD}>
			<ChatPageContent />
		</MessageScrollerProvider>
	)
}

function ChatPageContent() {
	const state = useChatStore((store) => store.state)
	const entries = useChatStore((store) => store.entries)
	const error = useChatStore((store) => store.error)
	const selfId = useUserStore((store) => store.id)

	const timeline = useMemo(() => buildTimeline(entries), [entries])
	const viewportRef = useRef<HTMLDivElement>(null)
	const anchorIdRef = useRef<string | null>(null)
	const scrollSnapshotRef = useRef<ChatScrollSnapshot>({
		top: 0,
		atBottom: true,
	})
	const hiddenSnapshotRef = useRef<ChatHiddenSnapshot | null>(null)
	const [newCount, setNewCount] = useState(0)
	const [countEntering, setCountEntering] = useState(false)
	const countEnteredRef = useRef(false)
	const composerRef = useRef<HTMLTextAreaElement>(null)
	const { scrollToEnd } = useMessageScroller()
	const scrollable = useMessageScrollerScrollable()
	const atBottom = !scrollable.end
	const [reducedMotion, setReducedMotion] = useState(
		() => window.matchMedia('(prefers-reduced-motion: reduce)').matches,
	)
	const lastEntryId = entries.length > 0 ? entries[entries.length - 1].id : null
	const hasTimeline = timeline.length > 0

	useEffect(() => {
		const media = window.matchMedia('(prefers-reduced-motion: reduce)')
		const onChange = () => setReducedMotion(media.matches)
		media.addEventListener('change', onChange)
		return () => media.removeEventListener('change', onChange)
	}, [])

	const scrollToBottom = useCallback(() => {
		anchorIdRef.current = lastEntryId
		setNewCount(0)
		scrollToEnd()
	}, [lastEntryId, scrollToEnd])

	const resendMessage = useCallback((messageId: string) => {
		// 从 store 读最新消息，回调才能保持稳定，不随每条新消息换引用。
		const message = useChatStore
			.getState()
			.entries.find((entry) => entry.id === messageId)
		if (!message || message.from.id !== useUserStore.getState().id) {
			return
		}
		if (message.kind === 'text') {
			if (!sendChatMessage(message.text)) {
				toast.add({ type: 'error', title: '消息未发送：连接已断开' })
			}
			return
		}
		const fileId = chatFileIdFromURL(message.file.url)
		if (!fileId) {
			console.error('chat: 无法从文件消息 URL 提取文件 ID', message.file.url)
			toast.add({ type: 'error', title: '无法重复发送这条消息' })
			return
		}
		if (!sendChatFile(fileId)) {
			toast.add({ type: 'error', title: '消息未发送：连接已断开' })
		}
	}, [])

	const onScroll = (event: UIEvent<HTMLDivElement>) => {
		const viewport = event.currentTarget
		// 藏起来时布局盒没了，这时读到的归零值不算数。
		if (viewport.offsetParent === null) {
			return
		}
		const top = viewport.scrollTop
		scrollSnapshotRef.current = {
			top,
			atBottom:
				viewport.scrollHeight - top - viewport.clientHeight < STICK_THRESHOLD,
		}
	}

	useEffect(() => {
		if (atBottom) {
			anchorIdRef.current = lastEntryId
			setNewCount(0)
			return
		}
		setNewCount(countAfterEntry(entries, anchorIdRef.current))
	}, [atBottom, entries, lastEntryId])

	useEffect(() => {
		if (atBottom || !hasTimeline) {
			countEnteredRef.current = false
			setCountEntering(false)
			return
		}
		if (countEnteredRef.current) {
			setCountEntering(false)
			return
		}
		countEnteredRef.current = true
		setCountEntering(true)
		const timer = window.setTimeout(() => setCountEntering(false), 220)
		return () => window.clearTimeout(timer)
	}, [atBottom, hasTimeline])

	// Activity 隐藏会清理 effect；借清理时的快照在复显后恢复上翻位置。
	useEffect(() => {
		const hidden = hiddenSnapshotRef.current
		hiddenSnapshotRef.current = null
		let frame = 0
		if (hidden && !hidden.atBottom) {
			// 等 MessageScroller 在复显时先跑完自动贴底，再把上翻的位置放回去。
			frame = requestAnimationFrame(() => {
				const viewport = viewportRef.current
				if (viewport && viewport.offsetParent !== null) {
					anchorIdRef.current = hidden.anchorId
					viewport.scrollTop = hidden.top
					// 复显时滚动器还在自动贴底的窗口里；告诉它用户已经往上翻，
					// 否则下一次尺寸变化或新消息又会把人拉回底部。
					viewport.dispatchEvent(
						new WheelEvent('wheel', {
							deltaY: -1,
							bubbles: true,
							cancelable: true,
						}),
					)
				}
			})
		}
		return () => {
			if (frame !== 0) {
				cancelAnimationFrame(frame)
			}
			hiddenSnapshotRef.current = {
				...scrollSnapshotRef.current,
				anchorId: anchorIdRef.current,
			}
		}
	}, [])

	return (
		<ChatDropTarget enabled={state === 'open'} onResendMessage={resendMessage}>
			<div className="flex h-full min-h-0 flex-col">
				<div className="relative min-h-0 flex-1">
					{hasTimeline ? (
						<MessageScroller>
							<MessageScrollerViewport
								ref={viewportRef}
								onScroll={onScroll}
								aria-label="消息"
							>
								<MessageList
									items={timeline}
									selfId={selfId}
									onResendMessage={resendMessage}
								/>
							</MessageScrollerViewport>
							<MessageScrollerButton
								direction="end"
								variant="outline"
								size="sm"
								behavior={reducedMotion ? 'auto' : 'smooth'}
								className={cn(
									'left-auto right-4 bottom-3 translate-x-0 gap-1.5 rounded-full shadow-sm',
									countEntering &&
										'motion-safe:animate-[chat-count-in_180ms_ease-out_both]',
								)}
								aria-label={
									newCount > 0 ? `回到底部，${newCount} 条新消息` : '回到底部'
								}
								onClick={() => {
									anchorIdRef.current = lastEntryId
									setNewCount(0)
								}}
							>
								<span className="tabular-nums">
									{newCount > 0 ? `${newCount} 条新消息` : '回到底部'}
								</span>
								<ArrowDown aria-hidden="true" />
							</MessageScrollerButton>
						</MessageScroller>
					) : state === 'open' ? (
						<Empty className="h-full">
							<EmptyMedia>
								<SignalBand state={state} variant="field" />
							</EmptyMedia>
						</Empty>
					) : null}
				</div>

				<div className={cn(CHAT_COLUMN_CLASS, 'pt-1 pb-4 sm:pb-6')}>
					<Composer
						state={state}
						error={error}
						onSent={scrollToBottom}
						textareaRef={composerRef}
					/>
				</div>
			</div>
		</ChatDropTarget>
	)
}
