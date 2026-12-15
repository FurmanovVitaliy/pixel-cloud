import { describe, expect, it } from 'vitest'
import { AV1, H264, preferFirst, preferredCodec } from './codec'

describe('the codec the page asks for', () => {
  it('is H.264 in the TV app; the address may ask for another on any device', () => {
    expect(preferredCodec(true, '')).toBe(H264)
    expect(preferredCodec(true, '?codec=h265')).toBeUndefined()
    expect(preferredCodec(true, '?codec=av1')).toBe(AV1)
    expect(preferredCodec(false, '')).toBeUndefined()
    expect(preferredCodec(false, '?codec=av1')).toBe(AV1)
    expect(preferredCodec(false, '?codec=h264')).toBe(H264)
  })

  const codecs = [
    { mimeType: 'video/H265' },
    { mimeType: 'video/H264' },
    { mimeType: 'video/AV1' },
    { mimeType: 'video/rtx' },
  ]

  it('goes first, the others keep their order', () => {
    expect(preferFirst(codecs, AV1).map((c) => c.mimeType)).toEqual([
      'video/AV1',
      'video/H265',
      'video/H264',
      'video/rtx',
    ])
  })

  it('H.264 goes without H.265 and AV1: the station takes it only then', () => {
    expect(preferFirst(codecs, H264).map((c) => c.mimeType)).toEqual(['video/H264', 'video/rtx'])
  })
})
