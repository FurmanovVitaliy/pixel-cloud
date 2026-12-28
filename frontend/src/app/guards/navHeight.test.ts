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

// Navigation height is driven by tokens: 72px on desktop/tablet, 56px on landscape phones, and a
// bottom dock (--dock-h) on portrait phones so top padding collapses to 0 and content clears the
// dock without page scroll.
it('drives bar and dock heights from shared tokens read by Layout and HomePage', () => {
  expect(css).toMatch(/:root\s*{\s*--nav-h:\s*72px;\s*--dock-h:\s*0px;\s*}/)
  expect(css).toMatch(/@media \(max-height: 500px\)\s*{\s*:root\s*{\s*--nav-h:\s*56px;/)
  expect(css).toMatch(
    /@media \(max-width: 639px\) and \(min-height: 501px\)\s*{\s*:root\s*{\s*--nav-h:\s*0px;\s*--dock-h:/,
  )
  expect(css).toContain('--fh: calc(100dvh - var(--top) - var(--dock-h) - var(--m));')
  const hard = Object.entries(SOURCES)
    .filter(([, text]) => /\b72px\b/.test(text))
    .map(([path]) => path)
  expect(hard).toEqual([])
  expect(SOURCES['/src/widgets/app-shell/ui/Nav.tsx']).toContain('h-(--nav-h)')
  expect(SOURCES['/src/widgets/app-shell/ui/Layout.tsx']).toContain('pt-(--nav-h)')
  expect(SOURCES['/src/widgets/app-shell/ui/Layout.tsx']).toContain('pb-(--dock-h)')
})
