import { expect, it } from 'vitest'
import { appendPage, officialSearch, remember } from './search'

it('关键词中的路径和查询分隔符不改变官网地址', () => {
	const q = '三体 / A+B & C#2'
	const url = new URL(officialSearch(q))
	expect(url.pathname).toBe('/index.php/vod/search.html')
	expect([...url.searchParams]).toEqual([['wd', q]])
})
it('追加时按编号去重，不合并同名版本', () => {
	const row = {
		id: 1,
		name: '三体',
		picture: '',
		year: '',
		area: '',
		category: '',
		remarks: '',
	}
	expect(
		appendPage([row], [row, { ...row, id: 2 }]).map((item) => item.id),
	).toEqual([1, 2])
})
it('历史记录去重前移，超出二十条时淘汰最旧项', () => {
	const items = Array.from({ length: 20 }, (_, i) => String(i))
	const next = remember(remember(items, '8'), '新片')
	expect(next.slice(0, 3)).toEqual(['新片', '8', '0'])
	expect(next).not.toContain('19')
	expect(next).toHaveLength(20)
})
