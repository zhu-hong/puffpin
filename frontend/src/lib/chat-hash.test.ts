import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { hashFileSha256 } from './chat-hash'

type Handler<T> = ((event: T) => void) | null

class FakeWorker {
	static instances: FakeWorker[] = []
	static failPostMessage = false

	onmessage: Handler<{ data: unknown }> = null
	onerror: Handler<{ error?: unknown; message?: string }> = null
	postMessage = vi.fn(() => {
		if (FakeWorker.failPostMessage) {
			throw new Error('cannot clone file')
		}
	})
	terminate = vi.fn()

	constructor() {
		FakeWorker.instances.push(this)
	}

	// 测试里用 worker.onmessage?.({ data }) 直接模拟 worker 的回包。
	reply(data: unknown): void {
		this.onmessage?.({ data })
	}
}

function file() {
	return { size: 3, chunks: [new Blob(['abc'])] }
}

beforeEach(() => {
	FakeWorker.instances = []
	FakeWorker.failPostMessage = false
	vi.stubGlobal('Worker', FakeWorker)
})

afterEach(() => {
	vi.unstubAllGlobals()
})

describe('hashFileSha256', () => {
	it('收到 progress 和 done 后 resolve 并终止 worker', async () => {
		const onProgress = vi.fn()
		const promise = hashFileSha256(file(), { onProgress })
		const worker = FakeWorker.instances.at(-1)

		expect(worker?.postMessage).toHaveBeenCalledOnce()
		worker?.reply({ type: 'progress', loaded: 2, total: 3 })
		worker?.reply({ type: 'done', hash: 'deadbeef' })

		await expect(promise).resolves.toBe('deadbeef')
		expect(onProgress).toHaveBeenCalledWith(2, 3)
		expect(worker?.terminate).toHaveBeenCalledOnce()
	})

	it('signal 已经取消时不创建 worker 并抛 aborted', async () => {
		const controller = new AbortController()
		controller.abort()

		await expect(
			hashFileSha256(file(), { signal: controller.signal }),
		).rejects.toMatchObject({ code: 'aborted' })
		expect(FakeWorker.instances).toHaveLength(0)
	})

	it('取消进行中的哈希会终止 worker 并抛 aborted', async () => {
		const controller = new AbortController()
		const promise = hashFileSha256(file(), { signal: controller.signal })
		const worker = FakeWorker.instances.at(-1)

		controller.abort()

		await expect(promise).rejects.toMatchObject({ code: 'aborted' })
		expect(worker?.terminate).toHaveBeenCalledOnce()
	})

	it('worker 回报 error 时 reject 并终止 worker', async () => {
		const promise = hashFileSha256(file())
		const worker = FakeWorker.instances.at(-1)
		worker?.reply({ type: 'error', message: '读文件失败' })

		await expect(promise).rejects.toThrow('读文件失败')
		expect(worker?.terminate).toHaveBeenCalledOnce()
	})

	it('worker onerror 时 reject 并终止 worker', async () => {
		const promise = hashFileSha256(file())
		const worker = FakeWorker.instances.at(-1)
		worker?.onerror?.({ error: new Error('boom'), message: 'boom' })

		await expect(promise).rejects.toThrow('文件读取失败')
		expect(worker?.terminate).toHaveBeenCalledOnce()
	})

	it('postMessage 抛错时 reject 并终止 worker', async () => {
		const consoleError = vi
			.spyOn(console, 'error')
			.mockImplementation(() => undefined)
		FakeWorker.failPostMessage = true
		const promise = hashFileSha256(file())
		const worker = FakeWorker.instances.at(-1)

		await expect(promise).rejects.toThrow('文件读取失败')
		expect(worker?.terminate).toHaveBeenCalledOnce()
		consoleError.mockRestore()
	})
})
