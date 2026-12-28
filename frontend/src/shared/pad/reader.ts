import type { Dir } from './spatial'

// What the player does with the pad, read from its state: presses, repeats of a held button, releases.
// Buttons follow the browser's Standard Gamepad layout. The left stick walks like the d-pad.
export type PadButton =
  'a' | 'b' | 'x' | 'y' | 'lb' | 'rb' | 'lt' | 'rt' | 'start' | 'l3' | 'r3' | 'home' | 'rsLeft' | 'rsRight' | Dir

export type Press = { button: PadButton; phase: 'down' | 'again' | 'up' }

const BUTTONS: [PadButton, number][] = [
  ['a', 0],
  ['b', 1],
  ['x', 2],
  ['y', 3],
  ['lb', 4],
  ['rb', 5],
  ['lt', 6],
  ['rt', 7],
  ['start', 9],
  ['l3', 10],
  ['r3', 11],
  ['home', 16],
]
const DPAD: [Dir, number][] = [
  ['up', 12],
  ['down', 13],
  ['left', 14],
  ['right', 15],
]
export const isDir = (button: PadButton): button is Dir => DPAD.some(([dir]) => dir === button)

// The stick starts a walk past the first tilt and ends it under the second, so a thumb that shakes at the
// edge does not walk twice.
const TILT_ON = 0.5
const TILT_OFF = 0.35

// A held button repeats after a pause, then steadily.
const AGAIN_FIRST_MS = 400
const AGAIN_NEXT_MS = 130

type PadState = Pick<Gamepad, 'buttons' | 'axes'>

function dirOf(pad: PadState, held: Dir | null): Dir | null {
  for (const [dir, i] of DPAD) if (pad.buttons[i]?.pressed) return dir
  const x = pad.axes[0] ?? 0
  const y = pad.axes[1] ?? 0
  if (Math.max(Math.abs(x), Math.abs(y)) < (held ? TILT_OFF : TILT_ON)) return null
  if (Math.abs(x) > Math.abs(y)) return x > 0 ? 'right' : 'left'
  return y > 0 ? 'down' : 'up'
}

// createReader gives a function that is called on every poll and returns what happened since the last one.
// Browsers reveal a pad only once one of its buttons is pressed on the page: what is held on the first read
// woke the pad, and is not a press until it is let go.
export function createReader() {
  // Each held button and when it repeats next; Infinity for one that woke the pad.
  const held = new Map<PadButton, number>()
  let dir: Dir | null = null
  let fresh = true

  return (pad: PadState, now: number): Press[] => {
    const out: Press[] = []
    dir = dirOf(pad, dir)
    const down = new Set<PadButton>(BUTTONS.filter(([, i]) => pad.buttons[i]?.pressed).map(([name]) => name))
    if (dir) down.add(dir)
    const x = pad.axes[2] ?? 0
    const horizontal = x < 0 ? 'rsLeft' : 'rsRight'
    if (Math.abs(x) > Math.abs(pad.axes[3] ?? 0) && Math.abs(x) >= (held.has(horizontal) ? TILT_OFF : TILT_ON))
      down.add(horizontal)
    for (const button of held.keys())
      if (!down.has(button)) {
        held.delete(button)
        out.push({ button, phase: 'up' })
      }
    for (const button of down) {
      const at = held.get(button)
      if (at === undefined) {
        held.set(button, fresh ? Infinity : now + AGAIN_FIRST_MS)
        if (!fresh) out.push({ button, phase: 'down' })
      } else if (now >= at) {
        held.set(button, now + AGAIN_NEXT_MS)
        out.push({ button, phase: 'again' })
      }
    }
    fresh = false
    return out
  }
}
