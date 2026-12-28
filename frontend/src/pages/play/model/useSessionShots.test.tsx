import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { addShot } from '@/entities/journal'
import { useSessionShots } from './useSessionShots'

vi.mock('@/entities/journal', () => ({ addShot: vi.fn().mockResolvedValue([]) }))

let light = 200
beforeEach(() => {
  vi.useFakeTimers()
  light = 200
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
    drawImage: () => {},
    getImageData: () => ({ data: new Uint8ClampedArray([light, light, light, 255]) }),
  } as unknown as CanvasRenderingContext2D)
  vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockReturnValue('data:shot')
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.mocked(addShot).mockClear()
})

const video = { current: { videoWidth: 1920, videoHeight: 1080 } as HTMLVideoElement }
const play = (on: boolean) => renderHook(() => useSessionShots(video, on, 'me|game'))

it('takes a picture every minute of play and one as the player leaves', () => {
  const { unmount } = play(true)
  vi.advanceTimersByTime(29_000)
  expect(addShot).not.toHaveBeenCalled()
  vi.advanceTimersByTime(62_000)
  expect(addShot).toHaveBeenCalledTimes(2)
  unmount()
  expect(addShot).toHaveBeenCalledTimes(3)
  expect(addShot).toHaveBeenLastCalledWith('me|game', 'data:shot')
  vi.advanceTimersByTime(120_000)
  expect(addShot).toHaveBeenCalledTimes(3)
})

it('keeps no black frames and takes none before the game runs', () => {
  play(false)
  light = 0
  play(true)
  vi.advanceTimersByTime(100_000)
  expect(addShot).not.toHaveBeenCalled()
})
