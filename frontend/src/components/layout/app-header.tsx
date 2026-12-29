import { useRouterState } from '@tanstack/react-router'
import { cn } from 'cn'
import { Moon, Sun } from 'lucide-react'
import { AppLogo } from '@/components/layout/app-logo'
import { WindowControls } from '@/components/layout/window-controls'
import { Button } from '@/components/ui/button'
import { SidebarTrigger, useSidebar } from '@/components/ui/sidebar'
import {
	Tooltip,
	TooltipContent,
	TooltipTrigger,
} from '@/components/ui/tooltip'
import { isWails, isWailsMac, isWailsWindows } from '@/lib/platform'
import { usePreferences } from '@/providers/preferences-provider'
import { DownloadHistory } from '@/tools/chat/download-history'
import { useMovement, useToolName } from '@/tools/movement/store'
import { getTool } from '@/tools/registry'

export function AppHeader({ workspace }: { workspace: HTMLElement | null }) {
	const { open, openMobile, isMobile } = useSidebar()
	const expanded = isMobile ? openMobile : open
	const sidebarLabel = expanded ? '收起侧栏' : '展开侧栏'
	const { isDark, setTheme } = usePreferences()
	const themeLabel = isDark ? '切换到浅色' : '切换到深色'
	const nameFor = useToolName()
	const immersive = useMovement((s) => s.immersive)
	const pathname = useRouterState({ select: (s) => s.location.pathname })
	const tool = pathname.startsWith('/tools/')
		? getTool(pathname.slice('/tools/'.length))
		: undefined

	return (
		<header
			className={cn(
				'workspace-bar flex shrink-0 items-center [--wails-draggable:drag]',
				isWailsMac ? 'pl-[80px]' : 'pl-2',
				!isWailsWindows && 'pr-2',
			)}
		>
			<div
				inert={immersive}
				className="workspace-bar-tools flex min-w-0 flex-1 items-center"
			>
				<Tooltip>
					<TooltipTrigger
						render={
							<SidebarTrigger
								className="workspace-icon"
								aria-label={sidebarLabel}
								aria-expanded={expanded}
							/>
						}
					/>
					<TooltipContent side="bottom">{sidebarLabel}</TooltipContent>
				</Tooltip>
				<span
					aria-hidden="true"
					className={cn(
						'ml-2 h-4 w-px shrink-0 bg-border',
						pathname === '/' && 'invisible',
					)}
				/>
				{workspace && (
					<AppLogo
						compact={pathname !== '/'}
						workspace={workspace}
						paused={immersive}
					/>
				)}
				{tool && (
					<h1 className="min-w-0 truncate text-sm font-medium">
						{nameFor(tool)}
					</h1>
				)}
				<div className="ml-auto flex shrink-0 items-center pl-2 [--wails-draggable:no-drag]">
					{isWails && tool?.id === 'chat' && <DownloadHistory />}
					<Tooltip>
						<TooltipTrigger
							render={
								<Button
									variant="ghost"
									size="icon"
									className="workspace-icon"
									aria-label={themeLabel}
									onClick={() => setTheme(isDark ? 'light' : 'dark')}
								/>
							}
						>
							{isDark ? <Sun /> : <Moon />}
						</TooltipTrigger>
						<TooltipContent side="bottom">{themeLabel}</TooltipContent>
					</Tooltip>
				</div>
			</div>
			<WindowControls />
		</header>
	)
}
