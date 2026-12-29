import {
	ArrowDown,
	ArrowUp,
	Check,
	Eye,
	EyeOff,
	Maximize,
	Minimize,
	Minus,
	Pause,
	Play,
	RotateCcw,
	Volume2,
	VolumeX,
} from 'lucide-react'
import {
	type ComponentType,
	type CSSProperties,
	useEffect,
	useEffectEvent,
	useRef,
	useState,
} from 'react'
import { Button } from '@/components/ui/button'
import { Options, PocketMenu } from './options'
import {
	duration,
	type Frame,
	formatDuration,
	type Kind,
	readSettings,
	type Settings,
	steps,
} from './rhythm'
import { load, save, setFlag, useMovement } from './store'
import { useSession } from './use-session'

export type SceneProps = { frame: Frame; settings: Settings; paused: boolean }

const stepIcons = {
	rise: ArrowUp,
	hold: Minus,
	fall: ArrowDown,
	recover: Pause,
}
const sharedLabels = {
	idle: '',
	prepare: '准备',
	recover: '休息',
	rest: '组间休息',
	done: '完成',
}
const phaseLabels = {
	balloon: { ...sharedLabels, rise: '收紧', hold: '保持', fall: '放松' },
	privateBalloon: { ...sharedLabels, rise: '上升', hold: '停留', fall: '下降' },
	tiptoe: { ...sharedLabels, rise: '踮起', hold: '保持', fall: '落下' },
}
export function Workout({
	kind,
	Scene,
}: {
	kind: Kind
	Scene: ComponentType<SceneProps>
}) {
	const [settings, setSettings] = useState(() =>
		readSettings(kind, load<Settings>(kind)),
	)
	const { active, running, frame, toggle, end, audioError, enableSound } =
		useSession(kind, settings)
	const immersive = useMovement((s) => s.immersive)
	const hidden = useMovement((s) => s.privateName)
	const stage = useRef<SVGSVGElement>(null)
	const primary = useRef<HTMLButtonElement>(null)
	const { phase, rep, set, left } = frame
	const [sleepy, setSleepy] = useState(false)
	useEffect(() => {
		if (phase !== 'idle') return
		if (sleepy) {
			const wake = () => setSleepy(false)
			window.addEventListener('pointermove', wake, { once: true })
			return () => window.removeEventListener('pointermove', wake)
		}
		const timer = window.setTimeout(() => setSleepy(true), 30000)
		return () => window.clearTimeout(timer)
	}, [phase, sleepy])
	const balloon = kind === 'balloon'
	const labels = phaseLabels[balloon && hidden ? 'privateBalloon' : kind]
	const totalTime =
		phase === 'idle' ? `共 ${formatDuration(duration(settings))}` : ''
	const paused = active && !running
	const done = phase === 'done'
	const action = labels[phase]
	const sound = settings.sound && !audioError
	const soundTitle = sound ? '关闭提示音' : '开启提示音'
	const privacy = hidden ? '关闭隐私模式' : '开启隐私模式'
	const focusTitle = immersive ? '退出沉浸' : '进入沉浸'
	function change(next: Settings) {
		if (next.sound && !sound) enableSound()
		setSettings(next)
		save(kind, next)
	}
	function focus(value: boolean) {
		useMovement.setState({ immersive: value })
		primary.current?.focus({ preventScroll: true })
	}
	const keydown = useEffectEvent((event: KeyboardEvent) => {
		if (event.defaultPrevented || event.isComposing || event.repeat) return
		if (immersive && (event.metaKey || event.ctrlKey) && event.key === 'b') {
			event.stopPropagation()
			event.preventDefault()
			return
		}
		if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
		if (document.querySelector('[role="dialog"],[data-slot="popover-content"]'))
			return
		if (event.key === 'Escape' && immersive) {
			event.preventDefault()
			focus(false)
			return
		}
		if (
			event.code !== 'Space' ||
			(event.target instanceof Element &&
				event.target.closest(
					'input,textarea,button,select,a,[contenteditable],[role="slider"],[role="switch"]',
				))
		)
			return
		event.preventDefault()
		toggle()
	})
	useEffect(() => {
		document.addEventListener('keydown', keydown)
		return () => document.removeEventListener('keydown', keydown)
	}, [])
	// 指针只改变视线，练习期间让表情跟随动作。
	useEffect(() => {
		const svg = stage.current
		if (!svg || phase !== 'idle') return
		const eyes = svg.querySelector<SVGGElement>('[data-gaze]')!
		const reduce = matchMedia('(prefers-reduced-motion: reduce)')
		const look = (event: PointerEvent) => {
			if (reduce.matches) return
			const r = svg.getBoundingClientRect()
			const x = event.clientX - r.x - r.width / 2,
				y = event.clientY - r.y - r.height * 0.65
			const distance = Math.max(80, Math.hypot(x, y))
			eyes.style.transform = `translate(${(4 * x) / distance}px,${(4 * y) / distance}px)`
		}
		window.addEventListener('pointermove', look)
		return () => {
			window.removeEventListener('pointermove', look)
			eyes.style.removeProperty('transform')
		}
	}, [phase])
	return (
		<section className="move-workout flex h-full flex-col items-center px-3 pt-1 pb-5 select-none md:px-6 md:pb-9">
			<div className="flex w-full shrink-0 items-center gap-0.5 py-1 text-muted-foreground">
				<span className="mr-auto pl-1 text-xs tabular-nums sm:text-sm">
					{active || done
						? `第 ${set} / ${settings.sets} 组`
						: `${settings.sets} 组 × ${settings.reps} 次`}
				</span>
				{!immersive && (
					<>
						{!active && <PocketMenu />}
						{balloon && (
							<Button
								variant="ghost"
								size="icon"
								className="size-11"
								aria-label={privacy}
								title={privacy}
								aria-pressed={hidden}
								onClick={() => setFlag('privateName', !hidden)}
							>
								{hidden ? <EyeOff /> : <Eye />}
							</Button>
						)}
						{phase === 'idle' && (
							<Options
								kind={kind}
								settings={settings}
								labels={labels}
								totalTime={totalTime}
								change={change}
							/>
						)}
					</>
				)}
				<Button
					variant="ghost"
					size="icon"
					className="size-11"
					aria-label={soundTitle}
					title={soundTitle}
					aria-pressed={sound}
					onClick={() => change({ ...settings, sound: !sound })}
				>
					{sound ? <Volume2 /> : <VolumeX />}
				</Button>
				{active && (
					<Button
						variant="ghost"
						className="h-11"
						aria-label={focusTitle}
						title={focusTitle}
						onClick={() => focus(!immersive)}
					>
						{immersive ? (
							<Minimize data-icon="inline-start" />
						) : (
							<Maximize data-icon="inline-start" />
						)}
						{focusTitle}
					</Button>
				)}
			</div>
			{settings.sound && audioError && (
				<span role="alert" className="text-xs text-destructive">
					提示音不可用，点声音按钮重试
				</span>
			)}
			<div className="relative flex min-h-0 w-full flex-1 items-center justify-center">
				<svg
					ref={stage}
					viewBox="0 0 600 360"
					aria-hidden="true"
					className="move-stage absolute size-full max-w-4xl"
					data-phase={phase}
					data-paused={paused}
					data-sleepy={phase === 'idle' && sleepy}
					style={
						{
							'--rise': `${settings.rise}s`,
							'--fall': `${settings.fall}s`,
						} as CSSProperties
					}
				>
					<Scene frame={frame} settings={settings} paused={paused} />
					{phase === 'idle' && sleepy && (
						<g
							transform="translate(370 172) rotate(-10)"
							fill="var(--muted-foreground)"
							fontWeight="600"
						>
							<text fontSize="14">z</text>
							<text x="14" y="-12" fontSize="19">
								z
							</text>
							<text x="32" y="-28" fontSize="24">
								Z
							</text>
						</g>
					)}
				</svg>
			</div>
			<div className="move-caption flex shrink-0 flex-col items-center justify-center gap-2 tabular-nums">
				{phase === 'idle' ? (
					<>
						<div className="flex flex-wrap items-center justify-center gap-3 sm:gap-7">
							{steps.map((key) => {
								const Icon = stepIcons[key]
								return settings[key] > 0 ? (
									<span
										key={key}
										className="flex items-center gap-1 text-sm font-medium sm:text-base"
									>
										<Icon className="hidden size-4 text-muted-foreground sm:block" />
										{labels[key]}
										<span className="text-muted-foreground">
											{settings[key]}s
										</span>
									</span>
								) : null
							})}
						</div>
						<span className="text-sm text-muted-foreground">{totalTime}</span>
					</>
				) : (
					<>
						<div
							role="status"
							className="flex items-center gap-2 text-2xl font-semibold sm:text-3xl"
						>
							{done && <Check className="size-6 text-link" />}
							{paused ? '已暂停' : action}
						</div>
						<div className="flex items-center gap-3 text-sm text-muted-foreground">
							{paused && <span>{action}</span>}
							{!done && <span>{left} 秒</span>}
							{rep > 0 && (
								<span>
									{rep} / {settings.reps} 次
								</span>
							)}
						</div>
					</>
				)}
			</div>
			<div className="mt-4 grid shrink-0 grid-cols-[1fr_auto_1fr] items-center gap-3">
				<Button
					ref={primary}
					className="col-start-2 h-11 min-w-36 text-base"
					size="lg"
					onClick={toggle}
				>
					{running ? (
						<Pause data-icon="inline-start" />
					) : done ? (
						<RotateCcw data-icon="inline-start" />
					) : (
						<Play data-icon="inline-start" />
					)}
					{running ? '暂停' : paused ? '继续' : done ? '再练一次' : '开始'}
				</Button>
				{(active || done) && (
					<Button
						variant="ghost"
						className="h-11"
						onClick={() => {
							end()
							primary.current?.focus()
						}}
					>
						结束
					</Button>
				)}
			</div>
		</section>
	)
}
