import { expect, it } from 'vitest'
import { seekPreview } from './seek-preview'

const origin = {
	x: 300,
	y: 160,
	width: 600,
	height: 320,
	time: 90,
	duration: 2700,
}

it('横滑后上移松手取消，移回后仍以原进度反向微调', () => {
	expect(seekPreview(origin, 500, 150)).toMatchObject({
		target: 130,
		cancel: false,
	})
	expect(seekPreview(origin, 500, 96).cancel).toBe(true)
	expect(seekPreview(origin, 250, 155)).toMatchObject({
		target: 80,
		cancel: false,
	})
})

it('顶边起滑时可以下移取消', () => {
	expect(seekPreview({ ...origin, y: 10 }, 100, 90)).toMatchObject({
		down: true,
		cancel: true,
	})
})

it.each([
	[300, 15],
	[301, 30],
	[1800, 30],
	[1801, 60],
	[5400, 60],
	[5401, 90],
])('时长 %i 秒时半屏对应 %i 秒', (duration, step) => {
	expect(seekPreview({ ...origin, duration }, 600, 160).target).toBe(90 + step)
})

it('不会越过开头或结尾', () => {
	expect(seekPreview({ ...origin, time: 2 }, 0, 160).target).toBe(0)
	expect(seekPreview({ ...origin, time: 2698 }, 600, 160).target).toBe(2700)
})
