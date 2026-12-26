import { useEffect, useState } from 'react'

const FALLBACK_MESSAGE_ENTER_MS = 200

// 入场时长与气泡尾角的圆角过渡共用 --message-enter-ms，改一处两边同步。
function readMessageEnterMs(): number {
	const value = Number.parseFloat(
		getComputedStyle(document.documentElement).getPropertyValue(
			'--message-enter-ms',
		),
	)
	return Number.isFinite(value) && value > 0 ? value : FALLBACK_MESSAGE_ENTER_MS
}

// Activity 隐藏再显示会让仍在元素上的 CSS 动画重播；入场只留一次，播完就去掉动画类。
export function useMessageEnterClass(): string | undefined {
	const [entering, setEntering] = useState(true)

	useEffect(() => {
		const timer = window.setTimeout(
			() => setEntering(false),
			readMessageEnterMs() + 20,
		)
		return () => window.clearTimeout(timer)
	}, [])

	return entering
		? 'motion-safe:animate-[chat-message-in_var(--message-enter-ms)_var(--workspace-arrive)_both]'
		: undefined
}
