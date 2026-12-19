import { cn } from 'cn'
import {
	type CSSProperties,
	type ReactElement,
	useLayoutEffect,
	useMemo,
	useRef,
	useState,
} from 'react'
import type { ChatState } from '@/lib/chat'

export type SignalPhase = 'off' | 'flowing' | 'idle' | 'active'
export type SignalBandVariant = 'band' | 'field'

// 与服务端文本上限一致；只用来决定波形振幅的上限。
const LEVEL_MAX_DRAFT = 2000
// 每根条占用的目标宽度按 --spacing 的倍数算，条数随容器宽度与密度一起变。
const BAR_PITCH = { band: 2, field: 1.625 } as const
const BAR_COUNT_LIMITS = { band: [24, 96], field: [24, 64] } as const
const DEFAULT_SPACING = 4

export function signalPhase(state: ChatState, draftCount: number): SignalPhase {
	if (state === 'closed') {
		return 'off'
	}
	if (state === 'connecting' || state === 'reconnecting') {
		return 'flowing'
	}
	return draftCount > 0 ? 'active' : 'idle'
}

export function signalLevel(draftCount: number): number {
	if (draftCount <= 0) {
		return 0
	}
	return Math.min(
		1,
		0.35 + (0.65 * Math.log1p(draftCount)) / Math.log1p(LEVEL_MAX_DRAFT),
	)
}

// 条数按容器宽度算：窄屏收、宽屏铺，密度切换后间距跟着 --spacing 缩。
export function signalBarCount(
	width: number,
	variant: SignalBandVariant = 'band',
	spacing = DEFAULT_SPACING,
): number {
	const [min, max] = BAR_COUNT_LIMITS[variant]
	if (!Number.isFinite(width) || width <= 0) {
		return min
	}
	const spacingPx =
		Number.isFinite(spacing) && spacing > 0 ? spacing : DEFAULT_SPACING
	const pitch = spacingPx * BAR_PITCH[variant]
	return Math.min(max, Math.max(min, Math.round(width / pitch)))
}

// 固定系数只负责形状，不用随机数；按进度取样的平滑包络归一化后，
// 容器变宽只是采样更密，波峰不会被拉碎。
function makeProfile(count: number): number[] {
	const raw = Array.from({ length: count }, (_, index) => {
		const progress = count === 1 ? 0.5 : index / (count - 1)
		const envelope = Math.sin(progress * Math.PI) ** 0.8
		const wave = Math.abs(Math.sin(progress * Math.PI * 3 + 0.35))
		return envelope * wave
	})
	const max = Math.max(1e-6, ...raw)
	return raw.map((value) => value / max)
}

// 复用聊天流光的暖色三色：左半玫粉混珊瑚，右半珊瑚混琥珀。
function shineBarColor(progress: number): string {
	if (progress <= 0.5) {
		const percent = Math.round(progress * 200)
		return `color-mix(in oklab, var(--shine-1) ${100 - percent}%, var(--shine-2))`
	}
	const percent = Math.round((progress - 0.5) * 200)
	return `color-mix(in oklab, var(--shine-2) ${100 - percent}%, var(--shine-3))`
}

function readSpacingPx(element: HTMLElement): number {
	const raw = getComputedStyle(element).getPropertyValue('--spacing').trim()
	const value = Number.parseFloat(raw)
	if (!Number.isFinite(value) || value <= 0) {
		return DEFAULT_SPACING
	}
	if (raw.endsWith('rem')) {
		const rootSize =
			Number.parseFloat(getComputedStyle(document.documentElement).fontSize) ||
			16
		return value * rootSize
	}
	return value
}

export type SignalBandProps = {
	state: ChatState
	draftCount?: number
	burst?: number
	variant?: SignalBandVariant
	className?: string
}

export function SignalBand({
	state,
	draftCount = 0,
	burst = 0,
	variant = 'band',
	className,
}: SignalBandProps): ReactElement {
	const field = variant === 'field'
	const phase = field ? signalPhase(state, 0) : signalPhase(state, draftCount)
	const level = field ? 1 : Math.max(signalLevel(draftCount), 0.28)
	const bandRef = useRef<HTMLDivElement>(null)
	const [barCount, setBarCount] = useState<number>(
		() => BAR_COUNT_LIMITS[variant][0],
	)
	const profile = useMemo(() => makeProfile(barCount), [barCount])
	const tone =
		phase === 'active'
			? 'text-primary'
			: phase === 'off'
				? 'text-muted-foreground/25'
				: 'text-muted-foreground/50'

	useLayoutEffect(() => {
		const element = bandRef.current
		if (!element) {
			return
		}
		const update = (width: number) => {
			setBarCount(signalBarCount(width, variant, readSpacingPx(element)))
		}
		update(element.getBoundingClientRect().width)
		if (typeof ResizeObserver === 'undefined') {
			return
		}
		const observer = new ResizeObserver((entries) => {
			const entry = entries[0]
			if (entry) {
				update(entry.contentRect.width)
			}
		})
		observer.observe(element)
		return () => observer.disconnect()
	}, [variant])

	return (
		<div
			ref={bandRef}
			aria-hidden="true"
			data-slot="signal-band"
			data-phase={phase}
			data-variant={variant}
			className={cn(
				'pointer-events-none relative flex w-full shrink-0 items-center overflow-hidden',
				field ? 'h-12 w-52 max-w-full' : 'h-4',
				tone,
				className,
			)}
		>
			{phase === 'flowing' ? (
				<span className="chat-signal-flowline motion-reduce:animate-none absolute inset-x-0 top-1/2 h-px -translate-y-1/2" />
			) : (
				<span
					className={cn(
						'chat-signal-fade flex h-full w-full items-center justify-between',
						field &&
							phase === 'idle' &&
							'origin-center motion-safe:animate-[chat-signal-breathe_3.6s_ease-in-out_infinite]',
					)}
				>
					{profile.map((value, index) => {
						const progress =
							profile.length === 1 ? 0.5 : index / (profile.length - 1)
						const height = Math.max(
							phase === 'off' ? 7 : phase === 'idle' ? 18 : 14,
							Math.round(value * (phase === 'active' ? level : 0.7) * 100),
						)
						return (
							<span
								key={index}
								className={cn(
									'block flex-none rounded-full bg-current',
									field ? 'w-1' : 'w-0.5',
									phase === 'active' &&
										'motion-safe:animate-[chat-signal-wave_1.15s_ease-in-out_infinite_alternate]',
								)}
								style={
									{
										height: `${height}%`,
										animationDelay: `${-(index * 73)}ms`,
										...(phase === 'active'
											? { backgroundColor: shineBarColor(progress) }
											: {}),
									} satisfies CSSProperties
								}
							/>
						)
					})}
				</span>
			)}
			{!field && burst > 0 && (
				<span
					key={burst}
					className="chat-signal-sweep pointer-events-none absolute inset-y-0 left-0 w-1/4 motion-reduce:hidden"
				/>
			)}
		</div>
	)
}
