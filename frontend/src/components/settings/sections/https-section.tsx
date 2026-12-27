import { Check, Copy, Download, Loader2 } from 'lucide-react'
import { QRCodeSVG } from 'qrcode.react'
import { useEffect, useRef, useState } from 'react'
import useSWR from 'swr'
import { SettingsGroup } from '@/components/settings/settings-group'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { toast } from '@/components/ui/toast'
import { API_BASE } from '@/config/app'
import { copyText } from '@/lib/clipboard'
import { request } from '@/lib/http'
import { type HTTPSInfo, httpsCaDownloadURL } from '@/lib/https'
import { openExternal } from '@/lib/open-external'

const HTTPS_INFO_KEY = '/api/https'

// HTTPS 入口和 CA 下载在 Wails 窗口和浏览器里都能看到：局域网设备正是从
// HTTP 页面下载并信任 CA，之后才用 HTTPS 地址访问。
export function HttpsSection() {
	const { data, error, isLoading, isValidating, mutate } = useSWR<HTTPSInfo>(
		HTTPS_INFO_KEY,
		() => request<HTTPSInfo>(HTTPS_INFO_KEY, undefined, { silent: true }),
	)

	const download = (caUrl: string) => {
		void openExternal(httpsCaDownloadURL(API_BASE, caUrl), 'CA 证书')
	}

	return (
		<div className="flex flex-col gap-6">
			{error ? (
				<div className="flex items-center justify-between gap-2">
					<p role="alert" className="text-sm text-destructive">
						读取 HTTPS 信息失败
					</p>
					<Button
						variant="outline"
						size="sm"
						disabled={isValidating}
						onClick={() => void mutate()}
					>
						{isValidating && (
							<Loader2 className="animate-spin motion-reduce:animate-none" />
						)}
						重试
					</Button>
				</div>
			) : isLoading ? (
				<div className="flex flex-col gap-2">
					<Skeleton className="h-5 w-40" />
					<Skeleton className="h-9 w-full" />
				</div>
			) : data ? (
				<>
					<SettingsGroup>
						<div className="flex flex-col gap-3">
							{hasWails ? (
								<Button
									type="button"
									variant="outline"
									size="sm"
									className="self-start"
									onClick={() => download(data.caUrl)}
								>
									<Download />
									下载 CA 证书
								</Button>
							) : (
								<Button
									variant="outline"
									size="sm"
									className="self-start"
									nativeButton={false}
									render={
										<a
											href={httpsCaDownloadURL(API_BASE, data.caUrl)}
											download="puffpin-ca.crt"
										/>
									}
								>
									<Download />
									下载 CA 证书
								</Button>
							)}
						</div>
					</SettingsGroup>
					<SettingsGroup>
						<div className="flex flex-col gap-3">
							{data.url ? (
								<div className="flex items-center gap-0.5">
									<span className="break-all font-mono text-xs text-muted-foreground">
										{data.url}
									</span>
									<CopyAddressButton url={data.url} />
								</div>
							) : (
								<p className="text-sm text-muted-foreground">
									未找到局域网地址
								</p>
							)}
							{data.url ? <HTTPSQRCode url={data.url} /> : null}
						</div>
					</SettingsGroup>
				</>
			) : null}
		</div>
	)
}

function CopyAddressButton({ url }: { url: string }) {
	const [copying, setCopying] = useState(false)
	const [copied, setCopied] = useState(false)
	const timerRef = useRef<number | null>(null)

	useEffect(() => {
		return () => {
			if (timerRef.current !== null) {
				window.clearTimeout(timerRef.current)
			}
		}
	}, [])

	const copy = async () => {
		if (copying) {
			return
		}
		setCopying(true)
		setCopied(false)
		try {
			await copyText(url)
			setCopied(true)
			if (timerRef.current !== null) {
				window.clearTimeout(timerRef.current)
			}
			timerRef.current = window.setTimeout(() => setCopied(false), 1500)
		} catch (cause) {
			console.error('复制 HTTPS 地址失败', cause)
			toast.add({ type: 'error', title: '复制失败，请手动选中地址' })
		} finally {
			setCopying(false)
		}
	}

	return (
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			disabled={copying}
			aria-label={copied ? '已复制 HTTPS 地址' : '复制 HTTPS 地址'}
			className="shrink-0 text-muted-foreground"
			onClick={() => void copy()}
		>
			{copying ? (
				<Loader2 className="animate-spin motion-reduce:animate-none" />
			) : copied ? (
				<Check />
			) : (
				<Copy />
			)}
		</Button>
	)
}

function HTTPSQRCode({ url }: { url: string }) {
	return (
		<button
			type="button"
			onClick={() => void openExternal(url, 'HTTPS 地址')}
			aria-label="在浏览器中打开 HTTPS 地址"
			className="group relative cursor-pointer self-start rounded-2xl outline-none focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-offset-2 focus-visible:ring-offset-background"
		>
			<span
				aria-hidden="true"
				className="pointer-events-none absolute -inset-1.5 rounded-[1.25rem] bg-primary/20 blur-md transition-colors group-hover:bg-primary/30"
			/>
			<span className="relative block rounded-xl border border-border bg-qr-background p-1.5 shadow-sm transition-[transform,box-shadow,border-color] duration-200 group-hover:-translate-y-0.5 group-hover:border-ring/50 group-hover:shadow-md motion-reduce:transition-none">
				<QRCodeSVG
					value={url}
					size={160}
					level="M"
					marginSize={0}
					bgColor="var(--qr-background)"
					fgColor="var(--qr-foreground)"
					className="size-40"
					aria-hidden="true"
				/>
			</span>
		</button>
	)
}
