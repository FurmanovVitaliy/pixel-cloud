export interface TrimmedLogo {
  src: string
  width: number
  height: number
  dark: boolean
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

// Trims transparent margins around logo artwork. When checkDark is true (Steam CDN fallback),
// checks only solid opaque pixels (alpha >= 220) so soft drop-shadows baked into colorful logos
// like Cyberpunk 2077 are never mistaken for black ink.
function trimAndAnalyze(img: HTMLImageElement, fallbackUrl: string, checkDark: boolean): TrimmedLogo {
  const w = img.naturalWidth
  const h = img.naturalHeight
  if (!w || !h) return { src: fallbackUrl, width: w, height: h, dark: false }

  try {
    const canvas = document.createElement('canvas')
    canvas.width = w
    canvas.height = h
    const ctx = canvas.getContext('2d', { willReadFrequently: true })
    if (!ctx) return { src: fallbackUrl, width: w, height: h, dark: false }

    ctx.drawImage(img, 0, 0, w, h)
    const { data } = ctx.getImageData(0, 0, w, h)

    let minX = w
    let minY = h
    let maxX = -1
    let maxY = -1
    let solid = 0
    let nearBlack = 0

    for (let y = 0; y < h; y++) {
      const row = y * w * 4
      for (let x = 0; x < w; x++) {
        const i = row + x * 4
        const a = data[i + 3]!
        if (a < 20) continue
        if (x < minX) minX = x
        if (x > maxX) maxX = x
        if (y < minY) minY = y
        if (y > maxY) maxY = y
        if (checkDark && a >= 220) {
          solid++
          const peak = Math.max(data[i]!, data[i + 1]!, data[i + 2]!)
          if (peak < 42) nearBlack++
        }
      }
    }

    const dark = checkDark && solid > 0 && nearBlack / solid >= 0.35
    if (maxX < minX || maxY < minY) {
      return { src: fallbackUrl, width: w, height: h, dark }
    }

    // Keep a tiny 2px bleed margin so anti-aliased edges and outer strokes are never clipped.
    const pad = 2
    const left = Math.max(0, minX - pad)
    const top = Math.max(0, minY - pad)
    const right = Math.min(w - 1, maxX + pad)
    const bottom = Math.min(h - 1, maxY + pad)
    const trimW = right - left + 1
    const trimH = bottom - top + 1

    const out = document.createElement('canvas')
    out.width = trimW
    out.height = trimH
    const outCtx = out.getContext('2d')
    if (!outCtx) return { src: fallbackUrl, width: w, height: h, dark }

    outCtx.drawImage(canvas, left, top, trimW, trimH, 0, 0, trimW, trimH)
    return {
      src: out.toDataURL('image/png'),
      width: trimW,
      height: trimH,
      dark,
    }
  } catch {
    return { src: fallbackUrl, width: w, height: h, dark: false }
  }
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

  const task = (async () => {
    // 1. Prefer the hub-provided logo URL (e.g. SteamGridDB) when present.
    if (source.logoUrl) {
      const corsImg = await loadImage(source.logoUrl, true)
      if (corsImg) {
        const result = trimAndAnalyze(corsImg, source.logoUrl, false)
        resolvedCache.set(key, result)
        pendingCache.delete(key)
        return result
      }
      const plainImg = await loadImage(source.logoUrl, false)
      if (plainImg) {
        const result: TrimmedLogo = {
          src: source.logoUrl,
          width: plainImg.naturalWidth,
          height: plainImg.naturalHeight,
          dark: false,
        }
        resolvedCache.set(key, result)
        pendingCache.delete(key)
        return result
      }
    }

    // 2. Fall back to Steam's official CDN logo_2x.png -> logo.png.
    if (source.steamAppId) {
      const base = `https://cdn.akamai.steamstatic.com/steam/apps/${source.steamAppId}`
      const hiUrl = `${base}/logo_2x.png`
      let url = hiUrl
      let img = await loadImage(hiUrl, true)
      if (!img) {
        url = `${base}/logo.png`
        img = await loadImage(url, true)
      }
      if (img) {
        const result = trimAndAnalyze(img, url, true)
        resolvedCache.set(key, result)
        pendingCache.delete(key)
        return result
      }
    }

    resolvedCache.set(key, null)
    pendingCache.delete(key)
    return null
  })()

  pendingCache.set(key, task)
  return task
}
