import { Backpack, Origami, SlidersHorizontal, Star } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
	Popover,
	PopoverContent,
	PopoverTitle,
	PopoverTrigger,
} from '@/components/ui/popover'
import { Scroller } from '@/components/ui/scroller'
import { Slider } from '@/components/ui/slider'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
	type Kind,
	limits,
	presets,
	readSettings,
	type Setting,
	type Settings,
	type Step,
	steps,
} from './rhythm'
import { useMovement } from './store'

export function PocketMenu() {
	const plane = useMovement((s) => s.plane),
		star = useMovement((s) => s.star)
	return (
		<Popover>
			<PopoverTrigger
				render={
					<Button
						variant="ghost"
						size="icon"
						className="size-11"
						title="泡芙的口袋"
						aria-label="泡芙的口袋"
					/>
				}
			>
				<Backpack />
			</PopoverTrigger>
			<PopoverContent align="end" className="w-60 p-4">
				<PopoverTitle>泡芙的口袋</PopoverTitle>
				<div className="flex justify-around gap-3 pt-2 text-center text-xs">
					{(
						[
							[Origami, '纸飞机', plane, '热气球'],
							[Star, '星星', star, '踮脚尖'],
						] as const
					).map(([Icon, name, found, source]) => (
						<div key={name} className="flex flex-col items-center gap-1">
							<Icon
								className={
									found
										? 'size-9 fill-status-warning/20 text-status-warning'
										: 'size-9 text-muted-foreground/40'
								}
								strokeWidth={1.4}
							/>
							<span>{name}</span>
							<span className="text-muted-foreground">
								{found ? '已收藏' : `完成${source}解锁`}
							</span>
						</div>
					))}
				</div>
			</PopoverContent>
		</Popover>
	)
}

export function Options({
	kind,
	settings: s,
	labels,
	totalTime,
	change,
}: {
	kind: Kind
	settings: Settings
	labels: Record<Step, string>
	totalTime: string
	change: (value: Settings) => void
}) {
	const choices = presets[kind]
	const preset = choices.findIndex(
		(p) =>
			p.rise === s.rise &&
			p.hold === s.hold &&
			p.fall === s.fall &&
			p.recover === s.recover &&
			p.reps === s.reps &&
			p.sets === s.sets &&
			p.rest === s.rest,
	)
	function slider(key: Setting, title: string, unit: string) {
		const [min, max] = limits[key]
		const id = `${kind}-${key}`
		return (
			<div
				key={key}
				className="grid min-h-11 grid-cols-[5em_1fr_3.5em] items-center gap-3 text-sm"
			>
				<span id={id}>{title}</span>
				<Slider
					aria-labelledby={id}
					name={id}
					min={min}
					max={max}
					value={[s[key]]}
					onValueChange={(value) =>
						change({ ...s, [key]: Array.isArray(value) ? value[0] : value })
					}
					className="py-4"
				/>
				<span className="text-right text-muted-foreground tabular-nums">
					{s[key]}
					{unit}
				</span>
			</div>
		)
	}
	return (
		<Popover>
			<PopoverTrigger render={<Button variant="ghost" className="h-11" />}>
				<SlidersHorizontal data-icon="inline-start" />
				节奏
			</PopoverTrigger>
			<PopoverContent align="end" className="w-[min(23rem,92vw)] gap-0 p-0">
				<div className="flex items-center justify-between px-4 pt-2">
					<PopoverTitle>运动节奏</PopoverTitle>
					<Button
						variant="ghost"
						className="h-11"
						onClick={() => change(readSettings(kind, null))}
					>
						恢复默认
					</Button>
				</div>
				<Scroller className="max-h-[min(65dvh,30rem)]">
					<div className="px-4 pb-2">
						<Tabs
							value={String(preset)}
							onValueChange={(v) => change({ ...s, ...choices[Number(v)] })}
						>
							<TabsList
								className="w-full group-data-horizontal/tabs:h-11"
								aria-label="节奏预设"
							>
								<TabsTrigger value="0">轻松</TabsTrigger>
								<TabsTrigger value="1">标准</TabsTrigger>
								{preset === -1 && <TabsTrigger value="-1">自定义</TabsTrigger>}
							</TabsList>
						</Tabs>
						{steps.map((step) =>
							step === 'recover' && kind === 'balloon'
								? null
								: slider(step, labels[step], ' 秒'),
						)}
						<div className="border-y">
							{slider('reps', '每组次数', ' 次')}
							{slider('sets', '组数', ' 组')}
							{s.sets > 1 && slider('rest', '组间休息', ' 秒')}
						</div>
						<label className="flex h-11 items-center justify-between">
							准备倒计时
							<Switch
								name={`${kind}-prepare`}
								checked={s.prepare}
								onCheckedChange={(prepare) => change({ ...s, prepare })}
							/>
						</label>
						<label className="flex h-11 items-center justify-between">
							提示音
							<Switch
								name={`${kind}-sound`}
								checked={s.sound}
								onCheckedChange={(sound) => change({ ...s, sound })}
							/>
						</label>
						{s.sound && slider('volume', '音量', '%')}
					</div>
				</Scroller>
				<div className="border-t px-4 py-3 text-xs text-muted-foreground tabular-nums">
					{totalTime}
				</div>
			</PopoverContent>
		</Popover>
	)
}
