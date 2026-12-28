import { Download } from 'lucide-react'
import { useShallow } from 'zustand/react/shallow'
import { Button } from '@/components/ui/button'
import {
	Popover,
	PopoverContent,
	PopoverTitle,
	PopoverTrigger,
} from '@/components/ui/popover'
import { Scroller } from '@/components/ui/scroller'
import { formatBytes } from '@/lib/bytes'
import { startChatDownload } from '@/lib/chat-download'
import { type DownloadTask, useChatFileStore } from '@/lib/chat-file-store'
import { FileTag } from './file-badge'
import { FileDownloadAction, FileDownloadStatus } from './file-download'
import { fileExtensionTag, fileKind } from './file-kind'

function historyURLs(downloads: Record<string, DownloadTask>) {
	const active: string[] = []
	const recent: string[] = []
	for (const [url, task] of Object.entries(downloads)) {
		if (task.state === 'done' || task.state === 'failed') recent.push(url)
		else active.push(url)
	}
	recent.sort(
		(a, b) => (downloads[b].sequence ?? 0) - (downloads[a].sequence ?? 0),
	)
	return active.concat(recent)
}

function DownloadRow({ url }: { url: string }) {
	const task = useChatFileStore((s) => s.downloads[url])
	if (!task) return null
	const name = task.name ?? '下载文件'
	const file = { name, url, size: Math.max(0, task.total), mime: '' }
	return (
		<li className="flex items-center gap-2.5 px-1 py-2.5">
			<FileTag
				className="size-9"
				kind={fileKind(name, file.mime)}
				label={fileExtensionTag(name)}
			/>
			<div className="min-w-0 flex-1">
				<p className="truncate font-medium" title={name}>
					{name}
				</p>
				{task.state === 'done' ? (
					<span className="text-xs text-muted-foreground tabular-nums">
						{formatBytes(task.received)}
					</span>
				) : (
					<FileDownloadStatus file={file} />
				)}
			</div>
			<FileDownloadAction file={file} className="shrink-0" />
			{task.state === 'done' && (
				<Button
					variant="ghost"
					size="icon-sm"
					aria-label={`再次下载：${name}`}
					title="再次下载"
					onClick={() => void startChatDownload(file)}
				>
					<Download aria-hidden="true" />
				</Button>
			)}
		</li>
	)
}

function DownloadList() {
	const urls = useChatFileStore(useShallow((s) => historyURLs(s.downloads)))
	return (
		<Scroller className="min-h-0 max-h-80">
			<ul className="divide-y divide-border">
				{urls.map((url) => (
					<DownloadRow key={url} url={url} />
				))}
			</ul>
		</Scroller>
	)
}

export function DownloadHistory() {
	const hasDownloads = useChatFileStore(
		(s) => Object.keys(s.downloads).length > 0,
	)
	if (!hasDownloads) return null
	return (
		<Popover>
			<PopoverTrigger
				render={
					<Button
						variant="ghost"
						size="icon"
						className="workspace-icon"
						aria-label="下载记录"
						title="下载记录"
					/>
				}
			>
				<Download aria-hidden="true" />
			</PopoverTrigger>
			<PopoverContent
				align="end"
				className="w-88 max-w-[calc(100vw-2rem)] max-h-(--available-height) gap-1"
			>
				<PopoverTitle className="px-1">下载记录</PopoverTitle>
				<DownloadList />
			</PopoverContent>
		</Popover>
	)
}
