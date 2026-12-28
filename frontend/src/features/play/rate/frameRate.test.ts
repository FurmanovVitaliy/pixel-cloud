import { describe, expect, it } from 'vitest'
import { fpsChoice, loadFrameRate, nextFrameRate } from './frameRate'

describe('frameRate', () => {
  it('goes 30, 60, auto and round', () => {
    expect(nextFrameRate('30')).toBe('60')
    expect(nextFrameRate('60')).toBe('auto')
    expect(nextFrameRate('auto')).toBe('30')
  })

  // The words are what the station reads (station-node text_input.go, fpsLow and fpsFull).
  it('asks the station for low, full or nothing', () => {
    expect(fpsChoice('30')).toBe('low')
    expect(fpsChoice('60')).toBe('full')
    expect(fpsChoice('auto')).toBeUndefined()
  })

  // The service picks the rate for the bitrate the path holds.
  it('is auto until the player chooses, outside the TV app', () => {
    localStorage.removeItem('pixelcloud.frameRate')
    expect(loadFrameRate()).toBe('auto')
    localStorage.setItem('pixelcloud.frameRate', '60')
    expect(loadFrameRate()).toBe('60')
    localStorage.removeItem('pixelcloud.frameRate')
  })
})
