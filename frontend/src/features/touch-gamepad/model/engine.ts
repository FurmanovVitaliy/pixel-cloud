import { BTN, type ControlId, type Geom, type StickMode } from '../lib/layout'

// The touch engine: which control each finger holds and what the pad then sends. It knows the
// controls only by their geometry, so the drawing (TouchGamepad) stays out of it and every
// rule here is tested without a page.
//
// What makes the pad pleasant to press, each from the guides of console streaming and mobile
// games:
// - a control answers a little beyond its drawn edge (HIT), and among overlapping ones the
//   nearest centre wins, so a thumb that lands between two gets the one it aimed at;
// - a finger slides from button to button without lifting, as on a real pad's face, and holds
//   its button while it drifts within HOLD of it;
// - a floating stick takes its centre where the thumb lands, and the centre follows a thumb that
//   runs past the rim, so turning back answers at once instead of after the way back to the rim;
// - a dead zone keeps a resting thumb from creeping, and the travel past it starts from zero.

// A control answers a touch up to this far from its centre, in its half sizes (1 is the edge).
const HIT = 1.3
// A held button stays held while its finger is within this far.
const HOLD = 1.6
// A stick's full tilt, in its radius.
const REACH = 0.8
// A stick's dead zone, in its full tilt.
export const DEAD_ZONE = 0.1

export type EngineOut = {
  press: (button: number, down: boolean) => void
  stick: (stick: 0 | 1, x: number, y: number) => void
  // The buttons a control shows pressed.
  showHeld: (id: ControlId, held: readonly number[]) => void
  // A stick's ring offset from its place and its knob from the ring, in px; active while held.
  showStick: (id: ControlId, ring: [number, number], knob: [number, number], active: boolean) => void
  // A button went down: the short buzz of a press.
  buzz: () => void
}

type StickFinger = { kind: 'stick'; g: Geom; ox: number; oy: number }
type PressFinger = { kind: 'press'; g: Geom | null; held: number[] }
type Finger = StickFinger | PressFinger

// The distance of x, y from a control's centre in its half sizes: 1 is its edge (an ellipse
// through a shoulder's corners is near enough to its pill).
function reach(g: Geom, x: number, y: number): number {
  return Math.hypot((x - g.cx) / (g.w / 2), (y - g.cy) / (g.h / 2))
}

const [A, B, X, Y, UP, DOWN, LEFT, RIGHT] = [BTN.A, BTN.B, BTN.X, BTN.Y, BTN.UP, BTN.DOWN, BTN.LEFT, BTN.RIGHT]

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
  let best: number = A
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

// What a finger at x, y holds on a control it is on.
function heldOn(g: Geom, x: number, y: number): number[] {
  if (g.kind === 'dpad' || g.kind === 'face') {
    const u = (x - (g.cx - g.w / 2)) / g.w
    const v = (y - (g.cy - g.h / 2)) / g.h
    return g.kind === 'dpad' ? dpadAt(u, v) : faceAt(u, v)
  }
  return [g.input]
}

// deadZone takes a stick's raw tilt (its length up to 1) to what the game gets: nothing inside
// the dead zone, and from zero to full over the rest.
export function deadZone(x: number, y: number, zone = DEAD_ZONE): [number, number] {
  const m = Math.hypot(x, y)
  if (m <= zone) return [0, 0]
  const k = Math.min(1, (m - zone) / (1 - zone)) / m
  return [x * k, y * k]
}

export class TouchEngine {
  private geoms: Geom[] = []
  private fingers = new Map<number, Finger>()
  private pressed = new Set<number>()
  private shown = new Map<ControlId, string>()
  private out: EngineOut
  private mode: StickMode

  constructor(out: EngineOut, mode: StickMode = 'floating') {
    this.out = out
    this.mode = mode
  }

  setMode(mode: StickMode) {
    this.mode = mode
  }

  // setGeometry takes the controls as now drawn; what the fingers held lets go.
  setGeometry(geoms: Geom[]) {
    this.releaseAll()
    this.geoms = geoms
    this.shown.clear()
  }

  // best is the control nearest a touch at x, y within HIT, sticks held by another finger aside.
  private best(x: number, y: number, only?: (g: Geom) => boolean): Geom | null {
    let found: Geom | null = null
    let dist = HIT
    for (const g of this.geoms) {
      if (only && !only(g)) continue
      const d = reach(g, x, y)
      if (d <= dist) {
        dist = d
        found = g
      }
    }
    return found
  }

  private stickTaken(g: Geom): boolean {
    for (const f of this.fingers.values()) if (f.kind === 'stick' && f.g.id === g.id) return true
    return false
  }

  // down: a finger touched at x, y; true when a control took it.
  down(id: number, x: number, y: number): boolean {
    const g = this.best(x, y, (c) => c.kind !== 'stick' || !this.stickTaken(c))
    if (!g) return false
    if (g.kind === 'stick') {
      const f: StickFinger =
        this.mode === 'floating' ? { kind: 'stick', g, ox: x, oy: y } : { kind: 'stick', g, ox: g.cx, oy: g.cy }
      this.fingers.set(id, f)
      this.moveStick(f, x, y)
    } else {
      this.fingers.set(id, { kind: 'press', g, held: heldOn(g, x, y) })
      this.apply()
    }
    return true
  }

  move(id: number, x: number, y: number) {
    const f = this.fingers.get(id)
    if (!f) return
    if (f.kind === 'stick') {
      this.moveStick(f, x, y)
      return
    }
    let g = f.g
    if (!g || reach(g, x, y) > HOLD) g = this.best(x, y, (c) => c.kind !== 'stick')
    f.g = g
    f.held = g ? heldOn(g, x, y) : []
    this.apply()
  }

  up(id: number) {
    const f = this.fingers.get(id)
    if (!f) return
    this.fingers.delete(id)
    if (f.kind === 'stick') {
      this.out.stick(f.g.input as 0 | 1, 0, 0)
      this.out.showStick(f.g.id, [0, 0], [0, 0], false)
    } else {
      this.apply()
    }
  }

  releaseAll() {
    for (const id of [...this.fingers.keys()]) this.up(id)
  }

  private moveStick(f: StickFinger, x: number, y: number) {
    const r = (f.g.w / 2) * REACH
    let vx = (x - f.ox) / r
    let vy = (y - f.oy) / r
    const m = Math.hypot(vx, vy)
    if (m > 1) {
      // Past the rim: a floating centre follows the thumb, a fixed one holds full tilt.
      if (this.mode === 'floating') {
        f.ox = x - (vx / m) * r
        f.oy = y - (vy / m) * r
      }
      vx /= m
      vy /= m
    }
    const [sx, sy] = deadZone(vx, vy)
    this.out.stick(f.g.input as 0 | 1, sx, sy)
    this.out.showStick(f.g.id, [f.ox - f.g.cx, f.oy - f.g.cy], [vx * r, vy * r], true)
  }

  // apply sends what the pressing fingers hold together: a button two fingers hold stays down
  // until both let go.
  private apply() {
    const held = new Set<number>()
    const byControl = new Map<ControlId, number[]>()
    for (const f of this.fingers.values()) {
      if (f.kind !== 'press' || !f.g) continue
      for (const b of f.held) held.add(b)
      byControl.set(f.g.id, [...(byControl.get(f.g.id) ?? []), ...f.held])
    }
    let fresh = false
    for (const b of held) {
      if (this.pressed.has(b)) continue
      this.pressed.add(b)
      this.out.press(b, true)
      fresh = true
    }
    for (const b of [...this.pressed]) {
      if (held.has(b)) continue
      this.pressed.delete(b)
      this.out.press(b, false)
    }
    if (fresh) this.out.buzz()
    for (const g of this.geoms) {
      if (g.kind === 'stick') continue
      const list = [...new Set(byControl.get(g.id) ?? [])].sort((a, b) => a - b)
      const key = list.join(',')
      if ((this.shown.get(g.id) ?? '') === key) continue
      this.shown.set(g.id, key)
      this.out.showHeld(g.id, list)
    }
  }
}
