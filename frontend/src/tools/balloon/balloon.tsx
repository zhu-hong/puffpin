import { Puff, Sky } from '../movement/art'
import { useMovement } from '../movement/store'
import { type SceneProps, Workout } from '../movement/workout'

function Balloon({ frame: { phase, set, rep }, settings, paused }: SceneProps) {
	const done = phase === 'done'
	const resting = paused || phase === 'rest'
	const stars = useMovement((s) => s.star)
	const dusk =
		((set - 1) * settings.reps + Math.max(0, rep - 1)) /
		Math.max(1, settings.sets * settings.reps - 1)
	return (
		<>
			<Sky id="balloon" />
			<defs>
				<linearGradient id="balloon-silk" x1="0" x2=".8" y2="1">
					<stop stopColor="var(--move-blush)" />
					<stop offset=".65" stopColor="var(--shine-1)" />
					<stop offset="1" stopColor="var(--shine-2)" />
				</linearGradient>
				<clipPath id="balloon-seat">
					{/* 裁切线落在前沿内部，点头时身体也不会从篮子下面露出。 */}
					<path d="M-48 29H48V111Q0 121 -48 111Z" />
				</clipPath>
				<radialGradient id="balloon-dusk">
					<stop stopColor="var(--move-evening)" stopOpacity=".75" />
					<stop offset="1" stopColor="var(--move-evening)" stopOpacity="0" />
				</radialGradient>
			</defs>
			<ellipse
				className="move-dusk"
				opacity={done ? 1 : dusk}
				cx="300"
				cy="164"
				rx="295"
				ry="183"
				fill="url(#balloon-dusk)"
			/>
			<g transform={`translate(156 ${79 + 105 * dusk})`} className="move-sun">
				<circle r="48" fill="url(#balloon-halo)" />
				<circle r="20" fill="url(#balloon-gold)" />
				<path
					d="M0 -27V-32M0 27V32M-27 0H-32M27 0H32M19 19L23 23M-19 19L-23 23M19 -19L23 -23M-19 -19L-23 -23"
					stroke="var(--move-gold)"
					strokeWidth="2.5"
					strokeLinecap="round"
				/>
			</g>
			<path
				className="move-moon"
				d="M155 52A22 22 0 1 0 179 80Q150 81 155 52Z"
				fill="var(--move-light)"
			/>
			<use href="#balloon-cloud" transform="translate(115 181) scale(.68)" />
			<use href="#balloon-cloud" transform="translate(464 103) scale(.61)" />
			<use href="#balloon-cloud" transform="translate(485 230) scale(.88)" />
			<g opacity={stars || done ? 1 : dusk}>
				<use
					href="#balloon-star"
					transform="translate(409 118) rotate(-12) scale(.63)"
				/>
				<use
					href="#balloon-star"
					transform="translate(185 143) rotate(15) scale(.46)"
				/>
				<use
					href="#balloon-star"
					transform="translate(455 46) rotate(16) scale(.48)"
				/>
			</g>
			<g transform="translate(440 188)">
				<g className="move-flyby">
					<path
						d="M-12 4C-56 33 -73 -11 -48 -7Q-18 2 -77 24"
						stroke="var(--move-outline)"
						strokeWidth="2"
						strokeDasharray="4 5"
						fill="none"
					/>
					<use href="#balloon-plane" transform="rotate(-6) scale(.68)" />
				</g>
			</g>
			<g transform="translate(300 309)">
				{done ? (
					<g className="move-finale">
						<path
							d="M-121 -3Q-92 31 -47 30L-20 45L10 36L35 39L61 21Q108 21 121 -3Z"
							fill="var(--move-amber)"
						/>
						<ellipse cy="-5" rx="122" ry="20" fill="var(--move-mint)" />
						{[-99, -74, 75, 97].map((x, i) => (
							<g
								key={x}
								transform={`translate(${x} -6) scale(${i % 2 ? 0.74 : 1})`}
							>
								<path
									d="M0 0V-29M0 -6L-8 -15M0 -12L7 -21"
									fill="none"
									stroke="var(--move-ink)"
									strokeWidth="2"
								/>
								<use
									href="#balloon-star"
									transform="translate(0 -30) scale(.68)"
								/>
							</g>
						))}
					</g>
				) : (
					<>
						<use
							href="#balloon-cloud"
							transform="translate(-78 -1) scale(1.08)"
						/>
						<use
							href="#balloon-cloud"
							transform="translate(67 -2) scale(1.18)"
						/>
						<ellipse cy="-5" rx="69" ry="9" fill="var(--move-outline)" />
					</>
				)}
			</g>
			<g transform="translate(300 161)">
				<g className="move-lift move-aerostat">
					<g strokeLinejoin="round" strokeLinecap="round">
						<g
							stroke="var(--foreground)"
							strokeOpacity=".55"
							fill="none"
							strokeWidth="2.2"
						>
							<path d="M-70 -18L-49 111M70 -18L49 111M-42 0L-45 110M42 0L45 110" />
						</g>
						<g transform="translate(0 -19) scale(1 .8)">
							<path
								d="M-22 54C-33 37 -91 14 -91 -33C-91 -76 -47 -96 0 -96S91 -76 91 -33C91 14 33 37 22 54Z"
								fill="url(#balloon-silk)"
								stroke="var(--move-outline)"
								strokeWidth="2"
							/>
							<path
								d="M-18 54C-32 28 -63 6 -63 -37C-63 -76 -25 -96 0 -96C-37 -76 -32 -2 -9 54Z M18 54C32 28 63 6 63 -37C63 -76 25 -96 0 -96C37 -76 32 -2 9 54Z"
								fill="var(--move-paper)"
								opacity=".96"
							/>
							<path
								d="M-71 -61Q-53 -80 -26 -83M-78 -47L-77 -50"
								fill="none"
								stroke="var(--move-paper)"
								opacity=".55"
								strokeWidth="6"
							/>
							<path
								d="M-90 -26Q-67 9 -56 -3Q-28 24 0 7Q29 24 56 -3Q67 9 90 -26"
								stroke="var(--move-gold)"
								fill="none"
								strokeWidth="3"
							/>
							{[-56, 0, 56].map((x) => (
								<use
									key={x}
									href="#balloon-star"
									transform={`translate(${x} ${x ? 2 : 13}) scale(.42)`}
								/>
							))}
							<rect
								x="-25"
								y="47"
								width="50"
								height="10"
								rx="5"
								fill="url(#balloon-gold)"
							/>
						</g>
						<ellipse
							cy="111"
							rx="52"
							ry="9"
							fill="var(--move-amber)"
							stroke="var(--move-gold)"
							strokeWidth="3"
						/>
						<g clipPath="url(#balloon-seat)">
							<g transform="translate(0 86) scale(.51)">
								<g className="move-passenger">
									<Puff
										id="balloon"
										rest={resting}
										happy={done || phase === 'hold'}
									/>
									{resting && (
										<path
											d="M-44 27C-36 15 -20 17 -18 29C-16 41 -30 43 -40 37M44 27C36 15 20 17 18 29C16 41 30 43 40 37"
											fill="url(#balloon-paper)"
											stroke="var(--move-rim)"
											strokeWidth="3"
										/>
									)}
								</g>
							</g>
						</g>
						<g stroke="var(--move-amber)" strokeWidth="2">
							<path
								d="M-49 113H49L43 135Q0 148 -43 135Z"
								fill="url(#balloon-gold)"
							/>
							<path
								d="M-45 126Q0 137 45 126M-26 119L-23 139M26 119L23 139"
								fill="none"
							/>
							<path
								d="M-50 105Q0 115 50 105C57 104 58 114 51 115Q0 126 -51 115C-58 114 -57 104 -50 105Z"
								fill="var(--move-light)"
							/>
						</g>
						{!resting &&
							[-28, 28].map((x) => (
								<ellipse
									key={x}
									cx={x}
									cy="108"
									rx="8"
									ry="7"
									fill="url(#balloon-paper)"
									stroke="var(--move-rim)"
									strokeWidth="1.5"
								/>
							))}
					</g>
				</g>
			</g>
		</>
	)
}

export default function BalloonPage() {
	return <Workout kind="balloon" Scene={Balloon} />
}
