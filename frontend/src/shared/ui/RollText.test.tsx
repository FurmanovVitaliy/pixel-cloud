import { act, cleanup, render } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { RollText } from './RollText'

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

it('rolls the old words out only when the words change, and never doubles the text', () => {
  vi.useFakeTimers()
  const { container, rerender } = render(<RollText text="Steam" />)
  const leaving = () => container.querySelector('.roll-out')?.getAttribute('data-text')
  rerender(<RollText text="Steam" />)
  expect(leaving()).toBeUndefined()
  rerender(<RollText text="Epic" />)
  expect(leaving()).toBe('Steam')
  expect(container.textContent).toBe('Epic')
  act(() => vi.advanceTimersByTime(500))
  expect(leaving()).toBeUndefined()
})
