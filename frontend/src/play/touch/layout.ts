// The player's touch layouts: which controls the on-screen gamepad draws, where and how large.
// A place is kept from the nearest edge of the screen, in units that follow the screen's short
// side within bounds, so a layout keeps to the thumbs on a phone and a tablet alike; the screen
// held upright and on its side has a place of its own.

export type ControlId =
  'lstick' | 'rstick' | 'dpad' | 'face' | 'lb' | 'rb' | 'lt' | 'rt' | 'back' | 'start' | 'home' | 'l3' | 'r3'

export type ControlKind = 'stick' | 'dpad' | 'face' | 'shoulder' | 'small' | 'round'

// Buttons of the Standard Gamepad layout.
export const BTN = {
  A: 0,
  B: 1,
  X: 2,
  Y: 3,
  LB: 4,
  RB: 5,
  LT: 6,
  RT: 7,
  BACK: 8,
  START: 9,
  L3: 10,
  R3: 11,
  UP: 12,
  DOWN: 13,
  LEFT: 14,
  RIGHT: 15,
  HOME: 16,
} as const

type ControlSpec = {
  kind: ControlKind
  // The button it presses, or the stick (0 left, 1 right); the clusters press their own four.
  input: number
  label: string
  // Its height in units at scale 1; a shoulder is wider than high, a small button wider still.
  size: number
}

export const CONTROLS: Record<ControlId, ControlSpec> = {
  lstick: { kind: 'stick', input: 0, label: 'Left stick', size: 30 },
  rstick: { kind: 'stick', input: 1, label: 'Right stick', size: 30 },
  dpad: { kind: 'dpad', input: -1, label: 'D-pad', size: 30 },
  face: { kind: 'face', input: -1, label: 'A B X Y', size: 36 },
  lb: { kind: 'shoulder', input: BTN.LB, label: 'LB', size: 11 },
  rb: { kind: 'shoulder', input: BTN.RB, label: 'RB', size: 11 },
  lt: { kind: 'shoulder', input: BTN.LT, label: 'LT', size: 11 },
  rt: { kind: 'shoulder', input: BTN.RT, label: 'RT', size: 11 },
  back: { kind: 'small', input: BTN.BACK, label: 'Back', size: 9 },
  start: { kind: 'small', input: BTN.START, label: 'Start', size: 9 },
  home: { kind: 'small', input: BTN.HOME, label: 'Home', size: 9 },
  l3: { kind: 'round', input: BTN.L3, label: 'L3', size: 11 },
  r3: { kind: 'round', input: BTN.R3, label: 'R3', size: 11 },
}

export const CONTROL_IDS = Object.keys(CONTROLS) as ControlId[]

// The width of a control over its height.
export function aspect(kind: ControlKind): number {
  return kind === 'shoulder' ? 1.45 : kind === 'small' ? 2.2 : 1
}

// A place: the anchor on the screen (0 the left or top edge, 0.5 the middle, 1 the right or
// bottom edge) and the control's centre from it in units.
export type Place = { ax: Anchor; ay: Anchor; dx: number; dy: number }
export type Anchor = 0 | 0.5 | 1

export type ControlSetup = { land: Place; port: Place; scale: number; hidden: boolean }

export type IconStyle = 'clean' | 'pixel'
// floating: the stick's centre is where the thumb lands; fixed: the centre of its ring.
export type StickMode = 'floating' | 'fixed'

export type Layout = {
  name: string
  controls: Record<ControlId, ControlSetup>
  // The look at rest, 0.2…1; a pressed control is always whole.
  opacity: number
  icons: IconStyle
  stick: StickMode
}

export type PresetId = 'standard' | 'action' | 'retro'

// The player's layouts: three to keep and rename, one of them in play.
export type TouchProfile = {
  v: 1
  active: number
  layouts: Layout[]
  haptics: boolean
}

export const LAYOUT_COUNT = 3
export const MAX_NAME = 24
export const SCALE_MIN = 0.6
export const SCALE_MAX = 1.8
export const OPACITY_MIN = 0.2

const p = (ax: Anchor, ay: Anchor, dx: number, dy: number): Place => ({ ax, ay, dx, dy })
const at = (land: Place, port: Place = land, scale = 1, hidden = false): ControlSetup => ({ land, port, scale, hidden })
const off = (land: Place, port: Place = land): ControlSetup => at(land, port, 1, true)

// Standard: every input of the pad. The left thumb has the stick with the d-pad over it, the right
// thumb A B X Y with the right stick under them; shoulders and triggers at the top corners,
// Back and Start at the foot (held upright, between the clusters).
function standard(): Layout {
  return {
    name: 'Standard',
    controls: {
      lstick: at(p(0, 1, 29, -19)),
      rstick: at(p(1, 1, -31, -19)),
      dpad: at(p(0, 1, 20, -52)),
      face: at(p(1, 1, -23, -53), p(1, 1, -21, -53)),
      lt: at(p(0, 0, 12, 22)),
      lb: at(p(0, 0, 31, 22)),
      rb: at(p(1, 0, -31, 22)),
      rt: at(p(1, 0, -12, 22)),
      back: at(p(0.5, 1, -11, -8), p(0.5, 1, 0, -57)),
      start: at(p(0.5, 1, 11, -8), p(0.5, 1, 0, -46)),
      home: off(p(0.5, 0, 0, 22), p(0.5, 1, 0, -68)),
      l3: off(p(0, 1, 52, -8)),
      r3: off(p(1, 1, -54, -8)),
    },
    opacity: 0.85,
    icons: 'clean',
    stick: 'floating',
  }
}

// Action: a 3D game's pad without the d-pad; the sticks and A B X Y larger, the clicks of the
// sticks at hand.
function action(): Layout {
  const s = standard()
  return {
    ...s,
    name: 'Action',
    controls: {
      ...s.controls,
      lstick: at(p(0, 1, 24, -24), p(0, 1, 24, -24), 1.15),
      rstick: at(p(1, 1, -52, -14), p(1, 1, -26, -21)),
      face: at(p(1, 1, -22, -50), p(1, 1, -24, -60), 1.1),
      back: at(p(0.5, 1, -11, -8), p(0, 1, 22, -68)),
      start: at(p(0.5, 1, 11, -8), p(0, 1, 22, -58)),
      dpad: off(p(0, 1, 20, -52)),
      l3: at(p(0, 1, 50, -9)),
      r3: at(p(1, 1, -12, -14), p(1, 1, -52, -46)),
    },
  }
}

// Retro: a 2D game's pad: a large d-pad where the left stick was, A B X Y, the shoulders, Back
// and Start; no sticks.
function retro(): Layout {
  const s = standard()
  return {
    ...s,
    name: 'Retro',
    controls: {
      ...s.controls,
      lstick: off(p(0, 1, 29, -19)),
      rstick: off(p(1, 1, -31, -19)),
      dpad: at(p(0, 1, 27, -27), p(0, 1, 26, -30), 1.3),
      face: at(p(1, 1, -27, -29), p(1, 1, -26, -32), 1.15),
      lt: off(p(0, 0, 12, 22)),
      rt: off(p(1, 0, -12, 22)),
      lb: at(p(0, 0, 14, 22)),
      rb: at(p(1, 0, -14, 22)),
      back: at(p(0.5, 1, -11, -8), p(0.5, 1, 0, -69)),
      start: at(p(0.5, 1, 11, -8), p(0.5, 1, 0, -58)),
    },
  }
}

const PRESETS: Record<PresetId, () => Layout> = { standard, action, retro }
export const PRESET_IDS = Object.keys(PRESETS) as PresetId[]

export function preset(id: PresetId): Layout {
  return PRESETS[id]()
}

export function defaultProfile(): TouchProfile {
  return { v: 1, active: 0, layouts: PRESET_IDS.map(preset), haptics: true }
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))
const num = (v: unknown, fallback: number, lo: number, hi: number) =>
  typeof v === 'number' && Number.isFinite(v) ? clamp(v, lo, hi) : fallback
const anchor = (v: unknown, fallback: Anchor): Anchor => (v === 0 || v === 0.5 || v === 1 ? v : fallback)
const obj = (v: unknown): Record<string, unknown> | null =>
  typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : null

// A place keeps to a few screens from its anchor: a broken value cannot throw a control far off.
const REACH = 400

function parsePlace(v: unknown, fallback: Place): Place {
  const o = obj(v)
  if (!o) return fallback
  return {
    ax: anchor(o.ax, fallback.ax),
    ay: anchor(o.ay, fallback.ay),
    dx: num(o.dx, fallback.dx, -REACH, REACH),
    dy: num(o.dy, fallback.dy, -REACH, REACH),
  }
}

function parseLayout(v: unknown, fallback: Layout): Layout {
  const o = obj(v)
  if (!o) return fallback
  const controls = obj(o.controls) ?? {}
  const out = {} as Record<ControlId, ControlSetup>
  for (const id of CONTROL_IDS) {
    const c = obj(controls[id])
    const f = fallback.controls[id]
    out[id] = c
      ? {
          land: parsePlace(c.land, f.land),
          port: parsePlace(c.port, f.port),
          scale: num(c.scale, f.scale, SCALE_MIN, SCALE_MAX),
          hidden: typeof c.hidden === 'boolean' ? c.hidden : f.hidden,
        }
      : f
  }
  return {
    name: typeof o.name === 'string' && o.name.trim() ? o.name.trim().slice(0, MAX_NAME) : fallback.name,
    controls: out,
    opacity: num(o.opacity, fallback.opacity, OPACITY_MIN, 1),
    icons: o.icons === 'pixel' || o.icons === 'clean' ? o.icons : fallback.icons,
    stick: o.stick === 'fixed' || o.stick === 'floating' ? o.stick : fallback.stick,
  }
}

// parseProfile reads a profile as kept on the server or in the browser: what it lacks or holds
// broken takes the default, so a profile of an older or newer page still plays.
export function parseProfile(v: unknown): TouchProfile {
  const d = defaultProfile()
  const o = obj(v)
  if (!o) return d
  const layouts = Array.isArray(o.layouts) ? o.layouts : []
  return {
    v: 1,
    active: num(o.active, 0, 0, LAYOUT_COUNT - 1) | 0,
    layouts: d.layouts.map((l, i) => parseLayout(layouts[i], l)),
    haptics: typeof o.haptics === 'boolean' ? o.haptics : d.haptics,
  }
}

// The unit in px: the short side's hundredth, kept between bounds so a control is neither too
// small for a thumb on a small phone nor huge on a tablet.
export const UNIT_MIN = 3.4
export const UNIT_MAX = 5.6

export function unitOf(width: number, height: number): number {
  return clamp(Math.min(width, height) / 100, UNIT_MIN, UNIT_MAX)
}

export type Orientation = 'land' | 'port'

export function orientationOf(width: number, height: number): Orientation {
  return height > width ? 'port' : 'land'
}

// A control drawn on the screen: its centre and size in px.
export type Geom = { id: ControlId; kind: ControlKind; input: number; cx: number; cy: number; w: number; h: number }

// geometry places the shown controls of a layout on a screen of width × height px.
export function geometry(layout: Layout, width: number, height: number): Geom[] {
  const unit = unitOf(width, height)
  const o = orientationOf(width, height)
  const out: Geom[] = []
  for (const id of CONTROL_IDS) {
    const c = layout.controls[id]
    if (c.hidden) continue
    const spec = CONTROLS[id]
    const h = spec.size * unit * c.scale
    const w = h * aspect(spec.kind)
    const pl = c[o]
    out.push({
      id,
      kind: spec.kind,
      input: spec.input,
      cx: clamp(pl.ax * width + pl.dx * unit, w / 2, Math.max(w / 2, width - w / 2)),
      cy: clamp(pl.ay * height + pl.dy * unit, h / 2, Math.max(h / 2, height - h / 2)),
      w,
      h,
    })
  }
  return out
}

// placeAt is the place of a control whose centre is dropped at x, y: kept from the nearest edge
// (a third of the screen each way), so it stays by the thumb when the screen is another size.
export function placeAt(x: number, y: number, width: number, height: number): Place {
  const unit = unitOf(width, height)
  const near = (v: number, size: number): Anchor => (v < size / 3 ? 0 : v > (size * 2) / 3 ? 1 : 0.5)
  const ax = near(x, width)
  const ay = near(y, height)
  const round = (v: number) => Math.round(v * 2) / 2
  return { ax, ay, dx: round((x - ax * width) / unit), dy: round((y - ay * height) / unit) }
}
