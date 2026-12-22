import { describe, expect, it } from 'vitest'
import {
  CONTROL_IDS,
  defaultProfile,
  geometry,
  MAX_NAME,
  parseProfile,
  placeAt,
  preset,
  PRESET_IDS,
  SCALE_MAX,
  unitOf,
  UNIT_MAX,
  UNIT_MIN,
} from './layout'

const overlap = (a: { cx: number; cy: number; w: number; h: number }, b: typeof a) =>
  Math.abs(a.cx - b.cx) < (a.w + b.w) / 2 && Math.abs(a.cy - b.cy) < (a.h + b.h) / 2

describe('presets', () => {
  // A phone on its side and upright, a small phone, a tablet.
  const screens: [number, number][] = [
    [844, 390],
    [390, 844],
    [667, 375],
    [1180, 820],
    [820, 1180],
  ]
  for (const id of PRESET_IDS)
    for (const [w, h] of screens)
      it(`${id} on ${w}×${h}: every control on the screen, none over another`, () => {
        const g = geometry(preset(id), w, h)
        expect(g.length).toBeGreaterThan(5)
        for (const c of g) {
          expect(c.cx - c.w / 2).toBeGreaterThanOrEqual(0)
          expect(c.cy - c.h / 2).toBeGreaterThanOrEqual(0)
          expect(c.cx + c.w / 2).toBeLessThanOrEqual(w)
          expect(c.cy + c.h / 2).toBeLessThanOrEqual(h)
        }
        for (let i = 0; i < g.length; i++)
          for (let j = i + 1; j < g.length; j++)
            expect(overlap(g[i]!, g[j]!), `${g[i]!.id} over ${g[j]!.id}`).toBe(false)
      })
})

describe('parseProfile', () => {
  it('gives the default to nothing and to junk', () => {
    expect(parseProfile(null)).toEqual(defaultProfile())
    expect(parseProfile('x')).toEqual(defaultProfile())
    expect(parseProfile([1, 2])).toEqual(defaultProfile())
  })

  it('reads back what it wrote', () => {
    const p = defaultProfile()
    p.active = 2
    p.haptics = false
    p.layouts[1]!.name = 'Mine'
    p.layouts[1]!.controls.face.scale = 1.4
    p.layouts[1]!.controls.face.land = { ax: 0.5, ay: 0, dx: 3, dy: 40 }
    expect(parseProfile(JSON.parse(JSON.stringify(p)))).toEqual(p)
  })

  it('bounds what it reads and fills what is missing', () => {
    const p = parseProfile({
      active: 9,
      layouts: [
        {
          name: 'x'.repeat(100),
          opacity: 5,
          icons: 'neon',
          controls: { face: { scale: 99, hidden: 'yes', land: { ax: 2, dx: 1e9 } } },
        },
      ],
    })
    expect(p.active).toBe(2)
    const l = p.layouts[0]!
    expect(l.name).toHaveLength(MAX_NAME)
    expect(l.opacity).toBe(1)
    expect(l.icons).toBe('clean')
    expect(l.controls.face.scale).toBe(SCALE_MAX)
    expect(l.controls.face.hidden).toBe(false)
    expect(l.controls.face.land.ax).toBe(preset('standard').controls.face.land.ax)
    expect(Math.abs(l.controls.face.land.dx)).toBeLessThan(1000)
    expect(Object.keys(l.controls).sort()).toEqual([...CONTROL_IDS].sort())
    expect(p.layouts).toHaveLength(3)
  })
})

describe('places', () => {
  it('keeps the unit within bounds', () => {
    expect(unitOf(200, 100)).toBe(UNIT_MIN)
    expect(unitOf(3000, 2000)).toBe(UNIT_MAX)
    expect(unitOf(844, 390)).toBeCloseTo(3.9)
  })

  it('places a dropped control from the nearest edge, so geometry puts it back where it fell', () => {
    for (const [x, y] of [
      [60, 330],
      [422, 40],
      [800, 200],
    ] as const) {
      const place = placeAt(x, y, 844, 390)
      const l = preset('standard')
      l.controls.start.land = place
      const g = geometry(l, 844, 390).find((c) => c.id === 'start')!
      expect(g.cx).toBeCloseTo(x, -1)
      expect(g.cy).toBeCloseTo(y, -1)
    }
    expect(placeAt(60, 330, 844, 390)).toMatchObject({ ax: 0, ay: 1 })
    expect(placeAt(800, 40, 844, 390)).toMatchObject({ ax: 1, ay: 0 })
  })
})
