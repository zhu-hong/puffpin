import { expect, it } from 'vitest'
import { runLines } from './speed'

it('四条并发，停止后不再发请求或写入迟到结果', async () => {
	const controller = new AbortController()
	const started: number[] = []
	const finished: number[] = []
	await runLines(
		controller.signal,
		async (id) => {
			started.push(id)
			return { ms: id + 10 }
		},
		(id, result) => {
			if (result) {
				finished.push(id)
				controller.abort()
			}
		},
	)
	expect(started).toEqual([0, 1, 2, 3])
	expect(finished).toEqual([0])
})

it('单个站点失败不影响剩余线路', async () => {
	const done: number[] = []
	await runLines(
		new AbortController().signal,
		async (id) => (id === 1 ? { failure: '连接超时' } : { ms: 100 }),
		(id, result) => {
			if (result) done.push(id)
		},
	)
	expect(done).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10])
})
