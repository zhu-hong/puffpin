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

const THEME_KEY = 'unfurl-theme'
const RADIUS_KEY = 'unfurl-radius'
const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')

function subscribeTheme(onChange: () => void) {
	systemTheme.addEventListener('change', onChange)
	return () => systemTheme.removeEventListener('change', onChange)
}

type Preferences = {
	theme: Theme
	isDark: boolean
	radius: Radius
	setTheme: (theme: Theme) => void
	setRadius: (radius: Radius) => void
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

export function PreferencesProvider({ children }: { children: ReactNode }) {
	const [theme, setThemeState] = useState<Theme>(readTheme)
	const [radius, setRadiusState] = useState<Radius>(readRadius)
	const isDark = useSyncExternalStore(subscribeTheme, () =>
		theme === 'system' ? systemTheme.matches : theme === 'dark',
	)

	useLayoutEffect(() => {
		const root = document.documentElement
		root.classList.toggle('dark', isDark)
		root.style.colorScheme = isDark ? 'dark' : 'light'
		root.dataset.radius = radius
	}, [isDark, radius])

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

	return (
		<PreferencesContext.Provider
			value={{ theme, isDark, radius, setTheme, setRadius }}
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
