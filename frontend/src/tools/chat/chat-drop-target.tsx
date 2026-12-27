import { Send, Upload } from 'lucide-react'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { uploadChatFile } from '@/lib/chat-upload'
import { isWails } from '@/lib/platform'
import { ChatUploadConfirmDialog } from './chat-upload-confirm-dialog'
import {
	type ChatDragKind,
	chatDragKind,
	filesFromTransfer,
	readDraggedMessageId,
} from './message-drag'

function hasOverlay() {
	return document.querySelector(
		'[role="dialog"], [role="alertdialog"], .PhotoView-Portal',
	)
}
type ChatDropTargetProps = {
	enabled: boolean
	onResendMessage: (messageId: string) => void
	children: ReactNode
}

export function ChatDropTarget({
	enabled,
	onResendMessage,
	children,
}: ChatDropTargetProps) {
	const [dragKind, setDragKind] = useState<ChatDragKind | null>(null)
	const [pendingFiles, setPendingFiles] = useState<File[]>([])
	const hasPending = pendingFiles.length > 0
	const enabledRef = useRef(enabled)
	const hasPendingRef = useRef(hasPending)
	const onResendRef = useRef(onResendMessage)

	useEffect(() => {
		enabledRef.current = enabled
	}, [enabled])

	useEffect(() => {
		hasPendingRef.current = hasPending
	}, [hasPending])

	useEffect(() => {
		onResendRef.current = onResendMessage
	}, [onResendMessage])

	useEffect(() => {
		if (enabled) {
			return
		}
		setPendingFiles([])
		setDragKind((kind) => (kind === 'files' ? null : kind))
	}, [enabled])

	useEffect(() => {
		let depth = 0

		const onDragEnter = (event: DragEvent) => {
			const kind = chatDragKind(event.dataTransfer?.types)
			if (!kind) {
				return
			}
			event.preventDefault()
			if (
				hasPendingRef.current ||
				(kind === 'files' && !enabledRef.current) ||
				hasOverlay()
			) {
				return
			}
			depth += 1
			setDragKind(kind)
		}

		const onDragOver = (event: DragEvent) => {
			const kind = chatDragKind(event.dataTransfer?.types)
			if (!kind) {
				return
			}
			event.preventDefault()
			if (!event.dataTransfer) {
				return
			}
			if (
				hasPendingRef.current ||
				(kind === 'files' && !enabledRef.current) ||
				hasOverlay()
			) {
				event.dataTransfer.dropEffect = 'none'
				return
			}
			event.dataTransfer.dropEffect = 'copy'
		}

		const onDragLeave = () => {
			if (depth === 0) {
				return
			}
			depth -= 1
			if (depth === 0) {
				setDragKind(null)
			}
		}

		const onDragEnd = () => {
			depth = 0
			setDragKind(null)
		}

		const onVisibilityChange = () => {
			if (document.hidden) {
				onDragEnd()
			}
		}

		const onDrop = (event: DragEvent) => {
			const kind = chatDragKind(event.dataTransfer?.types)
			if (!kind) {
				return
			}
			event.preventDefault()
			depth = 0
			setDragKind(null)
			if (hasPendingRef.current || hasOverlay()) {
				return
			}
			if (kind === 'files') {
				if (!enabledRef.current) {
					return
				}
				const files = filesFromTransfer(event.dataTransfer)
				if (files.length > 0) {
					setPendingFiles(files)
				}
				return
			}
			const messageId = readDraggedMessageId(event.dataTransfer)
			if (messageId) {
				onResendRef.current(messageId)
			}
		}

		window.addEventListener('dragenter', onDragEnter)
		window.addEventListener('dragover', onDragOver)
		window.addEventListener('dragleave', onDragLeave)
		window.addEventListener('dragend', onDragEnd)
		window.addEventListener('drop', onDrop)
		window.addEventListener('blur', onDragEnd)
		document.addEventListener('visibilitychange', onVisibilityChange)
		return () => {
			window.removeEventListener('dragenter', onDragEnter)
			window.removeEventListener('dragover', onDragOver)
			window.removeEventListener('dragleave', onDragLeave)
			window.removeEventListener('dragend', onDragEnd)
			window.removeEventListener('drop', onDrop)
			window.removeEventListener('blur', onDragEnd)
			document.removeEventListener('visibilitychange', onVisibilityChange)
			setDragKind(null)
		}
	}, [])

	useEffect(() => {
		if (!enabled || hasPending) {
			return
		}
		const onPaste = (event: ClipboardEvent) => {
			if (event.defaultPrevented || hasOverlay()) return
			const files = filesFromTransfer(event.clipboardData)
			if (files.length === 0) {
				return
			}
			event.preventDefault()
			setPendingFiles(files)
		}
		window.addEventListener('paste', onPaste)
		return () => window.removeEventListener('paste', onPaste)
	}, [enabled, hasPending])

	const confirmUpload = () => {
		if (!enabled) {
			setPendingFiles([])
			return
		}
		for (const file of pendingFiles) {
			uploadChatFile(file)
		}
		setPendingFiles([])
	}

	return (
		<>
			{children}
			{dragKind && (
				<div
					data-slot="chat-drop-overlay"
					aria-hidden="true"
					style={isWails ? { top: 'var(--bar-height)' } : undefined}
					className="pointer-events-none fixed inset-0 z-50 grid place-items-center bg-background/80 p-3 animate-in fade-in-0 duration-150 motion-reduce:animate-none"
				>
					<div className="absolute inset-3 rounded-4xl border-2 border-dashed border-primary/30" />
					<div className="relative">
						<div className="absolute -inset-8 rounded-full bg-primary/15 blur-2xl" />
						<div className="relative flex items-center gap-5 rounded-4xl border border-border bg-popover/95 px-8 py-5 text-popover-foreground shadow-xl ring-1 ring-primary/15 animate-in fade-in-0 zoom-in-95 duration-150 motion-reduce:animate-none">
							<span className="flex size-14 shrink-0 items-center justify-center rounded-2xl bg-primary text-primary-foreground shadow-sm">
								{dragKind === 'files' ? (
									<Upload aria-hidden="true" className="size-6" />
								) : (
									<Send aria-hidden="true" className="size-6" />
								)}
							</span>
							<span className="text-xl font-semibold tracking-tight">
								{dragKind === 'files' ? '松开选择文件' : '松开重新发送'}
							</span>
						</div>
					</div>
				</div>
			)}
			<ChatUploadConfirmDialog
				files={pendingFiles}
				onCancel={() => setPendingFiles([])}
				onConfirm={confirmUpload}
			/>
		</>
	)
}
