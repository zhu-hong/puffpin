import { describe, expect, it } from 'vitest'
import { startSidebarResize } from './sidebar-resize'

type Listener = (event: Event) => void

class FakeWindow {
	listeners = new Map<string, Set<Listener>>()

	addEventListener(type: string, listener: Listener): void {
		let set = this.listeners.get(type)
		if (!set) {
			set = new Set()
			this.listeners.set(type, set)
		}
		set.add(listener)
	}

	removeEventListener(type: string, listener: Listener): void {
		this.listeners.get(type)?.delete(listener)
	}

	dispatch(type: string, clientX: number): void {
		for (const listener of [...(this.listeners.get(type) ?? [])]) {
			listener({ clientX } as PointerEvent)
		}
	}

	count(type: string): number {
		return this.listeners.get(type)?.size ?? 0
	}
}

function start(
	window: FakeWindow,
	overrides: Partial<{
		startX: number
		startWidth: number
		onWidth: (width: number) => void
		onEnd: (width: number) => void
	}> = {},
): () => void {
	return startSidebarResize({
		window,
		startX: overrides.startX ?? 100,
		startWidth: overrides.startWidth ?? 256,
		min: 220,
		max: 380,
		onWidth: overrides.onWidth ?? (() => undefined),
		onEnd: overrides.onEnd ?? (() => undefined),
	})
}

describe('startSidebarResize', () => {
	it('pointermove 回调宽度并夹在上下限，pointerup 只提交一次', () => {
		const window = new FakeWindow()
		const widths: number[] = []
		const ends: number[] = []
		start(window, {
			onWidth: (width) => widths.push(width),
			onEnd: (width) => ends.push(width),
		})

		window.dispatch('pointermove', 150)
		window.dispatch('pointermove', 1000)
		window.dispatch('pointermove', 0)
		window.dispatch('pointerup', 0)
		window.dispatch('pointerup', 0)

		expect(widths).toEqual([306, 380, 220])
		expect(ends).toEqual([220])
		expect(window.count('pointermove')).toBe(0)
		expect(window.count('pointerup')).toBe(0)
		expect(window.count('pointercancel')).toBe(0)
	})

	it('拖拽两次后旧的监听器不会在第二次 pointerup 时重放', () => {
		const window = new FakeWindow()
		const firstEnds: number[] = []
		const secondEnds: number[] = []
		start(window, { onEnd: (width) => firstEnds.push(width) })
		window.dispatch('pointerup', 100)

		start(window, { onEnd: (width) => secondEnds.push(width) })
		window.dispatch('pointerup', 100)

		expect(firstEnds).toEqual([256])
		expect(secondEnds).toEqual([256])
		expect(window.count('pointerup')).toBe(0)
		expect(window.count('pointermove')).toBe(0)
	})

	it('pointercancel 也会结束并清理监听', () => {
		const window = new FakeWindow()
		const ends: number[] = []
		start(window, { onEnd: (width) => ends.push(width) })
		window.dispatch('pointermove', 130)
		window.dispatch('pointercancel', 130)

		expect(ends).toEqual([286])
		expect(window.count('pointermove')).toBe(0)
	})

	it('返回的清理函数只移除监听，不回调 onEnd', () => {
		const window = new FakeWindow()
		const widths: number[] = []
		const ends: number[] = []
		const stop = start(window, {
			onWidth: (width) => widths.push(width),
			onEnd: (width) => ends.push(width),
		})
		stop()
		window.dispatch('pointermove', 150)
		window.dispatch('pointerup', 150)

		expect(widths).toEqual([])
		expect(ends).toEqual([])
		expect(window.count('pointermove')).toBe(0)
		expect(window.count('pointerup')).toBe(0)
	})
})
