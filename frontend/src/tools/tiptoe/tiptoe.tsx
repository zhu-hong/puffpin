import type { CSSProperties } from 'react'
import { Puff, Sky } from '../movement/art'
import { useMovement } from '../movement/store'
import { type SceneProps, Workout } from '../movement/workout'

function Tiptoe({
	frame: { phase, rep },
	settings: { reps },
	paused,
}: SceneProps) {
	const done = phase === 'done'
	const resting = paused || phase === 'rest'
	const plane = useMovement((s) => s.plane)
	const high = phase === 'rise' || phase === 'hold'
	const count = rep - (high ? 1 : 0)
	return (
		<>
			<Sky id="tiptoe" />
			<defs>
				{/* 肩部的填色和描边渐隐到身体里，两侧共用同一个圆润的手型。 */}
				<linearGradient
					id="tiptoe-sleeve"
					gradientUnits="userSpaceOnUse"
					x1="0"
					y1="0"
					x2="0"
					y2="-72"
				>
					<stop stopColor="var(--move-paper)" stopOpacity="0" />
					<stop offset=".1" stopColor="var(--move-paper)" />
					<stop offset=".65" stopColor="var(--move-paper)" />
					<stop offset="1" stopColor="var(--move-edge)" />
				</linearGradient>
				<linearGradient
					id="tiptoe-seam"
					gradientUnits="userSpaceOnUse"
					x1="0"
					y1="-6"
					x2="0"
					y2="-29"
				>
					<stop stopColor="var(--move-rim)" stopOpacity="0" />
					<stop offset="1" stopColor="var(--move-rim)" />
				</linearGradient>
				<linearGradient id="tiptoe-instep" x2="0" y2="1">
					<stop stopColor="var(--move-rim)" stopOpacity="0" />
					<stop offset=".42" stopColor="var(--move-rim)" />
				</linearGradient>
				<linearGradient id="tiptoe-palm" x2="1" y2="0">
					<stop stopColor="var(--move-paper)" stopOpacity="0" />
					<stop offset=".45" stopColor="var(--move-paper)" />
					<stop offset="1" stopColor="var(--move-edge)" />
				</linearGradient>
				<linearGradient id="tiptoe-hug" x2="1" y2="0">
					<stop stopColor="var(--move-rim)" stopOpacity="0" />
					<stop offset=".54" stopColor="var(--move-rim)" />
				</linearGradient>
				<path
					id="tiptoe-arm"
					d="M-6 0C-9 -20 -24 -48 -14 -64C-8 -75 8 -75 14 -64C24 -48 17 -20 9 0Z"
					fill="url(#tiptoe-sleeve)"
					stroke="url(#tiptoe-seam)"
					strokeWidth="2.5"
				/>
			</defs>
			<use href="#tiptoe-cloud" transform="translate(119 166) scale(.75)" />
			<use href="#tiptoe-cloud" transform="translate(488 136) scale(.59)" />
			<use href="#tiptoe-cloud" transform="translate(451 225) scale(.35)" />
			{plane && (
				<g transform="translate(145 217) rotate(-12)">
					<path
						d="M-18 9Q-54 43 -69 15T-35 14Q-23 38 -100 47"
						stroke="var(--move-outline)"
						strokeWidth="2"
						strokeDasharray="4 5"
						fill="none"
					/>
					<use href="#tiptoe-plane" transform="scale(.78)" />
				</g>
			)}
			<g
				fill="none"
				stroke="var(--move-ink)"
				strokeOpacity=".46"
				strokeWidth="2"
				strokeLinecap="round"
			>
				<path d="M40 26Q300 84 560 26" />
				<path d="M45 27l-9 -12M45 27L30 29M555 27L564 15M555 27L570 29" />
			</g>
			{Array.from({ length: reps }, (_, i) => {
				// 绳子是二次贝塞尔曲线，挂点沿曲线等距排列。
				const t = (i + 0.5) / reps
				const x = 40 + 520 * t,
					y = 26 + 116 * t * (1 - t),
					dy = i % 2 ? 32 : 23
				const size = Math.min(1, 12 / reps)
				const tilt = i % 2 ? -9 : 9
				return (
					<g key={i} transform={`translate(${x} ${y})`}>
						<path
							d={`M0 0v${dy - 8}`}
							stroke="var(--move-ink)"
							opacity=".45"
							strokeWidth="1.6"
						/>
						<circle r="3" fill="var(--move-amber)" />
						<g transform={`translate(0 ${dy})`}>
							{i < count ? (
								<g
									key={done ? 'lit' : 'hung'}
									className={
										done
											? 'move-lit'
											: phase === 'fall' && i === rep - 1
												? 'move-hang'
												: undefined
									}
									style={
										{
											// 抬到最高处时的掌心坐标；交接前后位置、角度和大小一致。
											'--from-x': `${399 - x}px`,
											'--from-y': `${117.4 - y - dy}px`,
											'--from-angle': `${30 - tilt}deg`,
											'--from-size': 1.1 / size,
											'--delay': `${i * 80}ms`,
										} as CSSProperties
									}
								>
									<use
										href="#tiptoe-star"
										transform={`rotate(${tilt}) scale(${size})`}
									/>
								</g>
							) : (
								<g transform={`scale(${size})`}>
									<path
										d="M0 -14L5 -5L15 -3L8 5L9 14L0 10L-9 14L-8 5L-15 -3L-5 -5Z"
										fill="var(--move-cloud)"
										fillOpacity=".5"
										stroke="var(--move-ink)"
										strokeOpacity=".32"
										strokeWidth="1.6"
										strokeDasharray="3 3"
										strokeLinejoin="round"
									/>
								</g>
							)}
						</g>
					</g>
				)
			})}
			<g transform="translate(300 304)">
				<ellipse rx="165" ry="17" fill="var(--move-mint)" opacity=".22" />
				<ellipse
					className="move-shadow"
					rx="77"
					ry="9"
					fill="var(--move-outline)"
				/>
				{[-168, -114, 118, 162].map((x, i) => (
					<g
						key={x}
						transform={`translate(${x} ${i % 2 ? 6 : -5}) scale(${i % 2 ? 0.67 : 1})`}
					>
						<path
							d="M0 0Q-24 -3 -21 -20Q-6 -20 0 0Q3 -26 19 -25Q20 -8 0 0"
							fill="var(--move-mint)"
						/>
						{i % 2 === 0 && (
							<use
								href="#tiptoe-star"
								transform="translate(-1 -30) scale(.47)"
							/>
						)}
					</g>
				))}
			</g>
			<g
				transform="translate(300 304)"
				stroke="var(--move-rim)"
				strokeWidth="2"
				fill="var(--move-paper)"
			>
				{[-32, 32].map((x) => (
					<g key={x} transform={`translate(${x} 0)`}>
						<ellipse
							cy="1"
							rx="20"
							ry="3"
							fill="var(--move-outline)"
							stroke="none"
						/>
						<g transform="translate(0 -13)">
							<g className="move-ankle">
								<path
									d="M-14 -34Q-12 -15 -11 0H11Q12 -15 14 -34Z"
									fill="url(#tiptoe-paper)"
									vectorEffect="non-scaling-stroke"
								/>
							</g>
						</g>
						{/* 两只前掌在同一条地面线上。踮起时只收窄脚掌、抬高脚背。 */}
						<g className="move-heels">
							<path
								d="M0 0C-14 0 -21 -3 -21 -11C-21 -21 -11 -27 0 -27S21 -21 21 -11C21 -3 14 0 0 0Z"
								fill="url(#tiptoe-paper)"
								stroke="url(#tiptoe-instep)"
								vectorEffect="non-scaling-stroke"
							/>
							<path
								d="M-12 -6Q0 -2 12 -6"
								fill="none"
								stroke="var(--move-blush)"
								strokeOpacity=".4"
								strokeWidth="2.5"
								strokeLinecap="round"
							/>
							<ellipse
								cx="-6"
								cy="-16"
								rx="5"
								ry="2.5"
								fill="var(--overlay-foreground)"
								stroke="none"
							/>
						</g>
					</g>
				))}
			</g>
			<g transform="translate(300 222)">
				<g className="move-lift move-tiptoe">
					<g className="move-stretch">
						<Puff id="tiptoe" rest={resting} happy={done || phase === 'hold'} />
					</g>
					<g
						fill="url(#tiptoe-palm)"
						stroke="url(#tiptoe-hug)"
						strokeWidth="2.5"
					>
						{resting ? (
							<path d="M-62 18C-39 7 -17 9 -17 26C-17 40 -45 44 -62 34" />
						) : (
							<g transform="translate(-66 22) scale(.9)">
								<use href="#tiptoe-arm" className="move-balance" />
							</g>
						)}
						{phase === 'rest' && (
							<path
								transform="scale(-1 1)"
								d="M-51 17C-33 8 -15 11 -15 26C-15 42 -37 43 -51 33"
							/>
						)}
					</g>
					{phase !== 'rest' && (
						<g transform="translate(49 25)">
							<g className="move-hand">
								<use href="#tiptoe-arm" className="move-reach" />
								{!done && phase !== 'fall' && count < reps && (
									<g className="move-held-star">
										<use
											href="#tiptoe-star"
											transform="translate(0 -82) scale(1.1)"
										/>
									</g>
								)}
							</g>
						</g>
					)}
				</g>
			</g>
			{done && (
				<g className="move-finale">
					<use href="#tiptoe-spark" transform="translate(207 144) scale(1.5)" />
					<use href="#tiptoe-spark" transform="translate(396 137) scale(1.7)" />
				</g>
			)}
		</>
	)
}

export default function TiptoePage() {
	return <Workout kind="tiptoe" Scene={Tiptoe} />
}
