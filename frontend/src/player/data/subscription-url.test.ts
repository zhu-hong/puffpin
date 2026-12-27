import { describe, expect, it } from 'vitest'
import { subscriptionIDFromPlaylistURL } from './subscription-url'

describe('subscriptionIDFromPlaylistURL', () => {
	it('取出数字资源 ID', () => {
		const url = new URL(
			'http://127.0.0.1:12138/api/bf/subscriptions/161114/playlist.m3u?inline=1',
		)
		expect(subscriptionIDFromPlaylistURL(url)).toBe(161114)
	})

	it.each(['sub_old', '0', '-2', '1.5', '9007199254740992'])(
		'拒绝无效资源 ID %s',
		(id) => {
			expect(
				subscriptionIDFromPlaylistURL(
					new URL(`http://localhost/api/bf/subscriptions/${id}/playlist.m3u`),
				),
			).toBeNull()
		},
	)
	it('不是订阅地址返回 null', () => {
		expect(
			subscriptionIDFromPlaylistURL(new URL('http://example.com/list.m3u')),
		).toBeNull()
		expect(
			subscriptionIDFromPlaylistURL(
				new URL('http://127.0.0.1:12138/api/bf/subscriptions'),
			),
		).toBeNull()
	})
})
