import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { formatClock, formatCountdown, useSessionClock } from './clock'

beforeEach(() => {
  vi.useFakeTimers()
})
afterEach(() => {
  vi.useRealTimers()
})

it('writes a time as a player reads it', () => {
  expect(formatClock(6_400)).toBe('0:06')
  expect(formatClock(807_000)).toBe('13:27')
  expect(formatClock(3_725_000)).toBe('1:02:05')
  expect(formatClock(-1)).toBe('0:00')
})

it('counts the last second until it is over', () => {
  expect(formatCountdown(300_000)).toBe('5:00')
  expect(formatCountdown(200)).toBe('0:01')
  expect(formatCountdown(0)).toBe('0:00')
  expect(formatCountdown(-500)).toBe('0:00')
})

const pass = (ms: number) =>
  act(() => {
    vi.advanceTimersByTime(ms)
  })

it('counts only the time the game is on the screen, and anew after a new start', () => {
  const view = renderHook(({ on, attempt }) => useSessionClock(on, attempt), {
    initialProps: { on: false, attempt: 0 },
  })
  pass(5_000)
  expect(view.result.current.ran).toBe(false)
  view.rerender({ on: true, attempt: 0 })
  pass(10_000)
  expect(view.result.current.ran).toBe(true)
  // The connection is lost for a while.
  view.rerender({ on: false, attempt: 0 })
  pass(60_000)
  view.rerender({ on: true, attempt: 0 })
  pass(2_000)
  expect(view.result.current.played()).toBe(12_000)

  view.rerender({ on: false, attempt: 1 })
  expect(view.result.current.ran).toBe(false)
  expect(view.result.current.played()).toBe(0)
})
