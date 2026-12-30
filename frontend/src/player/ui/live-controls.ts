import { liveTarget } from '../core/live-target'
import { isLiveStream, video } from '../core/playback'
import { injectShadowStyle } from '../shared/shadow-style'
import styles from './live-controls.css?inline'

export function mountLiveControls(
	root: ShadowRoot,
	onModeChange: (live: boolean) => void,
) {
	const play = root.querySelector('.video-controls-play-button')
	if (!play) throw new Error('找不到播放器直播控件的挂载位置')
	injectShadowStyle(root, 'data-live-controls', styles)
	const syncButton = document.createElement('button')
	syncButton.type = 'button'
	syncButton.className = 'media-button puffpin-live-sync'
	syncButton.setAttribute('aria-label', '同步到最新')
	syncButton.innerHTML =
		'<svg class="media-button-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 10a9 9 0 1 1 1 7M3 4v6h6"/></svg>'
	const badge = document.createElement('button')
	badge.type = 'button'
	badge.className = 'media-button media-live-button'
	badge.textContent = '直播'
	badge.setAttribute('aria-label', '直播，同步到最新')
	play.after(syncButton, badge)
	const vodActions = root.querySelectorAll(
		'media-gesture[action="seekStep"], media-hotkey:is([action="seekStep"], [action="seekToPercent"], [action="speedUp"], [action="speedDown"])',
	)
	let live = false
	let pending = false
	let request = 0
	let lastStatus: string | undefined

	function refresh() {
		if (!live) return
		const target = liveTarget(video.seekable, video.liveEdgeStart)
		const syncing = pending || video.seeking
		const current =
			!syncing &&
			target !== null &&
			!video.paused &&
			video.currentTime >= target - 1
		const status = syncing
			? '同步中'
			: current
				? '已是最新'
				: target === null
					? '暂不可用'
					: ''
		if (lastStatus === status) return
		lastStatus = status
		badge.toggleAttribute('data-live-edge', current)
		syncButton.disabled = badge.disabled = syncing || current || target === null
		syncButton.title = badge.title = status || '同步到最新'
	}

	async function sync() {
		if (!live || pending) return
		// 直播窗口持续移动，点击时重新计算目标。
		const target = liveTarget(video.seekable, video.liveEdgeStart)
		if (target === null) return
		const id = ++request
		pending = true
		badge.textContent = '直播'
		refresh()
		try {
			if (video.currentTime < target) video.currentTime = target
			if (video.paused) await video.play()
		} catch (error) {
			if (id !== request) return
			console.error('同步直播失败', error)
			badge.textContent = '同步失败，重试'
		} finally {
			if (id === request) {
				pending = false
				refresh()
			}
		}
	}
	for (const button of [syncButton, badge]) {
		button.addEventListener('click', () => {
			button.blur()
			void sync()
		})
	}

	function updateMode() {
		const next = isLiveStream()
		if (live !== next) {
			live = next
			lastStatus = undefined
			root.host.toggleAttribute('data-live', live)
			for (const action of vodActions) action.toggleAttribute('disabled', live)
			if (live) video.playbackRate = 1
			onModeChange(live)
		}
		refresh()
	}
	video.addEventListener('loadstart', () => {
		request++
		pending = false
		badge.textContent = '直播'
		updateMode()
	})
	for (const type of [
		'loadedmetadata',
		'durationchange',
		'streamtypechange',
		'emptied',
	])
		video.addEventListener(type, updateMode)
	for (const type of [
		'timeupdate',
		'progress',
		'pause',
		'play',
		'seeking',
		'seeked',
	])
		video.addEventListener(type, refresh)
	updateMode()
}
