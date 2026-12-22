import { expect, it } from 'vitest'
import { ringStep } from './segmentMarker'

// FAQ, About, Legal.
it('goes straight back across the tabs between when a finger picks the first tab from the last', () => {
  expect(ringStep(2, 0, 3, false)).toEqual({ forward: false, wrap: false })
  expect(ringStep(0, 2, 3, false)).toEqual({ forward: true, wrap: false })
})

it('goes round the end only for the gamepad step past the last tab', () => {
  expect(ringStep(2, 0, 3, true)).toEqual({ forward: true, wrap: true })
  expect(ringStep(0, 2, 3, true)).toEqual({ forward: false, wrap: true })
  // Next to each other there is nothing to go round.
  expect(ringStep(1, 2, 3, true)).toEqual({ forward: true, wrap: false })
})
