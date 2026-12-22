import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { passwordLogin } from '@/features/auth'
import { ApiError } from '@/shared/api/client'
import { LoginPage } from './LoginPage'

vi.mock('@/features/auth', () => ({ passwordLogin: vi.fn() }))

afterEach(() => {
  cleanup()
  vi.resetAllMocks()
})

function open() {
  const router = createMemoryRouter(
    [
      { path: '/login', element: <LoginPage /> },
      { path: '/forgot-password', element: <div /> },
    ],
    { initialEntries: ['/login'] },
  )
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

it('keeps invalid credentials local and sends only the email into the recovery screen', async () => {
  const router = open()
  const email = screen.getByLabelText('Email')
  fireEvent.change(email, { target: { value: 'incomplete' } })
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'a password' } })
  fireEvent.click(screen.getByRole('button', { name: 'Log in' }))
  expect(document.activeElement).toBe(email)
  expect(passwordLogin).not.toHaveBeenCalled()
  fireEvent.change(email, { target: { value: 'alice@example.com' } })
  fireEvent.click(screen.getByRole('link', { name: 'Forgot password?' }))
  await waitFor(() => expect(router.state.location.pathname).toBe('/forgot-password'))
  expect(router.state.location.state).toEqual({ email: 'alice@example.com' })
})

it('selects a refused password and clears the error when the user edits the form', async () => {
  vi.mocked(passwordLogin).mockRejectedValueOnce(new ApiError(401, {}))
  open()
  const password = screen.getByLabelText<HTMLInputElement>('Password')
  fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'alice@example.com' } })
  fireEvent.change(password, { target: { value: 'wrong' } })
  fireEvent.click(screen.getByRole('button', { name: 'Log in' }))
  await screen.findByText('The email or password is wrong.')
  expect(document.activeElement).toBe(password)
  expect([password.selectionStart, password.selectionEnd]).toEqual([0, 5])
  fireEvent.change(password, { target: { value: 'updated' } })
  await waitFor(() => expect(password.getAttribute('aria-invalid')).toBe('false'))
})
