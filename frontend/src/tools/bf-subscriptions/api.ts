import { request } from '@/lib/http'
import {
	subscriptionsPath as BASE,
	type Subscription,
} from '@/lib/subscription'

export function syncSubscriptions(action: 'check' | 'refresh') {
	return request<void>(
		`${BASE}/${action}`,
		{ method: 'POST' },
		{ timeoutMs: 60000 },
	)
}

// listSubscriptions 由 SWR 调用，错误在页面里就地展示，不再弹 toast。
export function listSubscriptions(): Promise<Subscription[]> {
	return request<Subscription[]>(BASE, undefined, { silent: true })
}

// addSubscription 的错误显示在添加表单下方。
export function addSubscription(url: string): Promise<Subscription> {
	return request<Subscription>(
		BASE,
		{
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ url }),
		},
		{ silent: true },
	)
}

export function deleteSubscription(id: number): Promise<void> {
	return request<void>(`${BASE}/${id}`, {
		method: 'DELETE',
	})
}

// saveSubscription 只在 Wails 里调用：服务端弹原生保存对话框并写文件。
// 普通浏览器直接用 playlistUrl 打开下载链接，不走这个端点。
export function saveSubscription(id: number): Promise<{ path: string }> {
	return request<{ path: string }>(
		`${BASE}/${id}/save`,
		{ method: 'POST' },
		{ timeoutMs: 5 * 60_000 },
	)
}

export function refreshSubscription(id: number): Promise<Subscription> {
	return request<Subscription>(`${BASE}/${id}/refresh`, {
		method: 'POST',
	})
}

// reorderSubscriptions 提交整份显示顺序。失败由 request 弹错误 toast，页面会回滚并重新拉取。
export function reorderSubscriptions(ids: number[]): Promise<void> {
	return request<void>(`${BASE}/order`, {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ ids }),
	})
}
