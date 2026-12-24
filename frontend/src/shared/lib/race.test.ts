import { expect, it } from 'vitest'
import { race } from './race'

it('sends two runners that never arrive together, in an order that changes', () => {
  const runs = Array.from({ length: 200 }, race)
  const arrivals = runs.map((runners) => runners.map((r) => r.delay + r.duration))
  for (const [upper = 0, lower = 0] of arrivals) {
    expect(Math.abs(upper - lower)).toBeGreaterThanOrEqual(139)
    expect(Math.max(upper, lower)).toBeLessThanOrEqual(1081)
  }
  const upperFirst = arrivals.filter(([upper = 0, lower = 0]) => upper < lower).length
  expect(upperFirst).toBeGreaterThan(50)
  expect(upperFirst).toBeLessThan(150)
})
