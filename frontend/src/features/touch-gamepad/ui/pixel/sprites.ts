import type { CSSProperties } from 'react'
import { BTN } from '../../lib/layout'
import bases from './bases.png'
import glyphs from './glyphs.png'

// The Pixel skin of the touch gamepad: two sprite sheets drawn pixel by pixel on a grid (the
// letters exact, no generated text), scaled up whole with the browser's nearest-neighbour
// filter.
// glyphs.png: 16×16 cells in GLYPHS' order; bases.png: the button shapes at BASES' places.

const GLYPHS = ['A', 'B', 'X', 'Y', 'up', 'LB', 'RB', 'LT', 'RT', 'L3', 'R3', 'start', 'back', 'home'] as const
const GLYPHS_W = GLYPHS.length * 16

const BASES = {
  round: [0, 0, 16, 16],
  key: [16, 0, 16, 16],
  pill: [32, 0, 24, 16],
  knob: [56, 0, 16, 16],
  ring: [72, 0, 32, 32],
} as const
const BASES_W = 104
const BASES_H = 32

export type PixelBase = keyof typeof BASES

const PIXELATED: CSSProperties = { imageRendering: 'pixelated', backgroundRepeat: 'no-repeat' }

// sprite: the background that shows the cell x, y, w, h of a sheet over the whole element.
function sprite(
  url: string,
  sheetW: number,
  sheetH: number,
  [x, y, w, h]: readonly [number, number, number, number],
): CSSProperties {
  return {
    ...PIXELATED,
    backgroundImage: `url(${url})`,
    backgroundSize: `${(sheetW / w) * 100}% ${(sheetH / h) * 100}%`,
    backgroundPosition: `${sheetW === w ? 0 : (x / (sheetW - w)) * 100}% ${sheetH === h ? 0 : (y / (sheetH - h)) * 100}%`,
  }
}

export function baseStyle(base: PixelBase): CSSProperties {
  return sprite(bases, BASES_W, BASES_H, BASES[base])
}

const NAMES: Partial<Record<number, (typeof GLYPHS)[number]>> = {
  [BTN.A]: 'A',
  [BTN.B]: 'B',
  [BTN.X]: 'X',
  [BTN.Y]: 'Y',
  [BTN.UP]: 'up',
  [BTN.DOWN]: 'up',
  [BTN.LEFT]: 'up',
  [BTN.RIGHT]: 'up',
  [BTN.LB]: 'LB',
  [BTN.RB]: 'RB',
  [BTN.LT]: 'LT',
  [BTN.RT]: 'RT',
  [BTN.L3]: 'L3',
  [BTN.R3]: 'R3',
  [BTN.START]: 'start',
  [BTN.BACK]: 'back',
  [BTN.HOME]: 'home',
}

// glyphStyle: the button's face from the sheet; null for a button it has none of.
export function glyphStyle(button: number): CSSProperties | null {
  const name = NAMES[button]
  if (!name) return null
  return sprite(glyphs, GLYPHS_W, 16, [GLYPHS.indexOf(name) * 16, 0, 16, 16])
}
