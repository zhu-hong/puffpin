import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, fetchJSON, fetchText } from './http-core'

const encoder = new TextEncoder()

function streamResponse(chunks: Uint8Array[], init?: ResponseInit): Response {
	const body = new ReadableStream<Uint8Array>({
		start(controller) {
			for (const chunk of chunks) {
				controller.enqueue(chunk)
			}
			controller.close()
		},
	})
	return new Response(body, init)
}

describe('fetchJSON signal', () => {
	afterEach(() => {
		vi.unstubAllGlobals()
	})

	it('外部 signal 取消时抛 aborted，不当作超时或网络错误', async () => {
		vi.stubGlobal(
			'fetch',
			(_url: string, init: RequestInit) =>
				new Promise((_resolve, reject) => {
					init.signal?.addEventListener('abort', () => {
						reject(new DOMException('aborted', 'AbortError'))
					})
				}),
		)
		const controller = new AbortController()
		const pending = fetchJSON(
			'http://example.test/slow',
			{},
			{
				signal: controller.signal,
				timeoutMs: 10_000,
			},
		)
		controller.abort()
		await expect(pending).rejects.toMatchObject({
			code: 'aborted',
		})
		await expect(pending).rejects.toBeInstanceOf(ApiError)
	})
})

describe('fetchText', () => {
	afterEach(() => {
		vi.unstubAllGlobals()
	})

	it('分块传输的多字节字符能拼回去', async () => {
		vi.stubGlobal('fetch', () =>
			Promise.resolve(
				streamResponse([
					encoder.encode('a'),
					new Uint8Array([0xe4, 0xb8]),
					new Uint8Array([0xad, 0x62]),
				]),
			),
		)
		await expect(
			fetchText('http://example.test/file.txt', {}, { limitBytes: 1024 }),
		).resolves.toEqual({ text: 'a中b', truncated: false })
	})

	it('正好到上限不算截断，截在多字节中间不产生替换字符', async () => {
		const bytes = encoder.encode('a中')
		vi.stubGlobal('fetch', () => Promise.resolve(streamResponse([bytes])))
		await expect(
			fetchText('http://example.test/file.txt', {}, { limitBytes: 4 }),
		).resolves.toEqual({ text: 'a中', truncated: false })
		const truncated = await fetchText(
			'http://example.test/file.txt',
			{},
			{ limitBytes: 3 },
		)
		expect(truncated).toEqual({ text: 'a', truncated: true })
		expect(truncated.text).not.toContain('\uFFFD')
	})

	it('0 字节是成功空文本', async () => {
		vi.stubGlobal('fetch', () => Promise.resolve(streamResponse([])))
		await expect(
			fetchText('http://example.test/file.txt', {}, { limitBytes: 10 }),
		).resolves.toEqual({ text: '', truncated: false })
	})

	it('404 的错误信封变成带 code 和 message 的 ApiError', async () => {
		vi.stubGlobal('fetch', () =>
			Promise.resolve(
				new Response(
					JSON.stringify({
						error: { code: 'file_not_found', message: '文件不存在或还未就绪' },
					}),
					{
						status: 404,
						headers: { 'Content-Type': 'application/json' },
					},
				),
			),
		)
		await expect(
			fetchText('http://example.test/file.txt', {}, { limitBytes: 10 }),
		).rejects.toMatchObject({
			code: 'file_not_found',
			message: '文件不存在或还未就绪',
			status: 404,
		})
	})

	it('外部 signal 已经取消时抛 aborted', async () => {
		vi.stubGlobal('fetch', (_url: string, init: RequestInit) => {
			if (init.signal?.aborted) {
				return Promise.reject(new DOMException('aborted', 'AbortError'))
			}
			return Promise.reject(new Error('unexpected fetch'))
		})
		const controller = new AbortController()
		controller.abort()
		await expect(
			fetchText(
				'http://example.test/file.txt',
				{},
				{ signal: controller.signal, limitBytes: 10 },
			),
		).rejects.toMatchObject({ code: 'aborted' })
	})

	it('410 的错误信封也保留 code、message 和 status', async () => {
		vi.stubGlobal('fetch', () =>
			Promise.resolve(
				new Response(
					JSON.stringify({
						error: { code: 'file_gone', message: '发送方的文件已失效' },
					}),
					{
						status: 410,
						headers: { 'Content-Type': 'application/json' },
					},
				),
			),
		)
		await expect(
			fetchText('http://example.test/file.txt', {}, { limitBytes: 10 }),
		).rejects.toMatchObject({
			code: 'file_gone',
			message: '发送方的文件已失效',
			status: 410,
		})
	})

	it('网络失败抛 network_error', async () => {
		const errorLog = vi.spyOn(console, 'error').mockImplementation(() => {})
		vi.stubGlobal('fetch', () => Promise.reject(new TypeError('network down')))
		await expect(
			fetchText('http://example.test/file.txt', {}, { limitBytes: 10 }),
		).rejects.toMatchObject({
			code: 'network_error',
			message: '网络请求失败',
		})
		errorLog.mockRestore()
	})

	it('读取响应体途中取消也抛 aborted', async () => {
		const controller = new AbortController()
		vi.stubGlobal('fetch', (_url: string, init: RequestInit) => {
			const stream = new ReadableStream<Uint8Array>({
				start(streamController) {
					streamController.enqueue(encoder.encode('a'))
					init.signal?.addEventListener(
						'abort',
						() => {
							streamController.error(new DOMException('aborted', 'AbortError'))
						},
						{ once: true },
					)
				},
			})
			return Promise.resolve(new Response(stream))
		})
		const pending = fetchText(
			'http://example.test/file.txt',
			{},
			{ limitBytes: 10, signal: controller.signal },
		)
		await new Promise((resolve) => setTimeout(resolve, 0))
		controller.abort()
		await expect(pending).rejects.toMatchObject({ code: 'aborted' })
	})
})
