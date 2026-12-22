import { describe, expect, it } from 'vitest'
import { AV1, H264, decodesAv1InHardware, preferFirst, preferredCodec } from './codec'

describe('the codec the page asks for', () => {
  it('is H.264 in the TV app; the address may ask for another on any device', () => {
    expect(preferredCodec(true, '')).toBe(H264)
    expect(preferredCodec(true, '?codec=h265')).toBeUndefined()
    expect(preferredCodec(true, '?codec=av1')).toBe(AV1)
    expect(preferredCodec(false, '')).toBeUndefined()
    expect(preferredCodec(false, '?codec=av1')).toBe(AV1)
    expect(preferredCodec(false, '?codec=h264')).toBe(H264)
  })

  it("is AV1 in a browser that decodes it in hardware, else the station's order", () => {
    expect(preferredCodec(false, '', true)).toBe(AV1)
    expect(preferredCodec(false, '', false)).toBeUndefined()
    expect(preferredCodec(false, '?codec=h265', true)).toBeUndefined()
    expect(preferredCodec(false, '?codec=h264', true)).toBe(H264)
    expect(preferredCodec(true, '', true)).toBe(H264)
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

describe('AV1 in hardware', () => {
  const answering = (info: Partial<MediaCapabilitiesDecodingInfo> | Error, types: string[] = []) => ({
    decodingInfo: async (config: MediaDecodingConfiguration) => {
      types.push(config.type)
      if (info instanceof Error) throw info
      return { supported: true, smooth: true, powerEfficient: true, ...info } as MediaCapabilitiesDecodingInfo
    },
  })

  it('is a decoder that plays the stream smoothly and power-efficiently', async () => {
    expect(await decodesAv1InHardware(answering({}))).toBe(true)
    expect(await decodesAv1InHardware(answering({ powerEfficient: false }))).toBe(false)
    expect(await decodesAv1InHardware(answering({ smooth: false }))).toBe(false)
    expect(await decodesAv1InHardware(answering({ supported: false }))).toBe(false)
  })

  it('is asked of the media-source decoder when the browser has no webrtc type', async () => {
    const types: string[] = []
    const webrtcRefused = {
      decodingInfo: async (config: MediaDecodingConfiguration) => {
        types.push(config.type)
        if (config.type === 'webrtc') throw new TypeError('no webrtc type')
        return { supported: true, smooth: true, powerEfficient: true } as MediaCapabilitiesDecodingInfo
      },
    }
    expect(await decodesAv1InHardware(webrtcRefused)).toBe(true)
    expect(types).toEqual(['webrtc', 'media-source'])
  })

  it('is not there when the browser cannot tell', async () => {
    expect(await decodesAv1InHardware(undefined)).toBe(false)
    expect(await decodesAv1InHardware(answering(new Error('refused')))).toBe(false)
  })
})
