import type { Kind } from './rhythm'

// 两页可能同时留在 Activity 中，渐变和图形引用按场景隔离。
function Art({ id }: { id: Kind }) {
	return (
		<defs>
			<radialGradient id={`${id}-paper`} cx="38%" cy="24%" r="82%">
				<stop stopColor="var(--overlay-foreground)" />
				<stop offset=".6" stopColor="var(--move-paper)" />
				<stop offset="1" stopColor="var(--move-edge)" />
			</radialGradient>
			<linearGradient id={`${id}-gold`} x2="0" y2="1">
				<stop stopColor="var(--move-light)" />
				<stop offset=".53" stopColor="var(--move-gold)" />
				<stop offset="1" stopColor="var(--move-amber)" />
			</linearGradient>
			<radialGradient id={`${id}-halo`}>
				<stop stopColor="var(--move-gold)" stopOpacity=".42" />
				<stop offset="1" stopColor="var(--move-gold)" stopOpacity="0" />
			</radialGradient>
			<radialGradient id={`${id}-sky`}>
				<stop stopColor="var(--move-sky)" stopOpacity=".7" />
				<stop offset=".74" stopColor="var(--move-sky)" stopOpacity=".36" />
				<stop offset="1" stopColor="var(--move-sky)" stopOpacity="0" />
			</radialGradient>
			<g id={`${id}-star`}>
				<circle r="31" fill={`url(#${id}-halo)`} />
				<path
					d="M-2 -15Q0 -19 3 -14L7 -7L16 -5Q20 -4 16 0L10 6L11 15Q11 19 7 17L0 13L-9 17Q-13 18 -12 13L-10 5L-17 -2Q-20 -5 -15 -6L-6 -7Z"
					fill={`url(#${id}-gold)`}
					stroke="var(--move-amber)"
					strokeWidth="1.4"
					strokeLinejoin="round"
				/>
				<path
					d="M-11 -3L-4 -4L0 -12"
					fill="none"
					stroke="var(--move-light)"
					strokeWidth="2.7"
					strokeLinecap="round"
				/>
			</g>
			<g
				id={`${id}-plane`}
				stroke="var(--move-ink)"
				strokeOpacity=".5"
				strokeWidth="1.5"
				strokeLinejoin="round"
			>
				<path fill="var(--move-paper)" d="M-31 -6L31 -15L-4 18L-10 4Z" />
				<path fill="var(--move-edge)" d="M-10 4L31 -15L-4 18Z" />
				<path fill="var(--move-paper)" d="M-10 4L31 -15L-15 12Z" />
			</g>
			<g id={`${id}-cloud`}>
				<path
					d="M-78 8Q-84 -15 -53 -17C-53 -41 -18 -50 -6 -35C16 -69 61 -44 55 -15Q84 -17 80 8Q72 18 0 17T-78 8"
					fill="var(--move-cloud)"
					stroke="var(--move-outline)"
					strokeWidth="1.5"
				/>
				<path
					d="M-61 5Q-32 10 25 5"
					fill="none"
					stroke="var(--move-outline)"
					strokeWidth="2"
					strokeLinecap="round"
				/>
			</g>
			<path
				id={`${id}-spark`}
				d="M0 -10Q1 -1 8 0Q1 1 0 10Q-1 1 -8 0Q-1 -1 0 -10Z"
				fill="var(--move-gold)"
			/>
		</defs>
	)
}

export function Sky({ id }: { id: Kind }) {
	return (
		<>
			<Art id={id} />
			<ellipse cx="300" cy="174" rx="296" ry="184" fill={`url(#${id}-sky)`} />
			<g opacity=".85">
				<use href={`#${id}-spark`} x="132" y="125" />
				<use href={`#${id}-spark`} transform="translate(480 154) scale(.76)" />
				<use href={`#${id}-spark`} transform="translate(186 218) scale(.6)" />
				<use href={`#${id}-spark`} transform="translate(401 80) scale(.62)" />
			</g>
			<g fill="var(--move-gold)">
				<circle cx="163" cy="110" r="2" />
				<circle cx="509" cy="180" r="2.5" />
				<circle cx="154" cy="256" r="2" />
				<circle cx="389" cy="56" r="2" />
			</g>
		</>
	)
}

export function Puff({
	id,
	rest,
	happy,
}: {
	id: Kind
	rest: boolean
	happy: boolean
}) {
	return (
		<g
			transform="translate(-133 -133)"
			strokeLinecap="round"
			strokeLinejoin="round"
		>
			<path
				fill={`url(#${id}-paper)`}
				stroke="var(--move-rim)"
				strokeWidth="2.5"
				d={
					id === 'tiptoe'
						? // 摘星时双臂独立摆动，身体只保留腰线。
							'M51 150C51 110 64 66 109 58C154 50 188 77 198 121C203 146 204 170 185 181C186 204 161 212 142 197C129 217 99 214 93 192C68 204 40 189 51 150Z'
						: 'M51 150C51 110 64 66 109 58C154 50 188 77 198 121C202 137 212 149 216 161C221 178 205 187 185 181C186 204 161 212 142 197C129 217 99 214 93 192C68 204 40 189 51 150Z'
				}
			/>
			<g transform="rotate(-6 126 123)">
				<g data-gaze="" fill="var(--move-ink)">
					{[94, 162].map((x) => (
						<g key={x} transform={`translate(${x} 122)`}>
							{rest || happy ? (
								<path
									d={rest ? 'M-10 2Q0 11 10 2' : 'M-10 3Q0 -12 10 3'}
									stroke="currentColor"
									className="text-move-ink"
									strokeWidth="4"
									fill="none"
								/>
							) : (
								<>
									<ellipse rx="10.8" ry="13.4" />
									<ellipse
										cx="-3"
										cy="-4"
										rx="3.3"
										ry="3"
										fill="var(--overlay-foreground)"
									/>
									<circle cx="4" cy="5" r="1.7" fill="var(--move-blush)" />
								</>
							)}
						</g>
					))}
				</g>
				{[81, 175].map((x) => (
					<g key={x} transform={`translate(${x} 139)`}>
						<ellipse rx="17" ry="10" fill="var(--move-blush)" opacity=".19" />
						<ellipse rx="12" ry="6" fill="var(--move-blush)" opacity=".64" />
						<ellipse cx="-4" cy="-1" rx="3" ry="1.5" fill="var(--move-paper)" />
					</g>
				))}
				<path
					d="M117 135Q127 138 140 135C142 155 118 157 117 135"
					fill="var(--move-ink)"
				/>
				<path
					d="M121 147Q129 141 136 147Q129 154 121 147"
					fill="var(--move-blush)"
				/>
			</g>
			<g transform="translate(86 73) rotate(40)">
				<g className="move-pin" fill="none">
					<path
						d="M-8 4V-17A8.5 8.5 0 0 1 9-17V12A14 14 0 0 1-19 12V-13"
						stroke="var(--move-amber)"
						strokeWidth="11"
					/>
					<path
						d="M-8 4V-17A8.5 8.5 0 0 1 9-17V12A14 14 0 0 1-19 12V-13"
						stroke={`url(#${id}-gold)`}
						strokeWidth="8"
					/>
					<path
						d="M-20 -8V5M-7 -17Q-5 -25 2 -24"
						stroke="var(--move-light)"
						strokeWidth="2.5"
					/>
				</g>
			</g>
			{rest && (
				<g
					transform="translate(130 159)"
					stroke="var(--move-ink)"
					strokeWidth="2.5"
				>
					<path d="M16 -8Q38 -14 28 6Q24 12 15 9" fill="none" />
					<path d="M-19 -13H19L16 13Q0 21 -15 13Z" fill="var(--move-mint)" />
					<path
						d="M-6 -22Q-14 -28 -6 -36M6 -22Q-1 -28 6 -35"
						fill="none"
						opacity=".55"
					/>
				</g>
			)}
		</g>
	)
}
