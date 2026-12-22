import { expect, it } from 'vitest'

// The client is laid out in Feature-Sliced Design layers (.agents/services/frontend.md). A layer imports only the
// layers under it; another slice is entered only through its public API (its index.ts); a relative
// path never leaves its own slice. These checks keep the layout from drifting back into a tangle.

const FILES = import.meta.glob<string>('/src/**/*.{ts,tsx,css}', { query: '?raw', import: 'default', eager: true })

const LAYERS = ['shared', 'entities', 'features', 'widgets', 'pages', 'app'] as const
type Layer = (typeof LAYERS)[number]
const SLICED: Layer[] = ['entities', 'features', 'widgets', 'pages']

// A file over this many lines is split by what its parts do. Tests may run longer: a case reads as
// one story.
const MAX_LINES = 400
const MAX_TEST_LINES = 600

const isTest = (path: string) => /\.test\.tsx?$/.test(path)

// The unit a file belongs to: a slice of a sliced layer, a segment of shared, or the app.
function unitOf(path: string): { layer: Layer; unit: string } {
  const [, , layer, part] = path.split('/') as [string, string, Layer, string]
  if (layer === 'app') return { layer, unit: 'app' }
  return { layer, unit: `${layer}/${part}` }
}

function specifiers(text: string): string[] {
  const out: string[] = []
  for (const m of text.matchAll(/(?:from\s+|import\s*\(\s*|vi\.mock\(\s*|import\s+)'([^']+)'/g)) out.push(m[1]!)
  return out
}

function resolveRelative(from: string, spec: string): string {
  const parts = from.split('/').slice(0, -1)
  for (const p of spec.split('?')[0]!.split('/')) {
    if (p === '..') parts.pop()
    else if (p !== '.') parts.push(p)
  }
  return parts.join('/')
}

const code = Object.entries(FILES).filter(([path]) => !path.endsWith('.css'))

it('keeps only the layers at the root of src', () => {
  const stray = Object.keys(FILES).filter((path) => !LAYERS.includes(path.split('/')[2] as Layer))
  expect(stray).toEqual([])
})

it('imports only the layers below, and the same unit by a relative path', () => {
  const wrong: string[] = []
  for (const [path, text] of code) {
    const from = unitOf(path)
    for (const spec of specifiers(text)) {
      if (spec.startsWith('.')) {
        const target = resolveRelative(path, spec)
        if (unitOf(target).unit !== from.unit) wrong.push(`${path}: ${spec} leaves ${from.unit}`)
        continue
      }
      if (!spec.startsWith('@/')) continue
      // A test may read the site's stylesheet as text, to check a token or a variant it relies on.
      if (isTest(path) && /^@\/app\/styles\/[\w-]+\.css\?raw$/.test(spec)) continue
      const to = unitOf(`/src/${spec.slice(2)}`)
      if (to.unit === from.unit) {
        wrong.push(`${path}: ${spec} is its own unit; import it by a relative path`)
        continue
      }
      const below = LAYERS.indexOf(to.layer) < LAYERS.indexOf(from.layer)
      // Inside shared the segments use one another; an entity may use another entity's public API.
      const sideways = (from.layer === 'shared' || from.layer === 'entities') && to.layer === from.layer
      if (!below && !sideways) wrong.push(`${path}: ${spec} is not below ${from.layer}`)
    }
  }
  expect(wrong).toEqual([])
})

it('enters another slice only through its public API', () => {
  const deep: string[] = []
  for (const [path, text] of code) {
    // A test may reach inside a slice to mock or to check one part of it.
    if (isTest(path)) continue
    for (const spec of specifiers(text)) {
      if (!spec.startsWith('@/')) continue
      const [layer, slice, ...rest] = spec.slice(2).split('/')
      if (SLICED.includes(layer as Layer) && slice && rest.length > 0) deep.push(`${path}: ${spec}`)
    }
  }
  expect(deep).toEqual([])
})

it('gives every slice a public API', () => {
  const slices = new Set(
    Object.keys(FILES)
      .map((path) => path.split('/'))
      .filter((p) => SLICED.includes(p[2] as Layer) && p.length > 4)
      .map((p) => `/src/${p[2]}/${p[3]}`),
  )
  const missing = [...slices].filter((slice) => !(`${slice}/index.ts` in FILES))
  expect(missing).toEqual([])
})

it('keeps every file short enough to read whole', () => {
  const long = Object.entries(FILES)
    .map(([path, text]) => ({ path, lines: text.split('\n').length - 1 }))
    .filter(({ path, lines }) => lines > (isTest(path) ? MAX_TEST_LINES : MAX_LINES))
    .map(({ path, lines }) => `${path}: ${lines}`)
  expect(long).toEqual([])
})
