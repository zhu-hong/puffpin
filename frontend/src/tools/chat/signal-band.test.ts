import { describe, expect, it } from 'vitest'
import { signalBarCount, signalLevel, signalPhase } from './signal-band'

describe('signalBarCount', () => {
	it('没有尺寸用最小条数，间距非法用默认间距', () => {
		expect(signalBarCount(0)).toBe(24)
		expect(signalBarCount(-1)).toBe(24)
		expect(signalBarCount(656, 'band', 0)).toBe(82)
	})
	it('条数随容器宽度增加并封顶', () => {
		expect(signalBarCount(343)).toBe(43)
		expect(signalBarCount(656)).toBe(82)
		expect(signalBarCount(5000)).toBe(96)
	})
	it('紧凑密度下间距随 --spacing 缩小', () => {
		expect(signalBarCount(656, 'band', 3.2)).toBe(96)
		expect(signalBarCount(166, 'field', 3.2)).toBe(32)
	})
	it('空态待机波有自己的密度和上限', () => {
		expect(signalBarCount(208, 'field')).toBe(32)
		expect(signalBarCount(5000, 'field')).toBe(64)
	})
})

describe('signalPhase', () => {
	it('断开时始终 off', () => expect(signalPhase('closed', 8)).toBe('off'))
	it('连接中与重连中是 flowing', () => {
		expect(signalPhase('connecting', 0)).toBe('flowing')
		expect(signalPhase('reconnecting', 10)).toBe('flowing')
	})
	it('已连接按草稿区分 idle / active', () => {
		expect(signalPhase('open', 0)).toBe('idle')
		expect(signalPhase('open', 1)).toBe('active')
	})
})

describe('signalLevel', () => {
	it('零草稿为 0，随字数单调上升，且封顶 1', () => {
		expect(signalLevel(0)).toBe(0)
		const levels = [1, 20, 200, 2000].map(signalLevel)
		expect(levels).toEqual([...levels].sort((a, b) => a - b))
		expect(levels.at(-1)).toBeLessThanOrEqual(1)
		expect(signalLevel(9999)).toBe(1)
	})
})
