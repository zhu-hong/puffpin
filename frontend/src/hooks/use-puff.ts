import { useNavigate } from '@tanstack/react-router'
import { type RefObject, useEffect } from 'react'
import { useChatStore } from '@/lib/chat-store'

type Mood = 'eyes' | 'happy' | 'sleep' | 'dizzy' | 'shy'
const limit = (x: number) => Math.max(-1, Math.min(1, x))

export function usePuff(
	ref: RefObject<HTMLButtonElement | null>,
	paper: HTMLElement,
	paused: boolean,
) {
	const navigate = useNavigate()
	useEffect(() => {
		if (paused) return
		const button = ref.current!
		const header = button.parentElement!
		const artwork = button.querySelector('svg')!
		const carrier = button.querySelector<HTMLSpanElement>('[data-part="drag"]')!
		const part = (name: string) =>
			button.querySelector<SVGElement>(`[data-part="${name}"]`)!
		const body = part('body'),
			lean = part('lean'),
			pin = part('pin'),
			mouth = part('mouth'),
			blush = part('blush')
		const faces = {
			eyes: part('eyes'),
			sleep: part('sleep'),
			happy: part('happy'),
			dizzy: part('dizzy'),
		}
		const blink = part('blink')
		const float = part('float')
		const sway = part('sway')
		const play = part('play')
		const zzz = part('zzz')
		const zs = [...zzz.querySelectorAll('path')]
		let zzzOn = false
		function sleepZzz(on: boolean) {
			if (zzzOn === on) return
			zzzOn = on
			for (const z of zs) for (const a of z.getAnimations()) a.cancel()
			zzz.style.visibility = on ? 'visible' : 'hidden'
			zzz.style.opacity = on ? '1' : '0'
			if (!on || reduced.matches) return
			// 三枚 z 错峰上升，边升边淡出。
			zs.forEach((z, i) =>
				z.animate(
					[
						{ transform: 'translateY(6px) scale(.6)', opacity: 0 },
						{
							transform: 'translateY(0) scale(.85)',
							opacity: 1,
							offset: 0.28,
						},
						{
							transform: 'translateY(-8px) scale(1)',
							opacity: 1,
							offset: 0.68,
						},
						{ transform: 'translateY(-16px) scale(1.08)', opacity: 0 },
					],
					{
						duration: 3000,
						delay: i * 700,
						iterations: Infinity,
						easing: 'ease-out',
					},
				),
			)
		}
		let blinkTimer = 0
		let playTimer = 0
		let active = false
		let offline = false
		let pending: number | undefined
		let trick: Animation | undefined
		const reduced = matchMedia('(prefers-reduced-motion: reduce)')
		const events = new AbortController()
		const { signal } = events
		let mood: Mood = 'eyes',
			idle = 0,
			stare = 0,
			reset = 0
		let press:
			| {
					id: number
					x: number
					y: number
					startX: number
					startY: number
					dx: number
					dy: number
					vx: number
					vy: number
					time: number
					units: number
					drag: boolean
					woke: boolean
			  }
			| undefined
		let angle = 0,
			turn = 0,
			previous = 0,
			anchor = 0,
			direction = 0,
			rubs = 0,
			lastRub = 0,
			taps = 0,
			lastTap = 0
		let gaze = 'none'
		function motion(
			node: SVGElement,
			frames: string[],
			duration: number,
			iterations = 1,
		) {
			for (const a of node.getAnimations()) a.cancel()
			if (!reduced.matches)
				node.animate(
					frames.map((transform) => ({ transform })),
					{ duration, iterations, easing: 'ease-in-out' },
				)
		}
		// 眼睑在视线内层独立缩放，眨眼时仍能跟随指针。
		function blinkEyes(iterations: number, delay = 0) {
			blink.animate(
				[
					{ transform: 'none' },
					{ transform: 'scaleY(.08)', offset: 0.23 },
					{ transform: 'none', offset: 0.65 },
					{ transform: 'none' },
				],
				{ duration: 240, iterations, delay },
			)
		}
		function scheduleBlink() {
			blinkTimer = window.setTimeout(
				() => {
					if (mood === 'eyes' || mood === 'shy')
						blinkEyes(Math.random() < 0.18 ? 2 : 1)
					scheduleBlink()
				},
				2000 + Math.random() * 3000,
			)
		}
		function schedulePlay() {
			playTimer = window.setTimeout(
				() => {
					if (press || mood !== 'eyes') return
					const side = Math.random() < 0.5 ? -1 : 1
					const choice = Math.random()
					if (choice < 0.4) {
						trick = faces.eyes.animate(
							[
								{ transform: gaze },
								{ transform: `translate(${side * 6}px,-2px)` },
								{ transform: `translate(${-side * 5}px,1px)` },
								{ transform: gaze },
							],
							{ duration: 1300, easing: 'ease-in-out' },
						)
					} else {
						const hop = choice > 0.8
						trick = play.animate(
							(hop
								? [
										'none',
										'scale(1.05,.92)',
										'translateY(-13px) scale(.98,1.04)',
										'scale(1.02,.97)',
										'none',
									]
								: ['none', `rotate(${side * 6}deg)`, 'none']
							).map((transform) => ({ transform })),
							{ duration: hop ? 720 : 1450, easing: 'ease-in-out' },
						)
					}
					schedulePlay()
				},
				3000 + Math.random() * 2200,
			)
		}
		function express(next: Mood, ms = 0) {
			clearTimeout(reset)
			mood = next
			const visible = next === 'shy' ? 'eyes' : next
			for (const [key, node] of Object.entries(faces)) {
				node.style.visibility = key === visible ? 'visible' : 'hidden'
				node.style.opacity = key === visible ? '1' : '0'
			}
			faces.eyes.style.transform =
				next === 'shy' ? 'translate(-6px, 4px)' : gaze
			const smile = next !== 'sleep' && next !== 'dizzy'
			mouth.style.visibility = smile ? 'visible' : 'hidden'
			mouth.style.opacity = smile ? '1' : '0'
			mouth.style.transform =
				next === 'happy'
					? 'scale(1.14)'
					: next === 'shy'
						? 'scale(.55)'
						: 'none'
			blush.style.transform =
				next === 'shy' || next === 'happy' ? 'scale(1.06,1.45)' : 'none'
			sleepZzz(next === 'sleep')
			if (ms) reset = window.setTimeout(() => express('eyes'), ms)
		}
		function rest() {
			clearTimeout(stare)
			clearTimeout(idle)
			clearTimeout(playTimer)
			if (!active || offline) return
			if (trick) {
				trick.cancel()
				trick = undefined
			}
			if (!reduced.matches) schedulePlay()
			idle = window.setTimeout(() => {
				if (press) return
				clearTimeout(playTimer)
				clearTimeout(blinkTimer)
				trick?.cancel()
				for (const node of [float, sway, blink]) {
					for (const animation of node.getAnimations()) animation.cancel()
				}
				lean.style.transform = 'none'
				gaze = 'none'
				express('sleep')
				motion(body, ['none', 'scale(.98,1.035)', 'none'], 2900, Infinity)
			}, 15000)
		}
		function startDrift() {
			if (reduced.matches || !active) return
			if (!offline) scheduleBlink()
			const timing = {
				duration: 3600,
				iterations: Infinity,
				easing: 'ease-in-out',
			}
			float.animate(
				[
					{ transform: 'none' },
					{ transform: 'translateY(-5px) scale(.992,1.012)' },
					{ transform: 'none' },
				],
				timing,
			)
			sway.animate(
				[
					{ transform: 'none' },
					{ transform: 'rotate(-4deg) translateY(-1px)' },
					{ transform: 'none' },
				],
				{ ...timing, delay: 180 },
			)
		}
		function swayDizzy() {
			if (active)
				motion(
					play,
					['none', 'rotate(-6deg)', 'none', 'rotate(6deg)', 'none'],
					2200,
					Infinity,
				)
		}
		function showDisconnect() {
			if (!offline) {
				offline = true
				clearTimeout(blinkTimer)
				trick?.cancel()
				trick = undefined
				rest()
				if (mood === 'sleep') startDrift()
				for (const node of [body, blink]) {
					for (const animation of node.getAnimations()) animation.cancel()
				}
				if (!press) lean.style.transform = 'none'
				express('dizzy')
				swayDizzy()
			}
			const closed = useChatStore.getState().state === 'closed'
			body.style.transform = closed ? 'translateY(9px)' : 'none'
			pin.style.transform = closed ? 'rotate(-24deg)' : 'none'
		}
		function syncConnection() {
			const { state } = useChatStore.getState()
			// 手动重试会经过 connecting，只有收到 welcome 才解除已有的眩晕。
			if (state === 'open') {
				clearTimeout(pending)
				pending = undefined
				if (!offline) return
				offline = false
				body.style.transform = pin.style.transform = 'none'
				express('eyes')
				rest()
				if (!active || reduced.matches) return
				scheduleBlink()
				motion(
					play,
					['none', 'rotate(-9deg)', 'rotate(8deg)', 'rotate(-4deg)', 'none'],
					360,
				)
				blinkEyes(2, 260)
				motion(
					body,
					[
						'none',
						'none',
						'none',
						'scale(1.07,.9)',
						'translateY(-17px) scale(.96,1.05)',
						'scale(1.03,.97)',
						'none',
					],
					980,
				)
			} else if (offline) {
				showDisconnect()
			} else if (state !== 'connecting' && pending === undefined) {
				pending = window.setTimeout(() => {
					pending = undefined
					showDisconnect()
				}, 500)
			}
		}
		function wake() {
			rest()
			if (mood !== 'sleep') return false
			startDrift()
			express('eyes')
			motion(
				body,
				[
					'scale(1.06,.91)',
					'translateY(-15px) scale(.96,1.04)',
					'scale(1.03,.97)',
					'none',
				],
				520,
			)
			return true
		}
		function poke(x: number, y: number) {
			if (offline) {
				motion(blush, ['none', 'scale(1.08,1.45)', 'none'], 420)
				return
			}
			const now = performance.now()
			if (Math.hypot(x + 51, y + 55) < 30) {
				express('happy', 520)
				motion(
					pin,
					[
						'none',
						'translateY(-25px) rotate(170deg)',
						'rotate(360deg)',
						'translateY(-4px) rotate(369deg)',
						'rotate(360deg)',
					],
					650,
				)
				return
			}
			taps = now - lastTap < 420 ? taps + 1 : 1
			lastTap = now
			express('happy', 450)
			if (taps >= 4) {
				taps = 0
				motion(
					body,
					[
						'scale(1.26,.58)',
						'translateY(-26px) scale(.85,1.17)',
						'scale(1.1,.88)',
						'none',
					],
					680,
				)
			} else {
				motion(
					body,
					[
						'none',
						`scale(${1 + 0.05 * taps},${1 - 0.1 * taps})`,
						'scale(.97,1.04)',
						'none',
					],
					380,
				)
				motion(
					part(x < 0 ? 'left' : 'right'),
					[
						'none',
						`translateX(${x < 0 ? 7 : -7}px) scale(.55,.85)`,
						'scale(1.2)',
						'none',
					],
					370,
				)
			}
			motion(pin, ['none', 'rotate(-13deg)', 'rotate(9deg)', 'none'], 480)
		}
		// 固定命中框，所有距离换算为原画坐标，不让身体的回弹影响手势。
		function point(e: PointerEvent, box = artwork.getBoundingClientRect()) {
			return {
				x: 176 * ((e.clientX - box.left) / box.width - 0.5),
				y: 176 * ((e.clientY - box.top) / box.height - 0.5),
			}
		}
		function gesture(x: number, y: number) {
			const now = performance.now(),
				radius = Math.hypot(x, y),
				a = Math.atan2(y, x)
			const delta = a - angle
			// 穿过圆心或从挠痒切换到绕圈时，前一段反向轨迹不抵消新的一圈。
			const step = Math.atan2(Math.sin(delta), Math.cos(delta))
			if (
				radius < 42 ||
				!previous ||
				now - previous > 280 ||
				Math.abs(step) > Math.PI / 2
			) {
				turn = 0
			} else {
				turn = step * turn < 0 ? step : turn + step
			}
			angle = a
			previous = radius < 42 ? 0 : now
			if (Math.abs(turn) > Math.PI * 1.92) {
				turn = 0
				express('dizzy', 1600)
				motion(
					body,
					[
						'none',
						'rotate(10deg)',
						'rotate(-9deg)',
						'rotate(6deg)',
						'rotate(-3deg)',
						'none',
					],
					1400,
				)
				return true
			}
			if (Math.abs(y - 10) > 28 || Math.abs(x) > 84 || now - lastRub > 260) {
				anchor = x
				direction = 0
				rubs = 0
			}
			lastRub = now
			if (Math.abs(x - anchor) > 13) {
				const sign = Math.sign(x - anchor)
				if (direction && sign !== direction) rubs++
				direction = sign
				anchor = x
				if (rubs >= 3) {
					rubs = 0
					express('happy', 960)
					motion(
						body,
						['none', 'rotate(-6deg) scale(1.04,.95)', 'rotate(6deg)', 'none'],
						300,
						3,
					)
					return true
				}
			}
			return false
		}
		let frame = 0
		let strained = false
		// 拖出 32px 硬限位，不拉伸形变，改换眩晕表情。
		const dragLimit = 32
		function dragOffset(p: NonNullable<typeof press>) {
			const distance = Math.hypot(p.dx, p.dy)
			const ratio = distance > dragLimit ? dragLimit / distance : 1
			return { x: p.dx * ratio, y: p.dy * ratio, distance }
		}
		function setStrained(next: boolean) {
			if (strained === next) return
			strained = next
			if (offline) return
			if (next) {
				express('dizzy')
				swayDizzy()
			} else {
				for (const a of play.getAnimations()) a.cancel()
				express('eyes')
			}
		}
		function drawDrag() {
			frame = 0
			if (!press || !press.drag || reduced.matches) return
			const { x, y } = dragOffset(press)
			carrier.style.transform = `translate(${x}px,${y}px)`
			sway.style.rotate = 'none'
		}
		function trackDrag(e: PointerEvent, p: NonNullable<typeof press>) {
			const dx = e.clientX - p.startX,
				dy = e.clientY - p.startY
			if (!p.drag && Math.hypot(dx, dy) < 4) return
			p.drag = true
			const dt = Math.max(4, e.timeStamp - p.time)
			p.vx = (dx - p.dx) / dt
			p.vy = (dy - p.dy) / dt
			p.dx = dx
			p.dy = dy
			p.time = e.timeStamp
			const distance = Math.hypot(dx, dy)
			// 阈值间留回差，避免在 32px 附近抖动。
			if (!strained && distance > dragLimit) setStrained(true)
			else if (strained && distance < dragLimit - 6) setStrained(false)
			// 触屏没有悬停，保留绕圈和挠痒，但表情不再中断拖动。
			if (e.pointerType === 'touch' && !offline && !strained)
				gesture(p.x + dx * p.units, p.y + dy * p.units)
			if (!frame && !reduced.matches) frame = requestAnimationFrame(drawDrag)
		}
		function endPress(releaseTime?: number) {
			cancelAnimationFrame(frame)
			frame = 0
			const p = press
			press = undefined
			if (strained) {
				strained = false
				for (const a of play.getAnimations()) a.cancel()
				if (!offline) express('eyes')
			}
			const from = carrier.style.transform
			carrier.style.transform = 'none'
			sway.style.rotate = 'none'
			if (!p || releaseTime === undefined || reduced.matches) return
			if (!p.drag) {
				carrier.animate([{ transform: from }, { transform: 'none' }], {
					duration: 120,
				})
				return
			}
			const speed =
				releaseTime - p.time < 70 ? Math.min(1, Math.hypot(p.vx, p.vy) / 2) : 0
			const { x, y } = dragOffset(p)
			const impulse = 0.35 + speed * 0.45
			const bounceX = x * impulse
			const bounceY = y * impulse
			carrier.animate(
				[
					{ transform: from, easing: 'cubic-bezier(.3,0,.25,1)' },
					{
						transform: `translate(${-bounceX}px,${-bounceY}px)`,
						offset: 0.45,
						easing: 'ease-in-out',
					},
					{
						transform: `translate(${bounceX * 0.25}px,${bounceY * 0.25}px)`,
						offset: 0.75,
						easing: 'ease-out',
					},
					{ transform: 'none' },
				],
				{ duration: 360 + speed * 100 },
			)
		}
		function move(e: PointerEvent) {
			if (e.currentTarget === paper && button.dataset.compact === 'true') return
			if (
				e.currentTarget === header &&
				button.dataset.compact === 'false' &&
				e.target !== button
			)
				return
			if (!e.isPrimary || (press && press.id !== e.pointerId)) return
			if (press) {
				trackDrag(e, press)
				return
			}
			const { x, y } = point(e)
			const near = Math.hypot(x, y) < 105
			if (mood === 'sleep' && !near) return
			wake()
			if (!offline) gesture(x, y)
			if (offline) {
				blush.style.transform =
					y < -34 && Math.abs(x) < 65 ? 'scale(1.06,1.45)' : 'none'
				return
			}
			if (mood === 'shy') express('eyes')
			if (!reduced.matches) {
				const dx = limit(x / 112),
					dy = limit(y / 112)
				gaze = `translate(${dx * 6}px,${dy * 5}px)`
				faces.eyes.style.transform = gaze
				lean.style.transform = `translate(${dx * 6}px,${dy * 4}px) rotate(${dx * 6}deg) scale(${near ? 1.04 : 1})`
				pin.style.transform = `rotate(${dx * -8}deg)`
			}
			if (near) {
				if (y < -34 && Math.abs(x) < 65 && mood !== 'dizzy')
					express('happy', 600)
				stare = window.setTimeout(() => express('shy'), 3200)
			}
		}
		function release(e: PointerEvent) {
			if (press?.id !== e.pointerId) return
			if (
				e.type === 'pointerup' &&
				(e.clientX !== press.startX + press.dx ||
					e.clientY !== press.startY + press.dy)
			) {
				trackDrag(e, press)
			}
			if (frame) {
				cancelAnimationFrame(frame)
				drawDrag()
			}
			const { x, y, drag, woke } = press
			endPress(e.timeStamp)
			lean.style.transform = 'none'
			rest()
			if (e.type !== 'pointerup' || drag) return
			if (button.dataset.compact === 'true') void navigate({ to: '/' })
			else if (!woke) poke(x, y)
		}
		function leave() {
			if (press) return
			clearTimeout(stare)
			turn = 0
			previous = 0
			gaze = 'none'
			faces.eyes.style.transform = lean.style.transform = 'none'
			if (offline) blush.style.transform = 'none'
			else pin.style.transform = 'none'
			if (mood === 'shy') express('eyes')
		}
		function stop() {
			active = false
			clearTimeout(blinkTimer)
			clearTimeout(playTimer)
			endPress()
			leave()
			clearTimeout(idle)
			clearTimeout(reset)
			for (const a of button.getAnimations({ subtree: true })) a.cancel()
			express(offline ? 'dizzy' : 'eyes')
		}
		function configure() {
			stop()
			sway.style.transition = reduced.matches ? 'none' : 'rotate 130ms ease-out'
			for (const node of [lean, body, pin, blush])
				node.style.transition = reduced.matches
					? 'none'
					: `transform ${node === pin ? 260 : node === blush || node === body ? 340 : 110}ms ease-out`
			for (const node of [...Object.values(faces), mouth])
				node.style.transition = reduced.matches
					? 'none'
					: 'opacity 180ms, visibility 180ms, transform 110ms ease-out'
			zzz.style.transition = reduced.matches
				? 'none'
				: 'opacity 450ms ease, visibility 450ms'
			if (!document.hidden) {
				active = true
				if (offline) swayDizzy()
				startDrift()
				rest()
			}
		}
		header.addEventListener('pointermove', move, { signal })
		header.addEventListener('pointerleave', leave, { signal })
		paper.addEventListener('pointermove', move, { signal })
		paper.addEventListener(
			'pointerleave',
			(e) => {
				if (button.dataset.compact === 'false' && e.relatedTarget !== button)
					leave()
			},
			{ signal },
		)
		button.addEventListener(
			'pointerdown',
			(e) => {
				if (!e.isPrimary || e.button !== 0) return
				const woke = wake()
				previous = lastRub = turn = rubs = 0
				button.setPointerCapture(e.pointerId)
				for (const animation of carrier.getAnimations()) animation.cancel()
				const box = artwork.getBoundingClientRect()
				const { clientX, clientY } = e
				press = {
					id: e.pointerId,
					...point(e, box),
					startX: clientX,
					startY: clientY,
					dx: 0,
					dy: 0,
					vx: 0,
					vy: 0,
					time: e.timeStamp,
					units: 176 / box.width,
					drag: false,
					woke,
				}
				if (!reduced.matches) {
					const bounds = button.getBoundingClientRect()
					carrier.style.transformOrigin = `${clientX - bounds.left}px ${clientY - bounds.top}px`
					carrier.style.transform = 'scale(1.02,.96)'
				}
			},
			{ signal },
		)
		for (const name of [
			'pointerup',
			'pointercancel',
			'lostpointercapture',
		] as const)
			button.addEventListener(name, release, { signal })
		button.addEventListener(
			'click',
			(e) => {
				if (e.detail !== 0) return
				if (button.dataset.compact === 'true') void navigate({ to: '/' })
				else if (!wake()) poke(0, 0)
			},
			{ signal },
		)
		window.addEventListener('blur', stop, { signal })
		window.addEventListener('focus', configure, { signal })
		document.addEventListener('visibilitychange', configure, { signal })
		reduced.addEventListener('change', configure, { signal })
		configure()
		const unsubscribe = useChatStore.subscribe((current, previous) => {
			if (current.state !== previous.state) syncConnection()
		})
		syncConnection()
		return () => {
			unsubscribe()
			clearTimeout(pending)
			events.abort()
			stop()
		}
	}, [ref, paper, navigate, paused])
}
