export type Kind = 'balloon' | 'tiptoe'

export const steps = ['rise', 'hold', 'fall', 'recover'] as const
export type Step = (typeof steps)[number]

export const limits = {
	rise: [1, 10],
	hold: [0, 10],
	fall: [1, 15],
	recover: [0, 10],
	reps: [1, 25],
	sets: [1, 5],
	rest: [0, 60],
	volume: [1, 100],
} as const
export type Setting = keyof typeof limits
export type Settings = Record<Setting, number> & {
	prepare: boolean
	sound: boolean
}

export const presets = {
	balloon: [
		{ rise: 1, hold: 2, fall: 5, recover: 0, reps: 6, sets: 1, rest: 30 },
		{ rise: 1, hold: 4, fall: 3, recover: 0, reps: 25, sets: 2, rest: 30 },
	],
	tiptoe: [
		{ rise: 2, hold: 1, fall: 2, recover: 0, reps: 8, sets: 2, rest: 45 },
		{ rise: 2, hold: 1, fall: 1, recover: 1, reps: 25, sets: 2, rest: 15 },
	],
}

export function readSettings(
	kind: Kind,
	stored: Partial<Record<keyof Settings, unknown>> | null,
): Settings {
	const result: Settings = {
		...presets[kind][1],
		prepare: stored?.prepare !== false,
		sound: stored?.sound === true,
		volume: 35,
	}
	// 旧版保存的节奏没有落下后的休息，沿用原来的单次时长。
	if (stored?.reps != null && stored.recover === undefined) result.recover = 0
	if (stored)
		for (const key of Object.keys(limits) as Setting[]) {
			if (key === 'recover' && kind === 'balloon') continue
			const value = stored[key]
			const [min, max] = limits[key]
			if (
				typeof value === 'number' &&
				Number.isInteger(value) &&
				value >= min &&
				value <= max
			)
				result[key] = value
		}
	return result
}

function setLength(s: Settings) {
	return (s.rise + s.hold + s.fall + s.recover) * s.reps
}

export function duration(s: Settings) {
	return (s.prepare ? 3 : 0) + setLength(s) * s.sets + s.rest * (s.sets - 1)
}

export function formatDuration(seconds: number) {
	if (seconds < 60) return `${seconds} 秒`
	const minutes = Math.floor(seconds / 60)
	const rest = seconds % 60
	return rest ? `${minutes} 分 ${rest} 秒` : `${minutes} 分钟`
}

export type Phase = Step | 'idle' | 'prepare' | 'rest' | 'done'
export type Frame = {
	phase: Phase
	set: number
	rep: number
	left: number
	ms: number
}
export const idle: Frame = { phase: 'idle', set: 1, rep: 0, left: 0, ms: 0 }

// 用毫秒定位，不按定时器回调次数累加。休息留在上一组，最后一组直接结束。
export function frameAt(s: Settings, elapsed: number): Frame {
	let ms = elapsed
	let set = 1,
		rep = 0
	const frame = (phase: Phase, seconds: number): Frame => ({
		phase,
		set,
		rep,
		left: seconds - Math.floor(ms / 1000),
		ms,
	})
	if (s.prepare) {
		if (ms < 3000) return frame('prepare', 3)
		ms -= 3000
	}
	const active = setLength(s) * 1000
	const block = active + s.rest * 1000
	if (ms >= block * (s.sets - 1) + active)
		return { phase: 'done', set: s.sets, rep: s.reps, left: 0, ms: 0 }
	set = Math.floor(ms / block) + 1
	ms %= block
	if (ms >= active) {
		rep = s.reps
		ms -= active
		return frame('rest', s.rest)
	}
	const cycle = active / s.reps
	rep = Math.floor(ms / cycle) + 1
	ms %= cycle
	if (ms < s.rise * 1000) return frame('rise', s.rise)
	ms -= s.rise * 1000
	if (ms < s.hold * 1000) return frame('hold', s.hold)
	ms -= s.hold * 1000
	if (ms < s.fall * 1000) return frame('fall', s.fall)
	ms -= s.fall * 1000
	return frame('recover', s.recover)
}
