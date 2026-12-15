import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { SLIDE_MS } from './slides'
import { useSlides } from './useSlides'

let hidden = false

beforeEach(() => {
  vi.useFakeTimers()
  hidden = false
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
  window.matchMedia = vi.fn().mockReturnValue({ matches: false }) as never
})
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

it('turns to the next clip when one has played', () => {
  const view = renderHook(() => useSlides())
  act(() => {
    vi.advanceTimersByTime(SLIDE_MS)
  })
  expect(view.result.current[0]).toBe(1)
})

// The turn fell while the tab was hidden: it comes when the tab shows, and the clips go on.
it('turns once the tab shows again, and goes on turning', () => {
  const view = renderHook(() => useSlides())
  hidden = true
  act(() => {
    vi.advanceTimersByTime(SLIDE_MS)
  })
  expect(view.result.current[0]).toBe(0)

  hidden = false
  act(() => {
    document.dispatchEvent(new Event('visibilitychange'))
  })
  expect(view.result.current[0]).toBe(1)

  act(() => {
    vi.advanceTimersByTime(SLIDE_MS)
  })
  expect(view.result.current[0]).toBe(2)
})
