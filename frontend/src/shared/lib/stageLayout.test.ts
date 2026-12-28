import { act, fireEvent, renderHook } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { layoutFor, useStageLayout } from './stageLayout'

it('lays a page out by the screen and the way it is held', () => {
  expect(layoutFor(1440, 900)).toBe('columns')
  expect(layoutFor(1024, 698)).toBe('columns')
  expect(layoutFor(3440, 1440)).toBe('columns')
  expect(layoutFor(768, 954)).toBe('tall')
  expect(layoutFor(1024, 1292)).toBe('tall')
  expect(layoutFor(700, 760)).toBe('phone')
  expect(layoutFor(393, 852)).toBe('phone')
  expect(layoutFor(390, 664)).toBe('phone-low')
  expect(layoutFor(375, 635)).toBe('phone-low')
  expect(layoutFor(844, 340)).toBe('side')
  expect(layoutFor(960, 540)).toBe('side')
})

it('keeps the layout while the on-screen keyboard is up', () => {
  vi.stubGlobal('matchMedia', () => ({ matches: true }))
  const resize = (width: number, height: number) =>
    act(() => {
      vi.stubGlobal('innerWidth', width)
      vi.stubGlobal('innerHeight', height)
      fireEvent(window, new Event('resize'))
    })
  const { result } = renderHook(() => useStageLayout())
  resize(768, 954)
  expect(result.current.layout).toBe('tall')

  const field = document.body.appendChild(document.createElement('textarea'))
  act(() => field.focus())
  resize(768, 560)
  expect(result.current.layout).toBe('tall')
  // A press on a button beside the field: the keyboard has not gone yet.
  act(() => field.blur())
  expect(result.current.layout).toBe('tall')
  resize(768, 954)
  resize(954, 768)
  expect(result.current.layout).toBe('columns')
  field.remove()
  vi.unstubAllGlobals()
})
