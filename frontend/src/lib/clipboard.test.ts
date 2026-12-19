import { afterEach, describe, expect, it, vi } from 'vitest'
import { copyText } from './clipboard'

const { setText } = vi.hoisted(() => ({ setText: vi.fn() }))

vi.mock('@wailsio/runtime', () => ({
	Clipboard: { SetText: setText },
}))

function stubSelectionCopy(execResult: boolean) {
	const range = {}
	const selection = {
		rangeCount: 1,
		getRangeAt: vi.fn(() => range),
		removeAllRanges: vi.fn(),
		addRange: vi.fn(),
	}
	const textarea = {
		value: '',
		style: {},
		setAttribute: vi.fn(),
		select: vi.fn(),
		setSelectionRange: vi.fn(),
		remove: vi.fn(),
	}
	const append = vi.fn()
	const execCommand = vi.fn(() => execResult)
	vi.stubGlobal('document', {
		activeElement: null,
		body: { append },
		getSelection: () => selection,
		createElement: () => textarea,
		execCommand,
	})
	return { range, selection, textarea, append, execCommand }
}

afterEach(() => {
	vi.unstubAllGlobals()
	vi.restoreAllMocks()
	setText.mockReset()
})

describe('copyText', () => {
	it('浏览器里用 navigator.clipboard 写入完整原文', async () => {
		vi.stubGlobal('hasWails', false)
		const writeText = vi.fn(async () => {})
		vi.stubGlobal('navigator', { clipboard: { writeText } })

		await copyText('第一行\n第二行')

		expect(writeText).toHaveBeenCalledTimes(1)
		expect(writeText).toHaveBeenCalledWith('第一行\n第二行')
	})

	it('Wails 环境优先用运行时剪贴板', async () => {
		vi.stubGlobal('hasWails', true)
		setText.mockResolvedValue(undefined)
		const writeText = vi.fn(async () => {})
		vi.stubGlobal('navigator', { clipboard: { writeText } })

		await copyText('原文')

		expect(setText).toHaveBeenCalledTimes(1)
		expect(setText).toHaveBeenCalledWith('原文')
		expect(writeText).not.toHaveBeenCalled()
	})

	it('Wails 运行时失败后改用浏览器剪贴板', async () => {
		vi.stubGlobal('hasWails', true)
		setText.mockRejectedValue(new Error('bridge failed'))
		const writeText = vi.fn(async () => {})
		vi.stubGlobal('navigator', { clipboard: { writeText } })
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})

		await copyText('原文')

		expect(writeText).toHaveBeenCalledWith('原文')
		expect(warn).toHaveBeenCalled()
	})

	it('没有异步剪贴板时用 execCommand 复制并恢复选区', async () => {
		vi.stubGlobal('hasWails', false)
		vi.stubGlobal('navigator', {})
		const env = stubSelectionCopy(true)

		await copyText('要复制的原文')

		expect(env.execCommand).toHaveBeenCalledWith('copy')
		expect(env.textarea.value).toBe('要复制的原文')
		expect(env.textarea.select).toHaveBeenCalled()
		expect(env.append).toHaveBeenCalledWith(env.textarea)
		expect(env.textarea.remove).toHaveBeenCalled()
		expect(env.selection.removeAllRanges).toHaveBeenCalled()
		expect(env.selection.addRange).toHaveBeenCalledWith(env.range)
	})

	it('浏览器剪贴板失败且 execCommand 也失败时抛错', async () => {
		vi.stubGlobal('hasWails', false)
		const writeText = vi.fn(async () => {
			throw new Error('denied')
		})
		vi.stubGlobal('navigator', { clipboard: { writeText } })
		const env = stubSelectionCopy(false)
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})

		await expect(copyText('原文')).rejects.toThrow('浏览器不支持写入剪贴板')

		expect(env.textarea.remove).toHaveBeenCalled()
		expect(warn).toHaveBeenCalled()
	})
})
