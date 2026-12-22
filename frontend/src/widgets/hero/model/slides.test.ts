import { expect, it } from 'vitest'
import { SLIDES, nextSlide, phoneScreen } from './slides'

it('cycles through every slide and back to the first', () => {
  const seen = [0]
  for (let i = 0; i < SLIDES.length; i++) seen.push(nextSlide(seen.at(-1)!, SLIDES.length))
  expect(seen).toEqual([...SLIDES.map((_, i) => i), 0])
})

// A phone takes the lighter clips in either orientation; a small tablet already has the 1080p ones.
it('tells a phone from a tablet by the short side of its screen', () => {
  expect(phoneScreen({ width: 375, height: 812 })).toBe(true)
  expect(phoneScreen({ width: 812, height: 375 })).toBe(true)
  expect(phoneScreen({ width: 744, height: 1133 })).toBe(false)
  expect(phoneScreen({ width: 1920, height: 1080 })).toBe(false)
})

it('gives every clip a lighter one beside it', () => {
  for (const s of SLIDES) expect(s.small).toBe(s.video.replace(/\.webm$/, '-720.webm'))
})
