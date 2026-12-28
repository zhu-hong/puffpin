export type Resource = {
	id: number
	name: string
	picture: string
	year: string
	area: string
	category: string
	remarks: string
}
export type Page = { items: Resource[]; hasMore: boolean }
export type Movie = {
	date: string
	title: string
	image: string
	year: string
	area: string
	genres: string[] | null
	rating: string
	quote: string
}

export function officialSearch(keyword: string) {
	return `https://bfzy5.tv/index.php/vod/search.html?wd=${encodeURIComponent(keyword)}`
}
export function detailURL(id: number) {
	return `https://bfzy5.tv/index.php/vod/detail/id/${id}.html`
}

export function remember(history: string[], keyword: string) {
	return [keyword, ...history.filter((item) => item !== keyword)].slice(0, 20)
}

// 上游更新会让同一资源跨页出现；不为补齐条数再请求第三页。
export function appendPage(first: Resource[], second: Resource[]) {
	const seen = new Set(first.map((r) => r.id))
	return first.concat(
		second.filter((item) => {
			if (seen.has(item.id)) return false
			seen.add(item.id)
			return true
		}),
	)
}
