import { FolderOpen, Loader2 } from 'lucide-react'
import { useState } from 'react'
import useSWR from 'swr'
import { SettingsGroup } from '@/components/settings/settings-group'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { toast } from '@/components/ui/toast'
import { formatBytes } from '@/lib/bytes'
import { errorMessage } from '@/lib/error-message'
import { isWails } from '@/lib/platform'
import {
	clearAllSavedEpisodes,
	countSavedEpisodes,
} from '@/lib/playback-resume'

type FileCacheInfo = {
	Used: number
	Dir: string
}

const FILE_CACHE_INFO_KEY = 'wails:file-cache-info'

// loadFileService 只在 Wails 窗口里调用原生绑定。
function loadFileService() {
	return import(
		'../../../../bindings/local/puffpin/internal/service/fileservice'
	)
}

async function fetchFileCacheInfo(): Promise<FileCacheInfo> {
	const { FileCacheInfo } = await loadFileService()
	return FileCacheInfo()
}

function PlaybackHistoryGroup() {
	const [count, setCount] = useState(() => countSavedEpisodes())
	const [confirming, setConfirming] = useState(false)

	const clear = () => {
		clearAllSavedEpisodes()
		setCount(countSavedEpisodes())
		setConfirming(false)
	}

	return (
		<SettingsGroup title="播放记录">
			{confirming ? (
				<div className="flex flex-col gap-3 rounded-lg border border-border p-3">
					<p className="text-sm">清除后，所有播放列表将从头开始播放。</p>
					<div className="flex justify-end gap-2">
						<Button
							type="button"
							variant="outline"
							size="sm"
							autoFocus
							onClick={() => setConfirming(false)}
						>
							取消
						</Button>
						<Button
							type="button"
							variant="destructive"
							size="sm"
							onClick={clear}
						>
							确认清除
						</Button>
					</div>
				</div>
			) : (
				<div className="flex flex-wrap items-center gap-2">
					<span className="mr-auto text-sm text-muted-foreground tabular-nums">
						{count > 0 ? `共 ${count} 条` : '暂无播放记录'}
					</span>
					<Button
						type="button"
						variant="outline"
						size="sm"
						disabled={count === 0}
						onClick={() => setConfirming(true)}
					>
						清除全部
					</Button>
				</div>
			)}
		</SettingsGroup>
	)
}

// CacheSection 负责存储分类：Wails 窗口可查看并清空宿主机上的上传缓存，
// 所有环境都可以清除本地播放记录。清空操作都需要二次确认。
export function CacheSection() {
	const {
		data: info,
		error,
		isLoading,
		isValidating,
		mutate,
	} = useSWR<FileCacheInfo>(
		isWails ? FILE_CACHE_INFO_KEY : null,
		fetchFileCacheInfo,
		{
			onError: (cause) => {
				console.error('读取上传缓存用量失败', cause)
			},
		},
	)
	const [confirming, setConfirming] = useState(false)
	const [clearing, setClearing] = useState(false)
	const [opening, setOpening] = useState(false)

	const openFolder = async () => {
		setOpening(true)
		try {
			const { OpenFileCacheDir } = await loadFileService()
			await OpenFileCacheDir()
		} catch (cause) {
			console.error('打开上传缓存文件夹失败', cause)
			toast.add({ type: 'error', title: errorMessage(cause) })
		} finally {
			setOpening(false)
		}
	}

	const clear = async () => {
		setClearing(true)
		try {
			const { ClearFileCache } = await loadFileService()
			await ClearFileCache()
			setConfirming(false)
			await mutate()
		} catch (cause) {
			console.error('清空上传缓存失败', cause)
			toast.add({ type: 'error', title: errorMessage(cause) })
		} finally {
			setClearing(false)
		}
	}

	return (
		<div className="flex flex-col gap-6">
			{isWails ? (
				<SettingsGroup title="上传缓存">
					{error ? (
						<div className="flex items-center justify-between gap-2">
							<p role="alert" className="text-sm text-destructive">
								读取上传缓存用量失败
							</p>
							<Button
								variant="outline"
								size="sm"
								disabled={isValidating}
								onClick={() => void mutate()}
							>
								{isValidating && (
									<Loader2 className="animate-spin motion-reduce:animate-none" />
								)}
								重试
							</Button>
						</div>
					) : isLoading ? (
						<div className="flex flex-col gap-2">
							<Skeleton className="h-5 w-40" />
							<Skeleton className="h-9 w-full" />
						</div>
					) : info ? (
						<div className="flex flex-col gap-2">
							<div className="text-sm tabular-nums">
								已用 {formatBytes(info.Used)}
							</div>
							<div className="break-all rounded-md border border-border bg-muted/40 px-2 py-1.5 font-mono text-xs text-muted-foreground">
								{info.Dir}
							</div>
						</div>
					) : null}
					{error ? null : confirming ? (
						<div className="flex flex-col gap-3 rounded-lg border border-border p-3">
							<p className="text-sm">清空后，已分享的文件将无法下载。</p>
							<div className="flex justify-end gap-2">
								<Button
									type="button"
									variant="outline"
									size="sm"
									autoFocus
									disabled={clearing}
									onClick={() => setConfirming(false)}
								>
									取消
								</Button>
								<Button
									type="button"
									variant="destructive"
									size="sm"
									disabled={clearing}
									onClick={() => void clear()}
								>
									{clearing && (
										<Loader2 className="animate-spin motion-reduce:animate-none" />
									)}
									确认清空
								</Button>
							</div>
						</div>
					) : (
						<div className="flex flex-wrap gap-2">
							<Button
								type="button"
								variant="outline"
								size="sm"
								disabled={isLoading || opening || !info?.Dir}
								onClick={() => void openFolder()}
							>
								{opening ? (
									<Loader2 className="animate-spin motion-reduce:animate-none" />
								) : (
									<FolderOpen />
								)}
								打开文件夹
							</Button>
							<Button
								type="button"
								variant="outline"
								size="sm"
								disabled={isLoading || (info?.Used ?? 0) === 0}
								onClick={() => setConfirming(true)}
							>
								清空缓存
							</Button>
						</div>
					)}
				</SettingsGroup>
			) : null}
			<PlaybackHistoryGroup />
		</div>
	)
}
