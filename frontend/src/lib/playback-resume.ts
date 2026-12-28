const LAST_EPISODE_PREFIX = 'puffpin.player.last:'

export interface SavedEpisode {
	url: string
	time: number
}

/** 读取某个播放列表上次播到哪一集、哪个位置。 */
export function readSavedEpisode(playlistURL: string): SavedEpisode | null {
	try {
		const raw = localStorage.getItem(LAST_EPISODE_PREFIX + playlistURL)
		if (!raw) return null

		try {
			const parsed = JSON.parse(raw) as Partial<SavedEpisode> | null
			if (parsed && typeof parsed.url === 'string') {
				const time =
					typeof parsed.time === 'number' && Number.isFinite(parsed.time)
						? Math.max(0, parsed.time)
						: 0
				return { url: parsed.url, time }
			}
		} catch {
			// 旧格式直接存的是选集 URL，下面按纯 URL 兼容。
		}

		return { url: raw, time: 0 }
	} catch (error) {
		console.warn('读取上次播放位置失败', error)
		return null
	}
}

/** 写入上次播放位置；直播和时间无效的情况由调用方过滤。 */
export function writeSavedEpisode(
	playlistURL: string,
	episodeURL: string,
	time: number,
): void {
	try {
		const saved: SavedEpisode = {
			url: episodeURL,
			time: Math.max(0, Math.floor(time)),
		}
		localStorage.setItem(
			LAST_EPISODE_PREFIX + playlistURL,
			JSON.stringify(saved),
		)
	} catch (error) {
		console.warn('保存播放位置失败', error)
	}
}

/** 清除某个播放列表的续播记录。 */
export function clearSavedEpisode(playlistURL: string): void {
	try {
		localStorage.removeItem(LAST_EPISODE_PREFIX + playlistURL)
	} catch (error) {
		console.warn('清除播放位置失败', error)
	}
}

/** 统计当前的播放列表续播记录数量。 */
export function countSavedEpisodes(): number {
	try {
		let count = 0
		for (let index = 0; index < localStorage.length; index += 1) {
			const key = localStorage.key(index)
			if (key?.startsWith(LAST_EPISODE_PREFIX)) count += 1
		}
		return count
	} catch (error) {
		console.warn('统计播放位置失败', error)
		return 0
	}
}

/** 清除所有播放列表的续播记录，返回清除的条数。 */
export function clearAllSavedEpisodes(): number {
	try {
		const keys: string[] = []
		for (let index = 0; index < localStorage.length; index += 1) {
			const key = localStorage.key(index)
			if (key?.startsWith(LAST_EPISODE_PREFIX)) keys.push(key)
		}
		for (const key of keys) localStorage.removeItem(key)
		return keys.length
	} catch (error) {
		console.warn('清除所有播放位置失败', error)
		return 0
	}
}
