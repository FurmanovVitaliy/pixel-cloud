import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { CHROME_MS, useChrome } from './useChrome'

beforeEach(() => {
  vi.useFakeTimers()
})
afterEach(() => {
  vi.useRealTimers()
})

// jsdom has no PointerEvent; the hook reads only its type and pointerType.
function pointer(type: string, pointerType: string) {
  const e = new Event(type) as Event & { pointerType: string }
  e.pointerType = pointerType
  act(() => {
    window.dispatchEvent(e)
  })
}

function faded() {
  const view = renderHook(() => useChrome(true))
  act(() => {
    vi.advanceTimersByTime(CHROME_MS)
  })
  expect(view.result.current).toBe(false)
  return view
}

it('brings the controls back on a tap, which moves no pointer', () => {
  const view = faded()
  pointer('pointerdown', 'touch')
  expect(view.result.current).toBe(true)
  act(() => {
    vi.advanceTimersByTime(CHROME_MS)
  })
  expect(view.result.current).toBe(false)
})

it('brings them back on a move of the mouse', () => {
  const view = faded()
  pointer('pointermove', 'mouse')
  expect(view.result.current).toBe(true)
})

it('leaves a click of the mouse to the game', () => {
  const view = faded()
  pointer('pointerdown', 'mouse')
  expect(view.result.current).toBe(false)
})

it('keeps them while the game does not stream', () => {
  const view = renderHook(() => useChrome(false))
  act(() => {
    vi.advanceTimersByTime(CHROME_MS * 2)
  })
  expect(view.result.current).toBe(true)
})

it('leaves the mouse to the game that holds it', () => {
  const view = faded()
  Object.defineProperty(document, 'pointerLockElement', { value: document.body, configurable: true })
  try {
    pointer('pointermove', 'mouse')
    expect(view.result.current).toBe(false)
  } finally {
    Reflect.deleteProperty(document, 'pointerLockElement')
  }
})

it('brings them back when the browser gives the game no mouse', () => {
  const view = faded()
  act(() => {
    document.dispatchEvent(new Event('pointerlockerror'))
  })
  expect(view.result.current).toBe(true)
})
