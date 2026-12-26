import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Scroller } from '@/components/ui/scroller'
import { formatBytes } from '@/lib/bytes'

type ChatUploadConfirmDialogProps = {
	files: File[]
	onCancel: () => void
	onConfirm: () => void
}

export function ChatUploadConfirmDialog({
	files,
	onCancel,
	onConfirm,
}: ChatUploadConfirmDialogProps) {
	return (
		<Dialog
			open={files.length > 0}
			onOpenChange={(open) => {
				if (!open) {
					onCancel()
				}
			}}
		>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>上传文件？</DialogTitle>
				</DialogHeader>
				<Scroller className="max-h-60 min-h-0 rounded-lg border border-border">
					<ul className="divide-y divide-border">
						{files.map((file, index) => (
							<li
								key={`${file.name}:${file.size}:${file.lastModified}:${index}`}
								className="flex min-w-0 items-center gap-3 px-3 py-2"
							>
								<div className="min-w-0 flex-1">
									<div
										className="truncate text-sm font-medium"
										title={file.name}
									>
										{file.name}
									</div>
									<div className="font-mono text-xs text-muted-foreground tabular-nums">
										{formatBytes(file.size)}
									</div>
								</div>
							</li>
						))}
					</ul>
				</Scroller>
				<DialogFooter>
					<Button type="button" variant="outline" onClick={onCancel}>
						取消
					</Button>
					<Button type="button" onClick={onConfirm}>
						上传
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
