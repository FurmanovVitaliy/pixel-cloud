import { expect, it } from 'vitest'
import { focusFrom } from './bannerFocus'

const W = 64
const H = 20

// A sky with a figure of another colour standing around the given column.
function picture(figure?: number) {
  const pixels: number[] = []
  for (let y = 0; y < H; y++)
    for (let x = 0; x < W; x++) {
      const inFigure = figure !== undefined && y > 3 && Math.abs(x / W - figure) < 0.08
      pixels.push(...(inFigure ? [150, 60, 30, 255] : [120, 150 + y, 190, 255]))
    }
  return pixels
}

it.each([0.2, 0.5, 0.66, 0.8])('finds the figure at %f of the width', (at) => {
  expect(Math.abs(focusFrom(picture(at), W) - at)).toBeLessThan(0.05)
})

it('keeps the middle of a picture without a figure', () => {
  expect(Math.abs(focusFrom(picture(), W) - 0.5)).toBeLessThan(0.02)
  expect(focusFrom([], W)).toBe(0.5)
})
