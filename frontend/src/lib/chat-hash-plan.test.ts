import { createSHA256 } from 'hash-wasm'
import { describe, expect, it } from 'vitest'
import {
	HASH_SAMPLE_BLOCK_SIZE,
	HASH_SAMPLE_SIZE,
	hashPreamble,
	hashRanges,
	hashReadBytes,
	SAMPLED_HASH_THRESHOLD,
	sliceFileChunks,
	usesSampledHash,
} from './chat-hash-plan'

describe('chat-hash-plan', () => {
	it('按 32 MiB 阈值切换全量和抽样', () => {
		expect(usesSampledHash(0)).toBe(false)
		expect(usesSampledHash(SAMPLED_HASH_THRESHOLD)).toBe(false)
		expect(usesSampledHash(SAMPLED_HASH_THRESHOLD + 1)).toBe(true)
		expect(HASH_SAMPLE_BLOCK_SIZE).toBe(16 * 1024 * 1024)
		expect(hashRanges(SAMPLED_HASH_THRESHOLD)).toHaveLength(2)
		expect(
			hashRanges(SAMPLED_HASH_THRESHOLD).every(
				(range) => range.end - range.start === HASH_SAMPLE_BLOCK_SIZE,
			),
		).toBe(true)
	})

	it('大文件只采样头尾整块与每个中间块的头中尾', () => {
		const size = SAMPLED_HASH_THRESHOLD + 1
		const ranges = hashRanges(size)
		expect(ranges).toHaveLength(1 + 3 + 1)
		expect(ranges[0]).toEqual({ start: 0, end: HASH_SAMPLE_BLOCK_SIZE })
		expect(ranges[1]).toEqual({
			start: HASH_SAMPLE_BLOCK_SIZE,
			end: HASH_SAMPLE_BLOCK_SIZE + HASH_SAMPLE_SIZE,
		})
		expect(ranges[2]).toEqual({
			start:
				HASH_SAMPLE_BLOCK_SIZE +
				HASH_SAMPLE_BLOCK_SIZE / 2 -
				HASH_SAMPLE_SIZE / 2,
			end:
				HASH_SAMPLE_BLOCK_SIZE +
				HASH_SAMPLE_BLOCK_SIZE / 2 +
				HASH_SAMPLE_SIZE / 2,
		})
		expect(ranges[3]).toEqual({
			start: HASH_SAMPLE_BLOCK_SIZE * 2 - HASH_SAMPLE_SIZE,
			end: HASH_SAMPLE_BLOCK_SIZE * 2,
		})
		expect(ranges[ranges.length - 1]).toEqual({
			start: SAMPLED_HASH_THRESHOLD,
			end: size,
		})
		expect(hashReadBytes(size)).toBe(16_789_505)
		let previousEnd = 0
		for (const range of ranges) {
			expect(range.start).toBeGreaterThanOrEqual(previousEnd)
			expect(range.end).toBeLessThanOrEqual(size)
			expect(range.end).toBeGreaterThan(range.start)
			previousEnd = range.end
		}
		expect(hashReadBytes(36 * 1024 * 1024)).toBe(20_983_808)
	})

	it('小文件范围覆盖完整内容', () => {
		const size = 10_000_003
		const ranges = hashRanges(size)
		expect(ranges[0]).toEqual({ start: 0, end: size })
		expect(ranges[ranges.length - 1].end).toBe(size)
		expect(hashReadBytes(size)).toBe(size)
		expect(hashRanges(0)).toEqual([])
		expect(hashReadBytes(0)).toBe(0)
	})

	it('抽样哈希 preamble 与 Go 端一致', () => {
		const preamble = hashPreamble(33_554_433)
		expect(new TextDecoder().decode(preamble.slice(0, -8))).toBe(
			'puffpin-sampled-sha256\n',
		)
		expect(
			new DataView(preamble.buffer).getBigUint64(preamble.length - 8, false),
		).toBe(33_554_433n)
	})

	it('跨语言固定向量与 Go 的 TestSampledHashVector 一致', async () => {
		const size = SAMPLED_HASH_THRESHOLD + 1
		const data = new Uint8Array(size)
		for (let index = 0; index < size; index += 1) {
			data[index] = index % 251
		}
		const hasher = await createSHA256()
		hasher.init()
		hasher.update(hashPreamble(size))
		for (const range of hashRanges(size)) {
			hasher.update(data.subarray(range.start, range.end))
		}
		expect(hasher.digest('hex')).toBe(
			'c948f51245f23797ce39a4e0f95a3b220c876c2e7092a7ed099d8ab02c87cf99',
		)
	}, 10_000)

	it('按分片大小只切一次，空文件返回空数组', () => {
		const content = new Blob(['abcdefghij'])
		const { size, chunks } = sliceFileChunks(content, 4)
		expect(size).toBe(10)
		expect(chunks.map((chunk) => chunk.size)).toEqual([4, 4, 2])
		expect(sliceFileChunks(new Blob(), 4)).toEqual({ size: 0, chunks: [] })
	})
})
