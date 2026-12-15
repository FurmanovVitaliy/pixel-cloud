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

  it('finds nothing past the edge in line, and takes the nearest off line instead', () => {
    expect(nearest(grid[0], 'up', [...grid])).toBe(-1)
    expect(nearest(grid[0], 'left', [...grid])).toBe(-1)
    // The end of the first row: only the next row lies to the right of its centre.
    expect(nearest(grid[2], 'right', [...grid])).toBe(-1)
    expect(nearest(box(0, 0, 50), 'right', [box(300, 200)])).toBe(0)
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
})
