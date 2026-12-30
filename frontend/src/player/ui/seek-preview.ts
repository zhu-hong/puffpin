export interface SeekOrigin {
	x: number
	y: number
	width: number
	height: number
	time: number
	duration: number
}

/** 预览和松手使用同一组起点和边界；靠近顶边时向下取消，避免无处可滑。 */
export function seekPreview(origin: SeekOrigin, x: number, y: number) {
	const { time, duration, width, height } = origin
	const span =
		duration <= 300 ? 30 : duration <= 1800 ? 60 : duration <= 5400 ? 120 : 180
	const target = Math.max(
		0,
		Math.min(duration, time + ((x - origin.x) / width) * span),
	)
	const threshold = Math.min(80, height * 0.2)
	const down = origin.y < threshold + 16
	const cancel = (down ? y - origin.y : origin.y - y) >= threshold
	return { target, cancel, down }
}
