import { expect, it } from 'vitest'

// The site has one palette, and it is written in one place: app/styles/tokens.css. Elsewhere only black and
// white may stand as they are, for a mask, a shadow or a gleam.

const TOKENS = '/src/app/styles/tokens.css'
const styles = import.meta.glob<string>('/src/**/*.css', { query: '?raw&rules', import: 'default', eager: true })
const code = import.meta.glob<string>(['/src/**/*.{ts,tsx}', '!/src/**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const COLOUR = /(?<!#)#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|oklch|oklab)\([^)]*\)?/g
const PLAIN =
  /^#(?:0{3,4}|f{3,4}|0{3}[0-9a-f]|f{3}[0-9a-f]|0{6}(?:..)?|f{6}(?:..)?)$|^rgba?\((?:0[ ,]+0[ ,]+0|255[ ,]+255[ ,]+255)\b/i

it('writes no colour outside the palette', () => {
  const found = Object.entries({ ...styles, ...code })
    .filter(([file]) => file !== TOKENS)
    .flatMap(([file, text]) =>
      [...text.replace(/\/\*[^]*?\*\/|^\s*\/\/.*$/gm, '').matchAll(COLOUR)]
        .map(([colour]) => colour)
        .filter((colour) => !PLAIN.test(colour))
        .map((colour) => `${file}: ${colour}`),
    )
  expect(found).toEqual([])
})
