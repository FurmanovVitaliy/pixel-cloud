// The pixels of a game's logo: its margins cut off, its ink made readable on a dark page. Runs in a
// worker (logoWorker.ts), and on the page where a browser has no canvas for workers.

export interface TrimmedLogo {
  src: string
  width: number
  height: number
}

// Twice the largest box a logo is drawn in (scene.css), for sharp screens.
export const LOGO_MAX_W = 1200
const MAX_H = 440
// The first copy of an original: large enough to cut from, small enough for a tablet's memory.
export const LOGO_WORK_PX = 2400
// Rows and columns fainter than this are margin.
const SEEN_ALPHA = 20

type Box = { x: number; y: number; w: number; h: number }
type Canvas = HTMLCanvasElement | OffscreenCanvas
type NewCanvas = (w: number, h: number) => Canvas

const contextOf = (canvas: Canvas) =>
  canvas.getContext('2d', { willReadFrequently: true }) as OffscreenCanvasRenderingContext2D

function copy(make: NewCanvas, from: CanvasImageSource, box: Box, w: number, h: number) {
  const canvas = make(Math.max(1, Math.round(w)), Math.max(1, Math.round(h)))
  const ctx = contextOf(canvas)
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
// 15000 px: a browser shrinking one in a single step leaves it grainy, so it is halved in turns. null
// for a picture with nothing on it.
export function trimLogo(from: CanvasImageSource, w: number, h: number, make: NewCanvas): Canvas | null {
  if (!w || !h) return null
  const first = Math.min(1, LOGO_WORK_PX / Math.max(w, h))
  let canvas = copy(make, from, { x: 0, y: 0, w, h }, w * first, h * first)
  const seen = inspectLogo(
    contextOf(canvas).getImageData(0, 0, canvas.width, canvas.height).data,
    canvas.width,
    canvas.height,
  )
  if (!seen) return null
  let { box } = seen
  const scale = Math.min(1, LOGO_MAX_W / box.w, MAX_H / box.h)
  const [width, height] = [box.w * scale, box.h * scale]
  do {
    canvas = copy(make, canvas, box, Math.max(width, box.w / 2), Math.max(height, box.h / 2))
    box = { x: 0, y: 0, w: canvas.width, h: canvas.height }
  } while (canvas.width > Math.round(width) || canvas.height > Math.round(height))
  if (seen.dark) {
    const ctx = contextOf(canvas)
    const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height)
    lightenInk(pixels.data)
    ctx.putImageData(pixels, 0, 0)
  }
  return canvas
}
