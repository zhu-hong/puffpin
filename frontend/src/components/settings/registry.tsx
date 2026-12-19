import type { LucideIcon } from 'lucide-react'
import { HardDrive, LockKeyhole, Palette, User } from 'lucide-react'
import { type ComponentType, type LazyExoticComponent, lazy } from 'react'
import { filterSettingsSections } from './filter-sections'

export type SettingsSection = {
	id: string
	label: string
	icon: LucideIcon
	// 分区按需加载：设置弹窗常驻外壳，但 qrcode 这类依赖不该跟着首屏走。
	component: ComponentType | LazyExoticComponent<ComponentType>
	// wailsOnly 的分类只在 Wails 窗口显示，浏览器页面没有宿主机文件能力。
	wailsOnly?: boolean
}

/**
 * 设置分类的唯一登记处。
 * 新增配置类型：在 sections/ 下写一个分区组件，再往这里加一项，
 * 弹窗外壳不用改。
 */
const allSettingsSections: SettingsSection[] = [
	{
		id: 'appearance',
		label: '外观',
		icon: Palette,
		component: lazy(() =>
			import('@/components/settings/sections/appearance-section').then(
				(module) => ({ default: module.AppearanceSection }),
			),
		),
	},
	{
		id: 'profile',
		label: '资料',
		icon: User,
		component: lazy(() =>
			import('@/components/settings/sections/profile-section').then(
				(module) => ({ default: module.ProfileSection }),
			),
		),
	},
	{
		id: 'cache',
		label: '存储',
		icon: HardDrive,
		component: lazy(() =>
			import('@/components/settings/sections/cache-section').then((module) => ({
				default: module.CacheSection,
			})),
		),
		wailsOnly: true,
	},
	{
		id: 'https',
		label: 'HTTPS',
		icon: LockKeyhole,
		component: lazy(() =>
			import('@/components/settings/sections/https-section').then((module) => ({
				default: module.HttpsSection,
			})),
		),
	},
]

// 缓存目录是 Wails 宿主机上的本地路径，浏览器页面看不到这个分类。
export const settingsSections = filterSettingsSections(
	allSettingsSections,
	typeof hasWails !== 'undefined' && hasWails,
)
