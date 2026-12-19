import * as React from 'react'

const MOBILE_BREAKPOINT = 768

export function useIsMobile() {
	// 纯客户端 SPA：首帧直接读窗口宽度，避免窄窗口先按桌面布局闪一帧。
	const [isMobile, setIsMobile] = React.useState(
		() => window.innerWidth < MOBILE_BREAKPOINT,
	)

	React.useEffect(() => {
		const mql = window.matchMedia(`(max-width: ${MOBILE_BREAKPOINT - 1}px)`)
		const onChange = () => {
			setIsMobile(window.innerWidth < MOBILE_BREAKPOINT)
		}
		mql.addEventListener('change', onChange)
		setIsMobile(window.innerWidth < MOBILE_BREAKPOINT)
		return () => mql.removeEventListener('change', onChange)
	}, [])

	return isMobile
}
