export type ControlState = 'granted' | 'occupied' | 'available'

export type TrackpadServerFrame =
	| { type: 'typed'; chars: number }
	| { type: 'keyed'; key: string }
	| { type: 'control'; state: ControlState; reason?: 'takeover' }
	| { type: 'pong' }
	| { type: 'awake' }
	| { type: 'error'; code: string; message: string }

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function parseTrackpadFrame(raw: string): TrackpadServerFrame | null {
	let value: unknown
	try {
		value = JSON.parse(raw) as unknown
	} catch {
		return null
	}
	if (!isRecord(value)) {
		return null
	}

	switch (value.type) {
		case 'control':
			if (
				value.state !== 'available' &&
				value.state !== 'occupied' &&
				value.state !== 'granted'
			)
				return null
			if (value.reason === undefined)
				return { type: 'control', state: value.state }
			return value.state === 'occupied' && value.reason === 'takeover'
				? { type: 'control', state: value.state, reason: value.reason }
				: null
		case 'typed':
			if (typeof value.chars !== 'number' || !Number.isFinite(value.chars)) {
				return null
			}
			return { type: 'typed', chars: value.chars }
		case 'keyed':
			if (typeof value.key !== 'string') {
				return null
			}
			return { type: 'keyed', key: value.key }
		case 'pong':
			return { type: 'pong' }
		case 'awake':
			return { type: 'awake' }
		case 'error':
			if (typeof value.code !== 'string' || typeof value.message !== 'string') {
				return null
			}
			return { type: 'error', code: value.code, message: value.message }
		default:
			return null
	}
}
