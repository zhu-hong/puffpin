import { useEffect, useState } from 'react'
import { toast } from '@/components/ui/toast'
import {
	createTrackpadConnection,
	type TrackpadConnection,
	type TrackpadConnectionSnapshot,
} from './connection'

export function useTrackpadConnection(url: string): {
	connection: TrackpadConnection | null
	snapshot: TrackpadConnectionSnapshot
	awakeVersion: number
} {
	const [connection, setConnection] = useState<TrackpadConnection | null>(null)
	const [snapshot, setSnapshot] = useState<TrackpadConnectionSnapshot>({
		state: 'connecting',
	})
	const [awakeVersion, setAwakeVersion] = useState(0)

	useEffect(() => {
		// 延后建连以跳过 StrictMode 的试挂载，卸载时则立即释放控制权。
		let disposed = false
		let disconnect: (() => void) | undefined
		queueMicrotask(() => {
			if (disposed) return
			const current = createTrackpadConnection(url, {
				onMessageRejected: (error) => {
					toast.add({
						type: 'error',
						title: error.message,
						description: '这条消息已忽略，连接保持。',
					})
				},
			})
			setConnection(current)
			setSnapshot(current.snapshot())
			const unsubscribeSnapshot = current.subscribe(setSnapshot)
			const unsubscribeAwake = current.subscribeAwake(() => {
				setAwakeVersion((version) => version + 1)
			})
			disconnect = () => {
				unsubscribeSnapshot()
				unsubscribeAwake()
				current.close()
			}
		})
		return () => {
			disposed = true
			disconnect?.()
		}
	}, [url])

	return { connection, snapshot, awakeVersion }
}
