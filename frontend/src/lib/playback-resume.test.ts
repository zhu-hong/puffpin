import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearAllSavedEpisodes, countSavedEpisodes } from './playback-resume'

const stored = new Map<string, string>()

beforeEach(() => {
	stored.clear()
	vi.stubGlobal('localStorage', {
		get length() {
			return stored.size
		},
		key: (index: number) => [...stored.keys()][index] ?? null,
		getItem: (key: string) => stored.get(key) ?? null,
		setItem: (key: string, value: string) => {
			stored.set(key, value)
		},
		removeItem: (key: string) => {
			stored.delete(key)
		},
	})
})

afterEach(() => {
	vi.unstubAllGlobals()
})

describe('playback-resume', () => {
	it('统计并清除所有播放记录，保留其它本地数据', () => {
		stored.set(
			'puffpin.player.last:http://localhost/api/bf/subscriptions/1/playlist.m3u',
			'{"url":"a","time":1}',
		)
		stored.set(
			'puffpin.player.last:http://localhost/list/playlist.m3u?inline=1',
			'{"url":"b","time":2}',
		)
		stored.set('puffpin-theme', 'dark')

		expect(countSavedEpisodes()).toBe(2)
		expect(clearAllSavedEpisodes()).toBe(2)
		expect(countSavedEpisodes()).toBe(0)
		expect([...stored.keys()]).toEqual(['puffpin-theme'])
	})
})
