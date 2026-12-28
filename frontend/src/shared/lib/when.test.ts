import { expect, it } from 'vitest'
import { when } from './when'

// The sessions' times read on the 24-hour clock, whatever the language's own habit.
it('writes a session time on the 24-hour clock', () => {
  const shown = when('2026-12-11T12:44:00')
  expect(shown).toContain('12:44')
  expect(shown).not.toMatch(/AM|PM/)
  expect(when('2026-12-11T00:05:00')).toContain('00:05')
})

it('writes a dash for a time it cannot read', () => {
  expect(when('not a date')).toBe('—')
})
