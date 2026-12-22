import { expect, it } from 'vitest'
import { pixelPaths } from './pixelPaths'

it('draws a row run of one colour as one rectangle, not a rect per pixel', () => {
  const { fill, cut } = pixelPaths(['.##c#', '#....'])
  expect(fill).toBe('M1 0h2v1h-2zM4 0h1v1h-1zM0 1h1v1h-1z')
  expect(cut).toBe('M3 0h1v1h-1z')
})
