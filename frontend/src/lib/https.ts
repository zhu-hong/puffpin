export type HTTPSInfo = {
	url: string
	caUrl: string
}

// 下载 CA 证书要用 API 入口的绝对地址：Wails 窗口的页面 origin 是 wails://。
export function httpsCaDownloadURL(apiBase: string, caUrl: string): string {
	return `${apiBase}${caUrl}`
}
