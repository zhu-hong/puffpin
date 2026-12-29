import { type RefObject, useLayoutEffect, useRef } from 'react'
import { usePuff } from '@/hooks/use-puff'
import { useChatStore } from '@/lib/chat-store'

const connectionLabel = {
	connecting: '连接中',
	open: '已连接',
	reconnecting: '重连中',
	closed: '已断开',
}

function usePuffFlight(
	ref: RefObject<HTMLButtonElement | null>,
	workspace: HTMLElement,
	compact: boolean,
) {
	const previous = useRef(compact)
	useLayoutEffect(() => {
		const button = ref.current!
		const svg = button.querySelector('svg')!
		const reduced = matchMedia('(prefers-reduced-motion: reduce)')
		// 改布局前取正在显示的矩形，反向切换时包含上一段动画的进度。
		const from = svg.getBoundingClientRect()
		const moving = svg.getAnimations()
		for (const animation of moving) animation.cancel()
		const home = () => {
			const rect = workspace.getBoundingClientRect()
			const size = Math.max(
				44,
				Math.min(256, (Math.min(rect.width, rect.height) - 64) * 0.68),
			)
			button.style.width = button.style.height = `${size}px`
			button.style.left = `${rect.left + (rect.width - size) / 2}px`
			button.style.top = `${rect.top + (rect.height - size) / 2 - 32}px`
		}
		button.dataset.compact = String(compact)
		if (compact) {
			button.style.width =
				button.style.height =
				button.style.left =
				button.style.top =
					''
		} else home()

		if (previous.current !== compact && !reduced.matches && from.width) {
			const to = svg.getBoundingClientRect()
			const dx = from.left - to.left + (from.width - to.width) / 2
			const dy = from.top - to.top + (from.height - to.height) / 2
			// 飞行时用较大的一端绘制，避免把顶栏的小位图放大后发虚。
			const resolution = Math.max(from.width, to.width)
			const size = `${resolution}px`
			const scale = from.width / resolution
			const end = to.width / resolution
			const arc = Math.min(72, Math.abs(dy) * 0.23)
			const frame = (t: number, lift: number, zoom: number) =>
				`translate(${dx * (1 - t)}px, ${dy * (1 - t) - lift}px) scale(${zoom})`
			svg.animate(
				[
					{ width: size, height: size, transform: frame(0, 0, scale) },
					{
						transform: frame(
							0,
							moving.length ? 0 : -4,
							scale * (moving.length ? 1 : 0.95),
						),
						offset: moving.length ? 0 : 0.1,
						easing: 'ease-in',
					},
					{
						transform: frame(0.48, arc, scale * 0.52 + end * 0.48),
						offset: 0.46,
						easing: 'ease-out',
					},
					{ transform: frame(1, 0, end * 0.94), offset: 0.8 },
					{ transform: frame(1, 2, end * 1.045), offset: 0.91 },
					{ width: size, height: size, transform: frame(1, 0, end) },
				],
				{ duration: 450 },
			)
		}
		previous.current = compact
		const observer = compact ? null : new ResizeObserver(home)
		observer?.observe(workspace)
		const cancel = () => {
			for (const animation of svg.getAnimations()) animation.cancel()
		}
		reduced.addEventListener('change', cancel)
		return () => {
			observer?.disconnect()
			reduced.removeEventListener('change', cancel)
		}
	}, [compact, ref, workspace])
}

export function AppLogo({
	compact,
	workspace,
	paused,
}: {
	compact: boolean
	workspace: HTMLElement
	paused: boolean
}) {
	const state = useChatStore((s) => s.state)
	const ref = useRef<HTMLButtonElement>(null)
	usePuffFlight(ref, workspace, compact)
	usePuff(ref, workspace, paused)
	return (
		<button
			ref={ref}
			type="button"
			data-app-logo=""
			aria-label={compact ? '返回首页' : '和泡芙玩'}
			aria-description={`传纸条：${connectionLabel[state]}`}
			className="z-10 grid size-11 shrink-0 cursor-grab touch-none grid-cols-1 grid-rows-1 place-items-center rounded-full select-none [--wails-draggable:no-drag] focus-visible:outline-2 focus-visible:outline-ring active:cursor-grabbing data-[compact=false]:fixed"
		>
			<span
				data-part="drag"
				className="pointer-events-none grid size-full grid-cols-1 grid-rows-1 place-items-center"
			>
				<svg
					aria-hidden="true"
					className="size-full overflow-visible in-data-[compact=true]:size-5.5"
					viewBox="45 42 176 176"
				>
					<defs>
						<radialGradient id="home-snow" cx="42%" cy="32%" r="78%">
							<stop stopColor="white" />
							<stop offset=".48" stopColor="#fffefb" />
							<stop offset=".78" stopColor="#edf7ff" />
							<stop offset=".93" stopColor="#c1d8ff" />
							<stop offset="1" stopColor="#94bad8" />
						</radialGradient>
						<radialGradient id="home-iris" cx="49%" cy="27%" r="77%">
							<stop stopColor="#332b40" />
							<stop offset=".7" stopColor="#231b2b" />
							<stop offset="1" stopColor="#7b535c" />
						</radialGradient>
						<radialGradient id="home-rose">
							<stop stopColor="#ff697f" stopOpacity=".85" />
							<stop offset="1" stopColor="#ff697f" stopOpacity="0" />
						</radialGradient>
						<linearGradient id="home-gold" x2="0" y2="1">
							<stop stopColor="#ffe874" />
							<stop offset=".5" stopColor="#ffbf2b" />
							<stop offset="1" stopColor="#f58515" />
						</linearGradient>
						<path
							id="home-wire"
							d="M-8 4V-17A8.5 8.5 0 0 1 9-17V12A14 14 0 0 1-19 12V-13"
						/>
						<g id="home-eye">
							<ellipse rx="10.8" ry="13.4" fill="url(#home-iris)" />
							<ellipse cx="-2.8" cy="-4.5" rx="3" ry="2.7" fill="white" />
							<circle cx="3.5" cy="4.8" r="1.45" fill="#c6a5bc" />
						</g>
						<g id="home-cheek">
							<ellipse rx="21" ry="13" fill="url(#home-rose)" />
							<ellipse rx="10.8" ry="5.6" fill="#fe8a92" opacity=".64" />
							<ellipse cx="-3" cy="-.8" rx="2.2" ry="1.3" fill="#ffe5de" />
						</g>
						<path
							id="home-swirl"
							d="M0 0c5-6 10 6 0 6C-12 6-10-10 0-10C16-10 16 13 0 13"
						/>
					</defs>
					<g data-part="float" style={{ transformOrigin: '133px 206px' }}>
						<g data-part="play" style={{ transformOrigin: '133px 170px' }}>
							<g data-part="lean" style={{ transformOrigin: '133px 165px' }}>
								<g data-part="body" style={{ transformOrigin: '133px 206px' }}>
									<path
										fill="url(#home-snow)"
										stroke="#a7cae5"
										strokeWidth="2.5"
										d="M51 150C51 110 64 66 109 58C154 50 188 77 198 121C202 137 212 149 216 161C221 178 205 187 185 181C186 204 161 212 142 197C129 217 99 214 93 192C68 204 40 189 51 150Z"
									/>
									<g transform="rotate(-8 126 123)">
										<g
											data-part="blush"
											style={{ transformOrigin: '128px 139px' }}
										>
											<use
												data-part="left"
												href="#home-cheek"
												x="81"
												y="139"
												style={{ transformOrigin: '81px 139px' }}
											/>
											<use
												data-part="right"
												href="#home-cheek"
												x="175"
												y="139"
												style={{ transformOrigin: '175px 139px' }}
											/>
										</g>
										<g data-part="eyes">
											<g
												data-part="blink"
												style={{ transformOrigin: '128px 122px' }}
											>
												<use href="#home-eye" x="94" y="122" />
												<use href="#home-eye" x="162" y="122" />
											</g>
										</g>
										<g
											fill="none"
											stroke="#462743"
											strokeWidth="4"
											strokeLinecap="round"
										>
											<path
												data-part="happy"
												visibility="hidden"
												d="M83 125q11-16 22 0M151 125q11-16 22 0"
											/>
											<path
												data-part="sleep"
												visibility="hidden"
												d="M84 123q10 10 20 0M152 123q10 10 20 0M123 138q5 4 10 0"
											/>
											<g data-part="dizzy" visibility="hidden">
												<use href="#home-swirl" x="94" y="122" />
												<use href="#home-swirl" x="162" y="122" />
												<g stroke="none">
													<ellipse
														cx="128"
														cy="141"
														rx="8"
														ry="9"
														fill="#462743"
													/>
													<path
														d="M122.5 145Q128 140 133.5 145Q128 152 122.5 145Z"
														fill="#ff889d"
													/>
												</g>
											</g>
										</g>
										<g
											data-part="mouth"
											style={{ transformOrigin: '128px 140px' }}
										>
											<path
												d="M116 136C116 133 119 132 122 133Q128 135 134 133C137 132 140 133 140 136C140 156 116 156 116 136Z"
												fill="#462743"
											/>
											<path
												d="M120 146C123 141 133 141 136 146Q128 154 120 146Z"
												fill="#ff889d"
											/>
										</g>
									</g>
									<g data-part="sway" style={{ transformOrigin: '82px 75px' }}>
										<g data-part="pin" style={{ transformOrigin: '82px 75px' }}>
											<g
												transform="translate(86 76) rotate(39)"
												fill="none"
												strokeLinecap="round"
											>
												<use
													href="#home-wire"
													y="3"
													stroke="#7a415f"
													strokeWidth="9.5"
													opacity=".22"
												/>
												<use
													href="#home-wire"
													stroke="#e8811d"
													strokeWidth="9"
												/>
												<use
													href="#home-wire"
													stroke="url(#home-gold)"
													strokeWidth="7"
												/>
												<path
													d="M-9-11V-18Q-9-23-4-25M-19 6V-8"
													stroke="#fff4ce"
													strokeWidth="1.8"
												/>
											</g>
										</g>
									</g>
								</g>
							</g>
						</g>
						<g
							data-part="zzz"
							fill="none"
							stroke="#7fa8c9"
							strokeWidth="3"
							strokeLinecap="round"
							strokeLinejoin="round"
							visibility="hidden"
							opacity="0"
						>
							<g transform="translate(192 82)">
								<path
									data-part="z1"
									d="M0 0h10l-10 12h10"
									style={{
										transformBox: 'fill-box',
										transformOrigin: 'center',
									}}
								/>
							</g>
							<g transform="translate(205 66)">
								<path
									data-part="z2"
									d="M0 0h8l-8 9.6h8"
									style={{
										transformBox: 'fill-box',
										transformOrigin: 'center',
									}}
								/>
							</g>
							<g transform="translate(215 51)">
								<path
									data-part="z3"
									d="M0 0h6l-6 7.2h6"
									style={{
										transformBox: 'fill-box',
										transformOrigin: 'center',
									}}
								/>
							</g>
						</g>
					</g>
				</svg>
			</span>
		</button>
	)
}
