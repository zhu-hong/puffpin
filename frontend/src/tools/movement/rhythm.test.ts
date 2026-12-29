import { describe, expect, it } from 'vitest'
import { duration, formatDuration, frameAt, readSettings } from './rhythm'

it.each([
	[59, '59 秒'],
	[60, '1 分钟'],
	[61, '1 分 1 秒'],
	[268, '4 分 28 秒'],
	[433, '7 分 13 秒'],
] as const)('总时长 %i 秒按分秒显示', (seconds, expected) => {
	expect(formatDuration(seconds)).toBe(expected)
})

const rhythm = {
	rise: 2,
	hold: 1,
	fall: 3,
	recover: 0,
	reps: 2,
	sets: 2,
	rest: 4,
	prepare: true,
	sound: false,
	volume: 40,
}

describe('跟练时间轴', () => {
	it('踮脚落下后单独计时，最后一次也先完成休息再进入组间休息或结束', () => {
		const s = { ...rhythm, prepare: false, fall: 1, recover: 1, rest: 15 }
		expect(frameAt(s, 3999)).toMatchObject({ phase: 'fall', rep: 1 })
		expect(frameAt(s, 4000)).toMatchObject({
			phase: 'recover',
			rep: 1,
			left: 1,
			ms: 0,
		})
		expect(frameAt(s, 5000)).toMatchObject({ phase: 'rise', rep: 2 })
		expect(frameAt(s, 9999)).toMatchObject({ phase: 'recover', rep: 2 })
		expect(frameAt(s, 10000)).toMatchObject({ phase: 'rest', left: 15 })
		expect(frameAt(s, 25000)).toMatchObject({ phase: 'rise', set: 2, rep: 1 })
		expect(frameAt(s, 34999)).toMatchObject({
			phase: 'recover',
			set: 2,
			rep: 2,
		})
		expect(frameAt(s, 35000).phase).toBe('done')
		expect(duration(s)).toBe(35)
	})
	it('旧版自定义踮脚节奏不会额外加入休息', () => {
		const s = readSettings('tiptoe', {
			rise: 2,
			hold: 1,
			fall: 3,
			reps: 12,
			prepare: false,
		})
		expect(frameAt(s, 6000)).toMatchObject({ phase: 'rise', rep: 2 })
	})
	it('准备只播一次，跨过丢失的帧仍按实际时间进入下一轮', () => {
		expect(frameAt(rhythm, 2999)).toMatchObject({ phase: 'prepare', left: 1 })
		expect(frameAt(rhythm, 3000)).toMatchObject({
			phase: 'rise',
			left: 2,
			rep: 1,
		})
		expect(frameAt(rhythm, 5000)).toMatchObject({ phase: 'hold', left: 1 })
		expect(frameAt(rhythm, 6000)).toMatchObject({ phase: 'fall', left: 3 })
		expect(frameAt(rhythm, 10750)).toMatchObject({
			phase: 'rise',
			left: 1,
			rep: 2,
			ms: 1750,
		})
	})
	it('休息属于上一组，末组不多算休息', () => {
		expect(frameAt(rhythm, 15000)).toMatchObject({
			phase: 'rest',
			set: 1,
			rep: 2,
			left: 4,
		})
		expect(frameAt(rhythm, 19000)).toMatchObject({
			phase: 'rise',
			set: 2,
			rep: 1,
		})
		expect(duration(rhythm)).toBe(31)
		expect(frameAt(rhythm, 30999)).toMatchObject({
			phase: 'fall',
			left: 1,
			set: 2,
			rep: 2,
		})
		expect(frameAt(rhythm, 31500)).toMatchObject({
			phase: 'done',
			set: 2,
			rep: 2,
			left: 0,
		})
	})
	it('可关闭准备、停留和组间休息', () => {
		const short = { ...rhythm, prepare: false, hold: 0, rest: 0, reps: 1 }
		expect(frameAt(short, 0).phase).toBe('rise')
		expect(frameAt(short, 2000).phase).toBe('fall')
		expect(frameAt(short, 5000)).toMatchObject({ phase: 'rise', set: 2 })
		expect(frameAt(short, 10000).phase).toBe('done')
	})
	it('无效偏好不能导致零长循环或异常音量，保留合法设置', () => {
		const settings = readSettings('tiptoe', {
			rise: 0,
			reps: 100000,
			sets: 1.1,
			volume: 500,
			sound: 'true',
			rest: 0,
			hold: 0,
			fall: 7,
		})
		expect(settings.rise).toBeGreaterThan(0)
		expect(settings.reps).toBe(readSettings('tiptoe', null).reps)
		expect(Number.isInteger(settings.sets)).toBe(true)
		expect(settings.volume).toBeLessThanOrEqual(100)
		expect(settings).toMatchObject({ sound: false, rest: 0, hold: 0, fall: 7 })
	})
})
