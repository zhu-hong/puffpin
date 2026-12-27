import { useLayoutEffect, useState, useSyncExternalStore } from 'react'
import { toast } from '@/components/ui/toast'
import {
	createTrackpadConnection,
	type TrackpadConnection,
	type TrackpadConnectionSnapshot,
} from './connection'

// 一个文档只有一个会话。Activity 隐藏时仅取消订阅，不能关闭连接。
let session: TrackpadConnection | undefined
const initial: TrackpadConnectionSnapshot = { state: 'connecting' }
const snapshot = () => session?.snapshot() ?? initial

function startSession(url: string) {
	return createTrackpadConnection(url, {
		onMessageRejected(error) {
			toast.add({
				type: 'error',
				title: error.message,
				description: '这条消息已忽略，连接保持。',
			})
		},
	})
}

function subscribe(listener: () => void) {
	return session!.subscribe(listener)
}

export function resumeAuthorizedSession() {
	if (session?.snapshot().state === 'closed') session.reconnect()
}

window.addEventListener('pagehide', () => session?.close())
window.addEventListener('pageshow', (event) => {
	if (event.persisted) session?.reconnect()
})
if (import.meta.hot) import.meta.hot.dispose(() => session?.close())

export function useTrackpadConnection(url: string) {
	const [awakeVersion, setAwakeVersion] = useState(0)
	useLayoutEffect(() => {
		const connection = (session ??= startSession(url))
		const syncVisibility = () => connection.setActive(!document.hidden)
		syncVisibility()
		document.addEventListener('visibilitychange', syncVisibility)
		const unsubscribe = connection.subscribeAwake(() =>
			setAwakeVersion((version) => version + 1),
		)
		return () => {
			document.removeEventListener('visibilitychange', syncVisibility)
			unsubscribe()
			connection.setActive(false)
		}
	}, [url])
	const current = useSyncExternalStore(subscribe, snapshot)
	return { connection: session ?? null, snapshot: current, awakeVersion }
}
