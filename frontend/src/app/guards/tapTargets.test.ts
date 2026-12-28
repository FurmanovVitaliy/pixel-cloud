import { expect, it } from 'vitest'

const SOURCES = import.meta.glob<string>(['/src/**/*.tsx', '!/src/**/*.test.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

// A button forced down to 36px (h-9!) left its variant's touch target behind: "Change password",
// the account's row actions and the filter window's buttons were 36px under a finger. Each one
// carries tap-44, which reaches 44px on a touch screen.
it('gives every button forced to 36px a 44px target under a finger', () => {
  const bare = Object.entries(SOURCES).flatMap(([path, text]) =>
    [...text.matchAll(/className=\{?[`"][^`"]*\bh-9![^`"]*[`"]/g)]
      .map((m) => m[0])
      .filter((cls) => !cls.includes('tap-44'))
      .map((cls) => `${path}: ${cls}`),
  )
  expect(bare).toEqual([])
})
