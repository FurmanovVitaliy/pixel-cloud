import { renderHook } from '@testing-library/react'
import type { PointerEvent } from 'react'
import { expect, it, vi } from 'vitest'
import { useSwipe } from './useSwipe'

const at = (x: number, y: number, t: number, pointerType = 'touch') =>
  ({
    clientX: x,
    clientY: y,
    timeStamp: t,
    pointerId: 1,
    pointerType,
    currentTarget: { setPointerCapture() {} },
  }) as unknown as PointerEvent

function swipe() {
  const onMove = vi.fn()
  const onEnd = vi.fn()
  const { result } = renderHook(() => useSwipe({ onMove, onEnd }))
  return { h: result.current, onMove, onEnd }
}

it('follows a sideways finger and reports the flick it ends with', () => {
  const { h, onMove, onEnd } = swipe()
  h.onPointerDown(at(200, 100, 0))
  h.onPointerMove(at(180, 101, 16))
  h.onPointerMove(at(140, 102, 32))
  h.onPointerUp(at(140, 102, 40))
  expect(onMove).toHaveBeenLastCalledWith(-60)
  expect(onEnd).toHaveBeenCalledWith(-60, -2.5)
})

it('leaves an upward or downward move to the page scroll', () => {
  const { h, onMove, onEnd } = swipe()
  h.onPointerDown(at(200, 100, 0))
  h.onPointerMove(at(195, 130, 16))
  h.onPointerMove(at(150, 140, 32))
  h.onPointerUp(at(150, 140, 40))
  expect(onMove).not.toHaveBeenCalled()
  expect(onEnd).not.toHaveBeenCalled()
})

it('has no flick when the finger stopped before it lifted, and leaves a mouse to the arrows', () => {
  const { h, onEnd } = swipe()
  h.onPointerDown(at(200, 100, 0))
  h.onPointerMove(at(120, 100, 16))
  h.onPointerUp(at(120, 100, 300))
  expect(onEnd).toHaveBeenCalledWith(-80, 0)

  const mouse = swipe()
  mouse.h.onPointerDown(at(200, 100, 0, 'mouse'))
  mouse.h.onPointerMove(at(100, 100, 16, 'mouse'))
  expect(mouse.onMove).not.toHaveBeenCalled()
})
