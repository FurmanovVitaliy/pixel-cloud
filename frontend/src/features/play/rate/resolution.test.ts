import { describe, expect, it } from 'vitest'
import { largeScreen, nextResolution, screenToSend } from './resolution'

describe('resolution', () => {
  it('goes auto, 1080p and round', () => {
    expect(nextResolution('auto')).toBe('1080')
    expect(nextResolution('1080')).toBe('auto')
  })

  // The station gives 1440p to a screen of 2560x1440 or more either way round (service.go — sizeFor).
  it('sends the screen as it is on auto', () => {
    expect(screenToSend(3440, 1440, 'auto')).toEqual([3440, 1440])
  })

  it('sends no more than 1080p when the player chose it, in the screen own orientation', () => {
    expect(screenToSend(3840, 2160, '1080')).toEqual([1920, 1080])
    expect(screenToSend(1440, 3120, '1080')).toEqual([1080, 1920])
    expect(screenToSend(1280, 720, '1080')).toEqual([1280, 720])
  })

  it('offers the choice only on a screen that may get 1440p', () => {
    expect(largeScreen(2560, 1440)).toBe(true)
    expect(largeScreen(1440, 3120)).toBe(true)
    expect(largeScreen(2556, 1179)).toBe(false)
    expect(largeScreen(1920, 1080)).toBe(false)
  })
})
