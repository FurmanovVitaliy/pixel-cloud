import { useEffect, useLayoutEffect, useState } from 'react'

// The page's accent comes from a picture: the cover in the middle of the library reel, the banner on
// Home. The hue is the picture's; the lightness is
// ours, so dark text on the button and the marks on the cover's own light stay readable.

const BINS = 24
const MIN_LIGHT = 0.72
// Yellow turns to mustard at a lightness where red is still red: it starts this much higher.
const YELLOW_LIFT = 0.13
const YELLOW = (105 * Math.PI) / 180
const MAX_LIGHT = 0.93
// The contrast the accent keeps against the light behind it, and how much of the cover's own
// brightness that light can carry at its strongest setting.
const CONTRAST = 4.5
const SPILL = 0.15
// Less colour than this is a grey cover: it has no hue to give.
const GREY = 0.00008

export const linear = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)

export function toOklab(r: number, g: number, b: number) {
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
  return {
    l: 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    a: 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    b: 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  }
}

function inSrgb(light: number, chroma: number, hue: number) {
  const a = chroma * Math.cos(hue)
  const b = chroma * Math.sin(hue)
  const l = (light + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m = (light - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s = (light - 0.0894841775 * a - 1.291485548 * b) ** 3
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ].every((v) => v >= -0.0005 && v <= 1.0005)
}

// accentFrom picks the strongest hue of RGBA pixels as a CSS colour; null when they are grey.
export function accentFrom(pixels: ArrayLike<number>): string | null {
  const bins = Array.from({ length: BINS }, () => ({ weight: 0, a: 0, b: 0 }))
  let luminance = 0
  let count = 0
  for (let i = 0; i + 3 < pixels.length; i += 4) {
    if (pixels[i + 3]! < 128) continue
    const r = linear(pixels[i]! / 255)
    const g = linear(pixels[i + 1]! / 255)
    const b = linear(pixels[i + 2]! / 255)
    luminance += 0.2126 * r + 0.7152 * g + 0.0722 * b
    count++
    const lab = toOklab(r, g, b)
    // Vivid pixels say more about the cover than a large muddy area.
    const weight = (lab.a ** 2 + lab.b ** 2) * Math.min(1, lab.l * 2)
    const turn = Math.atan2(lab.b, lab.a) / (2 * Math.PI) + 1
    const bin = bins[Math.floor(turn * BINS) % BINS]!
    bin.weight += weight
    bin.a += lab.a * weight
    bin.b += lab.b * weight
  }
  if (!count) return null
  // A hue on the edge of two bins counts in both.
  const around = (i: number) => [bins[(i + BINS - 1) % BINS]!, bins[i]!, bins[(i + 1) % BINS]!]
  const score = (i: number) => around(i).reduce((sum, bin) => sum + bin.weight, 0)
  let best = 0
  for (let i = 1; i < BINS; i++) if (score(i) > score(best)) best = i
  const weight = score(best)
  if (weight / count < GREY) return null

  const a = around(best).reduce((sum, bin) => sum + bin.a, 0) / weight
  const b = around(best).reduce((sum, bin) => sum + bin.b, 0) / weight
  const hue = Math.atan2(b, a)
  // In Oklab the cube of the lightness is close to the relative luminance contrast is counted in.
  const behind = 0.01 + (luminance / count) * SPILL
  const floor = MIN_LIGHT + YELLOW_LIFT * Math.max(0, Math.cos(hue - YELLOW)) ** 2
  const light = Math.min(MAX_LIGHT, Math.max(floor, Math.cbrt(CONTRAST * (behind + 0.05) - 0.05)))
  let chroma = Math.min(0.19, Math.max(0.125, Math.hypot(a, b)))
  while (chroma > 0.01 && !inSrgb(light, chroma, hue)) chroma -= 0.005
  const degrees = ((hue * 180) / Math.PI + 360) % 360
  return `oklch(${light.toFixed(3)} ${chroma.toFixed(3)} ${degrees.toFixed(1)})`
}

const known = new Map<string, string | null>()
const asked = new Map<string, Promise<void>>()

function read(url: string) {
  let answer = asked.get(url)
  if (answer) return answer
  answer = new Promise((done) => {
    const img = new Image()
    // An answer cached from a plain <img> request does not allow reading the pixels: the URL is one
    // the page asks for only this way.
    img.crossOrigin = 'anonymous'
    img.onload = () => {
      try {
        const canvas = document.createElement('canvas')
        canvas.width = 24
        canvas.height = 32
        const ctx = canvas.getContext('2d', { willReadFrequently: true })!
        ctx.drawImage(img, 0, 0, 24, 32)
        known.set(url, accentFrom(ctx.getImageData(0, 0, 24, 32).data))
      } catch {
        known.set(url, null)
      }
      done()
    }
    img.onerror = () => {
      // Ask again the next time the cover comes to the middle.
      asked.delete(url)
      done()
    }
    img.src = url
  })
  asked.set(url, answer)
  return answer
}

// usePictureAccent sets the picture's accent on the page while its caller is shown, for the page and
// the navigation alike; the root's transition carries it from colour to colour. Until a new picture is
// read, or while its URL is not known yet (undefined), the last accent stays; the pictures ahead are
// read early, so a step starts at once.
export function usePictureAccent(url: string | undefined, neighbours: string[] = []) {
  const [accent, setAccent] = useState(() => known.get(url ?? ''))
  const ahead = neighbours.join('\n')
  useEffect(() => {
    if (url === undefined) return
    let live = true
    const show = () => live && setAccent(known.get(url))
    if (!url || known.has(url)) show()
    else void read(url).then(show)
    for (const next of ahead.split('\n')) if (next) void read(next)
    return () => {
      live = false
    }
  }, [url, ahead])
  useLayoutEffect(() => {
    const root = document.documentElement
    if (accent) root.style.setProperty('--accent', accent)
    else root.style.removeProperty('--accent')
  }, [accent])
  useLayoutEffect(() => () => void document.documentElement.style.removeProperty('--accent'), [])
}
