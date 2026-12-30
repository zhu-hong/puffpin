import { expect, it } from 'vitest'
import { liveTarget } from './live-target'

function ranges(...parts: [number, number][]): TimeRanges {
	return {
		length: parts.length,
		start: (i) => parts[i][0],
		end: (i) => parts[i][1],
	}
}

it('优先使用引擎推荐的同步位置', () => {
	expect(liveTarget(ranges([100, 140]), 132)).toBe(132)
})
it('旧位置已过期时只跳到最新连续区间', () => {
	expect(liveTarget(ranges([10, 50], [60, 85]), 40)).toBe(84)
})
it('没有推荐位置时不越过短分片边界', () => {
	expect(liveTarget(ranges([5, 5.5]), NaN)).toBe(5)
})
it('未加载或没有有限可定位区间时不能同步', () => {
	expect(liveTarget(ranges(), 35)).toBeNull()
	expect(liveTarget(ranges([10, Infinity]), 35)).toBeNull()
})
