// The video codec the page asks the station for. The station offers H.265, H.264 and last AV1:
// it takes AV1 when the answer puts it first, H.265 when the answer has it, else
// H.264. The TV app asks for H.264 while AV1 shows nothing there and H.265 looks poor;
// `?codec=av1`, `?codec=h265` and `?codec=h264` ask for one on any device.
export const AV1 = 'video/AV1'
export const H264 = 'video/H264'
const H265 = 'video/H265'

export function preferredCodec(tv: boolean, search: string): string | undefined {
  const asked = new URLSearchParams(search).get('codec')
  if (asked === 'av1') return AV1
  if (asked === 'h264') return H264
  if (asked === 'h265') return undefined
  return tv ? H264 : undefined
}

// preferFirst puts the codecs of the mime type ahead of the rest, keeping the order of both.
// H.264 is only taken from an answer without H.265 and AV1, so asking for it leaves them out.
export function preferFirst<T extends { mimeType: string }>(codecs: T[], mime: string): T[] {
  const is = (c: T, m: string) => c.mimeType.toLowerCase() === m.toLowerCase()
  const rest = codecs.filter((c) => !is(c, mime) && !(mime === H264 && (is(c, H265) || is(c, AV1))))
  return [...codecs.filter((c) => is(c, mime)), ...rest]
}
