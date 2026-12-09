import { expect, it } from 'vitest'
import { SLIDES, nextSlide } from './slides'

it('cycles through every slide and back to the first', () => {
  const seen = [0]
  for (let i = 0; i < SLIDES.length; i++) seen.push(nextSlide(seen.at(-1)!, SLIDES.length))
  expect(seen).toEqual([...SLIDES.map((_, i) => i), 0])
})
