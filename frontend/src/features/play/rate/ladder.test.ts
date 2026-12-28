import { describe, expect, it } from 'vitest'
import { fixedStream, kbpsAt, pathAsked, statsAsked } from './ladder'

describe('fixedStream', () => {
  it('takes the bitrate and the frame rate of the address', () => {
    expect(fixedStream('?bitrate=8000&fps=60')).toEqual({ kbps: 8000, frameRate: '60' })
    expect(fixedStream('?fps=30')).toEqual({ kbps: undefined, frameRate: '30' })
  })

  it('leaves the regulator and the player alone for anything else', () => {
    expect(fixedStream('')).toEqual({ kbps: undefined, frameRate: undefined })
    expect(fixedStream('?bitrate=500&fps=auto')).toEqual({ kbps: undefined, frameRate: undefined })
    expect(fixedStream('?bitrate=99999')).toEqual({ kbps: undefined, frameRate: undefined })
    expect(fixedStream('?bitrate=5e3')).toEqual({ kbps: undefined, frameRate: undefined })
  })

  it('walks the ladder by itself and stays on its last step', () => {
    const fixed = fixedStream('?ladder=3000,5000,x,99999,8000&step=60&fps=60')
    expect(fixed).toMatchObject({ ladder: [3000, 5000, 8000], stepSeconds: 60, frameRate: '60' })
    expect(kbpsAt(fixed, 0)).toBe(3000)
    expect(kbpsAt(fixed, 61)).toBe(5000)
    expect(kbpsAt(fixed, 600)).toBe(8000)
    expect(kbpsAt(fixedStream('?bitrate=8000'), 600)).toBe(8000)
    expect(fixedStream('?ladder=1,2').ladder).toBeUndefined()
  })
})

describe('statsAsked', () => {
  it('opens the stream stats from ?stats=1, for an automated browser, which cannot press the button', () => {
    expect(statsAsked('?stats=1')).toBe(true)
    expect(statsAsked('?bitrate=8000&stats=1')).toBe(true)
  })

  it('keeps them closed otherwise', () => {
    expect(statsAsked('')).toBe(false)
    expect(statsAsked('?stats=0')).toBe(false)
    expect(statsAsked('?bitrate=8000')).toBe(false)
  })
})

describe('pathAsked', () => {
  it('takes the path the regulator and the buffer plan for from ?path=, for a test station on the same host', () => {
    expect(pathAsked('?path=direct')).toBe('direct')
    expect(pathAsked('?stats=1&path=relay')).toBe('relay')
    expect(pathAsked('?path=lan')).toBe('lan')
  })

  it('leaves the path the connection found for anything else', () => {
    expect(pathAsked('')).toBeUndefined()
    expect(pathAsked('?path=moon')).toBeUndefined()
  })
})
