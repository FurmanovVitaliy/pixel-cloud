import { expect, it } from 'vitest'
import css from './index.css?raw'

const SOURCES = import.meta.glob<string>(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

// A phone on its side has under 400px of height, and a 72px site bar took a fifth of it: the
// library showed one cut row of covers. The bar's height is one token, lower on a low screen, and
// every page that sits under the bar reads it instead of its own 72px.
it('takes the site bar height from one token that a low screen lowers', () => {
  expect(css).toMatch(/:root\s*{\s*--nav-h:\s*72px;\s*}/)
  expect(css).toMatch(/@media \(max-height: 500px\)\s*{\s*:root\s*{\s*--nav-h:\s*56px;/)
  expect(css).toContain('--top: calc(var(--nav-h) + var(--m));')
  const hard = Object.entries(SOURCES)
    .filter(([, text]) => /\b72px\b/.test(text))
    .map(([path]) => path)
  expect(hard).toEqual([])
  expect(SOURCES['./components/Nav.tsx']).toContain('h-(--nav-h)')
  expect(SOURCES['./components/Layout.tsx']).toContain('pt-(--nav-h)')
})
