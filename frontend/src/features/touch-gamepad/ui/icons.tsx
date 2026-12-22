import { BTN, type IconStyle } from '../lib/layout'
import { glyphStyle } from './pixel/sprites'

// The faces of the touch gamepad's buttons. Clean: drawn here, in the site's font and line
// icons; Pixel: the pixel sheet (pixel/sprites.ts). The glyphs are generic (letters, arrows,
// lines), of no console maker.

const LETTERS: Partial<Record<number, string>> = {
  [BTN.A]: 'A',
  [BTN.B]: 'B',
  [BTN.X]: 'X',
  [BTN.Y]: 'Y',
  [BTN.LB]: 'LB',
  [BTN.RB]: 'RB',
  [BTN.LT]: 'LT',
  [BTN.RT]: 'RT',
  [BTN.L3]: 'L3',
  [BTN.R3]: 'R3',
}

const ARROW: Partial<Record<number, number>> = { [BTN.UP]: 0, [BTN.RIGHT]: 90, [BTN.DOWN]: 180, [BTN.LEFT]: 270 }

// Glyph: the face of one button, sized by its box (its font size follows --glyph).
export function Glyph({ button, style }: { button: number; style: IconStyle }) {
  if (style === 'pixel') {
    const sprite = glyphStyle(button)
    const turn = ARROW[button] ?? 0
    return sprite ? (
      <span aria-hidden className="block aspect-square h-full" style={{ ...sprite, rotate: `${turn}deg` }} />
    ) : null
  }
  const letter = LETTERS[button]
  if (letter) return <span className="leading-none">{letter}</span>
  const turn = ARROW[button]
  if (turn !== undefined)
    return (
      <svg viewBox="0 0 24 24" className="size-[46%]" style={{ rotate: `${turn}deg` }} aria-hidden>
        <path d="M12 5 L20 17 H4 Z" fill="currentColor" strokeLinejoin="round" stroke="currentColor" strokeWidth="2" />
      </svg>
    )
  const line = {
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 2.2,
    strokeLinecap: 'round',
    strokeLinejoin: 'round',
  } as const
  if (button === BTN.START)
    return (
      <svg viewBox="0 0 24 24" className="h-[58%]" aria-hidden>
        <path d="M5 7h14M5 12h14M5 17h14" {...line} />
      </svg>
    )
  if (button === BTN.BACK)
    return (
      <svg viewBox="0 0 24 24" className="h-[58%]" aria-hidden>
        <path d="M9 7 4 12l5 5M4.5 12H15a5 5 0 0 1 0 10h-2" {...line} transform="translate(0 -3)" />
      </svg>
    )
  if (button === BTN.HOME)
    return (
      <svg viewBox="0 0 24 24" className="h-[58%]" aria-hidden>
        <path d="M4 11 12 4l8 7M6.5 9.5V20h11V9.5" {...line} />
      </svg>
    )
  return null
}
