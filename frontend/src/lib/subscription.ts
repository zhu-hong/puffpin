import { API_BASE } from '@/config/app'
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
