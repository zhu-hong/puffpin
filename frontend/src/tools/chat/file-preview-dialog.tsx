import { Loader2, RotateCw } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { Scroller } from '@/components/ui/scroller'
import type { ChatFile } from '@/lib/chat'
import { errorMessage } from '@/lib/error-message'
import { requestText } from '@/lib/http'
import { TEXT_PREVIEW_LIMIT_BYTES } from './file-preview'

type TextPreviewDialogProps = {
	file: ChatFile
	open: boolean
	onOpenChange: (open: boolean) => void
}

type PreviewState =
	| { status: 'loading' }
	| { status: 'ready'; text: string; truncated: boolean }
	| { status: 'error'; message: string }

// TextPreviewDialog 用纯文本显示文件前缀，不渲染 Markdown 或 HTML。
export function TextPreviewDialog({
	file,
	open,
	onOpenChange,
}: TextPreviewDialogProps) {
	const [attempt, setAttempt] = useState(0)
	const [state, setState] = useState<PreviewState>({ status: 'loading' })

	useEffect(() => {
		if (!open) {
			return
		}
		const controller = new AbortController()
		setState({ status: 'loading' })
		void requestText(file.url, {
			limitBytes: TEXT_PREVIEW_LIMIT_BYTES,
			signal: controller.signal,
		})
			.then((result) => {
				if (controller.signal.aborted) {
					return
				}
				setState({
					status: 'ready',
					text: result.text,
					truncated: result.truncated,
				})
			})
			.catch((cause: unknown) => {
				if (controller.signal.aborted) {
					return
				}
				console.error('chat: 读取文本预览失败', cause)
				setState({ status: 'error', message: errorMessage(cause) })
			})
		return () => controller.abort()
	}, [file.url, open, attempt])

	const handleOpenChange = (next: boolean) => {
		if (!next) {
			setState({ status: 'loading' })
		}
		onOpenChange(next)
	}

	return (
		<Dialog open={open} onOpenChange={handleOpenChange}>
			<DialogContent className="flex h-[min(80dvh,44rem)] flex-col gap-0 overflow-hidden p-4 pt-12 sm:max-w-3xl">
				<DialogTitle className="sr-only">{file.name}</DialogTitle>
				<div className="min-h-0 flex-1 overflow-hidden">
					{state.status === 'loading' && (
						<div
							className="flex h-full items-center justify-center gap-2 text-xs text-muted-foreground"
							role="status"
							aria-live="polite"
						>
							<Loader2
								aria-hidden="true"
								className="animate-spin motion-reduce:animate-none"
							/>
							读取中…
						</div>
					)}

					{state.status === 'error' && (
						<div className="flex h-full flex-col items-start justify-center gap-3">
							<p role="alert" className="text-sm text-destructive">
								{state.message}
							</p>
							<Button
								type="button"
								variant="outline"
								size="sm"
								onClick={() => setAttempt((value) => value + 1)}
							>
								<RotateCw aria-hidden="true" />
								重试
							</Button>
						</div>
					)}

					{state.status === 'ready' && (
						<div className="flex h-full flex-col gap-2">
							{state.truncated && (
								<p className="shrink-0 text-xs text-muted-foreground">
									仅显示前 1 MiB
								</p>
							)}
							<Scroller
								className="min-h-0 flex-1 rounded-lg border border-border bg-background"
								viewportClassName="p-3"
								viewportProps={{ 'aria-label': '文件内容' }}
							>
								<pre className="font-mono text-xs leading-relaxed break-words whitespace-pre-wrap select-text">
									{state.text}
								</pre>
							</Scroller>
						</div>
					)}
				</div>
			</DialogContent>
		</Dialog>
	)
}
