import { Outlet } from '@tanstack/react-router'
import type { PointerEvent as ReactPointerEvent } from 'react'
import { useEffect, useRef, useState } from 'react'
import { AppHeader } from '@/components/layout/app-header'
import { AppSidebar } from '@/components/layout/app-sidebar'
import { startSidebarResize } from '@/components/layout/sidebar-resize'
import { SettingsDialog } from '@/components/settings/settings-dialog'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/toast'
import { useMovement } from '@/tools/movement/store'

const MIN_SIDEBAR_WIDTH = 220
const MAX_SIDEBAR_WIDTH = 380
const DEFAULT_SIDEBAR_WIDTH = 224
const SIDEBAR_WIDTH_KEY = 'puffpin-sidebar-width'
const SIDEBAR_OPEN_KEY = 'puffpin-sidebar-open'

function readSidebarWidth(): number {
	try {
		const stored = Number(localStorage.getItem(SIDEBAR_WIDTH_KEY))
		if (
			Number.isFinite(stored) &&
			stored >= MIN_SIDEBAR_WIDTH &&
			stored <= MAX_SIDEBAR_WIDTH
		) {
			return stored
		}
	} catch (cause) {
		// 存储不可用时就回退到默认宽度，但错误要留痕。
		console.warn('读取侧边栏宽度失败，回退到默认宽度', cause)
	}
	return DEFAULT_SIDEBAR_WIDTH
}

function readSidebarOpen(): boolean {
	try {
		return localStorage.getItem(SIDEBAR_OPEN_KEY) !== 'false'
	} catch (cause) {
		console.warn('读取侧边栏展开状态失败，默认展开', cause)
		return true
	}
}

export function AppShell() {
	const [workspace, setWorkspace] = useState<HTMLElement | null>(null)
	const [settingsOpen, setSettingsOpen] = useState(false)
	const immersive = useMovement((s) => s.immersive)
	const [settingsSection, setSettingsSection] = useState<string>()
	const [sidebarWidth, setSidebarWidth] = useState(readSidebarWidth)
	const [sidebarOpen, setSidebarOpen] = useState(readSidebarOpen)
	const [resizing, setResizing] = useState(false)
	const stopResizeRef = useRef<(() => void) | null>(null)

	useEffect(() => {
		return () => stopResizeRef.current?.()
	}, [])

	useEffect(() => {
		try {
			localStorage.setItem(SIDEBAR_WIDTH_KEY, String(sidebarWidth))
		} catch (cause) {
			console.warn('保存侧边栏宽度失败', cause)
		}
	}, [sidebarWidth])

	useEffect(() => {
		document.documentElement.dataset.sidebarResizing = resizing
			? 'true'
			: 'false'
	}, [resizing])

	useEffect(() => {
		try {
			localStorage.setItem(SIDEBAR_OPEN_KEY, String(sidebarOpen))
		} catch (cause) {
			console.warn('保存侧边栏展开状态失败', cause)
		}
	}, [sidebarOpen])

	const openSettings = (sectionId?: string) => {
		setSettingsSection(sectionId)
		setSettingsOpen(true)
	}

	const startResize = (event: ReactPointerEvent) => {
		event.preventDefault()
		stopResizeRef.current?.()
		const handle = event.currentTarget
		const wrapper = handle.closest<HTMLElement>('[data-slot="sidebar-wrapper"]')
		try {
			handle.setPointerCapture(event.pointerId)
		} catch (cause) {
			console.warn('侧栏拖拽无法捕获指针', cause)
		}
		setResizing(true)
		stopResizeRef.current = startSidebarResize({
			window,
			startX: event.clientX,
			startWidth: sidebarWidth,
			min: MIN_SIDEBAR_WIDTH,
			max: MAX_SIDEBAR_WIDTH,
			onWidth: (width) => {
				// 拖拽中直接写 CSS 变量，只让侧栏重排，不触发整棵应用树重渲染。
				wrapper?.style.setProperty('--sidebar-width', `${width}px`)
			},
			onEnd: (width) => {
				stopResizeRef.current = null
				setResizing(false)
				setSidebarWidth(width)
			},
		})
	}

	return (
		<Toaster>
			<SidebarProvider
				className="workspace h-dvh min-h-0 flex-col overflow-hidden"
				data-immersive={immersive}
				open={sidebarOpen}
				onOpenChange={setSidebarOpen}
				style={
					{
						'--sidebar-width': `${sidebarWidth}px`,
						'--sidebar-width-icon': '3.5rem',
					} as React.CSSProperties
				}
			>
				<AppHeader workspace={workspace} />
				<div className="flex min-h-0 flex-1">
					<div inert={immersive} className="relative shrink-0">
						<AppSidebar
							settingsOpen={settingsOpen}
							onOpenSettings={openSettings}
							onResizeStart={startResize}
							width={sidebarWidth}
							minWidth={MIN_SIDEBAR_WIDTH}
							maxWidth={MAX_SIDEBAR_WIDTH}
							onWidthChange={setSidebarWidth}
						/>
					</div>
					{/* 毛玻璃时外层容器铺满含外边距的区域并带圆角，SidebarInset 仍用原来的
					    m-2 留白，这样四周不会露出一圈直角背景框。 */}
					<div className="workspace-paper-frame flex min-h-0 min-w-0 flex-1 flex-col">
						{/* w-auto 覆盖 SidebarInset 默认的 w-full：带水平 margin 时 width:100% 会把右边距顶出容器，
					    导致左右留白不一致。 */}
						<SidebarInset
							ref={setWorkspace}
							className="workspace-paper min-h-0 w-auto min-w-0 overflow-hidden md:m-2 md:rounded-2xl md:shadow-sm"
						>
							<Outlet />
						</SidebarInset>
					</div>
				</div>
				<SettingsDialog
					open={settingsOpen}
					onOpenChange={setSettingsOpen}
					initialSectionId={settingsSection}
				/>
			</SidebarProvider>
		</Toaster>
	)
}
