import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// config/app 在模块加载时读 hasWails 与 window.location，测试入口要先垫上。
vi.hoisted(() => {
	Reflect.set(globalThis, 'hasWails', false)
	Reflect.set(globalThis, 'window', {
		location: { origin: 'http://localhost:9245' },
	})
})

import { clearSubscriptionSavedEpisode, playlistUrl } from './subscription'

const stored = new Map<string, string>()
const prefix = 'puffpin.player.last:'

beforeEach(() => {
	stored.clear()
	vi.stubGlobal('localStorage', {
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

describe('clearSubscriptionSavedEpisode', () => {
	it('清除订阅两种播放列表地址下的续播记录，不影响其它记录', () => {
		stored.set(prefix + playlistUrl(7), '{"url":"a","time":1}')
		stored.set(prefix + playlistUrl(7, true), '{"url":"b","time":2}')
		stored.set(prefix + playlistUrl(8, true), '{"url":"c","time":3}')
		stored.set('puffpin-theme', 'dark')

		clearSubscriptionSavedEpisode(7)

		expect([...stored.keys()].sort()).toEqual(
			[prefix + playlistUrl(8, true), 'puffpin-theme'].sort(),
		)
	})
})
