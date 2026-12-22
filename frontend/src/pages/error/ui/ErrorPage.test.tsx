import { cleanup, render, screen } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { ErrorPage } from './ErrorPage'

afterEach(cleanup)

function Broken(): never {
  throw new Error('broken page')
}

it('shows the site error screen with a way on when a page fails to draw', () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  const router = createMemoryRouter([{ path: '/', element: <Broken />, errorElement: <ErrorPage /> }])
  render(<RouterProvider router={router} />)
  expect(screen.getByRole('heading', { name: 'Something went wrong' })).toBeTruthy()
  expect(screen.getByRole('button', { name: /Reload/ })).toBeTruthy()
  vi.restoreAllMocks()
})
