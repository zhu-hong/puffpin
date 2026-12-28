// 消息只留在本次运行的内存里，条数上限防止长会话无限增长。
export const CHAT_ENTRY_LIMIT = 200

// appendCapped 只保留最近 limit 条，入参不变。
export function appendCapped<T>(
	list: readonly T[],
	item: T,
	limit: number,
): T[] {
	const start = limit > 0 ? Math.max(0, list.length + 1 - limit) : 0
	const next = list.slice(start)
	next.push(item)
	return next
}

// 和服务端一样按 Unicode 码点计数；只判断是否超限时数到上限后一位即可。
export function countChars(text: string, stopAt = Infinity): number {
	let count = 0
	for (let i = 0; i < text.length && count < stopAt; count++) {
		i += (text.codePointAt(i) ?? 0) > 0xffff ? 2 : 1
	}
	return count
}
