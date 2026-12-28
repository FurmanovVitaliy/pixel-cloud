import {
  MAX_NAME,
  OPACITY_MIN,
  orientationOf,
  placeAt,
  preset,
  SCALE_MAX,
  SCALE_MIN,
  type ControlId,
  type Geom,
  type Layout,
  type PresetId,
  type TouchProfile,
} from '../lib/layout'

// The changes the layout editor makes, each giving a new profile: the editor keeps a draft and
// the player's Done keeps it.

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

function withLayout(p: TouchProfile, change: (l: Layout) => Layout): TouchProfile {
  return { ...p, layouts: p.layouts.map((l, i) => (i === p.active ? change(l) : l)) }
}

function withControl(p: TouchProfile, id: ControlId, change: (c: Layout['controls'][ControlId]) => object) {
  return withLayout(p, (l) => ({
    ...l,
    controls: { ...l.controls, [id]: { ...l.controls[id], ...change(l.controls[id]) } },
  }))
}

// moveTo puts a control's centre at x, y on a screen of width × height: the place of the
// orientation the screen is held in, the other kept.
export function moveTo(p: TouchProfile, id: ControlId, x: number, y: number, width: number, height: number) {
  const o = orientationOf(width, height)
  return withControl(p, id, () => ({ [o]: placeAt(x, y, width, height) }))
}

export function scaleTo(p: TouchProfile, id: ControlId, scale: number) {
  return withControl(p, id, () => ({ scale: Math.round(clamp(scale, SCALE_MIN, SCALE_MAX) * 100) / 100 }))
}

export function setHidden(p: TouchProfile, id: ControlId, hidden: boolean) {
  return withControl(p, id, () => ({ hidden }))
}

// rename names a layout as typed; finished trims the names when the draft is kept.
export function rename(p: TouchProfile, index: number, name: string): TouchProfile {
  return { ...p, layouts: p.layouts.map((l, i) => (i === index ? { ...l, name: name.slice(0, MAX_NAME) } : l)) }
}

// finished is the draft as kept: names trimmed, an emptied one named after its place.
export function finished(p: TouchProfile): TouchProfile {
  return { ...p, layouts: p.layouts.map((l, i) => ({ ...l, name: l.name.trim() || `Layout ${i + 1}` })) }
}

// resetTo starts the layout in play anew from a preset, keeping its name.
export function resetTo(p: TouchProfile, id: PresetId): TouchProfile {
  return withLayout(p, (l) => ({ ...preset(id), name: l.name }))
}

export function setLook(p: TouchProfile, look: Partial<Pick<Layout, 'opacity' | 'icons' | 'stick'>>): TouchProfile {
  return withLayout(p, (l) => ({
    ...l,
    ...look,
    opacity: Math.round(clamp(look.opacity ?? l.opacity, OPACITY_MIN, 1) * 100) / 100,
  }))
}

// overlapping: the controls drawn over another, which the editor marks: a finger on one may land
// on the other.
export function overlapping(geoms: Geom[]): Set<ControlId> {
  const out = new Set<ControlId>()
  for (let i = 0; i < geoms.length; i++)
    for (let j = i + 1; j < geoms.length; j++) {
      const a = geoms[i]!
      const b = geoms[j]!
      if (Math.abs(a.cx - b.cx) < (a.w + b.w) / 2 - 2 && Math.abs(a.cy - b.cy) < (a.h + b.h) / 2 - 2) {
        out.add(a.id)
        out.add(b.id)
      }
    }
  return out
}

// The panel's header and the toolbar over it, in px.
const PANEL_HEAD = 44
const TOOLBAR = 60
const PANEL_W = 360

// freeBand is where the panel stands: in the middle of the screen, below the controls of its top
// third and above the rest, so it covers none it can avoid (a phone upright has its shoulders over
// the panel's width). Too narrow a band, and the panel takes what it needs and may be folded.
export function freeBand(geoms: Geom[], width: number, height: number): { top: number; height: number } {
  const left = width / 2 - PANEL_W / 2
  const right = width / 2 + PANEL_W / 2
  let top = TOOLBAR
  let bottom = height - 8
  for (const g of geoms) {
    if (g.cx + g.w / 2 < left || g.cx - g.w / 2 > right) continue
    if (g.cy < height / 3) top = Math.max(top, g.cy + g.h / 2 + 8)
    else bottom = Math.min(bottom, g.cy - g.h / 2 - 8)
  }
  return { top, height: Math.max(160, bottom - top - PANEL_HEAD) }
}
