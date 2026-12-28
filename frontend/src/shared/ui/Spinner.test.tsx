import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { Spinner } from './Spinner'

afterEach(cleanup)

// The wait stood in the middle of a 40vh block at the top of the page ("Loading the game" a
// quarter down an iPad): it takes the page's whole area now, as an outcome's StateScreen does.
it('stands in the middle of the whole area it is given', () => {
  render(<Spinner label="Loading the game" />)
  const box = screen.getByRole('status').className.split(' ')
  expect(box).toEqual(expect.arrayContaining(['h-full', 'justify-center', 'items-center']))
})
