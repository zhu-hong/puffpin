import { cn } from 'cn'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { Skeleton } from '@/components/ui/skeleton'
import { formatBytes } from '@/lib/bytes'
import type { ChatFile } from '@/lib/chat'
import { FileDocumentBubble } from './file-document-bubble'
import { FileDownloadAction, FileDownloadStatus } from './file-download'
import { fileExtensionTag } from './file-kind'
import { useMessageEnterClass } from './use-message-enter'

type OwnedFileBubbleProps = {
	file: ChatFile
	own: boolean
	tail: boolean
	dragHandle?: ReactNode
}

type ImageFileBubbleProps = OwnedFileBubbleProps & {
	onPreviewImage?: () => void
}

type MediaState = 'loading' | 'ready' | 'failed'

type MediaLayoutProps = {
	own: boolean
	enterClass: string | undefined
	dragHandle?: ReactNode
	frame: ReactNode
	children: ReactNode
}

// 媒体气泡没有纸/墨底色；宽度跟着内容收窄，拖柄紧贴画面左侧，说明留在画面下方。
function MediaLayout({
	own,
	enterClass,
	dragHandle,
	frame,
	children,
}: MediaLayoutProps) {
	return (
		<div
			className={cn(
				enterClass,
				'group/media group/resend flex w-fit min-w-0 max-w-[82%] flex-col gap-1.5',
				own ? 'items-end self-end' : 'items-start self-start',
			)}
		>
			<div
				className={cn(
					'flex w-full min-w-0 items-end gap-1.5',
					own ? 'justify-end' : 'justify-start',
				)}
			>
				{own && dragHandle}
				{frame}
			</div>
			{children}
		</div>
	)
}

function MediaCaption({ file, own }: { file: ChatFile; own: boolean }) {
	const tag = fileExtensionTag(file.name)

	return (
		<div
			className={cn(
				'flex w-full min-w-0 items-center gap-2 text-xs text-muted-foreground',
				own ? 'justify-end' : 'justify-start',
			)}
		>
			<span className="min-w-0 truncate" title={file.name}>
				{file.name}
			</span>
			<span className="shrink-0 font-mono tabular-nums">
				{tag} · {formatBytes(file.size)}
			</span>
			<FileDownloadAction file={file} className="shrink-0" />
		</div>
	)
}

// ImageFileBubble 用缩略图本身当内容；转成文档卡片的失败分支不显示破图。
export function ImageFileBubble({
	file,
	own,
	tail,
	onPreviewImage,
	dragHandle,
}: ImageFileBubbleProps) {
	const [state, setState] = useState<MediaState>('loading')
	const enterClass = useMessageEnterClass()
	const imgRef = useRef<HTMLImageElement>(null)

	// WKWebView 里图片事件可能在 React 订阅前就发生；和视频一样直接挂原生监听，
	// 并在挂载后补查 complete/naturalWidth，避免加载态一直盖着。
	useEffect(() => {
		if (state === 'failed') {
			return
		}
		const img = imgRef.current
		if (!img) {
			return
		}
		const onReady = () => setState('ready')
		const onError = () => setState('failed')
		img.addEventListener('load', onReady)
		img.addEventListener('error', onError)
		if (img.complete) {
			if (img.naturalWidth > 0) {
				onReady()
			} else {
				onError()
			}
		}
		return () => {
			img.removeEventListener('load', onReady)
			img.removeEventListener('error', onError)
		}
	}, [state])

	if (state === 'failed') {
		return (
			<FileDocumentBubble
				file={file}
				own={own}
				tail={tail}
				note="无法加载"
				dragHandle={dragHandle}
			/>
		)
	}

	const frameClass = cn(
		'chat-bubble-tail relative block overflow-hidden rounded-3xl border border-border bg-muted',
		tail && (own ? 'rounded-br-sm' : 'rounded-bl-sm'),
	)

	const media = (
		<>
			{state === 'loading' && (
				<span aria-hidden="true" className="absolute inset-0">
					<Skeleton className="size-full rounded-none" />
				</span>
			)}
			<img
				ref={imgRef}
				src={file.url}
				alt={file.name}
				loading="lazy"
				decoding="async"
				className={cn(
					'block max-h-72 max-w-full object-contain',
					state === 'loading' && 'opacity-0',
				)}
			/>
		</>
	)

	const loadingSize = state === 'loading' && 'min-h-40 min-w-56'

	const frame = onPreviewImage ? (
		<button
			type="button"
			aria-label={`预览图片：${file.name}`}
			aria-busy={state === 'loading'}
			onClick={onPreviewImage}
			className={cn(
				frameClass,
				loadingSize,
				'cursor-zoom-in text-left focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none',
			)}
		>
			{media}
		</button>
	) : (
		<div className={cn(frameClass, loadingSize)}>{media}</div>
	)

	return (
		<MediaLayout
			own={own}
			enterClass={enterClass}
			dragHandle={dragHandle}
			frame={frame}
		>
			<MediaCaption file={file} own={own} />
			<FileDownloadStatus
				file={file}
				className={cn('w-full', own && 'text-right')}
			/>
		</MediaLayout>
	)
}

// VideoFileBubble 直接渲染原生 video；元数据到了之后再决定原始比例。
export function VideoFileBubble({
	file,
	own,
	tail,
	dragHandle,
}: OwnedFileBubbleProps) {
	const [state, setState] = useState<MediaState>('loading')
	const enterClass = useMessageEnterClass()
	const videoRef = useRef<HTMLVideoElement>(null)

	// WKWebView 里媒体事件可能在 React 订阅前就发生；直接用原生监听并补查状态。
	useEffect(() => {
		if (state === 'failed') {
			return
		}
		const video = videoRef.current
		if (!video) {
			return
		}
		const onReady = () => setState('ready')
		const onError = () => setState('failed')
		video.addEventListener('loadedmetadata', onReady)
		video.addEventListener('error', onError)
		if (video.error) {
			onError()
		} else if (video.readyState >= 1) {
			onReady()
		}
		return () => {
			video.removeEventListener('loadedmetadata', onReady)
			video.removeEventListener('error', onError)
		}
	}, [state])

	if (state === 'failed') {
		return (
			<FileDocumentBubble
				file={file}
				own={own}
				tail={tail}
				note="无法播放"
				dragHandle={dragHandle}
			/>
		)
	}

	const frame = (
		<div
			className={cn(
				'chat-bubble-tail relative overflow-hidden rounded-3xl border border-border bg-muted',
				tail && (own ? 'rounded-br-sm' : 'rounded-bl-sm'),
			)}
		>
			{state === 'loading' && (
				<Skeleton className="absolute inset-0 rounded-none" />
			)}
			<video
				ref={videoRef}
				controls
				playsInline
				preload="metadata"
				src={file.url}
				aria-label={`播放视频：${file.name}`}
				className={cn(
					'block max-h-72 max-w-full object-contain',
					state === 'loading' && 'opacity-0',
				)}
			/>
		</div>
	)

	return (
		<MediaLayout
			own={own}
			enterClass={enterClass}
			dragHandle={dragHandle}
			frame={frame}
		>
			<MediaCaption file={file} own={own} />
			<FileDownloadStatus
				file={file}
				className={cn('w-full', own && 'text-right')}
			/>
		</MediaLayout>
	)
}

// AudioFileBubble 保留文件卡片，在卡片里放原生 audio 播放器。
export function AudioFileBubble({
	file,
	own,
	tail,
	dragHandle,
}: OwnedFileBubbleProps) {
	const [failed, setFailed] = useState(false)
	const audioRef = useRef<HTMLAudioElement>(null)

	// 同视频：某些 WebView 里 onError 来不及更新 React 状态，挂原生监听兜底。
	useEffect(() => {
		if (failed) {
			return
		}
		const audio = audioRef.current
		if (!audio) {
			return
		}
		const onError = () => setFailed(true)
		audio.addEventListener('error', onError)
		if (audio.error) {
			onError()
		}
		return () => audio.removeEventListener('error', onError)
	}, [failed])

	return (
		<FileDocumentBubble
			file={file}
			own={own}
			tail={tail}
			note={failed ? '无法播放' : undefined}
			dragHandle={dragHandle}
		>
			{!failed && (
				<div className="mt-2 w-72 max-w-full rounded-lg bg-background/80 p-1">
					<audio
						ref={audioRef}
						controls
						preload="metadata"
						src={file.url}
						aria-label={`播放音频：${file.name}`}
						className="block w-full max-w-full"
					/>
				</div>
			)}
		</FileDocumentBubble>
	)
}
