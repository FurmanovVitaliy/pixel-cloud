import { describe, expect, it } from 'vitest'
import { DEAD_ZONE, deadZone, dpadAt, faceAt, TouchEngine, type EngineOut } from './engine'
import { BTN, type Geom } from '../lib/layout'

const face: Geom = { id: 'face', kind: 'face', input: -1, cx: 300, cy: 100, w: 90, h: 90 }
const a: Geom = { id: 'start', kind: 'small', input: BTN.START, cx: 150, cy: 100, w: 44, h: 20 }
const lb: Geom = { id: 'lb', kind: 'shoulder', input: BTN.LB, cx: 190, cy: 100, w: 29, h: 20 }
const stick: Geom = { id: 'lstick', kind: 'stick', input: 0, cx: 100, cy: 300, w: 100, h: 100 }

function rig(geoms: Geom[] = [face, a, lb, stick], mode: 'floating' | 'fixed' = 'floating') {
  const log = { down: new Set<number>(), presses: [] as string[], stick: [0, 0] as [number, number], buzz: 0 }
  const out: EngineOut = {
    press: (b, down) => {
      if (down) log.down.add(b)
      else log.down.delete(b)
      log.presses.push(`${down ? '+' : '-'}${b}`)
    },
    stick: (_s, x, y) => {
      log.stick = [x, y]
    },
    showHeld: () => {},
    showStick: () => {},
    buzz: () => log.buzz++,
  }
  const engine = new TouchEngine(out, mode)
  engine.setGeometry(geoms)
  return { engine, log }
}

describe('TouchEngine', () => {
  it('takes a touch a little beyond the drawn edge, and nothing far from every control', () => {
    const { engine, log } = rig([face, a, stick])
    // 1.2 half widths right of Start's centre: outside it, within its touch area.
    expect(engine.down(1, 150 + 22 * 1.2, 100)).toBe(true)
    expect(log.down).toEqual(new Set([BTN.START]))
    expect(engine.down(2, 600, 600)).toBe(false)
  })

  it('gives a touch between two controls to the nearer centre', () => {
    const { engine, log } = rig()
    // Nearer LB (190) than Start (150), inside both touch areas.
    engine.down(1, 176, 100)
    expect(log.down).toEqual(new Set([BTN.LB]))
  })

  it('slides from button to button on the face without lifting, with one buzz per new press', () => {
    const { engine, log } = rig()
    engine.down(1, 300, 140) // A
    expect(log.down).toEqual(new Set([BTN.A]))
    engine.move(1, 340, 100) // B
    expect(log.down).toEqual(new Set([BTN.B]))
    expect(log.presses).toEqual([`+${BTN.A}`, `+${BTN.B}`, `-${BTN.A}`])
    expect(log.buzz).toBe(2)
  })

  it('holds a button while the finger drifts near it, and lets go far off', () => {
    const { engine, log } = rig([a])
    engine.down(1, 150, 100)
    engine.move(1, 150 + 22 * 1.5, 100)
    expect(log.down).toEqual(new Set([BTN.START]))
    engine.move(1, 150 + 22 * 3, 100)
    expect(log.down).toEqual(new Set())
    // Back on it, without lifting: pressed again.
    engine.move(1, 150, 100)
    expect(log.down).toEqual(new Set([BTN.START]))
  })

  it('keeps a button two fingers hold down until both let go', () => {
    const { engine, log } = rig([a])
    engine.down(1, 150, 100)
    engine.down(2, 152, 100)
    engine.up(1)
    expect(log.down).toEqual(new Set([BTN.START]))
    engine.up(2)
    expect(log.down).toEqual(new Set())
  })

  it('centres a floating stick where the thumb lands and follows a thumb past the rim', () => {
    const { engine, log } = rig()
    engine.down(1, 120, 310)
    expect(log.stick).toEqual([0, 0])
    // Full tilt is 40 px (0.8 of the radius); 80 px right drags the centre 40 px along.
    engine.move(1, 200, 310)
    expect(log.stick[0]).toBeCloseTo(1)
    // Turning back answers at once: 20 px left of where the thumb went is half tilt the other way
    // of the dragged centre, not still full right.
    engine.move(1, 140, 310)
    expect(log.stick[0]).toBeLessThan(0)
    engine.up(1)
    expect(log.stick).toEqual([0, 0])
  })

  it('reads a fixed stick from its centre', () => {
    const { engine, log } = rig([stick], 'fixed')
    engine.down(1, 120, 300)
    expect(log.stick[0]).toBeCloseTo(deadZone(0.5, 0)[0])
  })

  it('leaves a stick held by a finger to that finger', () => {
    const { engine } = rig([stick])
    expect(engine.down(1, 100, 300)).toBe(true)
    expect(engine.down(2, 110, 300)).toBe(false)
  })

  it('lets everything go when the controls move', () => {
    const { engine, log } = rig()
    engine.down(1, 300, 140)
    engine.down(2, 100, 300)
    engine.move(2, 150, 300)
    engine.setGeometry([face])
    expect(log.down).toEqual(new Set())
    expect(log.stick).toEqual([0, 0])
  })
})

describe('deadZone', () => {
  it('holds a resting thumb still and starts the travel past it from zero', () => {
    expect(deadZone(DEAD_ZONE * 0.9, 0)).toEqual([0, 0])
    expect(deadZone(DEAD_ZONE + 0.0001, 0)[0]).toBeCloseTo(0, 3)
    expect(deadZone(1, 0)[0]).toBeCloseTo(1)
    const [x, y] = deadZone(0.6, 0.8)
    expect(Math.hypot(x, y)).toBeCloseTo(1)
  })
})

it('reads the d-pad by direction, the corners as both, the middle as none', () => {
  expect(dpadAt(0.5, 0.05)).toEqual([12])
  expect(dpadAt(0.95, 0.5)).toEqual([15])
  expect(dpadAt(0.95, 0.05).sort()).toEqual([12, 15])
  expect(dpadAt(0.5, 0.5)).toEqual([])
})

it('reads A B X Y as the button nearest the finger', () => {
  expect(faceAt(0.5, 0.9)).toEqual([0])
  expect(faceAt(0.9, 0.5)).toEqual([1])
  expect(faceAt(0.1, 0.5)).toEqual([2])
  expect(faceAt(0.5, 0.1)).toEqual([3])
})
