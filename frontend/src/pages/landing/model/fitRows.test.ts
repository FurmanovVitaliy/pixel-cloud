import { expect, it } from 'vitest'
import { fitRows } from './fitRows'

const at = { row: 54, heading: 34 }

it('shares the height between the unlocked and the next ones', () => {
  expect(fitRows(400, 36, 42, at)).toEqual({ recent: 4, next: 2 })
  expect(fitRows(240, 36, 42, at)).toEqual({ recent: 2, next: 1 })
  expect(fitRows(150, 36, 42, at)).toEqual({ recent: 2, next: 0 })
  expect(fitRows(20, 36, 42, at)).toEqual({ recent: 0, next: 0 })
})

it('gives the place of a kind with few to the other', () => {
  expect(fitRows(400, 0, 9, at)).toEqual({ recent: 0, next: 6 })
  expect(fitRows(400, 2, 0, at)).toEqual({ recent: 2, next: 0 })
  expect(fitRows(400, 1, 42, at)).toEqual({ recent: 1, next: 3 })
})

it('stays short on a tall screen', () => {
  expect(fitRows(2000, 36, 42, at)).toEqual({ recent: 5, next: 3 })
})

it('counts by the size of a row on this screen', () => {
  expect(fitRows(400, 36, 42, { row: 80, heading: 50 })).toEqual({ recent: 2, next: 1 })
})

it('gives both kinds the whole height side by side', () => {
  expect(fitRows(240, 36, 42, { ...at, split: true })).toEqual({ recent: 3, next: 3 })
  expect(fitRows(240, 36, 0, { ...at, split: true })).toEqual({ recent: 3, next: 0 })
})
