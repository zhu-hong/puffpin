import { useEffect, useState } from 'react'

const relativeTime = new Intl.RelativeTimeFormat('zh-CN', { numeric: 'auto' })

export function formatRelativeTime(value: string, now: number): string {
	const time = Date.parse(value)
	if (Number.isNaN(time)) return value
	const seconds = (now - time) / 1000
	if (seconds < 60) return '刚刚'
	if (seconds < 3600)
		return relativeTime.format(-Math.floor(seconds / 60), 'minute')
	if (seconds < 86400)
		return relativeTime.format(-Math.floor(seconds / 3600), 'hour')
	if (seconds < 86400 * 30)
		return relativeTime.format(-Math.floor(seconds / 86400), 'day')
	if (seconds < 86400 * 365)
		return relativeTime.format(-Math.floor(seconds / (86400 * 30)), 'month')
	return relativeTime.format(-Math.floor(seconds / (86400 * 365)), 'year')
}

export function useRelativeTimeClock() {
	const [now, setNow] = useState(Date.now)
	useEffect(() => {
		// 工具从后台恢复时立即校准，不必等下一次定时刷新。
		setNow(Date.now())
		const timer = window.setInterval(() => setNow(Date.now()), 30_000)
		return () => window.clearInterval(timer)
	}, [])
	return now
}
