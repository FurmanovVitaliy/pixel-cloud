import { describe, expect, it } from 'vitest'
import { nearest, type Box } from './spatial'

const box = (left: number, top: number, w = 100, h = 50): Box => ({ left, top, right: left + w, bottom: top + h })

// A 3×2 grid of cards, 20 px apart.
const grid = [box(0, 0), box(120, 0), box(240, 0), box(0, 70), box(120, 70), box(240, 70)] as const

describe('nearest', () => {
  it('moves along the rows and columns of a grid', () => {
    expect(nearest(grid[0], 'right', [...grid])).toBe(1)
    expect(nearest(grid[1], 'left', [...grid])).toBe(0)
    expect(nearest(grid[1], 'down', [...grid])).toBe(4)
    expect(nearest(grid[5], 'up', [...grid])).toBe(2)
  })

  it('finds nothing past the end of a row', () => {
    expect(nearest(grid[0], 'up', [...grid])).toBe(-1)
    expect(nearest(grid[0], 'left', [...grid])).toBe(-1)
    expect(nearest(grid[2], 'right', [...grid])).toBe(-1)
  })

  it('takes one off the line only when asked to, and sideways only when it lies more ahead than aside', () => {
    expect(nearest(box(0, 0, 50), 'right', [box(300, 200)])).toBe(-1)
    expect(nearest(box(0, 0, 50), 'right', [box(300, 200)], true)).toBe(0)
    expect(nearest(box(0, 0, 50), 'right', [box(80, 200)], true)).toBe(-1)
    expect(nearest(box(0, 0, 50), 'down', [box(300, 200)], true)).toBe(0)
  })

  it('prefers a control in line over a closer one off line', () => {
    const from = box(0, 0)
    const inLine = box(0, 300)
    const offLine = box(150, 60)
    expect(nearest(from, 'down', [offLine, inLine])).toBe(1)
  })

  it('does not take a neighbour lifted a few pixels for the row below', () => {
    const lifted = box(120, -4)
    expect(nearest(lifted, 'down', [grid[0], lifted, grid[4]])).toBe(2)
  })

  it('goes down from a wide field to the first card under it', () => {
    const field = box(0, -60, 400, 44)
    expect(nearest(field, 'down', [...grid])).toBe(0)
  })

  it('reaches a button inside a wide field', () => {
    const field = box(0, 0, 400, 44)
    const clear = box(360, 6, 30, 30)
    expect(nearest(field, 'right', [field, clear])).toBe(1)
    expect(nearest(clear, 'left', [field, clear])).toBe(0)
  })

  it('goes from a link over a field to the field, not to the button inside it', () => {
    const link = box(320, -30, 80, 20)
    expect(nearest(link, 'down', [box(360, 1, 40, 42), box(0, 0, 400, 44)])).toBe(1)
  })
})
