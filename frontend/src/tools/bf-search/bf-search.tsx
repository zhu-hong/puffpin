import { Loader2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { PhotoSlider } from 'react-photo-view'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError, request } from '@/lib/http'
import { isWails } from '@/lib/platform'
import { DailyMovie } from './movie'
import { OfficialSearch, Results } from './results'
import { appendPage, type Page } from './search'
import { SearchForm, useSearchForm } from './search-form'

type SearchState = Page & {
	keyword: string
	page: 1 | 2
	loading: boolean
	error?: string
}

function ResultSkeleton() {
	return (
		<div className="w-full divide-y" aria-hidden="true">
			{[0, 1, 2].map((row) => (
				<div key={row} className="flex items-center gap-3 py-3">
					<Skeleton className="h-24 w-16 shrink-0 @lg:h-20 @lg:w-14" />
					<div className="flex min-w-0 flex-1 flex-col gap-2">
						<Skeleton className="h-4 w-2/5" />
						<Skeleton className="h-3 w-3/4" />
						<Skeleton className="h-8 w-32 @lg:hidden" />
					</div>
					<Skeleton className="hidden h-8 w-36 @lg:block" />
				</div>
			))}
		</div>
	)
}

export function BfSearch() {
	const form = useSearchForm()
	const [preview, setPreview] = useState('')
	const [result, setResult] = useState<SearchState | null>(null)
	const [slowRequest, setSlowRequest] = useState<SearchState | null>(null)
	useEffect(() => {
		if (!result?.loading) return
		const timer = window.setTimeout(() => setSlowRequest(result), 180)
		return () => {
			window.clearTimeout(timer)
			setSlowRequest(null)
		}
	}, [result])
	const showProgress = result !== null && slowRequest === result
	const searching =
		result?.page === 1 && result.loading && result.keyword === form.value.trim()
	const active = useRef<AbortController | null>(null)
	const cache = useRef(new Map<string, { data: Page; expires: number }>())
	function clear() {
		active.current?.abort()
		form.setValue('')
		setResult(null)
	}
	async function load(keyword: string, page: 1 | 2) {
		active.current?.abort()
		const controller = new AbortController()
		active.current = controller
		const previous = page === 2 && result ? result.items : []
		const pending = {
			keyword,
			page,
			items: previous,
			loading: true,
			hasMore: false,
		}
		setResult(pending)
		try {
			const path = `/api/bf/search?q=${encodeURIComponent(keyword)}&page=${page}`
			const cached = cache.current.get(path)
			let data: Page
			if (cached && cached.expires > Date.now()) {
				data = cached.data
			} else {
				data = await request<Page>(path, undefined, {
					silent: true,
					signal: controller.signal,
				})
				if (controller.signal.aborted) return
				for (const [key, entry] of cache.current)
					if (entry.expires <= Date.now()) cache.current.delete(key)
				cache.current.set(path, { data, expires: Date.now() + 300_000 })
			}
			setResult({
				keyword,
				page,
				loading: false,
				hasMore: data.hasMore,
				items: page === 1 ? data.items : appendPage(previous, data.items),
			})
		} catch (error) {
			if (controller.signal.aborted) return
			console.error('搜索资源失败', error)
			setResult({
				...pending,
				loading: false,
				error: error instanceof ApiError ? error.message : '搜索失败',
			})
		}
	}
	function search(keyword: string) {
		form.submit(keyword)
		void load(keyword, 1)
	}
	return (
		<div className="@container flex min-w-0 flex-col gap-5">
			<PhotoSlider
				visible={Boolean(preview)}
				images={preview ? [{ src: preview, key: 'cover' }] : []}
				className={isWails ? 'window-image-preview' : undefined}
				onClose={() => setPreview('')}
			/>
			<SearchForm
				form={form}
				busy={searching}
				showProgress={searching && showProgress}
				onSearch={search}
				onClear={clear}
			/>
			{!result ? (
				<DailyMovie onSearch={search} onPreview={setPreview} />
			) : (
				<section aria-label="搜索结果" aria-busy={result.loading}>
					<div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
						<span role="status" className="min-w-0 truncate">
							{result.keyword} ·{' '}
							{result.loading && result.page === 1
								? '搜索中…'
								: `已显示 ${result.items.length} 条`}
						</span>
						<Button
							variant="ghost"
							className="pointer-coarse:h-11"
							onClick={() => {
								clear()
								form.restoreFocus()
							}}
						>
							返回每日推荐
						</Button>
					</div>
					{result.items.length > 0 && (
						<Results items={result.items} onPreview={setPreview} />
					)}
					{result.loading && result.page === 1 && showProgress && (
						<ResultSkeleton />
					)}
					<div className="flex flex-col items-center gap-2 py-4 text-sm text-muted-foreground">
						{(result.loading && result.page === 2) ||
						(!result.loading &&
							!result.error &&
							result.items.length > 0 &&
							result.hasMore &&
							result.page === 1) ? (
							<Button
								variant="outline"
								className="w-32 pointer-coarse:h-11"
								disabled={result.loading}
								onClick={() => void load(result.keyword, 2)}
							>
								{showProgress ? (
									<>
										<Loader2 className="animate-spin motion-reduce:animate-none" />
										加载中…
									</>
								) : (
									'加载更多'
								)}
							</Button>
						) : result.loading ? null : result.error ? (
							<>
								<span role="alert">{result.error}</span>
								<Button
									variant="outline"
									onClick={() => void load(result.keyword, result.page)}
								>
									重试
								</Button>
								<OfficialSearch keyword={result.keyword} />
							</>
						) : !result.items.length ? (
							<>
								<span>没有找到相关资源</span>
								<OfficialSearch keyword={result.keyword} />
							</>
						) : result.hasMore ? (
							<OfficialSearch keyword={result.keyword} more />
						) : null}
					</div>
				</section>
			)}
		</div>
	)
}
