import { API_BASE } from '@/config/app'
import { clearSavedEpisode } from './playback-resume'

export type Subscription = {
	id: number
	name: string
	cover: string
	episodeCount: number
	syncedAt: string
	updateAvailableAt: string | null
}
export const subscriptionsPath = '/api/bf/subscriptions'
export function playlistUrl(id: number, inline = false) {
	const url = `${API_BASE}${subscriptionsPath}/${id}/playlist.m3u`
	return inline ? `${url}?inline=1` : url
}

/** 清除订阅对应的续播记录，兼容带不带 inline 参数的播放列表地址。 */
export function clearSubscriptionSavedEpisode(id: number): void {
	clearSavedEpisode(playlistUrl(id))
	clearSavedEpisode(playlistUrl(id, true))
}
