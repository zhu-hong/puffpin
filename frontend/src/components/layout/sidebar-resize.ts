export type SidebarResizeWindow = {
	addEventListener(type: string, listener: EventListener): void
	removeEventListener(type: string, listener: EventListener): void
}

export type SidebarResizeOptions = {
	window: SidebarResizeWindow
	startX: number
	startWidth: number
	min: number
	max: number
	onWidth: (width: number) => void
	onEnd: (width: number) => void
}

// startSidebarResize 在 window 上挂拖拽监听，返回移除监听的清理函数。
// 拖拽期间只回调 onWidth，不经过 React 状态；pointerup/pointercancel 才
// 回调一次 onEnd 并摘掉三个监听。
export function startSidebarResize(options: SidebarResizeOptions): () => void {
	const { window, startX, startWidth, min, max, onWidth, onEnd } = options
	let width = startWidth
	let stopped = false

	const onMove: EventListener = (event) => {
		const moveEvent = event as PointerEvent
		width = Math.min(
			max,
			Math.max(min, startWidth + moveEvent.clientX - startX),
		)
		onWidth(width)
	}
	const cleanup = () => {
		window.removeEventListener('pointermove', onMove)
		window.removeEventListener('pointerup', finish)
		window.removeEventListener('pointercancel', finish)
	}
	const finish: EventListener = () => {
		if (stopped) {
			return
		}
		stopped = true
		cleanup()
		onEnd(width)
	}

	window.addEventListener('pointermove', onMove)
	window.addEventListener('pointerup', finish)
	window.addEventListener('pointercancel', finish)

	return () => {
		if (stopped) {
			return
		}
		stopped = true
		cleanup()
	}
}
