import { expect, it } from 'vitest'
import { tileSpans } from './tiles'

it('fills every row of the six columns', () => {
  for (let count = 1; count <= 9; count++) {
    const spans = tileSpans(count)
    expect(spans).toHaveLength(count)
    let row = 0
    for (const span of spans) {
      row += span
      expect(row).toBeLessThanOrEqual(6)
      if (row === 6) row = 0
    }
    expect(row).toBe(0)
  }
})
