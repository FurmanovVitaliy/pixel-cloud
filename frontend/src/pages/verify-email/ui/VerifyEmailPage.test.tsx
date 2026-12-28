import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { authApi } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import type { User } from '@/shared/api/types'
import { VerifyEmailPage } from './VerifyEmailPage'

const unverified: User = {
  email: 'alice@example.com',
  username: 'alice',
  avatarUrl: '',
  role: 'USER',
  emailVerified: false,
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function open(user?: User | null) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  if (user !== undefined) client.setQueryData(['me'], user)
  const router = createMemoryRouter(
    [
      { path: '/verify-email', element: <VerifyEmailPage /> },
      { path: '/login', element: <div>login screen</div> },
      { path: '/library', element: <div>library screen</div> },
    ],
    { initialEntries: ['/verify-email'] },
  )
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return router
}

it('shows a loading status until the session is known', () => {
  vi.spyOn(authApi, 'me').mockReturnValue(new Promise(() => {}))
  open()
  expect(screen.getByRole('status')).toBeTruthy()
  expect(screen.getByText('Checking your login')).toBeTruthy()
})

it('redirects logged-out and already verified accounts away', async () => {
  const guest = open(null)
  await waitFor(() => expect(guest.state.location.pathname).toBe('/login'))
  cleanup()

  const verified = open({ ...unverified, emailVerified: true })
  await waitFor(() => expect(verified.state.location.pathname).toBe('/library'))
})

it('validates the code locally, submits 6 digits and lands in the library', async () => {
  const verify = vi.spyOn(authApi, 'verifyEmail').mockResolvedValueOnce({ success: true, message: 'ok' })
  vi.spyOn(authApi, 'me').mockResolvedValue({ ...unverified, emailVerified: true })
  const router = open(unverified)

  const input = screen.getByLabelText<HTMLInputElement>('Verification code')
  fireEvent.change(input, { target: { value: '12a3' } })
  expect(input.value).toBe('123')
  fireEvent.click(screen.getByRole('button', { name: 'Confirm email' }))
  expect(verify).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(input)
  expect(screen.getByText('Enter all 6 digits.')).toBeTruthy()

  fireEvent.change(input, { target: { value: '123456' } })
  fireEvent.click(screen.getByRole('button', { name: 'Confirm email' }))
  await waitFor(() => expect(verify).toHaveBeenCalledWith('123456'))
  await waitFor(() => expect(router.state.location.pathname).toBe('/library'))
})

it('selects a rejected code and clears the error when edited or resent', async () => {
  vi.spyOn(authApi, 'verifyEmail').mockRejectedValueOnce(new ApiError(400, { service_code: 'API-025' }))
  const resend = vi.spyOn(authApi, 'resendVerification').mockResolvedValueOnce({ success: true, message: 'ok' })
  open(unverified)

  const input = screen.getByLabelText<HTMLInputElement>('Verification code')
  fireEvent.change(input, { target: { value: '999999' } })
  fireEvent.click(screen.getByRole('button', { name: 'Confirm email' }))
  await screen.findByText('This code is wrong or has expired.')
  expect(document.activeElement).toBe(input)
  expect([input.selectionStart, input.selectionEnd]).toEqual([0, 6])

  fireEvent.change(input, { target: { value: '12345' } })
  await waitFor(() => expect(screen.queryByText('This code is wrong or has expired.')).toBeNull())

  fireEvent.click(screen.getByRole('button', { name: 'Send again' }))
  await screen.findByText('A new code is on its way.')
  expect(resend).toHaveBeenCalledTimes(1)
  expect(input.value).toBe('')
})

it('logs out back to the login screen', async () => {
  const logout = vi.spyOn(authApi, 'logout').mockResolvedValueOnce({ success: true, message: 'ok' })
  const router = open(unverified)
  fireEvent.click(screen.getByRole('button', { name: 'Log out' }))
  await waitFor(() => expect(logout).toHaveBeenCalledTimes(1))
  await waitFor(() => expect(router.state.location.pathname).toBe('/login'))
})
