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

// 只有桌面窗口会加载原生保存绑定，浏览器使用播放列表下载链接。
export async function saveSubscription(id: number): Promise<void> {
	const { SaveSubscription } = await import(
		'../../../bindings/local/puffpin/internal/service/subscriptionservice'
	)
	await SaveSubscription(id)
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
