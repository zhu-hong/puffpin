import { createFileRoute } from '@tanstack/react-router'

// 首页的泡芙由外壳持续挂载，切换工具时保留表情和手势状态。
export const Route = createFileRoute('/')({ component: () => null })
