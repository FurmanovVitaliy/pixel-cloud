import { describe, expect, it } from 'vitest'
import { cursorPlace, parseCursor } from './cursor'

describe('parseCursor', () => {
  it('reads the station message', () => {
    expect(parseCursor('{"type":"cursor","x":10,"y":20,"w":1920,"h":1080,"shown":true}')).toEqual({
      type: 'cursor',
      x: 10,
      y: 20,
      w: 1920,
      h: 1080,
      shown: true,
    })
  })

  it('takes anything else for no cursor', () => {
    for (const data of [
      '{"type":"rumble","ms":5}',
      '{"type":"cursor","x":1}',
      '{"type":"cursor","x":1,"y":1,"w":0,"h":1}',
      'cursor',
      7,
      null,
    ]) {
      expect(parseCursor(data)).toBeNull()
    }
  })
})

describe('cursorPlace', () => {
  const msg = { type: 'cursor' as const, x: 1280, y: 720, w: 2560, h: 1440, shown: true }

  it('puts the game screen in the picture as the video shows it', () => {
    expect(cursorPlace(msg, { width: 1920, height: 1080 }, { width: 1920, height: 1080 })).toEqual({
      left: 960,
      top: 540,
    })
  })

  it('counts the bars of a picture shown whole', () => {
    // 16:9 in a 4:3 box: bars above and below.
    expect(cursorPlace({ ...msg, x: 0, y: 0 }, { width: 1600, height: 1200 }, { width: 1920, height: 1080 })).toEqual({
      left: 0,
      top: 150,
    })
    // 16:9 in a wider box: bars at the sides.
    expect(cursorPlace({ ...msg, x: 0, y: 0 }, { width: 2400, height: 1080 }, { width: 1920, height: 1080 })).toEqual({
      left: 240,
      top: 0,
    })
  })

  it('fits a window of another shape into the picture as gamescope does', () => {
    // A 4:3 sign-in window in a 16:9 picture: bars at the sides, 1440 wide.
    const win = { type: 'cursor' as const, x: 400, y: 300, w: 800, h: 600, shown: true }
    expect(cursorPlace(win, { width: 1920, height: 1080 }, { width: 1920, height: 1080 })).toEqual({
      left: 960,
      top: 540,
    })
    expect(cursorPlace({ ...win, x: 0, y: 0 }, { width: 1920, height: 1080 }, { width: 1920, height: 1080 })).toEqual({
      left: 240,
      top: 0,
    })
  })

  it('waits for the picture', () => {
    expect(cursorPlace(msg, { width: 1920, height: 1080 }, { width: 0, height: 0 })).toBeNull()
  })
})
