import type { Episode } from '../core/playlist'
import { injectShadowStyle } from '../shared/shadow-style'
import episodeMenuStyles from './episode-menu.css?inline'
import { selectEpisodes } from './episode-selection'

export interface EpisodeMenu {
	setCurrent(index: number): void
	setLive(live: boolean): void
}

interface MediaMenuElement extends HTMLElement {
	open: boolean
}

interface EpisodeItemSlot {
	element: HTMLElement
	label: HTMLSpanElement
}

const MENU_ID = 'puffpin-episode-menu'
const TRIGGER_ID = 'puffpin-episode-trigger'
/** 总集数超过这个值才显示搜索框。 */
const SEARCH_MIN_EPISODES = 50

export function clearEpisodeMenu(root: ShadowRoot): void {
	root.querySelector(`#${TRIGGER_ID}`)?.remove()
	root.querySelector(`#${MENU_ID}`)?.remove()
	for (const button of root.querySelectorAll('.puffpin-episode-nav-button')) {
		button.remove()
	}
}

/** 上/下一集按钮：跳过一条的图标（三角加竖条），和快退/快进的双箭头区分开。 */
function createNavButton(kind: 'prev' | 'next'): HTMLButtonElement {
	const button = document.createElement('button')
	button.type = 'button'
	button.className = `media-button puffpin-episode-nav-button puffpin-episode-${kind}`
	button.innerHTML =
		kind === 'prev'
			? '<svg viewBox="0 0 18 18" fill="none" aria-hidden="true"><path d="M13.5 4.5 6.5 9l7 4.5V4.5Z" fill="currentColor" stroke="none"/><path d="M4.5 4.5v9" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>'
			: '<svg viewBox="0 0 18 18" fill="none" aria-hidden="true"><path d="M4.5 4.5 11.5 9l-7 4.5V4.5Z" fill="currentColor" stroke="none"/><path d="M13.5 4.5v9" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>'
	return button
}

/**
 * 在 Neutral 的控制条右侧挂一个带搜索的选集菜单。菜单本体、定位和
 * 外部点击仍交给 v10 的 media-menu；这里只控制渲染哪些条目。
 */
export function mountEpisodeMenu(
	root: ShadowRoot,
	episodes: Episode[],
	initialIndex: number,
	onSelect: (index: number) => void,
): EpisodeMenu | null {
	const controlsEnd = root.querySelector<HTMLElement>('.video-controls-end')
	if (!controlsEnd) {
		console.warn('找不到播放器控制条，选集菜单未挂载')
		return null
	}

	clearEpisodeMenu(root)
	injectShadowStyle(root, 'data-episode-menu', episodeMenuStyles)

	let currentIndex = initialIndex
	let renderTimer: number | null = null
	let composing = false

	const trigger = document.createElement('button')
	trigger.type = 'button'
	trigger.id = TRIGGER_ID
	trigger.className = 'puffpin-episode-trigger'
	trigger.setAttribute('commandfor', MENU_ID)
	trigger.setAttribute('aria-haspopup', 'menu')
	let label = '选集'
	trigger.innerHTML = `
		<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
			<path d="M4 6h12M4 11h8M4 16h5" />
			<path d="m15 12 4 3-4 3v-6Z" fill="currentColor" stroke="none" />
		</svg>
	`

	const menu = document.createElement('media-menu') as MediaMenuElement
	menu.id = MENU_ID
	menu.className =
		'media-popup media-popup-surface media-menu-popup media-menu-resizable-popup puffpin-episode-menu'
	menu.setAttribute('side', 'top')
	menu.setAttribute('align', 'end')

	const content = document.createElement('media-menu-content')
	content.className = 'media-menu-content'

	const search = document.createElement('input')
	search.type = 'search'
	search.id = 'puffpin-episode-search'
	search.name = 'episode-search'
	search.className = 'puffpin-episode-search'
	search.autocomplete = 'off'
	search.spellcheck = false
	// 集数少时菜单本身就能一眼看完，不显示搜索框。
	const searchEnabled = episodes.length > SEARCH_MIN_EPISODES
	search.hidden = !searchEnabled

	const hint = document.createElement('p')
	hint.className = 'puffpin-episode-hint'

	const list = document.createElement('div')
	list.className = 'puffpin-episode-list'

	content.append(search, hint, list)
	menu.append(content)
	// 放到进度条右侧、设置按钮左侧。
	controlsEnd.prepend(menu)
	controlsEnd.prepend(trigger)

	// 直播时让同步按钮和直播标识紧跟播放键，点播时两者隐藏。
	const prevButton = createNavButton('prev')
	const nextButton = createNavButton('next')

	const controlsStart = root.querySelector<HTMLElement>('.video-controls-start')
	if (!controlsStart) {
		console.warn('找不到播放控制条，上/下一集按钮未挂载')
	} else {
		const playButton = controlsStart.querySelector(
			'.video-controls-play-button',
		)
		if (playButton) {
			playButton.before(prevButton)
			const anchor =
				controlsStart.querySelector('.media-live-button') ?? playButton
			anchor.after(nextButton)
		} else {
			controlsStart.prepend(prevButton, nextButton)
		}
	}

	// 点完导航按钮后把焦点还给播放器：按钮到片头/片尾会隐藏，
	// 焦点留在隐藏按钮上会掉回 body，快捷键就断了。
	const focusStage = () => {
		root.querySelector<HTMLElement>('media-container')?.focus({
			preventScroll: true,
		})
	}
	prevButton.addEventListener('click', () => {
		if (currentIndex > 0) onSelect(currentIndex - 1)
		focusStage()
	})
	nextButton.addEventListener('click', () => {
		if (currentIndex < episodes.length - 1) onSelect(currentIndex + 1)
		focusStage()
	})

	// 固定池子复用节点：过滤时只改文字和 hidden，不增删 item。
	// v10 在 item 重新注册时会重新高亮并抢走输入框焦点，复用节点才稳。
	const pool: EpisodeItemSlot[] = []
	for (let index = 0; index < episodes.length; index += 1) {
		const element = document.createElement('media-menu-item')
		element.className =
			'media-menu-item media-menu-trigger-item puffpin-episode-item'
		element.hidden = true

		const label = document.createElement('span')
		label.className = 'puffpin-episode-name'

		const check = document.createElement('media-icon')
		check.setAttribute('family', 'neutral')
		check.setAttribute('name', 'check')
		check.className = 'media-menu-radio-item-icon puffpin-episode-check'

		element.append(label, check)
		list.append(element)
		pool.push({ element, label })
	}

	list.addEventListener('click', (event) => {
		const target = event.target as Element | null
		const element = target?.closest<HTMLElement>(
			'media-menu-item[data-episode-index]',
		)
		if (!element || element.hidden) return

		const index = Number(element.dataset.episodeIndex)
		if (Number.isInteger(index) && index >= 0) onSelect(index)
	})

	const render = () => {
		const items = selectEpisodes(episodes, search.value)

		for (const [slotIndex, slot] of pool.entries()) {
			const entry = items[slotIndex]
			if (!entry) {
				slot.element.hidden = true
				slot.element.removeAttribute('data-episode-index')
				slot.element.removeAttribute('aria-current')
				continue
			}

			slot.element.hidden = false
			slot.element.dataset.episodeIndex = String(entry.index)
			slot.element.title = entry.episode.name
			slot.label.textContent = entry.episode.name
			if (entry.index === currentIndex) {
				slot.element.setAttribute('aria-current', 'true')
			} else {
				slot.element.removeAttribute('aria-current')
			}
		}

		hint.textContent =
			searchEnabled && items.length === 0 ? `没有匹配的${label}` : ''
		hint.hidden = hint.textContent === ''
	}

	const applyFilter = () => {
		renderTimer = null
		content.scrollTop = 0
		render()
	}

	const queueRender = () => {
		if (renderTimer !== null) window.clearTimeout(renderTimer)
		renderTimer = window.setTimeout(applyFilter, 80)
	}

	search.addEventListener('compositionstart', () => {
		composing = true
	})
	search.addEventListener('compositionend', () => {
		composing = false
		queueRender()
	})
	search.addEventListener('input', () => {
		if (!composing) queueRender()
	})

	// v10 的菜单会把字母键当 typeahead、把方向键当菜单导航并 preventDefault，
	// 不拦住就没法在输入框里输入。上下键自己处理，直接把焦点送进可见列表。
	search.addEventListener('keydown', (event) => {
		if (composing || event.isComposing || event.keyCode === 229) {
			event.stopPropagation()
			return
		}
		if (event.key === 'Escape') {
			event.preventDefault()
			menu.open = false
			trigger.focus()
			return
		}
		// 键盘操作不能选中防抖前的旧结果。
		if (
			renderTimer !== null &&
			(event.key === 'Enter' ||
				event.key === 'ArrowDown' ||
				event.key === 'ArrowUp')
		) {
			window.clearTimeout(renderTimer)
			applyFilter()
		}
		if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
			event.preventDefault()
			event.stopPropagation()
			const visible = list.querySelectorAll<HTMLElement>(
				'media-menu-item:not([hidden])',
			)
			const target = visible[event.key === 'ArrowDown' ? 0 : visible.length - 1]
			target?.focus()
			return
		}
		if (event.key === 'Enter') {
			event.preventDefault()
			event.stopPropagation()
			if (!search.value.trim()) return
			list.querySelector<HTMLElement>('media-menu-item:not([hidden])')?.click()
			return
		}
		event.stopPropagation()
	})

	menu.addEventListener('open-change', (event) => {
		const { open } = (event as CustomEvent<{ open: boolean }>).detail
		composing = false
		if (!open) {
			if (renderTimer !== null) {
				window.clearTimeout(renderTimer)
				renderTimer = null
			}
			return
		}

		search.value = ''
		render()
		// 等 v10 完成打开和初始高亮后，把当前集滚进可视区。滚动容器是
		// v10 的菜单内容（列表本身 overflow: visible），不是 list。
		// 不主动聚焦搜索框，需要搜索时用户自己点。
		window.requestAnimationFrame(() => {
			window.requestAnimationFrame(() => {
				if (!menu.open) return

				const current = list.querySelector<HTMLElement>('[aria-current="true"]')
				if (!current) return

				const contentRect = content.getBoundingClientRect()
				const currentRect = current.getBoundingClientRect()
				const offset = currentRect.top - contentRect.top + content.scrollTop
				content.scrollTop = Math.max(
					0,
					offset - (content.clientHeight - currentRect.height) / 2,
				)
			})
		})
	})

	const setCurrent = (index: number) => {
		const episode = episodes[index]
		if (!episode) return
		currentIndex = index
		trigger.title = `${label}：${episode.name}`
		trigger.setAttribute('aria-label', `${label}，当前 ${episode.name}`)

		for (const { element } of pool) {
			if (element.hidden) continue
			if (Number(element.dataset.episodeIndex) === index) {
				element.setAttribute('aria-current', 'true')
			} else {
				element.removeAttribute('aria-current')
			}
		}

		prevButton.hidden = index <= 0
		nextButton.hidden = index >= episodes.length - 1
	}

	const setLive = (live: boolean) => {
		label = live ? '频道' : '选集'
		search.setAttribute('aria-label', `搜索${label}`)
		for (const [button, text] of [
			[prevButton, live ? '上一频道' : '上一集'],
			[nextButton, live ? '下一频道' : '下一集'],
		] as const) {
			button.title = text
			button.setAttribute('aria-label', text)
		}
		render()
		setCurrent(currentIndex)
	}
	setLive(root.host.hasAttribute('data-live'))
	return { setCurrent, setLive }
}
