import { createSHA256 } from 'hash-wasm'
import {
	HASH_SAMPLE_BLOCK_SIZE,
	hashPreamble,
	hashRanges,
	usesSampledHash,
} from './chat-hash-plan'

type HashRequest = { chunks: Blob[]; size: number }

type WorkerScope = {
	onmessage: ((event: MessageEvent<HashRequest>) => void) | null
	postMessage: (message: unknown) => void
}

const scope = self as unknown as WorkerScope
const PROGRESS_INTERVAL_MS = 100

// 在 Worker 里按哈希规则读取已切好的 16 MiB 分片：小文件全量，大文件只读
// 采样块的头尾整块和中间块的头、中、尾各 4 KiB。避免 8 GiB 的全量哈希占满
// 主线程太久。
scope.onmessage = (event) => {
	const { chunks, size } = event.data
	void (async () => {
		try {
			const ranges = hashRanges(size)
			const totalWork = ranges.reduce(
				(sum, range) => sum + (range.end - range.start),
				0,
			)
			const hasher = await createSHA256()
			hasher.init()
			if (usesSampledHash(size)) {
				hasher.update(hashPreamble(size))
			}
			let done = 0
			let lastReport = 0
			for (const range of ranges) {
				const chunkIndex = Math.floor(range.start / HASH_SAMPLE_BLOCK_SIZE)
				const chunk = chunks[chunkIndex]
				const chunkStart = chunkIndex * HASH_SAMPLE_BLOCK_SIZE
				if (!chunk) {
					throw new Error('文件分片缺失')
				}
				const start = range.start - chunkStart
				const end = range.end - chunkStart
				const region =
					start === 0 && end === chunk.size ? chunk : chunk.slice(start, end)
				const buffer = await region.arrayBuffer()
				if (buffer.byteLength !== range.end - range.start) {
					throw new Error('文件分片大小不合法')
				}
				hasher.update(new Uint8Array(buffer))
				done += buffer.byteLength
				const now = performance.now()
				if (done === totalWork || now - lastReport >= PROGRESS_INTERVAL_MS) {
					lastReport = now
					// 进度按已处理样本占全部样本的比例映射回 file.size，界面
					// 的百分比才不会被「只读不到 0.5% 字节」卡在 0%。
					const loaded =
						totalWork === 0 ? 0 : Math.round((done / totalWork) * size)
					scope.postMessage({ type: 'progress', loaded, total: size })
				}
			}
			const hash = hasher.digest('hex')
			scope.postMessage({ type: 'done', hash })
		} catch (cause) {
			scope.postMessage({
				type: 'error',
				message: cause instanceof Error ? cause.message : '文件读取失败',
			})
		}
	})()
}
