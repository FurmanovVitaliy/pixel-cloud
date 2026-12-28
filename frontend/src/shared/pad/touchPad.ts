import { rumble } from './feel'

// The on-screen gamepad of a touch screen without a real one: a pad of the Standard Gamepad layout
// that the overlay (TouchGamepad) presses and the pad loop (../gamepad.ts) reads in place of a real
// pad. Only while it is on: with a real pad connected the loop never asks for it.

export const TOUCH_PAD_ID = 'Touch gamepad (STANDARD GAMEPAD)'

const COUNT = 17
const buttons = Array.from({ length: COUNT }, () => ({ pressed: false, touched: false, value: 0 }))
const axes = [0, 0, 0, 0]
let on = false
let stamp = 0

// The pad as the Gamepad API would give it; null while the overlay is off.
const pad = {
  id: TOUCH_PAD_ID,
  index: -1,
  connected: true,
  mapping: 'standard',
  get timestamp() {
    return stamp
  },
  buttons,
  axes,
  // The game's rumble shakes the phone, where it can (feel.ts).
  vibrationActuator: {
    playEffect: (_type: string, p: { duration?: number; strongMagnitude?: number; weakMagnitude?: number }) => {
      rumble(Math.max(p.strongMagnitude ?? 0, p.weakMagnitude ?? 0), p.duration ?? 0)
      return Promise.resolve('complete')
    },
    reset: () => {
      navigator.vibrate?.(0)
      return Promise.resolve('complete')
    },
  },
} as unknown as Gamepad

export function touchPad(): Gamepad | null {
  return on ? pad : null
}

// setTouchPad turns the on-screen pad on or off. Off, everything is let go: nothing stays held on
// the station after the overlay goes.
export function setTouchPad(active: boolean) {
  on = active
  if (!active) releaseTouchPad()
}

export function pressTouch(button: number, down: boolean) {
  const b = buttons[button]
  if (!b || b.pressed === down) return
  b.pressed = down
  b.touched = down
  b.value = down ? 1 : 0
  stamp = performance.now()
}

// moveTouchStick sets stick 0 (left) or 1 (right) to x, y in -1…1, y down as on a real pad.
export function moveTouchStick(stick: 0 | 1, x: number, y: number) {
  axes[stick * 2] = x
  axes[stick * 2 + 1] = y
  stamp = performance.now()
}

export function releaseTouchPad() {
  for (let i = 0; i < COUNT; i++) pressTouch(i, false)
  moveTouchStick(0, 0, 0)
  moveTouchStick(1, 0, 0)
}
