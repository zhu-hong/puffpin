import { patchUploadTask, useChatFileStore } from '../chat-file-store'
import { type FileChunks, HASH_SAMPLE_BLOCK_SIZE } from '../chat-hash-plan'
import { ApiError, putUploadBlob, request } from '../http'

const CHUNK_CONCURRENCY = 4
// 每片失败后重试 3 次，退避依次 0.5、1、2 秒。
const RETRY_DELAYS_MS = [500, 1000, 2000]
// 16 MiB 分片在慢速网络上也要给够时间，不能被 35 秒默认超时掐断。
const CHUNK_TIMEOUT_MS = 120_000
// 服务端 complete 要复算内容 hash；大文件虽只读抽样区间，也给足时间。
const COMPLETE_TIMEOUT_MS = 300_000
const PROGRESS_INTERVAL_MS = 100

export type UploadStatus = {
	id: string
	name: string
	size: number
	mime: string
	hash: string
	state: 'uploading' | 'ready'
	chunks: number
	chunkSize: number
	receivedChunks: number[]
}

export type TaskRuntime = {
	file: File
	slices?: FileChunks
	hash?: string
	controller?: AbortController
	cancelled: boolean
}

export function getTask(id: string) {
	return useChatFileStore.getState().uploads.find((task) => task.id === id)
}

export function patchTask(
	id: string,
	patch: Parameters<typeof patchUploadTask>[1],
) {
	if (!getTask(id)) {
		return
	}
	patchUploadTask(id, patch)
}

// createProgressReporter 把高频进度回调压到每 100ms 一次，并保留最后一次的
// flush，避免进度条在任务结束时停在中途。
export function createProgressReporter(update: (loaded: number) => void) {
	let last = 0
	let pending: number | null = null
	let timer: ReturnType<typeof setTimeout> | null = null
	const flushPending = () => {
		timer = null
		if (pending !== null) {
			update(pending)
			pending = null
			last = Date.now()
		}
	}
	return {
		report(loaded: number) {
			const now = Date.now()
			if (now - last >= PROGRESS_INTERVAL_MS) {
				pending = null
				if (timer !== null) {
					clearTimeout(timer)
					timer = null
				}
				update(loaded)
				last = now
				return
			}
			pending = loaded
			if (timer === null) {
				timer = setTimeout(flushPending, PROGRESS_INTERVAL_MS - (now - last))
			}
		},
		flush(loaded: number) {
			pending = null
			if (timer !== null) {
				clearTimeout(timer)
				timer = null
			}
			update(loaded)
			last = Date.now()
		},
		cancel() {
			if (timer !== null) {
				clearTimeout(timer)
				timer = null
			}
			pending = null
		},
	}
}

function abortedError(): ApiError {
	return new ApiError('aborted', '请求已取消')
}

function retryable(error: unknown): boolean {
	if (!(error instanceof ApiError)) {
		return false
	}
	if (error.code === 'timeout' || error.code === 'network_error') {
		return true
	}
	// 507 是磁盘满，重试几次也不会变。
	return (error.status ?? 0) >= 500 && error.status !== 507
}

function wait(ms: number, signal: AbortSignal): Promise<void> {
	return new Promise((resolve, reject) => {
		if (signal.aborted) {
			reject(abortedError())
			return
		}
		let timer: ReturnType<typeof setTimeout>
		const onAbort = () => {
			clearTimeout(timer)
			reject(abortedError())
		}
		timer = setTimeout(() => {
			signal.removeEventListener('abort', onAbort)
			resolve()
		}, ms)
		signal.addEventListener('abort', onAbort, { once: true })
	})
}

async function putChunkWithRetry(
	uploadID: string,
	index: number,
	chunk: Blob,
	signal: AbortSignal,
	onProgress: (loaded: number) => void,
): Promise<void> {
	let attempt = 0
	while (true) {
		if (signal.aborted) {
			throw abortedError()
		}
		try {
			await putUploadBlob(
				`/api/chat/files/${encodeURIComponent(uploadID)}/chunks/${index}`,
				chunk,
				{ signal, timeoutMs: CHUNK_TIMEOUT_MS, onProgress },
			)
			return
		} catch (cause) {
			if (signal.aborted) {
				throw abortedError()
			}
			if (!retryable(cause) || attempt >= RETRY_DELAYS_MS.length) {
				throw cause
			}
			await wait(RETRY_DELAYS_MS[attempt], signal)
			attempt += 1
		}
	}
}

// uploadChunks 并发上传所有缺失分片。已确认的分片加上在途分片已发送字节就是
// 当前进度；任意一片最终失败会中止其它在途请求，任务进入 failed 可重试。
export async function uploadChunks(
	id: string,
	runtime: TaskRuntime,
	status: UploadStatus,
	signal: AbortSignal,
): Promise<void> {
	const slices = runtime.slices
	if (!slices) {
		throw new Error('文件分片缺失')
	}
	const size = slices.size
	const chunkSize = status.chunkSize
	if (
		chunkSize !== HASH_SAMPLE_BLOCK_SIZE ||
		status.chunks !== slices.chunks.length
	) {
		throw new Error('文件分片参数不一致')
	}
	const chunks = slices.chunks
	const lengthOf = (index: number) => chunks[index]?.size ?? 0
	const confirmed = new Set<number>()
	let confirmedLoaded = 0
	for (const index of status.receivedChunks) {
		if (
			Number.isInteger(index) &&
			index >= 0 &&
			index < chunks.length &&
			!confirmed.has(index)
		) {
			confirmed.add(index)
			confirmedLoaded += lengthOf(index)
		}
	}
	const inFlight = new Map<number, number>()
	const reporter = createProgressReporter((loaded) => patchTask(id, { loaded }))
	// 已确认分片的字节数只在确认时累加；进度回调很密，不能再每次遍历
	// confirmed 集合（分片多时会退化成 O(n²)）。
	const totalLoaded = () => {
		let total = confirmedLoaded
		for (const loaded of inFlight.values()) {
			total += loaded
		}
		return Math.min(size, total)
	}

	patchTask(id, {
		state: 'uploading',
		loaded: totalLoaded(),
		error: undefined,
	})
	const missing: number[] = []
	for (let index = 0; index < chunks.length; index += 1) {
		if (!confirmed.has(index)) {
			missing.push(index)
		}
	}
	if (missing.length === 0) {
		reporter.flush(totalLoaded())
		reporter.cancel()
		return
	}

	let cursor = 0
	const worker = async () => {
		while (true) {
			if (signal.aborted) {
				throw abortedError()
			}
			const index = missing[cursor]
			cursor += 1
			if (index === undefined) {
				return
			}
			const chunk = chunks[index]
			if (!chunk) {
				throw new Error('文件分片缺失')
			}
			if (!inFlight.has(index)) {
				inFlight.set(index, 0)
			}
			await putChunkWithRetry(status.id, index, chunk, signal, (loaded) => {
				// 重试从头再报进度时保留该分片已到达过的最大值，进度条不回退。
				inFlight.set(
					index,
					Math.max(inFlight.get(index) ?? 0, Math.min(loaded, lengthOf(index))),
				)
				reporter.report(totalLoaded())
			})
			confirmed.add(index)
			confirmedLoaded += lengthOf(index)
			inFlight.delete(index)
			reporter.flush(totalLoaded())
		}
	}
	const workers = Array.from(
		{ length: Math.min(CHUNK_CONCURRENCY, missing.length) },
		() => worker(),
	)
	try {
		await Promise.all(workers)
	} catch (cause) {
		// 让同文件的其它分片立刻停下；runtime.cancelled 才代表用户取消。
		runtime.controller?.abort()
		throw cause
	} finally {
		reporter.cancel()
	}
}

export async function completeUpload(
	uploadID: string,
	signal: AbortSignal,
): Promise<void> {
	let attempt = 0
	while (true) {
		if (signal.aborted) {
			throw abortedError()
		}
		try {
			await request<unknown>(
				`/api/chat/files/${encodeURIComponent(uploadID)}/complete`,
				{ method: 'POST' },
				{ silent: true, signal, timeoutMs: COMPLETE_TIMEOUT_MS },
			)
			return
		} catch (cause) {
			if (signal.aborted) {
				throw abortedError()
			}
			// complete 是幂等的：超时或 5xx 时自动重试，不必让用户手动点。
			if (!retryable(cause) || attempt >= RETRY_DELAYS_MS.length) {
				throw cause
			}
			await wait(RETRY_DELAYS_MS[attempt], signal)
			attempt += 1
		}
	}
}
