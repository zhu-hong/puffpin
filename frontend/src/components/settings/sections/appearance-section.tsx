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
import { isWails } from '@/lib/platform'
import { type Accent, usePreferences } from '@/providers/preferences-provider'

// 色板预览色与 index.css 里各 data-accent 的 --primary 亮色值一一对应，属配色数据不是样式覆盖。
const accentOptions: { value: Accent; label: string; color: string }[] = [
	{ value: 'rose', label: '玫粉', color: 'oklch(0.6811 0.2145 355.52)' },
	{ value: 'graphite', label: '石墨', color: 'oklch(0.38 0.03 260)' },
	{ value: 'indigo', label: '靛蓝', color: 'oklch(0.48 0.19 278)' },
	{ value: 'emerald', label: '墨绿', color: 'oklch(0.5 0.13 160)' },
	{ value: 'lavender', label: '薰衣草', color: 'oklch(0.52 0.18 300)' },
	{ value: 'amber', label: '琥珀', color: 'oklch(0.54 0.16 65)' },
]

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
	const {
		theme,
		radius,
		accent,
		glass,
		setTheme,
		setRadius,
		setAccent,
		setGlass,
	} = usePreferences()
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

			<SettingsGroup title="配色">
				<div className="workspace-options grid grid-cols-3 gap-1 rounded-xl bg-foreground/5 p-1">
					{accentOptions.map(({ value, label, color }) => (
						<Button
							key={value}
							aria-pressed={accent === value}
							variant="ghost"
							size="sm"
							className="gap-1.5"
							onClick={() => setAccent(value)}
						>
							<span
								aria-hidden="true"
								className="size-3.5 shrink-0 rounded-full"
								style={{ backgroundColor: color }}
							/>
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
			{isWails && (
				<label className="flex items-center justify-between gap-3 text-sm font-medium">
					毛玻璃窗口
					<Switch
						name="glass-window"
						checked={glass}
						onCheckedChange={(checked) => setGlass(checked)}
					/>
				</label>
			)}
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
