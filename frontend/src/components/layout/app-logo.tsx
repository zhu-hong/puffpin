import { useRef } from 'react'
import { useHoverSpin } from '@/hooks/use-hover-spin'

export function AppLogo({
	className,
	spin = false,
}: {
	className?: string
	spin?: boolean
}) {
	const ref = useRef<SVGSVGElement>(null)
	useHoverSpin(ref, spin)

	return (
		<svg
			ref={ref}
			viewBox="0 0 256 256"
			className={className}
			aria-hidden="true"
		>
			<image href="/favicon.svg" width="256" height="256" />
		</svg>
	)
}
