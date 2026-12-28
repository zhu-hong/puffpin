import { History, Loader2, Search, X } from 'lucide-react'
import {
	type KeyboardEvent,
	type RefObject,
	useId,
	useRef,
	useState,
} from 'react'
import { Button } from '@/components/ui/button'
import {
	InputGroup,
	InputGroupAddon,
	InputGroupButton,
	InputGroupInput,
} from '@/components/ui/input-group'
import { Popover, PopoverContent, PopoverTitle } from '@/components/ui/popover'
import { Scroller } from '@/components/ui/scroller'
import { remember } from './search'

const key = 'bf-search.history'
function readHistory(): string[] {
	try {
		const items: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
		if (Array.isArray(items))
			return items.filter((item) => typeof item === 'string').slice(0, 20)
	} catch (error) {
		console.warn('读取搜索记录失败', error)
	}
	return []
}

type FormState = {
	input: RefObject<HTMLInputElement | null>
	open: boolean
	setOpen: (open: boolean) => void
	restoreFocus: () => void
	value: string
	setValue: (q: string) => void
	history: string[]
	submit: (keyword: string) => void
	save: (items: string[]) => void
}

export function useSearchForm(): FormState {
	const input = useRef<HTMLInputElement>(null)
	const [open, setOpen] = useState(false)
	function restoreFocus() {
		input.current?.focus({ preventScroll: true })
		// focus 会同步触发输入框的 onFocus，程序恢复焦点时不展开历史。
		setOpen(false)
	}
	const [value, setValue] = useState('')
	const [history, setHistory] = useState(readHistory)
	function save(items: string[]) {
		setHistory(items)
		try {
			localStorage.setItem(key, JSON.stringify(items))
		} catch (error) {
			console.warn('保存搜索记录失败', error)
		}
	}
	function submit(keyword: string) {
		setValue(keyword)
		save(remember(history, keyword))
	}
	return {
		input,
		open,
		setOpen,
		restoreFocus,
		value,
		setValue,
		history,
		submit,
		save,
	}
}

export function SearchForm({
	form,
	busy,
	showProgress,
	onSearch,
	onClear,
}: {
	form: FormState
	busy: boolean
	showProgress: boolean
	onSearch: (q: string) => void
	onClear: () => void
}) {
	const { input, open, setOpen, restoreFocus, value, setValue, history, save } =
		form
	const anchor = useRef<HTMLDivElement>(null)
	const listId = useId()
	const [active, setActive] = useState(-1)
	const [confirming, setConfirming] = useState(false)
	const composing = useRef(false)
	const endedAt = useRef(-Infinity)
	const visible = open && history.length > 0
	function close(restore = false) {
		if (restore) restoreFocus()
		else setOpen(false)
		setActive(-1)
		setConfirming(false)
	}
	function choose(keyword: string) {
		close(true)
		onSearch(keyword)
	}
	function clear() {
		onClear()
		close(true)
	}
	function handleKey(event: KeyboardEvent<HTMLInputElement>) {
		const native = event.nativeEvent
		if (composing.current || native.isComposing || native.keyCode === 229)
			return
		if (event.key === 'Escape' && visible) {
			event.preventDefault()
			event.stopPropagation()
			close()
			return
		}
		if (event.key === 'Enter') {
			// WebKit 可能先结束组字，再派发候选词确认键。
			if (performance.now() - endedAt.current < 50) {
				event.preventDefault()
				return
			}
			if (visible && active >= 0) {
				event.preventDefault()
				choose(history[active])
			}
			return
		}
		if (
			!history.length ||
			(event.key !== 'ArrowDown' && event.key !== 'ArrowUp')
		)
			return
		event.preventDefault()
		const next =
			event.key === 'ArrowDown'
				? (active + 1) % history.length
				: active <= 0
					? history.length - 1
					: active - 1
		setOpen(true)
		setConfirming(false)
		setActive(next)
		requestAnimationFrame(() =>
			document
				.getElementById(`${listId}-${next}`)
				?.scrollIntoView({ block: 'nearest' }),
		)
	}
	return (
		<form
			role="search"
			className="flex items-center gap-2"
			onSubmit={(event) => {
				event.preventDefault()
				if (!composing.current && value.trim() && !busy) {
					close()
					onSearch(value.trim())
				}
			}}
		>
			<Popover
				open={visible}
				onOpenChange={(next, details) => {
					if (next) return
					if (
						details.event.target instanceof Node &&
						anchor.current?.contains(details.event.target)
					)
						return
					close(details.reason === 'escape-key')
				}}
			>
				<InputGroup ref={anchor} className="h-11 flex-1">
					<InputGroupAddon>
						<Search />
					</InputGroupAddon>
					<InputGroupInput
						ref={input}
						name="resourceSearch"
						role="combobox"
						aria-haspopup="grid"
						aria-expanded={visible}
						aria-controls={visible ? listId : undefined}
						aria-activedescendant={
							visible && active >= 0 ? `${listId}-${active}` : undefined
						}
						placeholder="搜索影片名称"
						aria-label="搜索影片名称"
						autoComplete="off"
						spellCheck={false}
						maxLength={100}
						value={value}
						onFocus={() => setOpen(true)}
						onClick={() => setOpen(true)}
						onKeyDown={handleKey}
						onCompositionStart={() => {
							composing.current = true
							close()
						}}
						onCompositionEnd={() => {
							composing.current = false
							endedAt.current = performance.now()
						}}
						onChange={(e) => {
							const q = e.target.value
							close()
							setValue(q)
							if (!q) onClear()
						}}
					/>
					{value && (
						<InputGroupAddon align="inline-end">
							<InputGroupButton
								aria-label="清空搜索"
								size="icon-sm"
								className="pointer-coarse:size-11"
								onClick={clear}
							>
								<X />
							</InputGroupButton>
						</InputGroupAddon>
					)}
				</InputGroup>
				<PopoverContent
					anchor={anchor}
					align="start"
					initialFocus={false}
					finalFocus={false}
					className="w-(--anchor-width) max-h-(--available-height) gap-1 p-1.5"
					onKeyDown={(event) => {
						if (event.key === 'Escape') {
							event.preventDefault()
							event.stopPropagation()
							close(true)
						}
					}}
				>
					<div className="flex flex-wrap items-center justify-between gap-1 pl-2">
						<PopoverTitle className="text-xs text-muted-foreground">
							{confirming ? '清空全部搜索记录？' : '最近搜索'}
						</PopoverTitle>
						<div className="flex gap-1">
							<Button
								type="button"
								variant="ghost"
								size="sm"
								onClick={(event) => {
									event.currentTarget.focus({ preventScroll: true })
									setActive(-1)
									setConfirming(!confirming)
								}}
							>
								{confirming ? '取消' : '清空记录'}
							</Button>
							{confirming && (
								<Button
									type="button"
									variant="destructive"
									size="sm"
									onClick={() => {
										save([])
										close(true)
									}}
								>
									确认清空
								</Button>
							)}
						</div>
					</div>
					<Scroller className="max-h-56">
						<div role="grid" id={listId} aria-label="最近搜索">
							{history.map((item, index) => (
								<div key={item} role="row" className="flex items-center">
									<div
										role="gridcell"
										className="min-w-0 flex-1"
										id={`${listId}-${index}`}
										aria-selected={index === active}
									>
										<Button
											variant="ghost"
											className="w-full justify-start aria-current:bg-muted active:bg-muted pointer-coarse:h-11"
											aria-current={index === active ? true : undefined}
											type="button"
											onClick={() => choose(item)}
										>
											<History />
											<span className="truncate">{item}</span>
										</Button>
									</div>
									<div role="gridcell">
										<Button
											type="button"
											size="icon"
											variant="ghost"
											className="pointer-coarse:size-11"
											aria-label={`删除记录 ${item}`}
											onClick={() => {
												save(history.filter((q) => q !== item))
												setActive(-1)
												setConfirming(false)
												if (history.length === 1) close(true)
												else input.current?.focus()
											}}
										>
											<X />
										</Button>
									</div>
								</div>
							))}
						</div>
					</Scroller>
				</PopoverContent>
			</Popover>
			<Button
				type="submit"
				className="h-11 min-w-20"
				disabled={!value.trim() || busy}
			>
				{showProgress ? (
					<Loader2
						className="animate-spin motion-reduce:animate-none"
						aria-label="搜索中"
					/>
				) : (
					'搜索'
				)}
			</Button>
		</form>
	)
}
