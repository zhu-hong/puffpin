import { useEffect, useRef } from 'react'

// 光带相位 0~1：0 和 1 在起点，0.5 在对角最远处；14 秒往返一轮。
const IDLE_SWEEP_MS = 14000
// 聚焦时慢慢铺满并加粗到 2px，失焦时慢慢恢复；单程各 0.5 秒。
const FADE_MS = 500
const FADE_EASING = 'cubic-bezier(0.4, 0, 0.2, 1)'

type ChatShineBorderProps = {
	focused: boolean
}

// 光带层是容器的 300%；平移 -2/3 个自身宽度，等价于原来的
// background-position 从 0% 走到 100%。
function sweepTransform(phase: number): string {
	const cycle = ((phase % 1) + 1) % 1
	const path = cycle <= 0.5 ? cycle * 2 : (1 - cycle) * 2
	const offset = (-200 / 3) * path
	return `translate3d(${offset}%, ${offset}%, 0)`
}

function prefersReducedMotion(): boolean {
	return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

// 聊天输入框的流光边框。未聚焦时慢速光带往返；聚焦后用 0.5 秒把满边框
// 淡入，再停住光带；失焦先把满边框慢慢淡出，随后才恢复慢速扫光。
export function ChatShineBorder({ focused }: ChatShineBorderProps) {
	const sweepRef = useRef<HTMLSpanElement>(null)
	const fillRef = useRef<HTMLSpanElement>(null)
	const idleRef = useRef<Animation | null>(null)
	const fadeRef = useRef<Animation | null>(null)

	useEffect(() => {
		const element = sweepRef.current
		if (!element) {
			return
		}
		const idle = element.animate(
			[0, 0.5, 1].map((phase) => ({
				offset: phase,
				transform: sweepTransform(phase),
			})),
			{
				duration: IDLE_SWEEP_MS,
				iterations: Number.POSITIVE_INFINITY,
				easing: 'linear',
			},
		)
		idleRef.current = idle
		if (prefersReducedMotion()) {
			idle.pause()
		}
		return () => {
			idle.cancel()
			idleRef.current = null
			fadeRef.current?.cancel()
			fadeRef.current = null
		}
	}, [])

	useEffect(() => {
		const fill = fillRef.current
		const idle = idleRef.current
		if (!fill || !idle) {
			return
		}

		const target = focused ? 1 : 0
		// 先读当前透明度（可能正处在上一段淡入/淡出里），再取消旧动画。
		const current = Number(getComputedStyle(fill).opacity) || 0
		fadeRef.current?.cancel()
		fadeRef.current = null

		if (prefersReducedMotion()) {
			idle.pause()
			fill.style.opacity = String(target)
			return
		}

		// 已经到位就不再补一段多余动画。
		if (current >= 0.999 && target === 1) {
			fill.style.opacity = '1'
			idle.pause()
			return
		}
		if (current <= 0.001 && target === 0) {
			fill.style.opacity = '0'
			idle.play()
			return
		}
		// 失焦：先停住光带，等满边框慢慢淡出后再恢复慢速扫光。
		if (target === 0) {
			idle.pause()
		}

		const fade = fill.animate([{ opacity: current }, { opacity: target }], {
			duration: FADE_MS,
			easing: FADE_EASING,
			fill: 'forwards',
		})
		fadeRef.current = fade
		fade.finished.then(
			() => {
				if (fadeRef.current !== fade) {
					return
				}
				fadeRef.current = null
				fade.cancel()
				fill.style.opacity = String(target)
				if (target === 1) {
					idle.pause()
				} else {
					idle.play()
				}
			},
			() => {
				// 被新的聚焦状态取消时 finished 会 reject，不需要处理。
			},
		)
	}, [focused])

	return (
		<div
			aria-hidden="true"
			className="chat-shine-border"
			data-focused={focused}
		>
			<span ref={sweepRef} className="chat-shine-sweep" />
			<span ref={fillRef} className="chat-shine-fill" />
		</div>
	)
}
