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
  vibrationActuator: null,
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

const [A, B, X, Y, UP, DOWN, LEFT, RIGHT] = [0, 1, 2, 3, 12, 13, 14, 15]

// The d-pad answers the direction from its centre, diagonals included; its middle holds nothing.
export function dpadAt(x: number, y: number): number[] {
  const dx = x - 0.5
  const dy = y - 0.5
  if (Math.hypot(dx, dy) < 0.12) return []
  const angle = (Math.atan2(dy, dx) * 180) / Math.PI
  const out: number[] = []
  // Each direction holds a sector of 135°, so the corners between two hold both.
  const near = (a: number) => Math.abs(((angle - a + 540) % 360) - 180) <= 67.5
  if (near(-90)) out.push(UP)
  if (near(90)) out.push(DOWN)
  if (near(180)) out.push(LEFT)
  if (near(0)) out.push(RIGHT)
  return out
}

// A B X Y: the button nearest the finger, as their places on the pad's face.
export function faceAt(x: number, y: number): number[] {
  const centres: [number, number, number][] = [
    [Y, 0.5, 1 / 6],
    [X, 1 / 6, 0.5],
    [B, 5 / 6, 0.5],
    [A, 0.5, 5 / 6],
  ]
  let best = A
  let dist = Infinity
  for (const [button, cx, cy] of centres) {
    const d = Math.hypot(x - cx, y - cy)
    if (d < dist) {
      dist = d
      best = button
    }
  }
  return [best]
}
