import { expect, it } from 'vitest'

const SOURCES = import.meta.glob<string>(['/src/**/*.{ts,tsx}', '!/src/**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

// Text under 12px is not read from a couch or on a phone. Only the gamepad's button names (key caps,
// not text), the TV's filter handle and the on-screen keyboard and gamepad of the player are smaller.
it('draws no text under 12px outside the key caps', () => {
  const allowed = new Set([
    '/src/shared/pad/PadHint.tsx',
    '/src/pages/library/ui/LibraryPage.tsx',
    '/src/shared/pad/PadKeyboard.tsx',
    '/src/features/touch-gamepad/ui/TouchGamepad.tsx',
  ])
  const small = Object.entries(SOURCES)
    .filter(([path, text]) => /text-\[(?:[0-9]|1[01])px\]/.test(text) && !allowed.has(path))
    .map(([path]) => path)
  expect(small).toEqual([])
  // In the library only the TV's handle counter keeps 10px.
  expect(SOURCES['/src/pages/library/ui/LibraryPage.tsx']!.match(/text-\[1[01]px\]/g)).toEqual(['text-[10px]'])
})
