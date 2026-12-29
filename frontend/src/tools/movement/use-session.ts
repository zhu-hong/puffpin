import { useEffectEvent, useLayoutEffect, useRef, useState } from 'react'
import { type Frame, frameAt, idle, type Kind, type Settings } from './rhythm'
import { Chimes } from './sound'
import { setFlag, useMovement } from './store'

export function useSession(kind: Kind, settings: Settings) {
	const [frame, setFrame] = useState(idle)
	const [running, setRunning] = useState(false)
	const [audioError, setAudioError] = useState(false)
	const [chimes] = useState(() => new Chimes())
	const clock = useRef({ elapsed: 0, start: 0, timeout: 0 })
	const active = frame.phase !== 'idle' && frame.phase !== 'done'
	const soundOn = settings.sound && !audioError
	function enableSound() {
		setAudioError(false)
		void chimes.enable().catch((cause) => {
			console.error('无法开启提示音', cause)
			setAudioError(true)
		})
	}
	function stop() {
		const time = clock.current
		window.clearTimeout(time.timeout)
		time.timeout = 0
		setRunning(false)
	}
	function update(current: Frame) {
		setFrame(current)
		if (current.phase === 'done') {
			stop()
			useMovement.setState({ immersive: false })
			setFlag(kind === 'balloon' ? 'plane' : 'star', true)
		}
	}
	const advance = useEffectEvent(() => {
		const time = clock.current
		const elapsed = performance.now() - time.start
		const next = frameAt(settings, elapsed)
		update(next)
		if (next.phase !== 'done')
			time.timeout = window.setTimeout(
				advance,
				Math.ceil(1000 - (elapsed % 1000)),
			)
	})
	function pause() {
		const time = clock.current
		if (!time.timeout) return
		stop()
		time.elapsed = performance.now() - time.start
		update(frameAt(settings, time.elapsed))
	}
	function toggle() {
		if (running) {
			pause()
			return
		}
		const time = clock.current
		if (!active) {
			time.elapsed = 0
			useMovement.setState({ immersive: true })
		}
		if (settings.sound) enableSound()
		time.start = performance.now() - time.elapsed
		setFrame(frameAt(settings, time.elapsed))
		setRunning(true)
	}
	function end() {
		stop()
		setFrame(idle)
		useMovement.setState({ immersive: false })
		chimes.close()
	}
	// 只在下一秒边界唤醒，不按动画帧重绘 React 树。
	useLayoutEffect(() => {
		if (!running) return
		const time = clock.current
		time.timeout = window.setTimeout(
			advance,
			Math.ceil(1000 - (time.elapsed % 1000)),
		)
		return () => window.clearTimeout(time.timeout)
	}, [running])
	const cue = useEffectEvent(() => {
		if (soundOn) chimes.play(frame.phase, settings.volume)
	})
	const beat = `${frame.set}:${frame.rep}:${frame.phase}:${frame.phase === 'prepare' ? frame.left : 0}`
	useLayoutEffect(() => {
		cue()
	}, [beat])
	const suspend = useEffectEvent(() => {
		pause()
		chimes.close()
		useMovement.setState({ immersive: false })
	})
	useLayoutEffect(() => {
		const hide = () => {
			if (document.hidden) suspend()
		}
		document.addEventListener('visibilitychange', hide)
		return () => {
			document.removeEventListener('visibilitychange', hide)
			suspend()
		}
	}, [])
	return { frame, running, active, toggle, end, enableSound, audioError }
}
