import { type HlsVideo, isLiveStream } from '../core/playback'
import { mountGestureOverlay } from './gesture-overlay'
import { isNoticeError } from './notice'
import { type SeekOrigin, seekPreview } from './seek-preview'

export interface GestureStore {
	state: {
		controlsVisible: boolean
		toggleControls(show?: boolean): void
		seek(time: number): void
	}
	subscribe(callback: () => void): () => void
}

const DOUBLE_TAP_MS = 250
const HOLD_MS = 400
const HOLD_RATE = 2

interface Touch extends SeekOrigin {
	left: number
	top: number
	id: number
	at: number
	mode: 'pending' | 'seek' | 'brightness' | 'volume' | 'hold' | 'ignored'
	level: number
	rate: number
}

function tapZone({ x, width }: SeekOrigin) {
	return Math.floor((x * 3) / width)
}

export function mountTouchGestures(
	root: ShadowRoot,
	stage: HTMLElement,
	video: HlsVideo,
	store: GestureStore,
	fullscreen: () => void,
	menuOpen: () => boolean,
) {
	const host = root.host as HTMLElement
	const hud = mountGestureOverlay(root, stage)
	const lock = hud.lock
	let touch: Touch | null = null
	let lastTap: Touch | null = null
	let holdTimer: number | undefined
	let tapTimer: number | undefined
	let lockTimer: number | undefined
	let brightness = 1
	let claimedTouch = false
	let locked = false
	let touchDevice = matchMedia('(any-pointer: coarse)').matches
	let reveal = false

	function syncLock() {
		const visible = locked
			? reveal
			: touchDevice &&
				store.state.controlsVisible &&
				!video.ended &&
				!isNoticeError() &&
				video.readyState > 0 &&
				!menuOpen() &&
				(!touch || touch.mode === 'pending')
		if (lock.hidden === visible) lock.hidden = !visible
	}
	function showUnlock() {
		reveal = true
		syncLock()
		window.clearTimeout(lockTimer)
		lockTimer = window.setTimeout(() => {
			reveal = false
			syncLock()
		}, 3000)
	}
	function clearTap() {
		window.clearTimeout(tapTimer)
		lastTap = null
	}
	function finish() {
		window.clearTimeout(holdTimer)
		const current = touch
		touch = null
		if (current?.mode === 'hold' && video.playbackRate === HOLD_RATE)
			video.playbackRate = current.rate
		syncLock()
	}
	function cancel() {
		clearTap()
		finish()
		hud.hide()
	}
	function setLocked(next: boolean) {
		cancel()
		locked = next
		reveal = false
		window.clearTimeout(lockTimer)
		host.toggleAttribute('data-locked', locked)
		lock.setAttribute('aria-label', locked ? '解锁' : '锁屏')
		lock.blur()
		store.state.toggleControls(!locked)
		syncLock()
	}
	lock.setAttribute('aria-label', '锁屏')
	lock.addEventListener('click', (event) => {
		event.stopPropagation()
		setLocked(!locked)
	})
	let visible = store.state.controlsVisible
	store.subscribe(() => {
		if (visible === store.state.controlsVisible) return
		visible = store.state.controlsVisible
		syncLock()
	})
	syncLock()

	function tap(current: Touch, event: PointerEvent) {
		const previous = lastTap
		clearTap()
		const zone = tapZone(current)
		if (
			previous &&
			event.timeStamp - previous.at <= DOUBLE_TAP_MS &&
			zone === tapZone(previous) &&
			Math.hypot(current.x - previous.x, current.y - previous.y) <= 32
		) {
			if (zone === 1) fullscreen()
			else if (!isLiveStream())
				store.state.seek(video.currentTime + (zone === 0 ? -10 : 10))
			return
		}
		current.at = event.timeStamp
		lastTap = current
		tapTimer = window.setTimeout(() => {
			lastTap = null
			if (!menuOpen()) store.state.toggleControls()
		}, DOUBLE_TAP_MS)
	}

	// 只截获画面上的触摸；菜单滚动、控件和系统边缘手势不参与识别。
	host.addEventListener(
		'pointerdown',
		(event) => {
			if (event.pointerType !== 'touch') return
			touchDevice = true
			if (!event.isPrimary) {
				if (touch) event.stopPropagation()
				cancel()
				return
			}
			claimedTouch = false
			const path = event.composedPath()
			if (
				path.includes(lock) ||
				menuOpen() ||
				(!path.includes(video) &&
					path[0] !== stage &&
					!(path[0] instanceof Element && path[0].closest('media-poster')))
			)
				return
			const rect = stage.getBoundingClientRect()
			const x = event.clientX - rect.left
			if (x < 16 || x > rect.width - 16) return
			claimedTouch = true
			event.stopPropagation()
			const current: Touch = {
				id: event.pointerId,
				at: event.timeStamp,
				x,
				y: event.clientY - rect.top,
				left: rect.left,
				top: rect.top,
				width: rect.width,
				height: rect.height,
				time: video.currentTime,
				duration: video.duration,
				mode: 'pending',
				level: 0,
				rate: 0,
			}
			touch = current
			syncLock()
			if (
				locked ||
				isLiveStream() ||
				video.paused ||
				video.playbackRate >= HOLD_RATE
			)
				return
			holdTimer = window.setTimeout(() => {
				if (isLiveStream() || video.paused || video.playbackRate >= HOLD_RATE)
					return
				clearTap()
				current.mode = 'hold'
				current.rate = video.playbackRate
				video.playbackRate = HOLD_RATE
				syncLock()
				hud.message(`${HOLD_RATE.toFixed(1)}× 播放中`)
			}, HOLD_MS)
		},
		true,
	)

	function move(current: Touch, event: PointerEvent, release: boolean) {
		if (current.mode === 'hold' || current.mode === 'ignored') return
		const x = event.clientX - current.left
		const y = event.clientY - current.top
		const dx = x - current.x
		const dy = y - current.y
		if (current.mode === 'pending') {
			if (Math.hypot(dx, dy) <= 10) return
			window.clearTimeout(holdTimer)
			clearTap()
			if (locked) {
				current.mode = 'ignored'
				return
			}
			if (Math.abs(dx) > Math.abs(dy)) {
				current.mode =
					Number.isFinite(current.duration) &&
					current.duration > 0 &&
					!isLiveStream() &&
					video.seekable.length > 0
						? 'seek'
						: 'ignored'
			} else {
				current.mode = current.x < current.width / 2 ? 'brightness' : 'volume'
				current.level =
					current.mode === 'brightness'
						? brightness
						: video.muted
							? 0
							: video.volume
			}
			syncLock()
		}
		if (current.mode === 'ignored') return
		if (current.mode === 'seek') {
			const { target, cancel, down } = seekPreview(current, x, y)
			if (!release)
				hud.seek(current.time, current.duration, target, cancel, down)
			else if (!cancel && target !== current.time) store.state.seek(target)
			return
		}
		const level = Math.min(
			1,
			Math.max(0, current.level - dy / (current.height * 0.6)),
		)
		if (current.mode === 'brightness') {
			brightness = Math.max(0.1, level)
			stage.style.setProperty('--gesture-dim', String(1 - brightness))
			hud.level('brightness', brightness)
		} else {
			video.volume = level
			if (Math.abs(video.volume - level) > 0.001) {
				hud.message('请使用设备音量键')
				return
			}
			video.muted = level === 0
			hud.level('volume', video.volume)
		}
	}
	host.addEventListener(
		'pointermove',
		(event) => {
			if (touch?.id !== event.pointerId) return
			event.stopPropagation()
			move(touch, event, false)
		},
		true,
	)
	host.addEventListener(
		'pointerup',
		(event) => {
			if (event.pointerType !== 'touch' || !claimedTouch) return
			event.stopPropagation()
			if (touch?.id !== event.pointerId) return
			const current = touch
			move(current, event, true)
			finish()
			if (current.mode === 'volume' || current.mode === 'brightness') hud.fade()
			else hud.hide()
			if (current.mode !== 'pending' || event.timeStamp - current.at > HOLD_MS)
				return
			if (locked) showUnlock()
			else tap(current, event)
		},
		true,
	)
	// 防止松手后生成鼠标点击，误触刚出现的控件；不影响按钮自身的点击。
	host.addEventListener(
		'touchend',
		(event) => {
			if (!claimedTouch || event.touches.length) return
			claimedTouch = false
			if (event.cancelable) event.preventDefault()
		},
		{ capture: true, passive: false },
	)
	host.addEventListener('pointercancel', cancel, true)
	host.addEventListener(
		'contextmenu',
		(event) => {
			if (touch || locked) {
				event.preventDefault()
				event.stopPropagation()
			}
		},
		true,
	)
	// 锁屏时也挡住混合设备的鼠标和皮肤热键，保留退出全屏和窗口操作。
	for (const type of ['pointerdown', 'pointerup', 'click'] as const) {
		host.addEventListener(
			type,
			(event) => {
				if (!locked || event.composedPath().includes(lock)) return
				event.stopImmediatePropagation()
				if (type === 'click') showUnlock()
			},
			true,
		)
	}
	host.addEventListener(
		'keydown',
		(event) => {
			if (
				locked &&
				event.key !== 'Escape' &&
				!event.composedPath().includes(lock)
			)
				event.stopPropagation()
		},
		true,
	)
	window.addEventListener('blur', cancel)
	window.addEventListener('pagehide', cancel)
	document.addEventListener('visibilitychange', cancel)
	video.addEventListener('loadstart', cancel)
	video.addEventListener('streamtypechange', cancel)
	video.addEventListener('loadedmetadata', syncLock)
	video.addEventListener('pause', () => {
		if (touch?.mode === 'hold') cancel()
	})
	function reset() {
		if (locked) setLocked(false)
		else cancel()
	}
	video.addEventListener('ended', reset)
	video.addEventListener('error', reset)
	document.addEventListener('player-error', reset)
}
