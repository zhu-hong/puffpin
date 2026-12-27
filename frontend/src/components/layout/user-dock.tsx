import { Settings } from 'lucide-react'
import {
	Tooltip,
	TooltipContent,
	TooltipTrigger,
} from '@/components/ui/tooltip'
import { UserAvatar } from '@/components/user'
import { useUserStore } from '@/lib/user'

type UserDockProps = {
	settingsOpen: boolean
	onOpenSettings: (sectionId?: string) => void
}

// 头像和昵称打开「资料」，齿轮始终贴住右下角。
export function UserDock({ settingsOpen, onOpenSettings }: UserDockProps) {
	const id = useUserStore((s) => s.id)
	const name = useUserStore((s) => s.name)

	return (
		<div className="border-t border-foreground/10 px-1 pt-2">
			<div className="workspace-dock relative">
				<button
					type="button"
					title={name}
					aria-label={`${name}，打开资料`}
					onClick={() => onOpenSettings('profile')}
					className="flex w-full items-center gap-2 rounded-md px-1 py-1 text-left text-sidebar-foreground outline-none ring-sidebar-ring transition-colors hover:bg-sidebar-accent focus-visible:ring-2"
				>
					<UserAvatar
						id={id}
						name={name}
						size={24}
						className="rounded-md"
						decorative
					/>
					<span className="workspace-nickname min-w-0 truncate text-sm">
						{name}
					</span>
				</button>
				<Tooltip>
					<TooltipTrigger
						render={
							<button
								type="button"
								aria-label="设置"
								aria-haspopup="dialog"
								aria-expanded={settingsOpen}
								onClick={() => onOpenSettings()}
								className="absolute right-0 bottom-0 flex size-8 items-center justify-center rounded-md text-sidebar-foreground/70 outline-none ring-sidebar-ring transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2"
							/>
						}
					>
						<Settings className="size-4" />
					</TooltipTrigger>
					<TooltipContent side="top">设置</TooltipContent>
				</Tooltip>
			</div>
		</div>
	)
}
