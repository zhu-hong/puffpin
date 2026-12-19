import { cn } from 'cn'
import { CircleCheck, Download, Loader2, RotateCw, X } from 'lucide-react'
import { useState } from 'react'
import { Button, buttonVariants } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { formatBytes } from '@/lib/bytes'
import type { ChatFile } from '@/lib/chat'
import {
	cancelChatDownload,
	openChatDownloadLocation,
	startChatDownload,
} from '@/lib/chat-download'
import { useChatFileStore } from '@/lib/chat-file-store'
import { isWails } from '@/lib/platform'

export const fileActionClass =
	'h-7 w-7 rounded-full border border-current/20 bg-transparent text-current hover:bg-current/10 hover:text-current'

type FileDownloadActionProps = {
	file: ChatFile
	own?: boolean
	className?: string
}

// FileDownloadAction 是文件消息的操作区：浏览器直接下载，Wails 走保存框和后台任务。
export function FileDownloadAction({
	file,
	own = false,
	className,
}: FileDownloadActionProps) {
	const download = useChatFileStore((state) => state.downloads[file.url])
	const [cancelling, setCancelling] = useState(false)
	const [openingLocation, setOpeningLocation] = useState(false)

	if (!isWails) {
		return (
			<a
				href={file.url}
				target="_blank"
				rel="noopener noreferrer"
				aria-label={`下载：${file.name}`}
				className={cn(
					buttonVariants({ variant: 'ghost', size: 'icon-sm' }),
					fileActionClass,
					className,
				)}
			>
				<Download aria-hidden="true" />
			</a>
		)
	}

	if (!download) {
		return (
			<Button
				type="button"
				variant="ghost"
				size="icon-sm"
				className={cn(fileActionClass, className)}
				aria-label={`下载：${file.name}`}
				onClick={() => void startChatDownload(file)}
			>
				<Download aria-hidden="true" />
			</Button>
		)
	}

	switch (download.state) {
		case 'starting':
			return (
				<Button
					type="button"
					variant="outline"
					size="xs"
					disabled
					className={className}
				>
					<Loader2 className="animate-spin motion-reduce:animate-none" />
					准备中
				</Button>
			)
		case 'downloading':
			return (
				<Button
					type="button"
					variant="outline"
					size="xs"
					disabled={cancelling}
					aria-label={`取消下载：${file.name}`}
					className={className}
					onClick={() => {
						setCancelling(true)
						void cancelChatDownload(file).finally(() => setCancelling(false))
					}}
				>
					{cancelling ? (
						<Loader2 className="animate-spin motion-reduce:animate-none" />
					) : (
						<X />
					)}
					取消
				</Button>
			)
		case 'done':
			return (
				<Button
					type="button"
					variant="ghost"
					size="xs"
					disabled={openingLocation || !download.path}
					aria-label={`打开文件位置：${file.name}`}
					title="打开文件所在位置"
					className={cn(
						'shrink-0 px-1.5 font-normal',
						own
							? 'text-current opacity-90 hover:bg-current/10 hover:text-current'
							: 'text-muted-foreground hover:text-foreground',
						className,
					)}
					onClick={() => {
						const savedPath = download.path
						if (!savedPath) {
							return
						}
						setOpeningLocation(true)
						void openChatDownloadLocation(savedPath).finally(() =>
							setOpeningLocation(false),
						)
					}}
				>
					{openingLocation ? (
						<Loader2
							aria-hidden="true"
							className="size-3.5 animate-spin motion-reduce:animate-none"
						/>
					) : (
						<CircleCheck aria-hidden="true" className="size-3.5" />
					)}
					已保存
				</Button>
			)
		case 'failed':
			return (
				<Button
					type="button"
					variant="outline"
					size="xs"
					aria-label={`重试下载：${file.name}`}
					className={className}
					onClick={() => void startChatDownload(file)}
				>
					<RotateCw />
					重试
				</Button>
			)
	}
}

type FileDownloadStatusProps = {
	file: ChatFile
	own?: boolean
	className?: string
}

// FileDownloadStatus 显示 Wails 下载进度和失败原因；浏览器下载没有应用内状态。
export function FileDownloadStatus({
	file,
	own = false,
	className,
}: FileDownloadStatusProps) {
	const download = useChatFileStore((state) => state.downloads[file.url])
	if (!isWails) {
		return null
	}

	const percent =
		download && download.total > 0
			? Math.min(100, Math.round((download.received / download.total) * 100))
			: null

	if (download?.state === 'downloading') {
		return (
			<div className={cn('flex min-w-0 items-center gap-2 pt-1', className)}>
				<Progress
					value={percent ?? 0}
					className="chat-progress-shine min-w-0 flex-1"
				/>
				<span
					className={cn(
						'shrink-0 text-xs tabular-nums',
						own ? 'opacity-80' : 'text-muted-foreground',
					)}
				>
					{percent !== null ? `${percent}%` : formatBytes(download.received)}
				</span>
			</div>
		)
	}

	if (download?.state === 'failed' && download.message) {
		return (
			<div
				className={cn(
					'max-w-full break-words pt-1 text-xs',
					own ? 'opacity-90' : 'text-destructive',
					className,
				)}
			>
				{download.message}
			</div>
		)
	}

	return null
}
