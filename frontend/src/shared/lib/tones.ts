import { hueOf, oklabToPixel, pixelToOklab } from './oklab'

// The light a picture spills on a page keeps to a few hues that go with each other and with the site's
// amber: each of its colours becomes the nearest of them. Where they stand on the wheel of Oklab:
const HUES = [
  40, // coral
  71, // amber
  97, // gold
  142, // leaf
  200, // aqua
  248, // azure
  297, // violet
  350, // rose
]
// The strongest colour of a light.
const MAX_CHROMA = 0.15

const apart = (a: number, b: number) => Math.abs(((a - b + 540) % 360) - 180)
export const nearestHue = (hue: number) => HUES.reduce((best, one) => (apart(one, hue) < apart(best, hue) ? one : best))

// tint turns each of the RGBA pixels, in place, to its nearest hue. Its lightness stays; its strength
// grows by the given number of times.
export function tint(pixels: Uint8ClampedArray, strength: number) {
  for (let i = 0; i + 3 < pixels.length; i += 4) {
    const { l, a, b } = pixelToOklab(pixels[i]!, pixels[i + 1]!, pixels[i + 2]!)
    const chroma = Math.min(MAX_CHROMA, Math.hypot(a, b) * strength)
    const hue = (nearestHue(hueOf(a, b)) * Math.PI) / 180
    pixels.set(oklabToPixel(l, chroma * Math.cos(hue), chroma * Math.sin(hue)), i)
  }
}
