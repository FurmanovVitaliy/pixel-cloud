import { cleanup, createEvent, fireEvent, render } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { Swap } from './Swap'

afterEach(cleanup)

const seen = () =>
  [...document.querySelectorAll<HTMLElement>('.home-swap')].map(
    (layer) => (layer.dataset.leaving ? 'out ' : 'in ') + layer.textContent,
  )

it('lets the old content leave while the next loads, and keeps what did not change', () => {
  const { rerender } = render(<Swap id="a">A</Swap>)
  rerender(<Swap id="a">A, edited</Swap>)
  expect(seen()).toEqual(['in A, edited'])
  const still = document.querySelector('.home-swap')

  rerender(<Swap id={undefined}>{null}</Swap>)
  expect(seen()).toEqual(['out A, edited'])
  rerender(<Swap id="b">B</Swap>)
  expect(seen()).toEqual(['out A, edited', 'in B'])
  expect(document.querySelector('[data-leaving]')).toBe(still)
  // jsdom knows no animations, so React listens there for the prefixed name.
  for (const name of ['animationend', 'webkitAnimationEnd'])
    fireEvent(still!, createEvent(name, still!, { bubbles: true }))
  expect(seen()).toEqual(['in B'])
})

it('comes back to the content that was leaving', () => {
  const { rerender } = render(<Swap id="a">A</Swap>)
  rerender(<Swap id="b">B</Swap>)
  rerender(<Swap id="a">A</Swap>)
  expect(seen()).toEqual(['out B', 'in A'])
})
