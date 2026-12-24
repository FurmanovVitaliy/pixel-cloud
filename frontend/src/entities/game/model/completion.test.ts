import { expect, it } from 'vitest'
import { timeScale } from './completion'

const hour = 3600000

it('positions elapsed time between the three estimates and caps the pointer at the end', () => {
  const scale = (h: number) => timeScale([10, 30, 70], h * hour)
  expect(scale(0).percent).toBe(0)
  expect(scale(10).percent).toBeCloseTo(100 / 3)
  expect(scale(20).percent).toBeCloseTo(50)
  expect(scale(50).percent).toBeCloseTo((5 * 100) / 6)
  expect(scale(104).percent).toBe(100)
  expect(scale(5).summary).toContain('50% of Main Story')
  expect(scale(15).summary).toContain('50% of Main + Extras')
  expect(scale(35).summary).toContain('50% of Completionist')
  expect(timeScale([77, 121, 172], 6 * 60000).summary).toBe('6m · < 1% of Main Story')
})

it('leaves unavailable estimates out of the elapsed-time comparison', () => {
  const scale = timeScale([0, 24, 0], 6 * hour)
  expect(scale.percent).toBe(25)
  expect(scale.tiers).toHaveLength(1)
  expect(scale.summary).toContain('25% of Main + Extras')
})

it('keeps every label and says so without estimates', () => {
  expect(timeScale(undefined, 0).summary).toBe('No estimates yet')
  expect(timeScale([0, 0, 0], 6 * 60000).summary).toBe('6m · No estimates yet')
  expect(timeScale(undefined, 0).tiers.map((t) => t.end)).toEqual([0, 0, 0])
})
