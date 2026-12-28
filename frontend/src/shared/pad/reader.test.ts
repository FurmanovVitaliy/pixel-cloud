import { expect, it } from 'vitest'
import { createReader } from './reader'

function pad(pressed: number[] = [], axes: number[] = [0, 0, 0, 0]) {
  return {
    axes,
    buttons: Array.from({ length: 17 }, (_, i) => ({ pressed: pressed.includes(i), touched: false, value: 0 })),
  }
}
const RT = 7
const DOWN = 13

it('tells a press once, repeats it while it is held, and tells the release', () => {
  const read = createReader()
  read(pad(), 0)
  expect(read(pad([RT]), 10)).toEqual([{ button: 'rt', phase: 'down' }])
  expect(read(pad([RT]), 300)).toEqual([])
  expect(read(pad([RT]), 420)).toEqual([{ button: 'rt', phase: 'again' }])
  expect(read(pad([RT]), 430)).toEqual([])
  expect(read(pad([RT]), 560)).toEqual([{ button: 'rt', phase: 'again' }])
  expect(read(pad(), 570)).toEqual([{ button: 'rt', phase: 'up' }])
})

it('does not take the press that woke the pad for a press', () => {
  const read = createReader()
  expect(read(pad([DOWN]), 0)).toEqual([])
  expect(read(pad([DOWN]), 5000)).toEqual([])
  read(pad(), 5010)
  expect(read(pad([DOWN]), 5020)).toEqual([{ button: 'down', phase: 'down' }])
})

it('walks with the left stick, and a thumb that shakes at the edge walks once', () => {
  const read = createReader()
  read(pad(), 0)
  expect(read(pad([], [0.6, 0.1]), 10)).toEqual([{ button: 'right', phase: 'down' }])
  expect(read(pad([], [0.42, 0.1]), 20)).toEqual([])
  expect(read(pad([], [0.6, 0.1]), 30)).toEqual([])
  expect(read(pad([], [0.1, 0.1]), 40)).toEqual([{ button: 'right', phase: 'up' }])
  expect(read(pad([], [0.42, 0.1]), 50)).toEqual([])
})

it('turns the reel with the horizontal right stick and leaves vertical scrolling alone', () => {
  const read = createReader()
  read(pad(), 0)
  const tilt = pad([], [0, 0, 0.8, 0.3])
  expect(read(tilt, 10)).toEqual([{ button: 'rsRight', phase: 'down' }])
  expect(read(tilt, 420)).toEqual([{ button: 'rsRight', phase: 'again' }])
  expect(read(pad([], [0, 0, 0.3, 0.8]), 450)).toEqual([{ button: 'rsRight', phase: 'up' }])
})
