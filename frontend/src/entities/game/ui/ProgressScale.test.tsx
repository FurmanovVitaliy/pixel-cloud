import { act, cleanup, render } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ProgressScale } from './ProgressScale'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

const scale = (main: number) => <ProgressScale gameName="Game" progress={{ hours: [main, 0, 0], playedMs: 0 }} />

it('counts minutes along with the hours, in and out', () => {
  vi.useFakeTimers()
  const { container, rerender } = render(scale(20))
  const time = () => container.querySelector('dd')!.textContent
  const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms))
  expect(time()).toBe('20h')

  rerender(scale(26.5))
  wait(100)
  const [, hours, minutes] = time()!
    .match(/^(\d+)h (\d\d)m$/)!
    .map(Number)
  expect(hours).toBeGreaterThanOrEqual(20)
  expect(hours).toBeLessThan(26)
  expect(minutes).toBeGreaterThan(0)
  expect(minutes).toBeLessThan(30)
  wait(700)
  expect(time()).toBe('26h 30m')

  rerender(scale(10))
  wait(100)
  expect(container.querySelector('[data-leaving]')).not.toBeNull()
  wait(700)
  expect(time()).toBe('10h')
})

it('shows a time under an hour in minutes alone', () => {
  const { container } = render(scale(0.75))
  expect(container.querySelector('dd')!.textContent).toBe('45m')
})
