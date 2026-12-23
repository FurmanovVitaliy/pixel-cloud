import { expect, it } from 'vitest'
import { accentFrom } from './posterAccent'

const fill = (...parts: [count: number, r: number, g: number, b: number][]) =>
  parts.flatMap(([count, r, g, b]) => Array.from({ length: count }, () => [r, g, b, 255]).flat())
const parse = (css: string | null) => {
  const [light, chroma, hue] = css!.match(/[\d.]+/g)!.map(Number)
  return { light: light!, chroma: chroma!, hue: hue! }
}

it('takes the vivid hue over a larger muddy area', () => {
  const { hue } = parse(accentFrom(fill([700, 40, 38, 36], [68, 20, 90, 230])))
  expect(hue).toBeGreaterThan(245)
  expect(hue).toBeLessThan(275)
})

it('lifts a dark cover to a readable lightness, and a bright cover higher still', () => {
  const dark = parse(accentFrom(fill([768, 60, 5, 5])))
  const bright = parse(accentFrom(fill([768, 250, 240, 20])))
  expect(dark.light).toBeGreaterThanOrEqual(0.72)
  expect(bright.light).toBeGreaterThan(dark.light)
})

it('gives no accent for a grey cover', () => {
  expect(accentFrom(fill([768, 90, 90, 90]))).toBeNull()
  expect(accentFrom([])).toBeNull()
})
