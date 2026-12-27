import { cn } from 'cn'
import { ExternalLink, Eye, Loader2 } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { Bubble, BubbleContent } from '@/components/ui/bubble'
import { Button } from '@/components/ui/button'
import { formatBytes } from '@/lib/bytes'
import type { ChatFile } from '@/lib/chat'
import { openExternal } from '@/lib/open-external'
import { isWails } from '@/lib/platform'
import { FileTag } from './file-badge'
import {
	FileDownloadAction,
	FileDownloadStatus,
	fileActionClass,
} from './file-download'
import { fileExtensionTag, fileKind, filePreviewKind } from './file-kind'
import { chatFilePreviewURL } from './file-preview'
import { TextPreviewDialog } from './file-preview-dialog'
import { useMessageEnterClass } from './use-message-enter'

type FileDocumentBubbleProps = {
	file: ChatFile
	own: boolean
	tail: boolean
	note?: string
	children?: ReactNode
	dragHandle?: ReactNode
}

// FileDocumentBubble 是纸/墨文件卡片：类型签、文件名、大小和操作区。
export function FileDocumentBubble({
	file,
	own,
	tail,
	note,
	children,
	dragHandle,
}: FileDocumentBubbleProps) {
	const kind = fileKind(file.name, file.mime)
	const tag = fileExtensionTag(file.name)
	const enterClass = useMessageEnterClass()
	const previewKind = filePreviewKind(file.name)
	const [textPreviewOpen, setTextPreviewOpen] = useState(false)
	const [openingPDF, setOpeningPDF] = useState(false)
	const previewURL = chatFilePreviewURL(file)

	const openPDF = async () => {
		if (!previewURL || openingPDF) {
			return
		}
		setOpeningPDF(true)
		try {
			await openExternal(previewURL, file.name)
		} finally {
			setOpeningPDF(false)
		}
	}

	return (
		<>
			<div
				className={cn(
					'group/resend flex w-full min-w-0 items-end gap-1.5',
					own ? 'justify-end' : 'justify-start',
				)}
			>
				{dragHandle}
				<Bubble
					align={own ? 'end' : 'start'}
					variant={own ? 'ink' : 'paper'}
					className={cn(enterClass, 'max-w-[82%]')}
				>
					<BubbleContent
						className={cn(
							'chat-bubble-tail rounded-3xl px-4 py-2.5',
							tail && (own ? 'rounded-br-sm' : 'rounded-bl-sm'),
						)}
					>
						<div className="flex min-w-0 items-center gap-3">
							<FileTag kind={kind} label={tag} />
							<div className="min-w-0 flex-1">
								<div
									className="truncate text-sm font-semibold"
									title={file.name}
								>
									{file.name}
								</div>
								<div
									className={cn(
										'font-mono text-xs tabular-nums',
										own ? 'opacity-75' : 'text-muted-foreground',
									)}
								>
									{tag} · {formatBytes(file.size)}
								</div>
							</div>
							{previewKind === 'text' && (
								<Button
									type="button"
									variant="ghost"
									size="icon-sm"
									className={fileActionClass}
									aria-label={`预览：${file.name}`}
									title="预览"
									onClick={() => setTextPreviewOpen(true)}
								>
									<Eye aria-hidden="true" />
								</Button>
							)}
							{previewURL &&
								(isWails ? (
									<Button
										type="button"
										variant="ghost"
										size="icon-sm"
										className={fileActionClass}
										disabled={openingPDF}
										aria-label={`在浏览器中打开：${file.name}`}
										title="在浏览器中打开"
										onClick={() => void openPDF()}
									>
										{openingPDF ? (
											<Loader2
												aria-hidden="true"
												className="animate-spin motion-reduce:animate-none"
											/>
										) : (
											<ExternalLink aria-hidden="true" />
										)}
									</Button>
								) : (
									<Button
										nativeButton={false}
										render={
											<a
												href={previewURL}
												target="_blank"
												rel="noopener noreferrer"
											/>
										}
										variant="ghost"
										size="icon-sm"
										aria-label={`在浏览器中打开：${file.name}`}
										title="在浏览器中打开"
										className={fileActionClass}
									>
										<ExternalLink aria-hidden="true" />
									</Button>
								))}
							<FileDownloadAction file={file} own={own} />
						</div>
						{children}
						{note && (
							<div
								role="status"
								className={cn(
									'pt-1 text-xs',
									own ? 'opacity-90' : 'text-destructive',
								)}
							>
								{note}
							</div>
						)}
						<FileDownloadStatus file={file} own={own} />
					</BubbleContent>
				</Bubble>
			</div>
			{previewKind === 'text' && (
				<TextPreviewDialog
					file={file}
					open={textPreviewOpen}
					onOpenChange={setTextPreviewOpen}
				/>
			)}
		</>
	)
}
