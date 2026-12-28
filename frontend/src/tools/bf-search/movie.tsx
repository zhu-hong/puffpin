import { Film, Loader2, Search } from 'lucide-react'
import { useState } from 'react'
import useSWR from 'swr'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { request } from '@/lib/http'
import type { Movie } from './search'

export function Cover({
	image,
	title,
	onPreview,
	className,
}: {
	image: string
	title: string
	onPreview: (url: string) => void
	className: string
}) {
	const [failed, setFailed] = useState('')
	const available = image && image !== failed
	return (
		<button
			type="button"
			className={`relative grid shrink-0 place-items-center overflow-hidden rounded-lg bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring enabled:cursor-zoom-in after:absolute after:inset-0 after:bg-foreground after:opacity-0 after:transition-opacity after:duration-150 enabled:hover:after:opacity-5 enabled:hover:after:duration-0 enabled:active:after:opacity-10 enabled:active:after:duration-0 ${className}`}
			aria-label={`放大${title}封面`}
			disabled={!available}
			onClick={() => onPreview(image)}
		>
			<Film className="size-5 text-muted-foreground" />
			{available && (
				<img
					src={image}
					alt={title}
					referrerPolicy="no-referrer"
					className="absolute inset-0 size-full object-cover"
					onError={() => setFailed(image)}
				/>
			)}
		</button>
	)
}

export function DailyMovie({
	onSearch,
	onPreview,
}: {
	onSearch: (q: string) => void
	onPreview: (url: string) => void
}) {
	const { data, error, isValidating, mutate } = useSWR<Movie>(
		'/api/bf/daily',
		(path: string) =>
			request<Movie>(path, undefined, { silent: true, timeoutMs: 40000 }),
		{ revalidateOnFocus: true },
	)
	if (!data) {
		if (!error)
			return <Skeleton className="h-56 rounded-xl" aria-label="加载每日推荐" />
		return (
			<div className="flex items-center justify-center gap-3 py-12 text-sm text-muted-foreground">
				每日推荐暂时不可用
				<Button
					variant="outline"
					disabled={isValidating}
					onClick={() => void mutate()}
				>
					{isValidating && (
						<Loader2 className="animate-spin motion-reduce:animate-none" />
					)}
					重试
				</Button>
			</div>
		)
	}
	const { title, image, date, quote, rating, year, area, genres } = data
	return (
		<Card className="overflow-hidden py-0">
			<CardContent className="grid gap-5 p-3 @md:grid-cols-[40%_1fr]">
				<Cover
					className="aspect-video w-full @md:aspect-auto @md:h-full @md:min-h-52"
					image={image}
					title={title}
					onPreview={onPreview}
				/>
				<div className="flex min-w-0 flex-col gap-3 px-1 pb-2 @md:pt-1">
					<time
						dateTime={date}
						className="text-xs text-muted-foreground tabular-nums"
					>
						{date}
					</time>
					<div>
						<div className="flex items-baseline justify-between gap-2">
							<h2 className="text-xl font-semibold wrap-anywhere">{title}</h2>
							<span className="font-semibold tabular-nums">{rating}</span>
						</div>
						<p className="mt-1 text-xs text-muted-foreground">
							{[year, area, genres?.join(' / ')].filter(Boolean).join('　')}
						</p>
					</div>
					{quote && (
						<blockquote className="my-auto text-sm leading-relaxed wrap-anywhere">
							“{quote}”
						</blockquote>
					)}
					<Button
						variant="secondary"
						className="mt-auto self-start pointer-coarse:h-11"
						onClick={() => onSearch(title)}
					>
						<Search />
						搜索资源
					</Button>
				</div>
			</CardContent>
		</Card>
	)
}
