import {
	createContext,
	type ReactNode,
	useContext,
	useLayoutEffect,
	useState,
	useSyncExternalStore,
} from 'react'

type Theme = 'light' | 'dark' | 'system'
type Radius = 'large' | 'small' | 'none'
export type Accent =
	'rose' | 'graphite' | 'indigo' | 'emerald' | 'lavender' | 'amber'

const THEME_KEY = 'unfurl-theme'
const RADIUS_KEY = 'unfurl-radius'
const ACCENT_KEY = 'unfurl-accent'
const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')

function subscribeTheme(onChange: () => void) {
	systemTheme.addEventListener('change', onChange)
	return () => systemTheme.removeEventListener('change', onChange)
}

type Preferences = {
	theme: Theme
	isDark: boolean
	radius: Radius
	accent: Accent
	setTheme: (theme: Theme) => void
	setRadius: (radius: Radius) => void
	setAccent: (accent: Accent) => void
}

const PreferencesContext = createContext<Preferences | null>(null)

function readTheme(): Theme {
	try {
		const stored = localStorage.getItem(THEME_KEY)
		if (stored === 'light' || stored === 'dark' || stored === 'system')
			return stored
	} catch (cause) {
		console.warn('读取主题设置失败，回退到系统主题', cause)
	}
	return 'system'
}

function readRadius(): Radius {
	try {
		const stored = localStorage.getItem(RADIUS_KEY)
		if (stored === 'large' || stored === 'small' || stored === 'none')
			return stored
	} catch (cause) {
		console.warn('读取圆角设置失败，回退到小圆角', cause)
	}
	return 'small'
}

const ACCENTS: readonly Accent[] = [
	'rose',
	'graphite',
	'indigo',
	'emerald',
	'lavender',
	'amber',
]

function readAccent(): Accent {
	try {
		const stored = localStorage.getItem(ACCENT_KEY)
		if (ACCENTS.includes(stored as Accent)) return stored as Accent
	} catch (cause) {
		console.warn('读取配色设置失败，回退到玫粉', cause)
	}
	return 'rose'
}

export function PreferencesProvider({ children }: { children: ReactNode }) {
	const [theme, setThemeState] = useState<Theme>(readTheme)
	const [radius, setRadiusState] = useState<Radius>(readRadius)
	const [accent, setAccentState] = useState<Accent>(readAccent)
	const isDark = useSyncExternalStore(subscribeTheme, () =>
		theme === 'system' ? systemTheme.matches : theme === 'dark',
	)

	useLayoutEffect(() => {
		const root = document.documentElement
		root.classList.toggle('dark', isDark)
		root.style.colorScheme = isDark ? 'dark' : 'light'
		root.dataset.radius = radius
		if (accent === 'rose') delete root.dataset.accent
		else root.dataset.accent = accent
	}, [isDark, radius, accent])

	const setTheme = (next: Theme) => {
		try {
			localStorage.setItem(THEME_KEY, next)
		} catch (cause) {
			console.warn('保存主题设置失败', cause)
		}
		setThemeState(next)
	}

	const setRadius = (next: Radius) => {
		try {
			localStorage.setItem(RADIUS_KEY, next)
		} catch (cause) {
			console.warn('保存圆角设置失败', cause)
		}
		setRadiusState(next)
	}

	const setAccent = (next: Accent) => {
		try {
			localStorage.setItem(ACCENT_KEY, next)
		} catch (cause) {
			console.warn('保存配色设置失败', cause)
		}
		setAccentState(next)
	}

	return (
		<PreferencesContext.Provider
			value={{ theme, isDark, radius, accent, setTheme, setRadius, setAccent }}
		>
			{children}
		</PreferencesContext.Provider>
	)
}

export function usePreferences(): Preferences {
	const context = useContext(PreferencesContext)
	if (!context)
		throw new Error('usePreferences must be used within PreferencesProvider')
	return context
}
