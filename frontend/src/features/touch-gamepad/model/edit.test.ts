import { expect, it } from 'vitest'
import { finished, freeBand, moveTo, overlapping, rename, resetTo, scaleTo, setHidden, setLook } from './edit'
import { defaultProfile, geometry, preset, SCALE_MAX } from '../lib/layout'

it('moves a control in the orientation the screen is held in only', () => {
  const p = defaultProfile()
  const land = moveTo(p, 'start', 422, 40, 844, 390)
  expect(land.layouts[0]!.controls.start.land).toEqual({ ax: 0.5, ay: 0, dx: 0, dy: 10.5 })
  expect(land.layouts[0]!.controls.start.port).toEqual(p.layouts[0]!.controls.start.port)
  const port = moveTo(p, 'start', 195, 40, 390, 844)
  expect(port.layouts[0]!.controls.start.land).toEqual(p.layouts[0]!.controls.start.land)
  // Only the layout in play.
  expect(land.layouts[1]).toBe(p.layouts[1])
})

it('bounds a control between its smallest and largest sizes', () => {
  const p = scaleTo(defaultProfile(), 'face', 9)
  expect(p.layouts[0]!.controls.face.scale).toBe(SCALE_MAX)
})

it('hides and shows a control', () => {
  const p = setHidden(defaultProfile(), 'dpad', true)
  expect(geometry(p.layouts[0]!, 844, 390).some((g) => g.id === 'dpad')).toBe(false)
  expect(setHidden(p, 'dpad', false).layouts[0]!.controls.dpad.hidden).toBe(false)
})

it('names a layout as typed and trims it when kept', () => {
  let p = rename(defaultProfile(), 1, 'My  racing ')
  expect(p.layouts[1]!.name).toBe('My  racing ')
  p = rename(p, 2, '')
  expect(finished(p).layouts.map((l) => l.name)).toEqual(['Standard', 'My  racing', 'Layout 3'])
})

it('starts a layout over from a preset and keeps its name', () => {
  let p = rename(defaultProfile(), 0, 'Mine')
  p = scaleTo(p, 'face', 1.5)
  p = resetTo(p, 'retro')
  expect(p.layouts[0]!.name).toBe('Mine')
  expect(p.layouts[0]!.controls).toEqual(preset('retro').controls)
})

it('bounds the look', () => {
  const p = setLook(defaultProfile(), { opacity: 0, icons: 'pixel', stick: 'fixed' })
  expect(p.layouts[0]).toMatchObject({ opacity: 0.2, icons: 'pixel', stick: 'fixed' })
})

it('marks the controls drawn over another', () => {
  const p = moveTo(defaultProfile(), 'start', 113, 315, 844, 390)
  expect([...overlapping(geometry(p.layouts[0]!, 844, 390))].sort()).toEqual(['lstick', 'start'])
  expect(overlapping(geometry(preset('standard'), 844, 390)).size).toBe(0)
})

it('stands the panel between the controls over and under the middle of the screen', () => {
  // Upright, the shoulders stand over the panel's width: it starts below them, ends above Back.
  const geoms = geometry(preset('standard'), 390, 844)
  const band = freeBand(geoms, 390, 844)
  const lowestTop = Math.max(...geoms.filter((g) => g.cy < 844 / 3).map((g) => g.cy + g.h / 2))
  expect(band.top).toBeGreaterThan(lowestTop)
  const back = geoms.find((g) => g.id === 'back')!
  expect(band.top + band.height).toBeLessThan(back.cy - back.h / 2)
  // On its side the shoulders stand clear of the middle: only the toolbar is over it.
  expect(freeBand(geometry(preset('standard'), 844, 390), 844, 390).top).toBe(60)
})
