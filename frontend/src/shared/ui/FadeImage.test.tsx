import { cleanup, fireEvent, render } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { FadeImage } from './FadeImage'

afterEach(cleanup)

const layers = (box: HTMLElement) =>
  Array.from(box.querySelectorAll('img'), (img) => img.getAttribute('src') + (img.dataset.ready ? ' seen' : ''))

it('keeps the picture on screen until the next one has loaded', () => {
  const { container, rerender } = render(<FadeImage src="a" />)
  fireEvent.load(container.querySelector('img')!)
  rerender(<FadeImage src="b" />)
  expect(layers(container)).toEqual(['a seen', 'b'])
  // b is passed over before it loads: a, the one in sight, stays under c.
  rerender(<FadeImage src="c" />)
  expect(layers(container)).toEqual(['a seen', 'c'])
  fireEvent.load(container.querySelector('img:last-child')!)
  expect(layers(container)).toEqual(['a seen', 'c seen'])
  rerender(<FadeImage src="a" />)
  expect(layers(container)).toEqual(['c seen', 'a'])
})

it('goes straight back to the picture still in sight', () => {
  const { container, rerender } = render(<FadeImage src="a" />)
  fireEvent.load(container.querySelector('img')!)
  rerender(<FadeImage src="b" />)
  rerender(<FadeImage src="a" />)
  expect(layers(container)).toEqual(['a seen'])
})

// Back to the first picture while the second is still fading in over it: the first one's element
// had loaded long ago and stayed hidden under the second for good.
it('shows a picture again when it returns in the middle of a fade', () => {
  const { container, rerender } = render(<FadeImage src="a" />)
  fireEvent.load(container.querySelector('img')!)
  const first = container.querySelector('img')
  rerender(<FadeImage src="b" />)
  fireEvent.load(container.querySelector('img:last-child')!)
  rerender(<FadeImage src="a" />)
  expect(layers(container)).toEqual(['b seen', 'a'])
  expect(container.querySelector('img:last-child')).not.toBe(first)
})
