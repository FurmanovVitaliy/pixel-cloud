import { expect, it } from 'vitest'
import { inspectLogo, lightenInk } from './logoTrim'

// A picture of w x h transparent pixels with the given ones painted: [x, y, brightness].
function picture(w: number, h: number, painted: [number, number, number][]) {
  const data = new Uint8ClampedArray(w * h * 4)
  for (const [x, y, light] of painted) data.set([light, light, light, 255], (y * w + x) * 4)
  return data
}

it('finds the artwork inside its transparent margins', () => {
  const seen = inspectLogo(
    picture(10, 6, [
      [3, 2, 255],
      [6, 4, 255],
    ]),
    10,
    6,
  )
  expect(seen).toEqual({ box: { x: 3, y: 2, w: 4, h: 3 }, dark: false })
  expect(inspectLogo(picture(4, 4, []), 4, 4)).toBeNull()
})

it('calls a logo dark only when most of it is black ink', () => {
  const row = (black: number) =>
    picture(
      10,
      1,
      Array.from({ length: 10 }, (_, x) => [x, 0, x < black ? 0 : 200]),
    )
  expect(inspectLogo(row(9), 10, 1)?.dark).toBe(true)
  expect(inspectLogo(row(4), 10, 1)?.dark).toBe(false)
})

it('lightens the ink and keeps the colours', () => {
  const data = new Uint8ClampedArray([0, 0, 0, 255, 220, 20, 30, 255])
  lightenInk(data)
  expect([...data]).toEqual([255, 255, 255, 255, 220, 20, 30, 255])
})
