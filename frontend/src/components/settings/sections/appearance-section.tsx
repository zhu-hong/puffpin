import {
	Monitor,
	Moon,
	Radius,
	Square,
	SquareRoundCorner,
	Sun,
} from 'lucide-react'
import { SettingsGroup } from '@/components/settings/settings-group'
import { Button } from '@/components/ui/button'
import { useSidebar } from '@/components/ui/sidebar'
import { Switch } from '@/components/ui/switch'
import { usePreferences } from '@/providers/preferences-provider'

const themeOptions = [
	{ value: 'light', label: '浅色', icon: Sun },
	{ value: 'dark', label: '深色', icon: Moon },
	{ value: 'system', label: '跟随系统', icon: Monitor },
] as const

const radiusOptions = [
	{ value: 'large', label: '大', icon: Radius },
	{ value: 'small', label: '小', icon: SquareRoundCorner },
	{ value: 'none', label: '无', icon: Square },
] as const

export function AppearanceSection() {
	const { theme, radius, setTheme, setRadius } = usePreferences()
	const { isMobile, open, setOpen } = useSidebar()

	return (
		<div className="flex flex-col gap-6">
			<SettingsGroup title="主题">
				<div className="workspace-options flex flex-wrap gap-1 rounded-xl bg-foreground/5 p-1">
					{themeOptions.map(({ value, label, icon: Icon }) => (
						<Button
							key={value}
							aria-pressed={theme === value}
							variant="ghost"
							size="sm"
							className="flex-1 basis-[6rem] gap-1.5"
							onClick={() => setTheme(value)}
						>
							<Icon />
							{label}
						</Button>
					))}
				</div>
			</SettingsGroup>

			<SettingsGroup title="圆角">
				<div className="workspace-options flex flex-wrap gap-1 rounded-xl bg-foreground/5 p-1">
					{radiusOptions.map(({ value, label, icon: Icon }) => (
						<Button
							key={value}
							aria-pressed={radius === value}
							variant="ghost"
							size="sm"
							className="flex-1 basis-[6rem] gap-1.5"
							onClick={() => setRadius(value)}
						>
							<Icon />
							{label}
						</Button>
					))}
				</div>
			</SettingsGroup>
			{!isMobile && (
				<label className="flex items-center justify-between gap-3 text-sm font-medium">
					折叠侧栏
					<Switch
						name="collapse-sidebar"
						checked={!open}
						onCheckedChange={(checked) => setOpen(!checked)}
					/>
				</label>
			)}
		</div>
	)
}
