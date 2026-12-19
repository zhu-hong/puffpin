// 写入系统剪贴板：Wails 窗口优先走运行时，普通浏览器用 Async Clipboard API，
// 局域网 HTTP 页面没有该 API 时退回 execCommand。
export async function copyText(text: string): Promise<void> {
	if (typeof hasWails !== 'undefined' && hasWails) {
		try {
			const { Clipboard } = await import('@wailsio/runtime')
			await Clipboard.SetText(text)
			return
		} catch (cause) {
			console.warn('Wails 剪贴板写入失败，改用浏览器剪贴板', cause)
		}
	}
	const clipboard = navigator.clipboard as Clipboard | undefined
	if (clipboard?.writeText) {
		try {
			await clipboard.writeText(text)
			return
		} catch (cause) {
			console.warn('浏览器剪贴板写入失败，改用选中文本复制', cause)
		}
	}
	if (!copyBySelection(text)) {
		throw new Error('浏览器不支持写入剪贴板')
	}
}

function copyBySelection(text: string): boolean {
	if (
		typeof document === 'undefined' ||
		typeof document.execCommand !== 'function'
	) {
		return false
	}
	const active = document.activeElement as HTMLElement | null
	const selection = document.getSelection()
	const ranges = selection
		? Array.from({ length: selection.rangeCount }, (_, index) =>
				selection.getRangeAt(index),
			)
		: []
	const textarea = document.createElement('textarea')
	textarea.value = text
	textarea.readOnly = true
	textarea.tabIndex = -1
	textarea.style.position = 'fixed'
	textarea.style.top = '0'
	textarea.style.left = '0'
	textarea.style.opacity = '0'
	textarea.style.pointerEvents = 'none'
	document.body.append(textarea)
	try {
		textarea.select()
		textarea.setSelectionRange(0, text.length)
		return document.execCommand('copy')
	} finally {
		textarea.remove()
		active?.focus?.({ preventScroll: true })
		if (selection) {
			selection.removeAllRanges()
			for (const range of ranges) {
				selection.addRange(range)
			}
		}
	}
}
