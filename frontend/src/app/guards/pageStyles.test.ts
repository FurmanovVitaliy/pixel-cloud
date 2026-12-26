import { expect, it } from 'vitest'

// The styles of every page visited stay in the document. The home page, the game page and the session
// share their parts (.stage-pin, .game-mark) and the names of the layouts, so a rule for a shared part
// that names only the layout changes it on the other pages too: the game page's small pin stood out of
// line in the row of the phone's home page.

const SOURCES = Object.entries(
  import.meta.glob<string>('/src/**/*.css', { query: '?raw&rules', import: 'default', eager: true }),
).map(([file, text]) => [file, text.replace(/\/\*[\s\S]*?\*\//g, '')] as const)
const isPage = (file: string) => file.startsWith('/src/pages/')
const classes = (text: string) => [...text.matchAll(/\.([a-z][\w-]*)/g)].map((m) => m[1])

// The selectors of a list, not split at the commas inside brackets.
const split = (list: string) => list.split(/,(?![^()]*\))/).map((one) => one.trim())

// `a :is(b, c)` as the two selectors it stands for.
function spread(selector: string): string[] {
  const [all, inside] = /:is\(([^()]*)\)/.exec(selector) ?? []
  return all && inside ? split(inside).flatMap((one) => spread(selector.replace(all, one))) : [selector]
}

it('names the page in a layout rule for a part that other pages have too', () => {
  const shared = new Set(SOURCES.filter(([file]) => !isPage(file)).flatMap(([, text]) => classes(text)))
  const leaks = SOURCES.filter(([file]) => isPage(file)).flatMap(([file, text]) =>
    [...text.matchAll(/([^{};]+)\{/g)]
      .flatMap((rule) => split(rule[1] ?? ''))
      .flatMap(spread)
      .filter((selector) => selector.startsWith('[data-layout'))
      .filter((selector) => classes(selector).length && classes(selector).every((name) => shared.has(name)))
      .map((selector) => file + ': ' + selector),
  )
  expect(leaks).toEqual([])
})
