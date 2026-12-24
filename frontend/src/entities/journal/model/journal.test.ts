import { expect, it } from 'vitest'
import { byDay, matching, withShot, type Entry } from './journal'

const minute = 60_000
const session = (at: number, shots: string[]): Entry => ({
  id: 's' + at,
  shelf: 'x',
  kind: 'session',
  at,
  until: at,
  shots,
})
const note = (at: number, text: string): Entry => ({ id: 'n' + at, shelf: 'x', kind: 'note', at, text })

it('goes on with the running session and keeps its last four pictures', () => {
  const { put, remove } = withShot([session(0, ['d', 'c', 'b', 'a'])], 'x', 'e', 5 * minute)
  expect(put).toEqual([{ ...session(0, ['e', 'd', 'c', 'b']), until: 5 * minute }])
  expect(remove).toEqual([])
})

it('starts a new session after a break and leaves the earlier one its last picture', () => {
  const { put } = withShot([session(0, ['b', 'a']), note(1, 'kept')], 'x', 'c', 60 * minute)
  expect(put.map((e) => [e.at, e.shots])).toEqual([
    [60 * minute, ['c']],
    [0, ['b']],
  ])
})

it('lets the oldest sessions go but never a note', () => {
  const many = Array.from({ length: 60 }, (_, i) => session(i * 60 * minute, ['a']))
  const { remove } = withShot([...many, note(0, 'old')], 'x', 'b', 9999 * minute)
  expect(remove).toEqual(['s0'])
})

it('groups by day, searches notes and can hide days without them', () => {
  const day = (d: number) => new Date(2026, 0, d, 12).getTime()
  const days = byDay([session(day(1), ['a']), note(day(2), 'Find the Cave'), session(day(2), ['b'])])
  expect(days.map((d) => d.length)).toEqual([2, 1])
  expect(matching(days, '', true)).toHaveLength(1)
  expect(matching(days, 'cave', false)[0]!.map((e) => e.text)).toEqual(['Find the Cave'])
  expect(matching(days, 'castle', false)).toEqual([])
})
