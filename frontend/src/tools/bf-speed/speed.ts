export const lines = Array.from({ length: 11 }, (_, id) => {
	const host = `bfzy${id || ''}.tv`
	return {
		id,
		host,
		url: `${id ? 'http' : 'https'}://${host}/`,
		name: id ? `备用 ${id}` : '主站',
	}
})

export type Result =
	{ ms: number; failure?: never } | { failure: string; ms?: never }

export async function runLines(
	signal: AbortSignal,
	measure: (id: number) => Promise<Result>,
	update: (id: number, result?: Result) => void,
) {
	// 四个任务共享迭代器，先完成的立即取下一条。
	const queue = lines.values()
	async function worker() {
		for (const { id } of queue) {
			if (signal.aborted) return
			update(id)
			const result = await measure(id)
			if (signal.aborted) return
			update(id, result)
		}
	}
	await Promise.all(Array.from({ length: 4 }, worker))
}
