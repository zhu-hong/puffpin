import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { sliceFileChunks } from './chat-hash-plan'

type WorkerMessage =
	| { type: 'progress'; loaded: number; total: number }
	| { type: 'done'; hash: string }
	| { type: 'error'; message: string }

type WorkerEvent = { data: { chunks: Blob[]; size: number } }

type WorkerScope = {
	onmessage: ((event: WorkerEvent) => void) | null
	postMessage: (message: WorkerMessage) => void
}

let scope: WorkerScope
let resolveResult: ((message: WorkerMessage) => void) | null = null

// hashChunks 把 sliceFileChunks 切好的分片直接交给真实 worker，模拟上传时的调用。
function hashChunks(file: Blob, size = file.size): Promise<WorkerMessage> {
	return new Promise((resolve) => {
		resolveResult = resolve
		const { chunks } = sliceFileChunks(file)
		scope.onmessage?.({ data: { chunks, size } })
	})
}

beforeAll(async () => {
	scope = {
		onmessage: null,
		postMessage: (message) => {
			if (message.type !== 'progress') {
				resolveResult?.(message)
			}
		},
	}
	vi.stubGlobal('self', scope)
	await import('./chat-hash-worker')
})

afterAll(() => {
	vi.unstubAllGlobals()
})

describe('chat-hash-worker', () => {
	it('小文件读完整分片，输出全量 SHA-256', async () => {
		await expect(hashChunks(new Blob(['abc']))).resolves.toEqual({
			type: 'done',
			hash: 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad',
		})
	})

	it('空文件输出空输入的 SHA-256', async () => {
		await expect(hashChunks(new Blob())).resolves.toEqual({
			type: 'done',
			hash: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
		})
	})

	it('33,554,433 字节文件从 16 MiB 分片读抽样区间，结果与 Go 固定向量一致', async () => {
		const size = 32 * 1024 * 1024 + 1
		const data = new Uint8Array(size)
		for (let index = 0; index < size; index += 1) {
			data[index] = index % 251
		}
		await expect(hashChunks(new Blob([data]), size)).resolves.toEqual({
			type: 'done',
			hash: 'c948f51245f23797ce39a4e0f95a3b220c876c2e7092a7ed099d8ab02c87cf99',
		})
	}, 20_000)
})
