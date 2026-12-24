import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { useMenuKeys } from './useMenuKeys'

const game = vi.fn()
afterEach(() => {
  cleanup()
  window.removeEventListener('keydown', game)
  vi.clearAllMocks()
})

function press(code: string, how: KeyboardEventInit = { ctrlKey: true }) {
  const e = new KeyboardEvent('keydown', { code, cancelable: true, ...how })
  window.dispatchEvent(e)
  return e
}

it('takes its two keys before the game gets them', () => {
  const menu = vi.fn()
  const stats = vi.fn()
  renderHook(() => useMenuKeys(true, menu, stats))
  window.addEventListener('keydown', game)
  expect(press('KeyM').defaultPrevented).toBe(true)
  press('KeyH')
  press('KeyH', { ctrlKey: true, repeat: true })
  expect(menu).toHaveBeenCalledTimes(1)
  expect(stats).toHaveBeenCalledTimes(1)
  expect(game).not.toHaveBeenCalled()
})

it('leaves every other key to the game, and all of them while the game is not on the screen', () => {
  const menu = vi.fn()
  const view = renderHook(({ on }) => useMenuKeys(on, menu), { initialProps: { on: true } })
  window.addEventListener('keydown', game)
  press('KeyM', {})
  press('KeyM', { ctrlKey: true, shiftKey: true })
  press('KeyH')
  expect(game).toHaveBeenCalledTimes(3)
  view.rerender({ on: false })
  press('KeyM')
  expect(game).toHaveBeenCalledTimes(4)
  expect(menu).not.toHaveBeenCalled()
})
