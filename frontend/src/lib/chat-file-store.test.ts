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

	it('移除任务后到达的进度不触发更新', () => {
		const store = useChatFileStore.getState()
		store.addUpload(uploadTask('a'))
		store.removeUpload('a')
		const before = useChatFileStore.getState()
		store.patchUpload('a', { loaded: 10 })
		expect(useChatFileStore.getState()).toBe(before)
	})

	it('只淘汰最早结束的下载，不移除进行中的任务', () => {
		const { setDownload } = useChatFileStore.getState()
		setDownload('active', { state: 'downloading' })
		for (let sequence = 21; sequence >= 1; sequence--) {
			setDownload(String(sequence), {
				state: sequence % 2 ? 'done' : 'failed',
				sequence,
			})
		}
		const { downloads } = useChatFileStore.getState()
		expect(downloads.active.state).toBe('downloading')
		expect(downloads['1']).toBeUndefined()
		expect(downloads['2'].state).toBe('failed')
		expect(Object.keys(downloads)).toHaveLength(21)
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
