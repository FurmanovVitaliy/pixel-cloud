import { LOGO_WORK_PX, trimLogo, type TrimmedLogo } from './logoTrim'

// Decoding, reading and encoding a logo of several thousand pixels held the page for up to a second:
// all of it happens here. A picture of the site's own is fetched here too; another host's comes decoded,
// since the page may load it only as an image.
// low: after everything else, as the sharper copy of a logo on the page or one that may be shown next.
export type LogoJob = { id: number; url?: string; low?: boolean; bitmap?: ImageBitmap }
export type LogoDone = { id: number; logo: TrimmedLogo | null }

// The width a PNG's header tells, so that a huge one is decoded straight into a smaller copy.
async function pngWidth(blob: Blob) {
  const head = new DataView(await blob.slice(0, 24).arrayBuffer())
  return head.byteLength === 24 && head.getUint32(0) === 0x89504e47 ? head.getUint32(16) : 0
}

async function fetched(url: string, low = false) {
  const answer = await fetch(url, { priority: low ? 'low' : 'auto' })
  // A server that does not know the address answers with the site's page.
  if (!answer.ok || !answer.headers.get('content-type')?.startsWith('image/')) return null
  const blob = await answer.blob()
  const large = (await pngWidth(blob)) > LOGO_WORK_PX
  return createImageBitmap(blob, large ? { resizeWidth: LOGO_WORK_PX, resizeQuality: 'high' } : undefined)
}

async function cut({ url, low, bitmap }: LogoJob): Promise<TrimmedLogo | null> {
  const picture = bitmap ?? (url ? await fetched(url, low) : null)
  if (!picture) return null
  const canvas = trimLogo(picture, picture.width, picture.height, (w, h) => new OffscreenCanvas(w, h))
  picture.close()
  if (!(canvas instanceof OffscreenCanvas)) return null
  const blob = await canvas.convertToBlob({ type: 'image/webp', quality: 0.92 })
  return { src: await dataUrl(blob), width: canvas.width, height: canvas.height }
}

// The site's rules let a page show pictures of data: addresses and not of blob: ones.
function dataUrl(blob: Blob) {
  return new Promise<string>((done, fail) => {
    const reader = new FileReader()
    reader.onload = () => done(reader.result as string)
    reader.onerror = () => fail(reader.error)
    reader.readAsDataURL(blob)
  })
}

// One at a time: two decoded originals at once are more memory than an old tablet has.
let turn: Promise<unknown> = Promise.resolve()
self.addEventListener('message', ({ data }: MessageEvent<LogoJob>) => {
  turn = turn
    .then(() => cut(data))
    .catch(() => null)
    .then((logo) => self.postMessage({ id: data.id, logo } satisfies LogoDone))
})
