import { expect, it } from 'vitest'
import { firstStatsLevel, nextStatsLevel } from './statsLevel'

it('goes through every level and back to none', () => {
  expect(nextStatsLevel('off')).toBe('compact')
  expect(nextStatsLevel('compact')).toBe('full')
  expect(nextStatsLevel('full')).toBe('diagnostics')
  expect(nextStatsLevel('diagnostics')).toBe('off')
})

it('starts with every number when the address asks for them', () => {
  expect(firstStatsLevel('')).toBe('off')
  expect(firstStatsLevel('?stats=1')).toBe('diagnostics')
})
