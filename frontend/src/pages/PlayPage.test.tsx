import { cleanup, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { PlayPage } from './PlayPage'

vi.mock('../auth/useMe', () => ({ useMe: () => ({ user: { email: 'p@example.com' }, error: null }) }))
vi.mock('../keys/useKeys', () => ({
  usePlayerKeys: () => ({ status: 'loading' }),
  keysActions: {},
}))

afterEach(cleanup)

// The screens over the game (the saves' form, connecting, an ended session) are centred while they
// fit. In a phone's browser tab (375×635) the saves' form is taller than the screen and lost its
// title and its "Play without saves" to the two edges: the screen scrolls instead.
it('lets a screen over the game scroll when it is taller than the window', () => {
  const router = createMemoryRouter([{ path: '/session/:gameId', element: <PlayPage /> }], {
    initialEntries: ['/session/g1'],
  })
  render(<RouterProvider router={router} />)
  const column = screen.getByText('Opening your saved games').closest('[role="status"]') as HTMLElement
  expect(column.className.split(' ')).toEqual(expect.arrayContaining(['min-h-full', 'justify-center']))
  expect(column.parentElement!.className.split(' ')).toContain('overflow-y-auto')
})
