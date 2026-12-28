import { expect, it } from 'vitest'
import { hueOf, oklabToPixel, pixelToOklab } from './oklab'
import { nearestHue, tint } from './tones'

it('goes to Oklab and back', () => {
  const { l, a, b } = pixelToOklab(20, 90, 230)
  expect(oklabToPixel(l, a, b)).toEqual([20, 90, 230])
})

it('finds the nearest hue across the turn of the wheel', () => {
  expect(nearestHue(2)).toBe(350)
  expect(nearestHue(30)).toBe(40)
})

it('turns a picture to the hues of the site and leaves its greys grey', () => {
  const pixels = new Uint8ClampedArray([200, 60, 20, 255, 90, 90, 90, 255])
  tint(pixels, 1)
  const red = pixelToOklab(pixels[0]!, pixels[1]!, pixels[2]!)
  expect(Math.abs(hueOf(red.a, red.b) - 40)).toBeLessThan(2)
  const grey = pixelToOklab(pixels[4]!, pixels[5]!, pixels[6]!)
  expect(Math.hypot(grey.a, grey.b)).toBeLessThan(0.01)
})
