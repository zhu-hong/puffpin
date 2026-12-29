import { Link, useRouterState } from '@tanstack/react-router'
import {
	type MouseEvent,
	type PointerEvent as ReactPointerEvent,
	useLayoutEffect,
	useRef,
} from 'react'
import { UserDock } from '@/components/layout/user-dock'
import {
	Sidebar,
	SidebarContent,
	SidebarFooter,
	SidebarGroup,
	SidebarGroupContent,
	SidebarGroupLabel,
	SidebarMenu,
	SidebarMenuButton,
	SidebarMenuItem,
	useSidebar,
} from '@/components/ui/sidebar'
import { openExternal } from '@/lib/open-external'
import { isWails } from '@/lib/platform'
import { useCapabilities } from '@/lib/use-capabilities'
import { useToolName } from '@/tools/movement/store'
import { toolGroupsFor, visibleTools } from '@/tools/registry'

type AppSidebarProps = {
	settingsOpen: boolean
	onOpenSettings: (sectionId?: string) => void
	onResizeStart: (event: ReactPointerEvent) => void
	width: number
	minWidth: number
	maxWidth: number
	onWidthChange: (width: number) => void
}

function ToolLinks() {
	const { isMobile, setOpenMobile } = useSidebar()
	const pathname = useRouterState({ select: (s) => s.location.pathname })
	const capabilities = useCapabilities()
	const tools = visibleTools(capabilities)
	const nameFor = useToolName()
	const selection = useRef<HTMLSpanElement>(null)
	const previousRow = useRef<HTMLElement | null>(null)
	// 底板随当前行布局，只有切换工具时才从上一行滑过来。
	useLayoutEffect(() => {
		const plate = selection.current
		const previous = previousRow.current
		const row = plate?.parentElement ?? null
		previousRow.current = row
		if (!plate || !row || !previous?.isConnected || previous === row) return
		if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
		const offset =
			previous.getBoundingClientRect().top - row.getBoundingClientRect().top
		plate.animate(
			[{ transform: `translateY(${offset}px)` }, { transform: 'none' }],
			{
				duration: 180,
				easing: getComputedStyle(plate)
					.getPropertyValue('--workspace-ease')
					.trim(),
			},
		)
	}, [pathname, capabilities])
	return (
		<div className="workspace-tools relative isolate">
			{toolGroupsFor(tools).map((group) => (
				<SidebarGroup key={group}>
					<SidebarGroupLabel>{group}</SidebarGroupLabel>
					<SidebarGroupContent>
						<SidebarMenu>
							{tools
								.filter((tool) => tool.group === group)
								.map((tool) => {
									const Icon = tool.icon
									const name = nameFor(tool)
									const active =
										tool.type === 'internal' && pathname === `/tools/${tool.id}`
									const onClick = (event: MouseEvent) => {
										if (isMobile) setOpenMobile(false)
										if (tool.type === 'external' && isWails) {
											event.preventDefault()
											void openExternal(tool.url, tool.name)
										}
									}
									return (
										<SidebarMenuItem key={tool.id}>
											{active && (
												<span
													ref={selection}
													aria-hidden="true"
													className="workspace-selection"
												/>
											)}
											<SidebarMenuButton
												isActive={active}
												aria-current={active ? 'page' : undefined}
												aria-label={name}
												tooltip={isMobile ? undefined : name}
												render={
													tool.type === 'internal' ? (
														<Link
															to="/tools/$toolId"
															params={{ toolId: tool.id }}
															onClick={onClick}
														/>
													) : (
														<a
															href={tool.url}
															target="_blank"
															rel="noopener noreferrer"
															onClick={onClick}
														/>
													)
												}
											>
												<Icon />
												<span>{name}</span>
											</SidebarMenuButton>
										</SidebarMenuItem>
									)
								})}
						</SidebarMenu>
					</SidebarGroupContent>
				</SidebarGroup>
			))}
		</div>
	)
}

export function AppSidebar({
	settingsOpen,
	onOpenSettings,
	onResizeStart,
	width,
	minWidth,
	maxWidth,
	onWidthChange,
}: AppSidebarProps) {
	const { isMobile, open, setOpenMobile } = useSidebar()
	return (
		<Sidebar collapsible="icon">
			<SidebarContent>
				<ToolLinks />
			</SidebarContent>
			<SidebarFooter>
				<UserDock
					settingsOpen={settingsOpen}
					onOpenSettings={(section) => {
						if (isMobile) setOpenMobile(false)
						onOpenSettings(section)
					}}
				/>
			</SidebarFooter>
			{open && !isMobile && (
				<div
					role="separator"
					aria-orientation="vertical"
					aria-label="调整侧栏宽度"
					tabIndex={0}
					aria-valuemin={minWidth}
					aria-valuemax={maxWidth}
					aria-valuenow={width}
					aria-valuetext={`${width} 像素`}
					className="absolute inset-y-0 -right-1 z-30 w-2 cursor-col-resize touch-none select-none focus-visible:bg-ring/30 focus-visible:outline-2 focus-visible:outline-ring"
					onPointerDown={onResizeStart}
					onKeyDown={(event) => {
						if (
							event.nativeEvent.isComposing ||
							event.altKey ||
							event.ctrlKey ||
							event.metaKey
						)
							return
						const step = event.shiftKey ? 1 : 8
						let next: number
						switch (event.key) {
							case 'ArrowLeft':
								next = Math.max(minWidth, width - step)
								break
							case 'ArrowRight':
								next = Math.min(maxWidth, width + step)
								break
							case 'Home':
								next = minWidth
								break
							case 'End':
								next = maxWidth
								break
							default:
								return
						}
						event.preventDefault()
						onWidthChange(next)
					}}
				/>
			)}
		</Sidebar>
	)
}
