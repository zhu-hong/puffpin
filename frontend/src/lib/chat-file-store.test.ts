import { beforeEach, describe, expect, it } from 'vitest'
import { type UploadTask, useChatFileStore } from './chat-file-store'

function uploadTask(id: string): UploadTask {
	return {
		id,
		uploadId: null,
		name: `${id}.bin`,
		size: 100,
		mime: 'application/octet-stream',
		lastModified: 0,
		state: 'uploading',
		loaded: 0,
	}
}

describe('useChatFileStore', () => {
	beforeEach(() => {
		useChatFileStore.setState({ uploads: [], downloads: {} })
	})

	it('patchUpload 只替换目标任务，其它任务保持引用不变', () => {
		const first = uploadTask('a')
		const second = uploadTask('b')
		useChatFileStore.setState({ uploads: [first, second] })

		useChatFileStore.getState().patchUpload('a', { loaded: 10 })

		const [nextFirst, nextSecond] = useChatFileStore.getState().uploads
		expect(nextFirst.loaded).toBe(10)
		expect(nextFirst).not.toBe(first)
		expect(nextSecond).toBe(second)
	})
})
