import type { Phase } from './rhythm'

// 只在点击开始、继续或开启声音时创建音频上下文。
export class Chimes {
	private audio?: AudioContext
	async enable() {
		const audio = (this.audio ??= new AudioContext())
		if (audio.state !== 'running') await audio.resume()
	}
	play(phase: Phase, volume: number) {
		const audio = this.audio
		if (
			!audio ||
			audio.state !== 'running' ||
			phase === 'hold' ||
			phase === 'recover' ||
			phase === 'idle'
		)
			return
		const bell = phase === 'done' || phase === 'rest'
		const tick = phase === 'prepare'
		const seconds = tick ? 0.09 : bell ? 0.55 : 0.3
		const start = audio.currentTime
		const osc = audio.createOscillator(),
			gain = audio.createGain()
		osc.frequency.setValueAtTime(
			tick ? 530 : bell ? 1046 : phase === 'rise' ? 410 : 720,
			start,
		)
		if (!bell && !tick)
			osc.frequency.exponentialRampToValueAtTime(
				phase === 'rise' ? 720 : 410,
				start + seconds * 0.7,
			)
		gain.gain.setValueAtTime(0, start)
		gain.gain.linearRampToValueAtTime(volume * 0.0015, start + 0.008)
		gain.gain.exponentialRampToValueAtTime(0.0001, start + seconds)
		osc.connect(gain).connect(audio.destination)
		osc.start(start)
		osc.stop(start + seconds)
	}
	close() {
		void this.audio
			?.close()
			.catch((cause) => console.error('关闭提示音失败', cause))
		this.audio = undefined
	}
}
