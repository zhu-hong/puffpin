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
import { toolGroupsFor, visibleTools } from '@/tools/registry'

type AppSidebarProps = {
	onOpenSettings: (sectionId?: string) => void
	onResizeStart: (event: ReactPointerEvent) => void
}

function ToolLinks() {
	const { isMobile, setOpenMobile, open } = useSidebar()
	const pathname = useRouterState({ select: (s) => s.location.pathname })
	const capabilities = useCapabilities()
	const tools = visibleTools(capabilities)
	const list = useRef<HTMLDivElement>(null)
	// 只移动选中底板。菜单的真实行高也包含触屏点击区，不按工具序号猜偏移。
	useLayoutEffect(() => {
		const root = list.current
		const row = root?.querySelector<HTMLElement>('[aria-current="page"]')
		if (!root || !row) return
		const rect = row.getBoundingClientRect()
		root.style.setProperty(
			'--selection-y',
			`${rect.top - root.getBoundingClientRect().top}px`,
		)
		root.style.setProperty('--selection-height', `${rect.height}px`)
	}, [pathname, capabilities, isMobile, open])
	return (
		<div ref={list} className="workspace-tools relative isolate">
			{toolGroupsFor(tools).map((group) => (
				<SidebarGroup key={group}>
					<SidebarGroupLabel>{group}</SidebarGroupLabel>
					<SidebarGroupContent>
						<SidebarMenu>
							{tools
								.filter((tool) => tool.group === group)
								.map((tool) => {
									const Icon = tool.icon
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
											<SidebarMenuButton
												isActive={active}
												aria-current={active ? 'page' : undefined}
												aria-label={tool.name}
												tooltip={tool.name}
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
												<span>{tool.name}</span>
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

export function AppSidebar({ onOpenSettings, onResizeStart }: AppSidebarProps) {
	const { isMobile, open, setOpenMobile } = useSidebar()
	return (
		<Sidebar collapsible="icon">
			<SidebarContent>
				<ToolLinks />
			</SidebarContent>
			<SidebarFooter>
				<UserDock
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
					className="absolute inset-y-0 -right-1 z-30 w-2 cursor-col-resize touch-none select-none"
					onPointerDown={onResizeStart}
				/>
			)}
		</Sidebar>
	)
}
