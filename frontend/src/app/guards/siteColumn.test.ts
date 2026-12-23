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

// On an ultrawide screen the bar took the game page's column (as wide as the height allows) and
// the other pages a 2400px one: the logo stood 175px right of the content on 2560x1080 and 140px
// left of it on 3440x1440. Every page and the bar now share one column token.
it('gives the bar and every page one column on an ultrawide screen', () => {
  expect(css).toMatch(/--col-ultra:\s*calc\(100dvh \* 1\.75 \+ 10rem\);/)
  // Filters now share the centered settings panel. Only the shell sets the library column.
  expect(SOURCES['/src/pages/library/ui/LibraryPage.tsx']).not.toMatch(/max-w-\[\d{4}px\]/)
  expect(css).toContain('--nav-edge: calc(max(0px, (100vw - var(--col-ultra)) / 2) + 5rem);')
  expect(SOURCES['/src/widgets/app-shell/ui/Nav.tsx']).toContain('ultra:max-w-(--col-ultra)')
  expect(SOURCES['/src/widgets/app-shell/ui/Layout.tsx']).toContain('ultra:max-w-(--col-ultra)')
  const other = Object.entries(SOURCES)
    .filter(([, text]) => /2400px|100dvh\*1\.75/.test(text))
    .map(([path]) => path)
  expect(other).toEqual([])
})

// On a wide screen the home page's words started at 5% of the frame: 167px from the left on
// 2560x1080 while the logo stood at 335px. They start on the bar's content edge now, a token that
// repeats Nav's padding beside its centred column.
it('starts the home page words on the bar content edge on a wide screen', () => {
  expect(SOURCES['/src/widgets/app-shell/ui/Nav.tsx']).toContain('max-w-[1600px]')
  expect(SOURCES['/src/widgets/app-shell/ui/Nav.tsx']).toContain('px-5 sm:gap-7 sm:px-10 lg:px-20')
  expect(css).toMatch(/--nav-edge: 1\.25rem;/)
  expect(css).toMatch(/min-width: 640px\) {\s*:root {\s*--nav-edge: 2\.5rem;/)
  expect(css).toContain('--nav-edge: calc(max(0px, (100vw - 1600px) / 2) + 5rem);')
  expect(css).toContain('--nav-edge: calc(max(0px, (100vw - var(--col-ultra)) / 2) + 5rem);')
  const home = SOURCES['/src/pages/landing/ui/HomePage.tsx']!
  expect(home.match(/wide:pl-\[calc\(var\(--nav-edge\)-var\(--m\)\)\]/g)).toHaveLength(2)
})

// The owner's call: on every screen, portrait ones too, the home page's words stand in the middle of
// the frame top to bottom, not at its foot.
it('centres the home page words top to bottom on every screen', () => {
  const main = /<main className="([^"]*)"/.exec(SOURCES['/src/pages/landing/ui/HomePage.tsx']!)![1]!.split(' ')
  expect(main).toContain('items-center')
  expect(main.filter((c) => /items-end/.test(c))).toEqual([])
})
