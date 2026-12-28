import { Check, ExternalLink, Loader2, Play, Plus } from 'lucide-react'
import { useState } from 'react'
import useSWR from 'swr'
import { Button } from '@/components/ui/button'
import { toast } from '@/components/ui/toast'
import { API_BASE } from '@/config/app'
import { ApiError } from '@/lib/http'
import { openExternal } from '@/lib/open-external'
import { isWails } from '@/lib/platform'
import { play } from '@/lib/player'
import { subscriptionsPath } from '@/lib/subscription'
import { addSubscription, listSubscriptions } from '../bf-subscriptions/api'
import { Cover } from './movie'
import { detailURL, officialSearch, type Resource } from './search'

export function OfficialSearch({
	keyword,
	more = false,
}: {
	keyword: string
	more?: boolean
}) {
	return (
		<Button
			variant="ghost"
			className="pointer-coarse:h-11"
			onClick={() => void openExternal(officialSearch(keyword), '暴风资源')}
		>
			{more ? '去暴风资源查看更多' : '去暴风资源搜索'}
			<ExternalLink />
		</Button>
	)
}

export function Results({
	items,
	onPreview,
}: {
	items: Resource[]
	onPreview: (url: string) => void
}) {
	const { data, error, mutate, isValidating } = useSWR(
		subscriptionsPath,
		listSubscriptions,
	)
	const [adding, setAdding] = useState<number | null>(null)
	const [playing, setPlaying] = useState<number | null>(null)
	async function subscribe(id: number) {
		setAdding(id)
		try {
			const sub = await addSubscription(detailURL(id))
			await mutate((current) => [
				sub,
				...(current ?? []).filter((s) => s.id !== id),
			])
		} catch (cause) {
			if (
				cause instanceof ApiError &&
				cause.code === 'subscription_duplicate'
			) {
				await mutate()
			} else {
				console.error('添加订阅失败', cause)
				toast.add({
					type: 'error',
					title: cause instanceof ApiError ? cause.message : '添加订阅失败',
				})
			}
		} finally {
			setAdding(null)
		}
	}
	async function start(id: number) {
		setPlaying(id)
		try {
			await play(`${API_BASE}/api/bf/search/${id}/playlist.m3u`)
		} catch (cause) {
			console.error('打开播放器失败', cause)
			toast.add({ type: 'error', title: '打开播放器失败' })
		} finally {
			setPlaying(null)
		}
	}
	return (
		<>
			{error && (
				<div className="flex items-center gap-2 text-sm text-muted-foreground">
					无法读取订阅状态
					<Button
						variant="ghost"
						disabled={isValidating}
						onClick={() => void mutate()}
					>
						重试
					</Button>
				</div>
			)}
			<ul className="divide-y">
				{items.map((item) => {
					const { id, name, picture, year, area, category, remarks } = item
					const subscribed = data?.some((s) => s.id === id)
					const url = detailURL(id)
					return (
						<li
							key={id}
							className="grid grid-cols-[auto_1fr] items-center gap-x-3 gap-y-1 py-3 @lg:grid-cols-[auto_1fr_auto]"
						>
							<Cover
								image={picture}
								title={name}
								onPreview={onPreview}
								className="row-span-2 h-24 w-16 @lg:row-span-1 @lg:h-20 @lg:w-14"
							/>
							<div className="min-w-0">
								<a
									href={url}
									target="_blank"
									rel="noopener noreferrer"
									className="inline-flex min-w-0 items-center rounded-sm font-medium wrap-anywhere outline-none transition-colors duration-150 hover:underline hover:duration-0 focus-visible:ring-2 focus-visible:ring-ring active:bg-muted active:duration-0 pointer-coarse:min-h-11 pointer-coarse:min-w-11"
									onClick={(event) => {
										if (!isWails) return
										event.preventDefault()
										void openExternal(url, name)
									}}
								>
									{name}
								</a>
								<p className="mt-1 text-xs leading-relaxed text-muted-foreground wrap-anywhere">
									{[year, area, category, remarks].filter(Boolean).join('　')}
								</p>
							</div>
							<div className="flex flex-wrap items-center gap-1">
								<Button
									variant="secondary"
									className="pointer-coarse:h-11"
									disabled={playing !== null}
									onClick={() => void start(id)}
								>
									{playing === id ? (
										<Loader2 className="animate-spin motion-reduce:animate-none" />
									) : (
										<Play />
									)}
									播放
								</Button>
								<Button
									variant="ghost"
									className="min-w-20 pointer-coarse:h-11"
									disabled={!data || subscribed || adding !== null}
									onClick={() => void subscribe(id)}
								>
									{adding === id ? (
										<Loader2 className="animate-spin motion-reduce:animate-none" />
									) : subscribed ? (
										<Check />
									) : (
										<Plus />
									)}
									{subscribed ? '已订阅' : '订阅'}
								</Button>
							</div>
						</li>
					)
				})}
			</ul>
		</>
	)
}
