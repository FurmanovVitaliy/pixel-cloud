import { afterEach, expect, it, vi } from 'vitest'
import { startGamepadLoop } from './gamepad'
import { moveTouchStick, pressTouch, setTouchPad, touchPad, TOUCH_PAD_ID } from './touchPad'

afterEach(() => {
  setTouchPad(false)
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const last = (sent: string[]) => JSON.parse(sent[sent.length - 1]!) as Record<string, unknown>

it('plays through the pad loop as a real pad while it shows and no real pad is there', () => {
  vi.useFakeTimers()
  vi.stubGlobal('navigator', { getGamepads: () => [null] })
  const sent: string[] = []
  const pads: (string | null)[] = []
  const loop = startGamepadLoop(
    (d) => (sent.push(d), true),
    (p) => pads.push(p?.id ?? null),
  )
  setTouchPad(true)
  pressTouch(0, true)
  moveTouchStick(0, 0.5, -1)
  vi.advanceTimersByTime(8)
  expect(pads).toContain(TOUCH_PAD_ID)
  expect(last(sent)).toMatchObject({ btn0: 1, axes0: { x: 0.5, y: -1 } })

  // Put away, it lets everything go: nothing stays held on the station.
  setTouchPad(false)
  expect(touchPad()).toBeNull()
  setTouchPad(true)
  vi.advanceTimersByTime(8)
  expect(last(sent)).toMatchObject({ btn0: 0, axes0: { x: 0, y: 0 } })
  loop.stop()
})

it('gives way to a real pad', () => {
  vi.useFakeTimers()
  const real = { id: 'Xbox (STANDARD GAMEPAD)', connected: true, mapping: 'standard', buttons: [], axes: [0, 0, 0, 0] }
  vi.stubGlobal('navigator', { getGamepads: () => [real] })
  const pads: (string | null)[] = []
  const loop = startGamepadLoop(
    () => true,
    (p) => pads.push(p?.id ?? null),
  )
  setTouchPad(true)
  vi.advanceTimersByTime(8)
  expect(pads).toEqual(['Xbox (STANDARD GAMEPAD)'])
  loop.stop()
})
