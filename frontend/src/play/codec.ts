// The video codec the page asks the station for. The station offers H.265, H.264 and last AV1:
// it takes AV1 when the answer puts it first, H.265 when the answer has it, else
// H.264. A browser asks for AV1 when its device decodes it in hardware: the same picture at a
// quarter less bitrate, much finer at the same (the bench 2026-12-18: VMAF 96 -> 99.9 at
// 8.9 -> 6.9 Mbit/s); decoded in software it would cost the player time and battery, and H.265
// it is. The TV app asks for H.264 while AV1 shows nothing there and H.265 looks poor;
// `?codec=av1`, `?codec=h265` and `?codec=h264` ask for one on any device.
export const AV1 = 'video/AV1'
export const H264 = 'video/H264'
const H265 = 'video/H265'

export function preferredCodec(tv: boolean, search: string, av1InHardware = false): string | undefined {
  const asked = new URLSearchParams(search).get('codec')
  if (asked === 'av1') return AV1
  if (asked === 'h264') return H264
  if (asked === 'h265') return undefined
  if (tv) return H264
  return av1InHardware ? AV1 : undefined
}

// The stream the station sends at most: 1440p at 120 fps, 25 Mbit/s.
const MOST = { width: 2560, height: 1440, framerate: 120, bitrate: 25_000_000 }

type Capabilities = Pick<MediaCapabilities, 'decodingInfo'>

// decodesAv1InHardware tells whether the device decodes the station's AV1 stream smoothly and
// power-efficiently — in hardware; false when the browser cannot tell.
export async function decodesAv1InHardware(
  capabilities: Capabilities | undefined = globalThis.navigator?.mediaCapabilities,
): Promise<boolean> {
  if (!capabilities?.decodingInfo) return false
  const tries: MediaDecodingConfiguration[] = [
    { type: 'webrtc', video: { contentType: AV1, ...MOST } },
    // A browser without the webrtc type: its decoder is the same one.
    { type: 'media-source', video: { contentType: 'video/mp4; codecs="av01.0.12M.08"', ...MOST } },
  ]
  for (const config of tries) {
    try {
      const info = await capabilities.decodingInfo(config)
      return info.supported && info.smooth && info.powerEfficient
    } catch {
      // The next type.
    }
  }
  return false
}

// preferFirst puts the codecs of the mime type ahead of the rest, keeping the order of both.
// H.264 is only taken from an answer without H.265 and AV1, so asking for it leaves them out.
export function preferFirst<T extends { mimeType: string }>(codecs: T[], mime: string): T[] {
  const is = (c: T, m: string) => c.mimeType.toLowerCase() === m.toLowerCase()
  const rest = codecs.filter((c) => !is(c, mime) && !(mime === H264 && (is(c, H265) || is(c, AV1))))
  return [...codecs.filter((c) => is(c, mime)), ...rest]
}
