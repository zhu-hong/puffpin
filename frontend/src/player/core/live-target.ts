/** 只在最新的连续区间内同步。原生播放没有推荐位置时避开分片末尾。 */
export function liveTarget(ranges: TimeRanges, edge: number) {
	const last = ranges.length - 1
	if (last < 0) return null
	const start = ranges.start(last)
	const end = ranges.end(last)
	if (!Number.isFinite(end) || end <= start) return null
	if (Number.isFinite(edge) && edge >= start && edge < end) return edge
	return Math.max(start, end - 1)
}
