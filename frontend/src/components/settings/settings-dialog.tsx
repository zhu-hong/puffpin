import { Suspense, useEffect, useState } from 'react'
import { AboutPopover } from '@/components/settings/about-popover'
import { settingsSections } from '@/components/settings/registry'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { Scroller } from '@/components/ui/scroller'
import { Skeleton } from '@/components/ui/skeleton'
import {
	Tabs,
	TabsContent,
	TabsIndicator,
	TabsList,
	TabsTrigger,
} from '@/components/ui/tabs'
import { useIsMobile } from '@/hooks/use-mobile'

function SectionFallback() {
	return (
		<div className="flex flex-col gap-4" aria-busy="true">
			<Skeleton className="h-5 w-24" />
			<Skeleton className="h-20 w-full" />
		</div>
	)
}

type SettingsDialogProps = {
	open: boolean
	onOpenChange: (open: boolean) => void
	initialSectionId?: string
}

export function SettingsDialog({
	open,
	onOpenChange,
	initialSectionId,
}: SettingsDialogProps) {
	// 每次打开都回到第一个分类，避免上次停在边缘分区
	const [activeId, setActiveId] = useState(settingsSections[0].id)
	const activeSection =
		settingsSections.find((section) => section.id === activeId) ??
		settingsSections[0]
	const ActiveSection = activeSection.component
	const isMobile = useIsMobile()

	useEffect(() => {
		if (open) {
			setActiveId(initialSectionId ?? settingsSections[0].id)
		}
	}, [open, initialSectionId])

	const tabs = (
		<TabsList
			className={
				isMobile ? 'w-max' : 'w-full flex-1 justify-start gap-1 bg-transparent'
			}
		>
			<TabsIndicator className="settings-indicator" />
			{settingsSections.map(({ id, label, icon: Icon }) => (
				<TabsTrigger
					key={id}
					value={id}
					className={
						isMobile
							? 'flex-none px-3 text-muted-foreground'
							: 'h-auto flex-none justify-start text-muted-foreground'
					}
				>
					<Icon />
					{label}
				</TabsTrigger>
			))}
		</TabsList>
	)

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="workspace-glass workspace-settings flex h-[480px] max-h-[calc(100dvh-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-[680px]">
				<DialogTitle className="sr-only">设置</DialogTitle>

				{isMobile ? (
					// 小屏没有空间放左侧分类栏，分类改成顶部横向标签，内容占满整宽
					<Tabs
						orientation="horizontal"
						value={activeId}
						onValueChange={setActiveId}
						className="min-h-0 flex-1 gap-0"
					>
						<div className="flex h-11 shrink-0 items-center border-b border-border px-4 text-xs font-medium text-muted-foreground">
							设置
						</div>
						<Scroller
							orientation="horizontal"
							className="mx-2 mt-2 w-fit max-w-[calc(100%-1rem)] shrink-0"
						>
							{tabs}
						</Scroller>
						<TabsContent
							key={activeSection.id}
							value={activeSection.id}
							className="flex min-h-0 flex-1 flex-col"
						>
							<Scroller
								className="min-h-0 flex-1"
								viewportClassName="px-4 pt-3 pb-2"
							>
								<Suspense fallback={<SectionFallback />}>
									<ActiveSection />
								</Suspense>
							</Scroller>
						</TabsContent>
						<div className="flex shrink-0 items-center justify-end px-4 pb-3">
							<AboutPopover />
						</div>
					</Tabs>
				) : (
					<Tabs
						orientation="vertical"
						value={activeId}
						onValueChange={setActiveId}
						className="min-h-0 flex-1 gap-0"
					>
						<aside className="flex w-40 shrink-0 flex-col bg-foreground/5 p-2 pt-0">
							<div className="flex h-11 shrink-0 items-center px-1 text-xs font-medium text-muted-foreground">
								设置
							</div>
							{tabs}
						</aside>

						<div className="flex min-w-0 flex-1 flex-col">
							{/* 与左栏顶部对齐，关闭按钮浮在这一行 */}
							<div className="h-11 shrink-0" />
							<TabsContent
								key={activeSection.id}
								value={activeSection.id}
								className="flex min-h-0 flex-1 flex-col"
							>
								<Scroller
									className="min-h-0 flex-1"
									viewportClassName="px-5 pb-5"
								>
									<Suspense fallback={<SectionFallback />}>
										<ActiveSection />
									</Suspense>
								</Scroller>
							</TabsContent>
							<div className="flex shrink-0 items-center justify-end px-5 pb-3">
								<AboutPopover />
							</div>
						</div>
					</Tabs>
				)}
			</DialogContent>
		</Dialog>
	)
}
