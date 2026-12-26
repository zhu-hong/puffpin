import { ImageOff, Loader2 } from 'lucide-react'
import { useEffect, useMemo } from 'react'
import { PhotoSlider } from 'react-photo-view'
import { isWailsMac } from '@/lib/platform'
import { FileDownloadAction, FileDownloadStatus } from './file-download'
import type { ImagePreviewItem } from './file-preview'

type ChatImagePreviewProps = {
	items: ImagePreviewItem[]
	activeId: string | null
	onActiveIdChange: (id: string | null) => void
}

const loadingElement = (
	<div className="flex items-center justify-center text-overlay-foreground/70">
		<Loader2
			aria-hidden="true"
			className="size-6 animate-spin motion-reduce:animate-none"
		/>
		<span className="sr-only">图片加载中</span>
	</div>
)

const brokenElement = (
	<div className="flex flex-col items-center gap-2 px-6 py-8 text-center text-sm text-overlay-foreground/80">
		<ImageOff aria-hidden="true" className="size-6" />
		图片无法加载
	</div>
)

// ChatImagePreview 用受控 PhotoSlider 浏览当前时间线里的图片，按消息 id 定位。
export function ChatImagePreview({
	items,
	activeId,
	onActiveIdChange,
}: ChatImagePreviewProps) {
	const activeIndex =
		activeId === null ? -1 : items.findIndex((item) => item.id === activeId)
	const visible = activeIndex >= 0
	const loop = items.length > 3

	const images = useMemo(
		() =>
			items.map((item) => ({
				key: item.id,
				src: item.file.url,
			})),
		[items],
	)

	useEffect(() => {
		if (activeId !== null && activeIndex === -1) {
			onActiveIdChange(null)
		}
	}, [activeId, activeIndex, onActiveIdChange])

	useEffect(() => {
		if (!visible) {
			return
		}
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') {
				return
			}
			if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
				return
			}
			event.preventDefault()
			// 必须走库自己的切换路径，外部只改 index 不会同步它内部的位移状态。
			window.dispatchEvent(
				new KeyboardEvent('keydown', {
					key: event.key === 'ArrowUp' ? 'ArrowLeft' : 'ArrowRight',
					bubbles: true,
					cancelable: true,
				}),
			)
		}
		window.addEventListener('keydown', onKeyDown)
		return () => window.removeEventListener('keydown', onKeyDown)
	}, [visible])

	return (
		<PhotoSlider
			images={images}
			visible={visible}
			index={visible ? activeIndex : 0}
			loop={loop}
			className={isWailsMac ? 'chat-image-preview-mac' : undefined}
			onIndexChange={(index) => {
				const next = items[index]
				if (next) {
					onActiveIdChange(next.id)
				}
			}}
			onClose={() => onActiveIdChange(null)}
			loadingElement={loadingElement}
			brokenElement={brokenElement}
			toolbarRender={({ index }) => {
				const item = items[index]
				if (!item) {
					return null
				}
				return (
					<>
						<span
							className="max-w-20 truncate px-2 text-xs font-medium text-overlay-foreground sm:max-w-40"
							title={item.file.name}
						>
							{item.file.name}
						</span>
						<FileDownloadStatus
							file={item.file}
							own
							className="w-20 shrink-0 pt-0 sm:w-28"
						/>
						<FileDownloadAction
							file={item.file}
							own
							className="shrink-0 text-overlay-foreground"
						/>
					</>
				)
			}}
		/>
	)
}
