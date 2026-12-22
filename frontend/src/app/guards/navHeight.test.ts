import { expect, it } from 'vitest'

// The site's stylesheet is split into parts (app/styles); the tokens may sit in any of them.
const css = Object.values(
  import.meta.glob<string>('/src/app/styles/*.css', { query: '?raw', import: 'default', eager: true }),
).join('\n')

const SOURCES = import.meta.glob<string>(['/src/**/*.{ts,tsx}', '!/src/**/*.test.{ts,tsx}'], {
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
  expect(SOURCES['/src/widgets/app-shell/ui/Nav.tsx']).toContain('h-(--nav-h)')
  expect(SOURCES['/src/widgets/app-shell/ui/Layout.tsx']).toContain('pt-(--nav-h)')
})
