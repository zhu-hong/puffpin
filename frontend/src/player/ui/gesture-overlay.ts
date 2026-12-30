import { injectShadowStyle } from '../shared/shadow-style'
import styles from './gesture-overlay.css?inline'

function clock(seconds: number) {
	const total = Math.floor(seconds)
	const hours = Math.floor(total / 3600)
	const minutes = String(Math.floor(total / 60) % 60).padStart(2, '0')
	return `${hours ? `${hours}:` : ''}${minutes}:${String(total % 60).padStart(2, '0')}`
}

export function mountGestureOverlay(root: ShadowRoot, stage: HTMLElement) {
	injectShadowStyle(root, 'data-gesture-styles', styles)
	const lock = document.createElement('button')
	lock.type = 'button'
	lock.className = 'gesture-lock'
	lock.hidden = true
	lock.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="4" y="10" width="16" height="12" rx="2"/><path d="M12 15v2M7 10V7a5 5 0 0 1 10 0"/><path class="shackle" d="M17 7v3"/></svg>`
	const hud = document.createElement('div')
	hud.className = 'gesture-hud'
	hud.hidden = true
	const label = document.createElement('span')
	const value = document.createElement('strong')
	const track = document.createElement('div')
	const fill = document.createElement('div')
	track.append(fill)
	const hint = document.createElement('small')
	hud.append(label, value, track, hint)
	stage.append(lock, hud)
	let timer: number | undefined
	function show(
		mode: string,
		text: string,
		reading = '',
		fraction = 0,
		help = '',
	) {
		window.clearTimeout(timer)
		if (hud.dataset.mode !== mode) hud.dataset.mode = mode
		if (label.textContent !== text) label.textContent = text
		if (value.textContent !== reading) value.textContent = reading
		if (hint.textContent !== help) hint.textContent = help
		fill.style.transform =
			mode === 'seek' ? `scaleX(${fraction})` : `scaleY(${fraction})`
		hud.hidden = false
	}
	function hide() {
		window.clearTimeout(timer)
		hud.hidden = true
	}
	return {
		lock,
		hide,
		fade() {
			timer = window.setTimeout(hide, 600)
		},
		seek(
			time: number,
			duration: number,
			target: number,
			cancel: boolean,
			down: boolean,
		) {
			const delta = target - time
			show(
				'seek',
				cancel
					? '松手取消'
					: `${delta < 0 ? '快退' : '快进'} ${clock(Math.abs(delta))}`,
				`${clock(target)} / ${clock(duration)}`,
				target / duration,
				cancel ? '移回继续调节' : down ? '下滑取消' : '上滑取消',
			)
		},
		level(mode: 'brightness' | 'volume', amount: number) {
			show(
				mode,
				mode === 'brightness' ? '亮度' : '音量',
				`${Math.round(amount * 100)}%`,
				amount,
			)
		},
		message(text: string) {
			show('message', text)
		},
	}
}
