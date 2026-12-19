import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'

// 只跑纯逻辑单测：不加载 React、Tailwind 这些构建插件，也不需要 DOM。
export default defineConfig({
	// 和 vite.config.ts 保持同一套 @ 别名，单测可以导入真实模块。
	resolve: {
		alias: {
			'@': fileURLToPath(new URL('./src', import.meta.url)),
		},
	},
	test: {
		include: ['src/**/*.test.ts'],
		environment: 'node',
	},
})
