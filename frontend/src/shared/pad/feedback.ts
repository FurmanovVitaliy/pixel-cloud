import { preference } from '@/shared/lib/interfacePrefs'

// Feedback of the gamepad's walk through the site: a short sound for each step and a light
// rumble in a few places only (a press, the end of the page). The sounds are synthesized, no
// files to load. Browsers without vibrationActuator (Firefox) or without audio skip it quietly.
export type Cue = 'move' | 'press' | 'back' | 'edge'

const SOUND: Record<Cue, { from: number; to: number; ms: number; gain: number }> = {
  move: { from: 620, to: 560, ms: 40, gain: 0.06 },
  press: { from: 380, to: 540, ms: 70, gain: 0.09 },
  back: { from: 460, to: 300, ms: 80, gain: 0.08 },
  edge: { from: 150, to: 110, ms: 100, gain: 0.12 },
}

const RUMBLE: Partial<Record<Cue, { duration: number; weakMagnitude: number; strongMagnitude: number }>> = {
  press: { duration: 40, weakMagnitude: 0.3, strongMagnitude: 0 },
  edge: { duration: 70, weakMagnitude: 0.2, strongMagnitude: 0.4 },
}

let audio: AudioContext | null = null

export function cue(kind: Cue, pad: Gamepad) {
  if (preference('haptics') !== 'Off') rumble(kind, pad)
  if (preference('sounds') !== 'Off') sound(kind)
}

function rumble(kind: Cue, pad: Gamepad) {
  const effect = RUMBLE[kind]
  const actuator = (pad as Gamepad & { vibrationActuator?: GamepadHapticActuator | null }).vibrationActuator
  if (!effect || !actuator?.playEffect) return
  actuator.playEffect('dual-rumble', { startDelay: 0, ...effect }).catch(() => {})
}

function sound(kind: Cue) {
  try {
    audio ??= new AudioContext()
    // A context made before the player touched the page starts suspended.
    if (audio.state === 'suspended') void audio.resume()
    const { from, to, ms, gain } = SOUND[kind]
    const now = audio.currentTime
    const end = now + ms / 1000
    const osc = audio.createOscillator()
    const amp = audio.createGain()
    osc.type = 'sine'
    osc.frequency.setValueAtTime(from, now)
    osc.frequency.exponentialRampToValueAtTime(to, end)
    amp.gain.setValueAtTime(gain, now)
    amp.gain.exponentialRampToValueAtTime(0.0001, end)
    osc.connect(amp).connect(audio.destination)
    osc.start(now)
    osc.stop(end)
  } catch {
    // No audio in this browser.
  }
}
