import {
	type Announcements,
	closestCenter,
	DndContext,
	type DragEndEvent,
	KeyboardSensor,
	MouseSensor,
	type ScreenReaderInstructions,
	TouchSensor,
	type UniqueIdentifier,
	useSensor,
	useSensors,
} from '@dnd-kit/core'
import { restrictToVerticalAxis } from '@dnd-kit/modifiers'
import {
	arrayMove,
	SortableContext,
	sortableKeyboardCoordinates,
	useSortable,
	verticalListSortingStrategy,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import {
	Check,
	Copy,
	Download,
	Ellipsis,
	Film,
	Loader2,
	Play,
	Plus,
	RefreshCw,
	Trash2,
} from 'lucide-react'
import {
	type ComponentProps,
	useCallback,
	useEffect,
	useEffectEvent,
	useRef,
	useState,
} from 'react'
import useSWR from 'swr'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
	Dialog,
	DialogContent,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
	Popover,
	PopoverContent,
	PopoverTrigger,
} from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'
import { toast } from '@/components/ui/toast'
import { copyText } from '@/lib/clipboard'
import { play as openPlayer } from '@/lib/player'
import { formatRelativeTime, useRelativeTimeClock } from '@/lib/relative-time'
import {
	playlistUrl,
	type Subscription,
	subscriptionsPath,
} from '@/lib/subscription'
import {
	addSubscription,
	deleteSubscription,
	listSubscriptions,
	refreshSubscription,
	reorderSubscriptions,
	saveSubscription,
	syncSubscriptions,
} from './api'

function formatTime(value: string): string {
	const date = new Date(value)
	if (Number.isNaN(date.getTime())) {
		return value
	}
	const pad = (part: number) => String(part).padStart(2, '0')
	return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(
		date.getDate(),
	)} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function ActionButton({
	label,
	children,
	...props
}: ComponentProps<typeof Button> & { label: string }) {
	return (
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			className="pointer-coarse:size-11"
			{...props}
			aria-label={label}
		>
			{children}
		</Button>
	)
}

type RowProps = {
	sub: Subscription
	now: number
	lockOrder: boolean
	savingId: number | null
	playingId: number | null
	copyingId: number | null
	refreshing: boolean
	copied: boolean
	onRefresh: () => void
	onDownload: () => void
	onCopy: () => void
	onPlay: () => void
	onDelete: () => void
}

function SubscriptionRow({
	sub,
	now,
	lockOrder,
	refreshing,
	savingId,
	playingId,
	copyingId,
	copied,
	onRefresh,
	onDownload,
	onCopy,
	onPlay,
	onDelete,
}: RowProps) {
	const [menu, setMenu] = useState(false)
	const [failedCover, setFailedCover] = useState('')
	const pending = sub.updateAvailableAt !== null
	const saving = savingId === sub.id
	const playing = playingId === sub.id
	const copying = copyingId === sub.id
	const busy = refreshing || saving || playing
	const {
		attributes,
		listeners,
		setNodeRef,
		setActivatorNodeRef,
		transform,
		transition,
		isDragging,
	} = useSortable({ id: sub.id, disabled: lockOrder || refreshing })

	// 同一个节点既是拖拽节点也是键盘激活节点；给了激活节点，键盘事件才只
	// 在卡片本身获得焦点时触发，不会吞掉里面按钮和链接的空格/回车。
	const setRefs = useCallback(
		(node: HTMLDivElement | null) => {
			setNodeRef(node)
			setActivatorNodeRef(node)
		},
		[setNodeRef, setActivatorNodeRef],
	)

	return (
		<Card
			ref={setRefs}
			style={{ transform: CSS.Transform.toString(transform), transition }}
			{...attributes}
			{...listeners}
			role="group"
			tabIndex={0}
			aria-roledescription="可拖动排序"
			aria-label={`${sub.name}，拖动排序`}
			size="sm"
			className={[
				'cursor-grab focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none',
				isDragging ? 'cursor-grabbing shadow-lg ring-2 ring-ring/40' : '',
			].join(' ')}
		>
			<CardContent className="flex items-start gap-4">
				<div className="flex aspect-2/3 w-16 shrink-0 items-center justify-center overflow-hidden rounded-md bg-muted text-muted-foreground sm:w-20">
					{sub.cover && failedCover !== sub.cover ? (
						<img
							src={sub.cover}
							alt=""
							loading="lazy"
							referrerPolicy="no-referrer"
							draggable={false}
							className="size-full object-cover"
							onError={() => setFailedCover(sub.cover)}
						/>
					) : (
						<Film aria-hidden="true" />
					)}
				</div>
				<div className="grid min-w-0 flex-1 items-center gap-1 self-stretch sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-3">
					<span className="truncate font-medium" title={sub.name}>
						{sub.name}
					</span>
					<span className="text-sm text-muted-foreground tabular-nums sm:col-start-1 sm:row-start-2">
						{sub.episodeCount} 个条目
					</span>
					<span
						className="text-xs text-muted-foreground tabular-nums sm:col-start-1 sm:row-start-3"
						title={formatTime(sub.syncedAt)}
					>
						本地更新于 {formatRelativeTime(sub.syncedAt, now)}
					</span>
					<div className="flex flex-wrap gap-1 sm:col-start-2 sm:row-start-1 sm:justify-self-end">
						<ActionButton
							label="播放"
							disabled={busy || playingId !== null}
							onClick={onPlay}
						>
							{playing ? <Loader2 className="animate-spin" /> : <Play />}
						</ActionButton>
						<ActionButton
							label="下载"
							disabled={busy || savingId !== null}
							onClick={onDownload}
						>
							{saving ? <Loader2 className="animate-spin" /> : <Download />}
						</ActionButton>
						<ActionButton
							label={copied ? '已复制' : '复制下载链接'}
							disabled={copyingId !== null}
							onClick={onCopy}
						>
							{copying ? (
								<Loader2 className="animate-spin" />
							) : copied ? (
								<Check />
							) : (
								<Copy />
							)}
						</ActionButton>
						<Popover open={menu} onOpenChange={setMenu}>
							<PopoverTrigger
								render={
									<Button
										variant="ghost"
										size="icon-sm"
										className="pointer-coarse:size-11"
										aria-label="更多操作"
									/>
								}
							>
								{refreshing && !pending ? (
									<Loader2 className="animate-spin" />
								) : (
									<Ellipsis />
								)}
							</PopoverTrigger>
							<PopoverContent
								align="end"
								className="w-36 gap-1 p-1"
								aria-label="订阅操作"
							>
								<Button
									variant="ghost"
									className="justify-start pointer-coarse:h-11"
									disabled={busy || lockOrder}
									onClick={() => {
										setMenu(false)
										onRefresh()
									}}
								>
									<RefreshCw />
									强制刷新
								</Button>
								<Button
									variant="ghost"
									className="justify-start text-destructive pointer-coarse:h-11"
									disabled={busy || copying || lockOrder}
									onClick={() => {
										setMenu(false)
										onDelete()
									}}
								>
									<Trash2 />
									删除
								</Button>
							</PopoverContent>
						</Popover>
					</div>
					{sub.updateAvailableAt !== null && (
						<div className="flex flex-wrap items-center gap-2 sm:col-start-2 sm:row-start-3 sm:justify-self-end">
							<span
								className="text-xs text-muted-foreground tabular-nums"
								title={formatTime(sub.updateAvailableAt)}
							>
								官方 {formatRelativeTime(sub.updateAvailableAt, now)}更新
							</span>
							<Button
								size="sm"
								className="pointer-coarse:h-11"
								disabled={busy || lockOrder}
								onClick={onRefresh}
							>
								<RefreshCw
									data-icon="inline-start"
									className={refreshing ? 'animate-spin' : undefined}
								/>
								{refreshing ? '更新中' : '有更新'}
							</Button>
						</div>
					)}
				</div>
			</CardContent>
		</Card>
	)
}

export function BfSubscriptions() {
	const { data, error, isLoading, isValidating, mutate } = useSWR<
		Subscription[]
	>(subscriptionsPath, () => listSubscriptions())
	const [url, setUrl] = useState('')
	const [adding, setAdding] = useState(false)
	const [addError, setAddError] = useState<string | null>(null)

	const [refreshingIds, setRefreshingIds] = useState<number[]>([])
	const [copyingId, setCopyingId] = useState<number | null>(null)

	const [playingId, setPlayingId] = useState<number | null>(null)

	const [deleting, setDeleting] = useState<Subscription | null>(null)
	const [deletingBusy, setDeletingBusy] = useState(false)

	const [savingId, setSavingId] = useState<number | null>(null)
	const [copiedId, setCopiedId] = useState<number | null>(null)
	const [reordering, setReordering] = useState(false)
	const copiedTimer = useRef<number | null>(null)
	const [batch, setBatch] = useState<'check' | 'refresh' | null>(null)
	const lastCheck = useRef(0)
	const pending = data?.filter((sub) => sub.updateAvailableAt !== null) ?? []
	const canCheck = (data?.length ?? 0) > pending.length
	const lockOrder = reordering || adding || deletingBusy || batch !== null
	const batchBusy =
		lockOrder ||
		refreshingIds.length > 0 ||
		playingId !== null ||
		savingId !== null
	const sync = async (action: 'check' | 'refresh') => {
		if (batchBusy || (action === 'check' ? !canCheck : !pending.length)) return
		if (action === 'check') lastCheck.current = Date.now()
		setBatch(action)
		try {
			await syncSubscriptions(action)
		} catch (cause) {
			console.error('同步订阅失败', cause)
		} finally {
			try {
				await mutate()
			} finally {
				setBatch(null)
			}
		}
	}
	const autoCheck = useEffectEvent(() => {
		if (!document.hidden && Date.now() - lastCheck.current >= 5 * 60_000)
			void sync('check')
	})
	const ready = data !== undefined
	useEffect(() => {
		if (!ready) return
		const onVisible = () => autoCheck()
		onVisible()
		document.addEventListener('visibilitychange', onVisible)
		return () => document.removeEventListener('visibilitychange', onVisible)
	}, [ready])
	const now = useRelativeTimeClock()

	const sensors = useSensors(
		useSensor(MouseSensor, { activationConstraint: { distance: 8 } }),
		useSensor(TouchSensor, {
			activationConstraint: { delay: 250, tolerance: 5 },
		}),
		useSensor(KeyboardSensor, {
			coordinateGetter: sortableKeyboardCoordinates,
		}),
	)

	useEffect(() => {
		return () => {
			if (copiedTimer.current !== null) {
				window.clearTimeout(copiedTimer.current)
			}
		}
	}, [])

	const markCopied = (id: number) => {
		setCopiedId(id)
		if (copiedTimer.current !== null) {
			window.clearTimeout(copiedTimer.current)
		}
		copiedTimer.current = window.setTimeout(() => setCopiedId(null), 1500)
	}

	const add = async () => {
		const trimmed = url.trim()
		if (!trimmed || lockOrder) {
			return
		}
		setAdding(true)
		setAddError(null)
		try {
			await addSubscription(trimmed)
			setUrl('')
			await mutate()
		} catch (cause) {
			console.error('添加订阅失败', cause)
			setAddError(cause instanceof Error ? cause.message : '添加失败')
		} finally {
			setAdding(false)
		}
	}

	const refresh = async (sub: Subscription) => {
		if (refreshingIds.includes(sub.id) || reordering) return
		setRefreshingIds((ids) => [...ids, sub.id])
		try {
			await refreshSubscription(sub.id)
			await mutate()
		} catch (cause) {
			// request 默认弹错误 toast，这里只补控制台痕迹。
			console.error('刷新订阅失败', cause)
		} finally {
			setRefreshingIds((ids) => ids.filter((id) => id !== sub.id))
		}
	}

	const confirmDelete = async () => {
		if (!deleting || deletingBusy) {
			return
		}
		setDeletingBusy(true)
		try {
			await deleteSubscription(deleting.id)
			setDeleting(null)
			await mutate()
		} catch (cause) {
			// request 默认弹错误 toast，这里只补控制台痕迹。
			console.error('删除订阅失败', cause)
		} finally {
			setDeletingBusy(false)
		}
	}

	const download = async (sub: Subscription) => {
		if (savingId !== null) {
			return
		}
		if (!hasWails) {
			window.open(playlistUrl(sub.id), '_blank', 'noopener')
			return
		}
		setSavingId(sub.id)
		try {
			await saveSubscription(sub.id)
		} catch (cause) {
			// request 默认弹错误 toast，这里只补控制台痕迹。
			console.error('保存订阅文件失败', cause)
		} finally {
			setSavingId(null)
		}
	}

	const copyLink = async (sub: Subscription) => {
		if (copyingId !== null) return
		setCopyingId(sub.id)
		try {
			await copyText(playlistUrl(sub.id))
			markCopied(sub.id)
		} catch (cause) {
			console.error('复制 m3u 下载链接失败', cause)
			toast.add({ type: 'error', title: '复制失败，请手动选中链接' })
		} finally {
			setCopyingId(null)
		}
	}

	const play = async (sub: Subscription) => {
		if (playingId !== null) {
			return
		}
		setPlayingId(sub.id)
		try {
			await openPlayer(playlistUrl(sub.id, true))
		} catch (cause) {
			console.error('打开播放器失败', cause)
			toast.add({ type: 'error', title: '打开播放器失败' })
		} finally {
			setPlayingId(null)
		}
	}

	const move = async (next: Subscription[]) => {
		const previous = data ?? []
		setReordering(true)
		try {
			await mutate(next, {
				optimisticData: next,
				populateCache: true,
				revalidate: false,
			})
			await reorderSubscriptions(next.map((sub) => sub.id))
		} catch (cause) {
			console.error('保存订阅排序失败', cause)
			// 失败时先回到本地旧顺序，再让 SWR 拉一次服务端真实顺序。
			await mutate(previous, {
				optimisticData: previous,
				populateCache: true,
				revalidate: true,
			})
		} finally {
			setReordering(false)
		}
	}

	const handleDragEnd = (event: DragEndEvent) => {
		if (!data || reordering) {
			return
		}
		const { active, over } = event
		if (!over || active.id === over.id) {
			return
		}
		const oldIndex = data.findIndex((sub) => sub.id === active.id)
		const newIndex = data.findIndex((sub) => sub.id === over.id)
		if (oldIndex < 0 || newIndex < 0) {
			return
		}
		void move(arrayMove(data, oldIndex, newIndex))
	}

	const nameOf = (id: UniqueIdentifier) =>
		data?.find((sub) => sub.id === id)?.name ?? '卡片'

	const announcements: Announcements = {
		onDragStart({ active }) {
			return `已拿起 ${nameOf(active.id)}`
		},
		onDragOver({ active, over }) {
			return over
				? `${nameOf(active.id)} 移到了 ${nameOf(over.id)} 的位置`
				: `${nameOf(active.id)} 移出了列表`
		},
		onDragEnd({ active, over }) {
			return over
				? `${nameOf(active.id)} 已放下，位于 ${nameOf(over.id)} 的位置`
				: `${nameOf(active.id)} 已放下`
		},
		onDragCancel({ active }) {
			return `已取消拖动 ${nameOf(active.id)}`
		},
	}

	const screenReaderInstructions: ScreenReaderInstructions = {
		draggable:
			'按空格键拿起卡片，用上下方向键移动，按空格键放下，按 Escape 取消。',
	}

	const listError = error instanceof Error ? error.message : null

	return (
		<>
			<div className="flex flex-col gap-4">
				<form
					className="flex gap-2"
					onSubmit={(event) => {
						event.preventDefault()
						void add()
					}}
				>
					<Input
						name="subscriptionURL"
						value={url}
						onChange={(event) => setUrl(event.target.value)}
						placeholder="https://bfzy5.tv/index.php/vod/detail/id/…"
						disabled={adding}
						spellCheck={false}
						aria-label="暴风资源详情页链接"
					/>
					<Button type="submit" disabled={lockOrder || url.trim() === ''}>
						{adding ? (
							<>
								<Loader2 className="animate-spin" />
								解析中
							</>
						) : (
							<>
								<Plus />
								添加
							</>
						)}
					</Button>
				</form>

				{addError ? (
					<p className="text-sm text-destructive" role="alert">
						{addError}
					</p>
				) : null}

				{data && data.length > 0 && (
					<div className="flex flex-wrap items-center gap-2">
						<span className="mr-auto text-sm text-muted-foreground tabular-nums">
							{data.length} 个订阅
						</span>
						<Button
							size="sm"
							variant="outline"
							className="pointer-coarse:h-11"
							disabled={batchBusy || !canCheck}
							onClick={() => void sync('check')}
						>
							{batch === 'check' && <Loader2 className="animate-spin" />}
							检查更新
						</Button>
						{pending.length > 0 && (
							<Button
								size="sm"
								variant="secondary"
								className="pointer-coarse:h-11"
								disabled={batchBusy}
								onClick={() => void sync('refresh')}
							>
								{batch === 'refresh' && <Loader2 className="animate-spin" />}
								全部更新 ({pending.length})
							</Button>
						)}
					</div>
				)}
				{listError ? (
					<div className="flex items-center justify-between gap-3 rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive">
						<span className="min-w-0 truncate">{listError}</span>
						<Button
							variant="outline"
							size="sm"
							disabled={isValidating}
							onClick={() => void mutate()}
						>
							{isValidating && <Loader2 className="animate-spin" />}
							重试
						</Button>
					</div>
				) : null}

				{isLoading && !data ? (
					<div className="flex flex-col gap-2">
						{Array.from({ length: 3 }, (_, index) => (
							<Skeleton key={index} className="h-24 w-full" />
						))}
					</div>
				) : data && data.length > 0 ? (
					<DndContext
						sensors={sensors}
						collisionDetection={closestCenter}
						modifiers={[restrictToVerticalAxis]}
						accessibility={{ announcements, screenReaderInstructions }}
						onDragEnd={handleDragEnd}
					>
						<SortableContext
							items={data.map((sub) => sub.id)}
							strategy={verticalListSortingStrategy}
						>
							<div className="flex flex-col gap-2">
								{data.map((sub) => (
									<SubscriptionRow
										key={sub.id}
										sub={sub}
										now={now}
										lockOrder={lockOrder}
										refreshing={
											refreshingIds.includes(sub.id) ||
											(batch === 'refresh' && sub.updateAvailableAt !== null)
										}
										savingId={savingId}
										playingId={playingId}
										copyingId={copyingId}
										copied={copiedId === sub.id}
										onRefresh={() => void refresh(sub)}
										onDownload={() => void download(sub)}
										onCopy={() => void copyLink(sub)}
										onPlay={() => void play(sub)}
										onDelete={() => setDeleting(sub)}
									/>
								))}
							</div>
						</SortableContext>
					</DndContext>
				) : listError ? null : (
					<p className="text-sm text-muted-foreground">
						还没有订阅。把暴风资源详情页链接粘到上面。
					</p>
				)}
			</div>

			<Dialog
				open={deleting !== null}
				onOpenChange={(open) => {
					if (!open) {
						setDeleting(null)
					}
				}}
			>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>删除订阅？</DialogTitle>
					</DialogHeader>
					<DialogFooter>
						<Button
							variant="outline"
							disabled={deletingBusy}
							onClick={() => setDeleting(null)}
						>
							取消
						</Button>
						<Button
							variant="destructive"
							disabled={deletingBusy}
							onClick={() => void confirmDelete()}
						>
							{deletingBusy ? <Loader2 className="animate-spin" /> : null}
							删除
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	)
}
