import { describe, expect, it } from 'vitest'
import { appendCapped, countChars } from './chat-buffer'

describe('countChars', () => {
	it('按码点计数，超过判断阈值时可以提前停止', () => {
		expect(countChars('你好')).toBe(2)
		expect(countChars('😀')).toBe(1)
		expect(countChars('甲😀乙', 2)).toBe(2)
	})
})

describe('appendCapped', () => {
	it('不改原数组，超过容量时只保留末尾', () => {
		const input = [1, 2, 3]
		expect(appendCapped([], 1, 3)).toEqual([1])
		expect(appendCapped(input, 4, 5)).toEqual([1, 2, 3, 4])
		expect(appendCapped(input, 4, 2)).toEqual([3, 4])
		expect(appendCapped(input, 4, 1)).toEqual([4])
		expect(input).toEqual([1, 2, 3])
	})
	it('缓冲只保留最后 limit 条', () => {
		expect(appendCapped([1, 2, 3], 4, 3)).toEqual([2, 3, 4])
	})
})
