import { cn } from 'cn'
import { Gauge, Info, Loader2, Square } from 'lucide-react'
import { nanoid } from 'nanoid'
import { useRef, useState } from 'react'
import useSWR from 'swr'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
	Popover,
	PopoverContent,
	PopoverTrigger,
} from '@/components/ui/popover'
import { request } from '@/lib/http'
import { openExternal } from '@/lib/open-external'
import { formatRelativeTime, useRelativeTimeClock } from '@/lib/relative-time'
import { lines, type Result, runLines } from './speed'

type Report = {
	measuredAt: string | null
	fastestUrl: string
	results: (Result & { id: number; url: string })[]
}
type Phase = 'idle' | 'running' | 'stopped' | 'refreshing'

function LastMeasurement({ value }: { value: string }) {
	const now = useRelativeTimeClock()
	return (
		<time
			dateTime={value}
			title={new Date(value).toLocaleString('zh-CN', { hour12: false })}
			className="text-xs font-normal text-muted-foreground"
		>
			上次测速 {formatRelativeTime(value, now)}
		</time>
	)
}

export function BfSpeed() {
	const [phase, setPhase] = useState<Phase>('idle')
	const [results, setResults] = useState<Record<number, Result | undefined>>({})
	const { data, isLoading, error, mutate } = useSWR<Report>('/api/bf/speed', {
		revalidateOnFocus: true,
	})
	const active = useRef<AbortController | null>(null)
	const running = phase === 'running'
	const refreshing = phase === 'refreshing'
	const completed = Object.values(results).filter(Boolean).length
	const history = !running && !refreshing && data?.measuredAt ? data : null
	const available =
		history?.results.filter((r) => r.ms !== undefined).length ?? 0
	const rows = history ? history.results.map((r) => lines[r.id]) : lines
	const status = running
		? `测速中 ${completed} / ${lines.length}`
		: refreshing || isLoading
			? '读取中'
			: error && !data
				? '读取失败'
				: phase === 'stopped'
					? '已停止'
					: history
						? `可用 ${available} / ${lines.length}`
						: '未测速'

	function stop() {
		active.current?.abort()
		active.current = null
		setPhase('stopped')
	}
	async function start() {
		if (active.current) return
		const controller = new AbortController()
		active.current = controller
		const { signal } = controller
		const run = nanoid()
		setResults({})
		setPhase('running')
		try {
			await runLines(
				signal,
				(id) =>
					request<Result>(
						`/api/bf/speed/${id}?run=${run}`,
						{ method: 'POST' },
						{ signal, timeoutMs: 20000 },
					),
				(id, result) => setResults((prev) => ({ ...prev, [id]: result })),
			)
			if (signal.aborted) return
			setPhase('refreshing')
			await mutate()
			active.current = null
			setPhase('idle')
		} catch (error) {
			if (signal.aborted) {
				console.debug('测速已取消', error)
				return
			}
			console.error('测速请求失败', error)
			stop()
		}
	}
	return (
		<section className="@container flex flex-col gap-4 tabular-nums">
			<div className="flex items-center justify-between gap-2">
				<div
					role="status"
					className="flex flex-wrap items-baseline gap-x-3 text-sm font-medium"
				>
					{status}
					{history?.measuredAt && (
						<LastMeasurement value={history.measuredAt} />
					)}
				</div>
				<div className="flex items-center gap-1">
					<Popover>
						<PopoverTrigger
							openOnHover
							aria-label="测速说明"
							render={
								<Button
									variant="ghost"
									size="icon"
									className="pointer-coarse:size-11"
								/>
							}
						>
							<Info className="text-muted-foreground" />
						</PopoverTrigger>
						<PopoverContent aria-label="测速说明" className="w-fit max-w-xs">
							测速在服务端进行，结果仅供参考。
						</PopoverContent>
					</Popover>
					<Button
						className="pointer-coarse:min-h-11"
						onClick={running ? stop : start}
						disabled={isLoading || refreshing}
						variant={running ? 'outline' : 'default'}
					>
						{running ? (
							<Square data-icon="inline-start" />
						) : (
							<Gauge data-icon="inline-start" />
						)}
						{running
							? '停止测速'
							: history || phase === 'stopped'
								? '重新测速'
								: '开始测速'}
					</Button>
				</div>
			</div>
			<div className="divide-y divide-border">
				<div className="hidden grid-cols-[7rem_9rem_1fr] items-center px-2 pb-2 text-xs text-muted-foreground @xl:grid">
					<span>线路</span>
					<span>访问地址</span>
					<span>响应时间 {available > 0 ? '↑' : ''}</span>
				</div>
				{rows.map((line, index) => {
					const result = history ? history.results[index] : results[line.id]
					const fastest = history?.fastestUrl === line.url
					const pending = running && line.id in results && !result
					return (
						<div
							key={line.id}
							className={cn(
								'grid grid-cols-[3fr_2fr] items-center gap-x-1 py-1.5 text-sm @xl:grid-cols-[7rem_9rem_1fr] @xl:gap-0 @xl:px-2',
								fastest && 'bg-status-online/5',
							)}
						>
							<div className="flex items-center gap-1 text-xs text-muted-foreground @xl:text-sm @xl:text-foreground">
								{line.name}
								{fastest && <Badge variant="secondary">最快</Badge>}
							</div>
							<Button
								variant="link"
								className="col-start-1 row-start-2 w-fit px-0 pointer-coarse:min-h-11 @xl:col-auto @xl:row-auto"
								onClick={() => openExternal(line.url, line.host)}
							>
								{line.host}
							</Button>
							<div className="col-start-2 row-span-2 row-start-1 flex items-center gap-3 @xl:col-auto @xl:row-auto">
								{result?.ms !== undefined ? (
									<Latency ms={result.ms} />
								) : result ? (
									<span className="text-destructive">{result.failure}</span>
								) : (
									<span className="flex items-center gap-1 text-muted-foreground">
										{pending && (
											<Loader2 className="size-3 motion-safe:animate-spin" />
										)}
										{running
											? pending
												? '测速中'
												: '等待中'
											: isLoading
												? '读取中'
												: '未测速'}
									</span>
								)}
							</div>
						</div>
					)
				})}
			</div>
		</section>
	)
}

function Latency({ ms }: { ms: number }) {
	const color =
		ms <= 300
			? 'bg-status-online'
			: ms <= 800
				? 'bg-status-warning'
				: 'bg-destructive'
	return (
		<>
			<div className="hidden flex-1 @xl:block">
				<div
					className={cn('h-1.5 min-w-1 rounded-full', color)}
					style={{ width: `${Math.min(100, ms / 15)}%` }}
				/>
			</div>
			<span className="flex items-center justify-end gap-1.5 whitespace-nowrap @xl:w-20">
				<span className={cn('size-1.5 rounded-full @xl:hidden', color)} />
				{ms} ms
			</span>
		</>
	)
}
