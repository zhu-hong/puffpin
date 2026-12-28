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
	Tv,
} from 'lucide-react'
import { useCallback, useEffect, useEffectEvent, useRef, useState } from 'react'
import { PhotoSlider } from 'react-photo-view'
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
import { IPTV_PLAYLIST_URL } from '@/config/iptv'
import { copyText } from '@/lib/clipboard'
import { isWails } from '@/lib/platform'
import { play as openPlayer } from '@/lib/player'
import { formatRelativeTime, useRelativeTimeClock } from '@/lib/relative-time'
import {
	clearSubscriptionSavedEpisode,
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

type RowProps = {
	onPreview: (cover: string) => void
	sub: Subscription
	now: number
	lockOrder: boolean
	savingId: number | null
	playingKey: PlayKey | null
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
	onPreview,
	sub,
	now,
	lockOrder,
	refreshing,
	savingId,
	playingKey,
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
	const playing = playingKey === sub.id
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
			<CardContent className="@container flex items-start gap-4">
				{sub.cover && failedCover !== sub.cover ? (
					<Button
						variant="ghost"
						aria-label={`预览《${sub.name}》封面`}
						className="h-24 w-16 cursor-zoom-in overflow-hidden rounded-md border-0 bg-muted p-0"
						onClick={() => onPreview(sub.cover)}
					>
						<img
							src={sub.cover}
							alt=""
							loading="lazy"
							referrerPolicy="no-referrer"
							draggable={false}
							className="size-full object-cover"
							onError={() => setFailedCover(sub.cover)}
						/>
					</Button>
				) : (
					<div className="flex h-24 w-16 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground">
						<Film aria-hidden="true" />
					</div>
				)}
				<div className="flex min-w-0 flex-1 flex-col justify-center gap-2 self-stretch @md:flex-row @md:items-center @md:gap-4">
					<div className="flex min-w-0 flex-1 flex-col gap-1.5">
						<div className="flex items-center gap-2">
							<span
								className="line-clamp-2 min-w-0 text-base font-semibold leading-snug wrap-anywhere"
								title={sub.name}
							>
								{sub.name}
							</span>
							{pending && (
								<Button
									size="xs"
									variant="ghost"
									className="bg-status-online/10 text-status-online hover:bg-status-online/20 hover:text-status-online"
									disabled={busy || lockOrder}
									onClick={onRefresh}
								>
									{refreshing ? <Loader2 className="animate-spin" /> : null}
									{refreshing ? '更新中' : '有更新'}
								</Button>
							)}
						</div>
						<span className="text-muted-foreground tabular-nums">
							{sub.episodeCount} 个条目
						</span>
						<span
							className="text-xs text-muted-foreground tabular-nums"
							title={formatTime(sub.syncedAt)}
						>
							同步于 {formatRelativeTime(sub.syncedAt, now)}
						</span>
					</div>
					<div className="flex items-center gap-2">
						<Button
							variant="ghost"
							className="min-w-20 bg-primary/10 text-link hover:bg-primary/20 hover:text-link"
							disabled={busy || playingKey !== null}
							onClick={onPlay}
						>
							{playing ? (
								<Loader2 data-icon="inline-start" className="animate-spin" />
							) : (
								<Play data-icon="inline-start" fill="currentColor" />
							)}
							播放
						</Button>
						<Popover open={menu} onOpenChange={setMenu}>
							<PopoverTrigger
								render={
									<Button variant="ghost" size="icon" aria-label="更多操作" />
								}
							>
								{saving || copying || (refreshing && !pending) ? (
									<Loader2 className="animate-spin" />
								) : (
									<Ellipsis />
								)}
							</PopoverTrigger>
							<PopoverContent
								align="end"
								className="w-44 gap-1 p-1"
								aria-label="订阅操作"
							>
								<Button
									variant="ghost"
									className="justify-start"
									disabled={busy || lockOrder}
									onClick={() => {
										setMenu(false)
										onRefresh()
									}}
								>
									<RefreshCw data-icon="inline-start" />
									更新订阅
								</Button>
								<Button
									variant="ghost"
									className="justify-start"
									disabled={busy || savingId !== null}
									onClick={() => {
										setMenu(false)
										onDownload()
									}}
								>
									<Download data-icon="inline-start" />
									下载
								</Button>
								<Button
									variant="ghost"
									className="justify-start"
									disabled={copyingId !== null}
									onClick={onCopy}
								>
									{copying ? (
										<Loader2
											data-icon="inline-start"
											className="animate-spin"
										/>
									) : copied ? (
										<Check data-icon="inline-start" />
									) : (
										<Copy data-icon="inline-start" />
									)}
									{copied ? '已复制' : '复制下载链接'}
								</Button>
								<Button
									variant="ghost"
									className="justify-start text-destructive"
									disabled={busy || copying || lockOrder}
									onClick={() => {
										setMenu(false)
										onDelete()
									}}
								>
									<Trash2 data-icon="inline-start" />
									删除
								</Button>
							</PopoverContent>
						</Popover>
					</div>
				</div>
			</CardContent>
		</Card>
	)
}

function IptvRow({
	playing,
	disabled,
	onPlay,
}: {
	playing: boolean
	disabled: boolean
	onPlay: () => void
}) {
	return (
		<Card size="sm" role="group" aria-label="IPTV">
			<CardContent className="@container flex items-start gap-4">
				<div className="flex h-24 w-16 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground">
					<Tv aria-hidden="true" />
				</div>
				<div className="flex min-w-0 flex-1 flex-col justify-center gap-2 self-stretch @md:flex-row @md:items-center @md:gap-4">
					<div className="flex min-w-0 flex-1 flex-col gap-1.5">
						<span className="line-clamp-2 min-w-0 text-base font-semibold leading-snug wrap-anywhere">
							IPTV
						</span>
					</div>
					<div className="flex items-center gap-2">
						<Button
							variant="ghost"
							className="min-w-20 bg-primary/10 text-link hover:bg-primary/20 hover:text-link"
							disabled={disabled}
							onClick={onPlay}
						>
							{playing ? (
								<Loader2 data-icon="inline-start" className="animate-spin" />
							) : (
								<Play data-icon="inline-start" fill="currentColor" />
							)}
							播放
						</Button>
					</div>
				</div>
			</CardContent>
		</Card>
	)
}

type PlayKey = number | 'iptv'

export function BfSubscriptions() {
	const { data, error, isLoading, isValidating, mutate } = useSWR<
		Subscription[]
	>(subscriptionsPath, () => listSubscriptions())
	const [preview, setPreview] = useState('')
	const [url, setUrl] = useState('')
	const [adding, setAdding] = useState(false)
	const [addError, setAddError] = useState<string | null>(null)

	const [refreshingIds, setRefreshingIds] = useState<number[]>([])
	const [copyingId, setCopyingId] = useState<number | null>(null)
	const [manualLink, setManualLink] = useState('')

	const [playingKey, setPlayingKey] = useState<PlayKey | null>(null)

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
		playingKey !== null ||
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
			clearSubscriptionSavedEpisode(deleting.id)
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
			console.error('保存订阅文件失败', cause)
			toast.add({ type: 'error', title: '保存订阅文件失败' })
		} finally {
			setSavingId(null)
		}
	}

	const copyLink = async (sub: Subscription) => {
		if (copyingId !== null) return
		const link = playlistUrl(sub.id)
		setCopyingId(sub.id)
		try {
			await copyText(link)
			markCopied(sub.id)
		} catch (cause) {
			console.error('复制 m3u 下载链接失败', cause)
			setManualLink(link)
		} finally {
			setCopyingId(null)
		}
	}

	const play = async (sub: Subscription) => {
		if (playingKey !== null) {
			return
		}
		setPlayingKey(sub.id)
		try {
			await openPlayer(playlistUrl(sub.id, true))
		} catch (cause) {
			console.error('打开播放器失败', cause)
			toast.add({ type: 'error', title: '打开播放器失败' })
		} finally {
			setPlayingKey(null)
		}
	}

	const playIptv = async () => {
		if (playingKey !== null) {
			return
		}
		setPlayingKey('iptv')
		try {
			await openPlayer(IPTV_PLAYLIST_URL)
		} catch (cause) {
			console.error('打开播放器失败', cause)
			toast.add({ type: 'error', title: '打开播放器失败' })
		} finally {
			setPlayingKey(null)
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
			<PhotoSlider
				visible={Boolean(preview)}
				images={preview ? [{ key: preview, src: preview }] : []}
				className={isWails ? 'window-image-preview' : undefined}
				onClose={() => setPreview('')}
				loadingElement={
					<Loader2
						aria-label="封面加载中"
						className="animate-spin text-overlay-foreground motion-reduce:animate-none"
					/>
				}
				brokenElement={
					<span className="text-overlay-foreground">封面无法加载</span>
				}
			/>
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

				<IptvRow
					playing={playingKey === 'iptv'}
					disabled={playingKey !== null}
					onPlay={() => void playIptv()}
				/>

				{data && data.length > 0 && (
					<div className="flex flex-wrap items-center gap-2">
						<span className="mr-auto text-sm text-muted-foreground tabular-nums">
							{data.length} 个订阅
						</span>
						<Button
							size="sm"
							variant="outline"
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
							<Skeleton key={index} className="h-30 w-full" />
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
										onPreview={setPreview}
										now={now}
										lockOrder={lockOrder}
										refreshing={
											refreshingIds.includes(sub.id) ||
											(batch === 'refresh' && sub.updateAvailableAt !== null)
										}
										savingId={savingId}
										playingKey={playingKey}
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
				open={Boolean(manualLink)}
				onOpenChange={(open) => {
					if (!open) setManualLink('')
				}}
			>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>复制失败，请手动复制链接</DialogTitle>
					</DialogHeader>
					<Input
						readOnly
						aria-label="下载链接"
						value={manualLink}
						onFocus={(event) => event.currentTarget.select()}
					/>
				</DialogContent>
			</Dialog>

			<Dialog
				open={deleting !== null}
				onOpenChange={(open) => {
					if (!open && !deletingBusy) {
						setDeleting(null)
					}
				}}
			>
				<DialogContent showCloseButton={!deletingBusy} aria-busy={deletingBusy}>
					<DialogHeader>
						<DialogTitle className="wrap-anywhere pr-8">
							删除订阅「{deleting?.name}」？
						</DialogTitle>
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
