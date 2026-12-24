export interface TrimmedLogo {
  src: string
  width: number
  height: number
}

export interface LogoSource {
  logoUrl?: string
  steamAppId?: number
}

const resolvedCache = new Map<string, TrimmedLogo | null>()
const pendingCache = new Map<string, Promise<TrimmedLogo | null>>()

function cacheKey(source: LogoSource): string {
  return `${source.logoUrl ?? ''}|${source.steamAppId ?? ''}`
}

function loadImage(url: string, cors: boolean): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    const img = new Image()
    if (cors) img.crossOrigin = 'anonymous'
    img.onload = () => resolve(img)
    img.onerror = () => resolve(null)
    img.src = url
  })
}

// Twice the largest box a logo is drawn in (home.css), for sharp screens.
const MAX_W = 1200
const MAX_H = 440
// The first copy of an original: large enough to cut from, small enough for a phone's memory.
const WORK_PX = 4096
// Rows and columns fainter than this are margin.
const SEEN_ALPHA = 20

type Box = { x: number; y: number; w: number; h: number }

function copy(from: CanvasImageSource, box: Box, w: number, h: number) {
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(w))
  canvas.height = Math.max(1, Math.round(h))
  const ctx = canvas.getContext('2d')!
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(from, box.x, box.y, box.w, box.h, 0, 0, canvas.width, canvas.height)
  return canvas
}

// The box the artwork fills, and whether it is black ink that a dark page would swallow. Only
// solid pixels are counted for the ink: a soft shadow under a bright logo is not ink.
export function inspectLogo(data: Uint8ClampedArray, w: number, h: number): { box: Box; dark: boolean } | null {
  let minX = w
  let minY = h
  let maxX = -1
  let maxY = -1
  let solid = 0
  let black = 0
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const i = (y * w + x) * 4
      const alpha = data[i + 3]!
      if (alpha < SEEN_ALPHA) continue
      if (x < minX) minX = x
      if (x > maxX) maxX = x
      if (y < minY) minY = y
      if (y > maxY) maxY = y
      if (alpha < 220) continue
      solid++
      if (Math.max(data[i]!, data[i + 1]!, data[i + 2]!) < 42) black++
    }
  }
  if (maxX < 0) return null
  return { box: { x: minX, y: minY, w: maxX - minX + 1, h: maxY - minY + 1 }, dark: black > solid * 0.6 }
}

// Turns black ink white and leaves the colours in the logo as they are.
export function lightenInk(data: Uint8ClampedArray) {
  for (let i = 0; i < data.length; i += 4) {
    const rgb = [data[i]!, data[i + 1]!, data[i + 2]!]
    if (Math.max(...rgb) - Math.min(...rgb) < 40)
      data.set(
        rgb.map((v) => 255 - v),
        i,
      )
  }
}

// Cuts the transparent margins off and brings the logo to the size it is drawn at. Originals run to
// 15000 px: a browser shrinking one in a single step leaves it grainy, so it is halved in turns.
function prepare(img: HTMLImageElement): TrimmedLogo | null {
  const { naturalWidth: w, naturalHeight: h } = img
  if (!w || !h) return null
  try {
    const first = Math.min(1, WORK_PX / Math.max(w, h))
    let canvas = copy(img, { x: 0, y: 0, w, h }, w * first, h * first)
    const seen = inspectLogo(
      canvas.getContext('2d')!.getImageData(0, 0, canvas.width, canvas.height).data,
      canvas.width,
      canvas.height,
    )
    if (!seen) return null
    let { box } = seen
    const scale = Math.min(1, MAX_W / box.w, MAX_H / box.h)
    const [width, height] = [box.w * scale, box.h * scale]
    do {
      canvas = copy(canvas, box, Math.max(width, box.w / 2), Math.max(height, box.h / 2))
      box = { x: 0, y: 0, w: canvas.width, h: canvas.height }
    } while (canvas.width > Math.round(width) || canvas.height > Math.round(height))
    if (seen.dark) {
      const ctx = canvas.getContext('2d')!
      const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height)
      lightenInk(pixels.data)
      ctx.putImageData(pixels, 0, 0)
    }
    return { src: canvas.toDataURL('image/png'), width: canvas.width, height: canvas.height }
  } catch {
    return null
  }
}

const SGDB = 'https://cdn2.steamgriddb.com/logo/'

async function fetchLogo({ logoUrl, steamAppId }: LogoSource): Promise<TrimmedLogo | null> {
  if (logoUrl) {
    // SteamGridDB does not let a page read its pictures, so the site's own server passes them on.
    const readable = logoUrl.replace(SGDB, '/game-logo/')
    const img = await loadImage(readable, true)
    const logo = img && prepare(img)
    if (logo) return logo
    // Where it does not, SteamGridDB's own small copy is shown as it is.
    const small = logoUrl.replace(SGDB, SGDB.replace('/logo/', '/logo_thumb/'))
    const plain = await loadImage(small, false)
    if (plain) return { src: small, width: plain.naturalWidth, height: plain.naturalHeight }
  }
  if (steamAppId) {
    const base = `https://cdn.akamai.steamstatic.com/steam/apps/${steamAppId}`
    const img = (await loadImage(`${base}/logo_2x.png`, true)) ?? (await loadImage(`${base}/logo.png`, true))
    if (img) return prepare(img)
  }
  return null
}

export function cachedLogo(source: LogoSource): TrimmedLogo | null | undefined {
  if (!source.logoUrl && !source.steamAppId) return null
  const key = cacheKey(source)
  return resolvedCache.has(key) ? resolvedCache.get(key) : undefined
}

export function loadTrimmedLogo(source: LogoSource): Promise<TrimmedLogo | null> {
  if (!source.logoUrl && !source.steamAppId) return Promise.resolve(null)
  const key = cacheKey(source)
  if (resolvedCache.has(key)) return Promise.resolve(resolvedCache.get(key) ?? null)
  const inflight = pendingCache.get(key)
  if (inflight) return inflight

  const task = fetchLogo(source).then((logo) => {
    resolvedCache.set(key, logo)
    pendingCache.delete(key)
    return logo
  })
  pendingCache.set(key, task)
  return task
}
