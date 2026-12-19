// 请求超时、错误信封和 JSON 解析的公共实现。这里不依赖 React 和 toast：
// 应用侧由 lib/http.ts 负责弹提示，播放器页面自己决定怎么展示。

export const DEFAULT_TIMEOUT_MS = 35_000

// 服务端失败响应的统一信封，见 docs/superpowers/specs 的响应协议。
export type ErrorPayload = {
	error?: { code?: string; message?: string }
}

export type HttpErrorMessages = {
	// 请求超时。
	timeout?: string
	// 网络层失败，例如连不上、跨域被拒。
	network?: string
	// 非 2xx 且响应里没有可用的错误信封时的文案。
	status?: (status: number) => string
}

// ApiError 是所有端点调用唯一会抛的错误类型。code 是响应协议里的稳定分支键，
// message 保证可以直接展示。
export class ApiError extends Error {
	readonly code: string
	readonly status?: number

	constructor(code: string, message: string, status?: number) {
		super(message)
		this.name = 'ApiError'
		this.code = code
		this.status = status
	}
}

const DEFAULT_MESSAGES: Required<HttpErrorMessages> = {
	timeout: '请求超时',
	network: '网络请求失败',
	status: (status) => `请求失败（HTTP ${status}）`,
}

export interface FetchJSONOptions {
	timeoutMs?: number
	messages?: HttpErrorMessages
	// signal 让调用方取消请求，例如上传分片时取消正在传的一片。
	signal?: AbortSignal
}

// fetchJSON 按响应协议处理超时、错误信封和 Content-Type，成功时返回业务对象
// 本身；204 返回 undefined，调用方不用自己判空响应。
export async function fetchJSON<T>(
	url: string,
	init: RequestInit = {},
	options: FetchJSONOptions = {},
): Promise<T> {
	const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS
	const messages = { ...DEFAULT_MESSAGES, ...options.messages }
	const controller = new AbortController()
	let timedOut = false
	const timer = setTimeout(() => {
		timedOut = true
		controller.abort()
	}, timeoutMs)
	const external = options.signal
	const onExternalAbort = () => controller.abort()
	if (external) {
		if (external.aborted) {
			controller.abort()
		} else {
			external.addEventListener('abort', onExternalAbort, { once: true })
		}
	}

	let response: Response
	try {
		response = await fetch(url, { ...init, signal: controller.signal })
	} catch (cause) {
		if (timedOut) {
			console.warn(`请求超时（${timeoutMs}ms）：${url}`, cause)
			throw new ApiError('timeout', messages.timeout)
		}
		if (external?.aborted) {
			throw new ApiError('aborted', '请求已取消')
		}
		console.error(`网络请求失败：${url}`, cause)
		throw new ApiError('network_error', messages.network)
	} finally {
		clearTimeout(timer)
		external?.removeEventListener('abort', onExternalAbort)
	}

	if (!response.ok) {
		let payload: ErrorPayload | undefined
		try {
			payload = (await response.json()) as ErrorPayload
		} catch (cause) {
			console.error(`错误响应不是合法 JSON：${url}`, cause)
			payload = undefined
		}
		if (payload?.error) {
			throw new ApiError(
				payload.error.code || 'unknown_error',
				payload.error.message || messages.status(response.status),
				response.status,
			)
		}
		throw new ApiError(
			'protocol_error',
			messages.status(response.status),
			response.status,
		)
	}

	if (response.status === 204) {
		return undefined as T
	}

	const contentType = response.headers.get('Content-Type') ?? ''
	if (!contentType.includes('application/json')) {
		throw new ApiError(
			'protocol_error',
			`响应不是 JSON（HTTP ${response.status}）`,
			response.status,
		)
	}

	try {
		return (await response.json()) as T
	} catch (cause) {
		console.error(`响应不是合法 JSON：${url}`, cause)
		throw new ApiError(
			'protocol_error',
			`响应不是合法 JSON（HTTP ${response.status}）`,
			response.status,
		)
	}
}

export type TextReadOptions = {
	// 最多读取的字节数；不传时按 1 MiB 处理。
	limitBytes?: number
	timeoutMs?: number
	signal?: AbortSignal
	messages?: HttpErrorMessages
}

export type TextReadResult = {
	text: string
	truncated: boolean
}

const DEFAULT_TEXT_LIMIT_BYTES = 1024 * 1024

// fetchText 按响应协议读取文本前缀。它不要求 JSON，达到字节上限就停止；
// 截断点落在多字节字符中间时不 flush 解码器，避免尾随替换字符。
export async function fetchText(
	url: string,
	init: RequestInit = {},
	options: TextReadOptions = {},
): Promise<TextReadResult> {
	const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS
	const messages = { ...DEFAULT_MESSAGES, ...options.messages }
	const limitBytes = Math.max(
		0,
		Math.floor(options.limitBytes ?? DEFAULT_TEXT_LIMIT_BYTES),
	)
	const controller = new AbortController()
	let timedOut = false
	const timer = setTimeout(() => {
		timedOut = true
		controller.abort()
	}, timeoutMs)
	const external = options.signal
	const onExternalAbort = () => controller.abort()
	if (external) {
		if (external.aborted) {
			controller.abort()
		} else {
			external.addEventListener('abort', onExternalAbort, { once: true })
		}
	}

	try {
		const response = await fetch(url, {
			...init,
			signal: controller.signal,
		})

		if (!response.ok) {
			let payload: ErrorPayload | undefined
			try {
				payload = (await response.json()) as ErrorPayload
			} catch (cause) {
				if (controller.signal.aborted) {
					throw cause
				}
				console.error(`错误响应不是合法 JSON：${url}`, cause)
				payload = undefined
			}
			if (payload?.error) {
				throw new ApiError(
					payload.error.code || 'unknown_error',
					payload.error.message || messages.status(response.status),
					response.status,
				)
			}
			throw new ApiError(
				'protocol_error',
				messages.status(response.status),
				response.status,
			)
		}

		if (response.status === 204) {
			return { text: '', truncated: false }
		}

		if (!response.body) {
			const bytes = new Uint8Array(await response.arrayBuffer())
			const truncated = bytes.byteLength > limitBytes
			const allowed = bytes.subarray(0, limitBytes)
			return {
				text: new TextDecoder('utf-8').decode(allowed, {
					stream: truncated,
				}),
				truncated,
			}
		}

		const reader = response.body.getReader()
		const decoder = new TextDecoder('utf-8')
		const parts: string[] = []
		let total = 0
		let truncated = false
		try {
			while (true) {
				const { done, value } = await reader.read()
				if (done) {
					break
				}
				if (!value || value.byteLength === 0) {
					continue
				}
				const remaining = limitBytes - total
				if (remaining <= 0) {
					truncated = true
					await reader.cancel()
					break
				}
				if (value.byteLength > remaining) {
					parts.push(
						decoder.decode(value.subarray(0, remaining), {
							stream: true,
						}),
					)
					total = limitBytes
					truncated = true
					await reader.cancel()
					break
				}
				parts.push(decoder.decode(value, { stream: true }))
				total += value.byteLength
			}
		} finally {
			reader.releaseLock()
		}
		if (!truncated) {
			parts.push(decoder.decode())
		}
		return { text: parts.join(''), truncated }
	} catch (cause) {
		if (cause instanceof ApiError) {
			throw cause
		}
		if (timedOut) {
			console.warn(`读取超时（${timeoutMs}ms）：${url}`, cause)
			throw new ApiError('timeout', messages.timeout)
		}
		if (external?.aborted) {
			throw new ApiError('aborted', '请求已取消')
		}
		console.error(`读取文本失败：${url}`, cause)
		throw new ApiError('network_error', messages.network)
	} finally {
		clearTimeout(timer)
		external?.removeEventListener('abort', onExternalAbort)
	}
}

export type BlobUploadOptions = {
	// signal 取消上传，XHR 会立刻 abort 并抛 ApiError('aborted')。
	signal?: AbortSignal
	timeoutMs?: number
	// onProgress 报告本次请求已发字节；分片并发时由调用方汇总。
	onProgress?: (loaded: number, total: number) => void
}

// putBlob 用 XHR 发送二进制分片。fetch 没有上传进度，所以分片上传单独走这里，
// 错误仍按响应协议解析成 ApiError。
export function putBlob(
	url: string,
	blob: Blob,
	options: BlobUploadOptions = {},
): Promise<void> {
	const signal = options.signal
	if (signal?.aborted) {
		return Promise.reject(new ApiError('aborted', '请求已取消'))
	}
	return new Promise((resolve, reject) => {
		const xhr = new XMLHttpRequest()
		let settled = false
		const cleanup = () => {
			signal?.removeEventListener('abort', onAbort)
		}
		const settle = (fn: () => void) => {
			if (settled) {
				return
			}
			settled = true
			cleanup()
			fn()
		}
		const onAbort = () => {
			xhr.abort()
		}

		xhr.open('PUT', url)
		xhr.timeout = options.timeoutMs ?? DEFAULT_TIMEOUT_MS
		xhr.setRequestHeader('Content-Type', 'application/octet-stream')
		xhr.upload.onprogress = (event) => {
			if (event.lengthComputable) {
				options.onProgress?.(event.loaded, event.total)
			}
		}
		xhr.onload = () => {
			if (xhr.status >= 200 && xhr.status < 300) {
				settle(resolve)
				return
			}
			let payload: ErrorPayload | undefined
			try {
				payload = JSON.parse(xhr.responseText) as ErrorPayload
			} catch (cause) {
				console.error(`上传错误响应不是合法 JSON：${url}`, cause)
			}
			if (payload?.error) {
				settle(() =>
					reject(
						new ApiError(
							payload?.error?.code || 'unknown_error',
							payload?.error?.message || `请求失败（HTTP ${xhr.status}）`,
							xhr.status,
						),
					),
				)
				return
			}
			settle(() =>
				reject(
					new ApiError(
						'protocol_error',
						`请求失败（HTTP ${xhr.status}）`,
						xhr.status,
					),
				),
			)
		}
		xhr.onerror = () => {
			console.error(`上传网络错误：${url}`, xhr.statusText)
			settle(() => reject(new ApiError('network_error', '网络请求失败')))
		}
		xhr.ontimeout = () => {
			console.warn(`上传超时（${xhr.timeout}ms）：${url}`)
			settle(() => reject(new ApiError('timeout', '请求超时')))
		}
		xhr.onabort = () => {
			settle(() => reject(new ApiError('aborted', '请求已取消')))
		}
		signal?.addEventListener('abort', onAbort, { once: true })
		xhr.send(blob)
	})
}
