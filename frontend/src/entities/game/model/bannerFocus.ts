import { linear, toOklab } from './accent'

// Where the main figure of a banner stands. Artists put it anywhere, and a narrow screen shows a
// quarter of the picture: the middle of the file is often an empty sky with an arm at its edge.

const W = 64
const H = 20
// A figure's half width, as a part of the picture.
const REACH = 0.1
// How much less a figure at the very edge counts than the same one in the middle.
const EDGE = 0.3
// Every pixel is compared with each of these steps: enough to know the whole picture's colours.
const STEP = 5

// Pictures whose loudest colours are not their hero: the car of Forza Horizon 4 is as grey as its
// road, and the castle of Hogwarts Legacy outweighs the rider.
const TOLD: Record<string, number> = { '1293830': 0.62, '990080': 0.78 }

// focusFrom finds the column, from 0 to 1, around which the colours are least like the rest of the
// picture. RGBA pixels, row by row.
export function focusFrom(pixels: ArrayLike<number>, width: number): number {
  const colours = Array.from({ length: Math.floor(pixels.length / 4) }, (_, i) => {
    const at = (channel: number) => linear(pixels[i * 4 + channel]! / 255)
    return toOklab(at(0), at(1), at(2))
  })
  const some = colours.filter((_, i) => i % STEP === 0)
  const columns = new Array<number>(width).fill(0)
  colours.forEach((c, i) => {
    let apart = 0
    for (const other of some) apart += Math.hypot(c.l - other.l, c.a - other.a, c.b - other.b)
    columns[i % width]! += (apart / some.length) ** 2
  })
  let focus = 0.5
  let best = 0
  for (let x = 0; x < width; x++) {
    const place = (x + 0.5) / width
    const around = columns.reduce((sum, v, i) => sum + v * Math.exp(-(((i - x) / width / REACH) ** 2) / 2), 0)
    const score = around * (1 - EDGE * Math.abs(place - 0.5) * 2)
    // A plain picture has no figure: its middle stays.
    if (score > best * 1.0001) {
      best = score
      focus = place
    }
  }
  return best ? focus : 0.5
}

export function focusOf(steamAppId: number, img: HTMLImageElement): number {
  const told = TOLD[steamAppId]
  if (told) return told
  try {
    const canvas = document.createElement('canvas')
    canvas.width = W
    canvas.height = H
    const ctx = canvas.getContext('2d', { willReadFrequently: true })!
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(img, 0, 0, W, H)
    return focusFrom(ctx.getImageData(0, 0, W, H).data, W)
  } catch {
    return 0.5
  }
}
