import { create } from 'zustand'

export function load<T>(key: string): T | null {
	try {
		return JSON.parse(localStorage.getItem(`puffpin-move-${key}`) ?? 'null')
	} catch (cause) {
		console.warn('无法读取运动偏好，使用默认值', cause)
		return null
	}
}
export function save(key: string, value: unknown) {
	try {
		localStorage.setItem(`puffpin-move-${key}`, JSON.stringify(value))
	} catch (cause) {
		console.warn('运动偏好仅在本次使用中生效', cause)
	}
}

type Flag = 'privateName' | 'plane' | 'star'
export const useMovement = create<
	Record<Flag, boolean> & { immersive: boolean }
>(() => ({
	privateName: load('privateName') === true,
	plane: load('plane') === true,
	star: load('star') === true,
	immersive: false,
}))
export function setFlag(key: Flag, value: boolean) {
	if (useMovement.getState()[key] === value) return
	useMovement.setState({ [key]: value })
	save(key, value)
}
export function useToolName() {
	const hidden = useMovement((s) => s.privateName)
	return (tool: { id: string; name: string }) =>
		hidden && tool.id === 'balloon' ? '热气球' : tool.name
}
