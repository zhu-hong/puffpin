import { ScrollArea as ScrollAreaPrimitive } from '@base-ui/react/scroll-area'
import { cn } from 'cn'
import type * as React from 'react'

type ScrollerOrientation = 'vertical' | 'horizontal' | 'both'

// auto：悬停或滚动时浮现；always：常显；hidden：不画滚动条。
type ScrollerScrollbar = 'auto' | 'always' | 'hidden'

type ScrollerProps = Omit<ScrollAreaPrimitive.Root.Props, 'children'> & {
	/** 可滚动的方向，决定显示哪几条滚动条；默认纵向。 */
	orientation?: ScrollerOrientation
	/** 滚动条出现方式；默认悬停或滚动时浮现。 */
	scrollbar?: ScrollerScrollbar
	/** 挂到实际滚动元素上，用于读写滚动位置。 */
	viewportRef?: React.Ref<HTMLDivElement>
	viewportClassName?: string
	viewportProps?: Omit<
		React.ComponentPropsWithoutRef<'div'>,
		'ref' | 'onScroll'
	>
	onScroll?: React.UIEventHandler<HTMLDivElement>
	children?: React.ReactNode
}

function Scroller({
	className,
	orientation = 'vertical',
	scrollbar = 'auto',
	viewportRef,
	viewportClassName,
	viewportProps,
	onScroll,
	children,
	...props
}: ScrollerProps) {
	const showVertical = orientation !== 'horizontal' && scrollbar !== 'hidden'
	const showHorizontal = orientation !== 'vertical' && scrollbar !== 'hidden'
	const { className: extraViewportClassName, ...restViewportProps } =
		viewportProps ?? {}

	return (
		<ScrollAreaPrimitive.Root
			data-slot="scroller"
			data-scrollbar={scrollbar}
			className={cn(
				'group/scroller relative min-h-0 min-w-0 overflow-hidden',
				className,
			)}
			{...props}
		>
			<ScrollAreaPrimitive.Viewport
				ref={viewportRef}
				data-slot="scroller-viewport"
				className={cn(
					// 调用方只在 Root 上给高度约束时，让滚动视口继承同样的 max-height 才能滚动。
					'size-full max-h-[inherit] rounded-[inherit] outline-none focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-inset',
					viewportClassName,
					extraViewportClassName,
				)}
				onScroll={onScroll}
				{...restViewportProps}
			>
				{/* 视口尺寸不变时由 Content 监听内容增减。保留视口的布局，避免长文本撑宽纵向滚动区。 */}
				<ScrollAreaPrimitive.Content
					className="shrink-0 [display:inherit] [flex-direction:inherit] [gap:inherit]"
					style={showHorizontal ? undefined : { minWidth: 0 }}
				>
					{children}
				</ScrollAreaPrimitive.Content>
			</ScrollAreaPrimitive.Viewport>
			{showVertical && <ScrollerScrollbar orientation="vertical" />}
			{showHorizontal && <ScrollerScrollbar orientation="horizontal" />}
			{showVertical && showHorizontal && (
				<ScrollAreaPrimitive.Corner data-slot="scroller-corner" />
			)}
		</ScrollAreaPrimitive.Root>
	)
}

function ScrollerScrollbar({
	orientation,
}: {
	orientation: 'vertical' | 'horizontal'
}) {
	return (
		<ScrollAreaPrimitive.Scrollbar
			data-slot="scroller-scrollbar"
			orientation={orientation}
			className={cn(
				'flex touch-none p-[3px] opacity-0 transition-opacity duration-200 select-none data-hovering:opacity-100 data-scrolling:opacity-100 group-hover/scroller:opacity-100 group-data-[scrollbar=always]/scroller:opacity-100',
				orientation === 'vertical' ? 'w-2.5' : 'h-2.5 flex-col',
			)}
		>
			<ScrollAreaPrimitive.Thumb
				data-slot="scroller-thumb"
				className="relative flex-1 rounded-full bg-foreground/25 transition-colors hover:bg-foreground/40"
			/>
		</ScrollAreaPrimitive.Scrollbar>
	)
}

export type { ScrollerOrientation, ScrollerScrollbar }
export { Scroller }
